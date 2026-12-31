// Package cache owns every Redis interaction: the link cache that fronts the
// redirect path, unique-visitor deduplication, and rate limiting. No other
// package issues Redis commands.
package cache

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/mheob/kurze-url/apps/api/internal/link"
)

//go:embed lua/ratelimit.lua
var rateLimitSource string

var rateLimitScript = redis.NewScript(rateLimitSource)

//go:embed lua/ratelimit_peek.lua
var rateLimitPeekSource string

var rateLimitPeekScript = redis.NewScript(rateLimitPeekSource)

//go:embed lua/ratelimit_count.lua
var rateLimitCountSource string

var rateLimitCountScript = redis.NewScript(rateLimitCountSource)

//go:embed lua/redirect_lookup.lua
var redirectLookupSource string

var redirectLookupScript = redis.NewScript(redirectLookupSource)

// Client wraps the Redis connection with the small set of operations the
// redirect path needs. Every method costs a known number of Redis commands —
// the free tier's 500K/month ceiling is the binding constraint on this project,
// so that cost is part of each method's contract.
type Client struct {
	prefix string
	rdb    *redis.Client
}

// productionEnvironment is the single VERCEL_ENV value that gets the
// unprefixed keyspace. Every other value, and an absent one, gets its own.
const productionEnvironment = "production"

// New dials Redis from a redis:// or rediss:// URL and scopes every key this
// client touches to environment, which is config.Config.Environment — that
// is, VERCEL_ENV, defaulted to "development".
//
// The scoping exists because preview and production share one Upstash
// database: the free tier allows exactly one, so there is no second instance
// to point preview at. Without a prefix, a preview deployment — which by
// definition runs code nobody has reviewed yet — writes into the keyspace
// production serves redirects from, and `rl:invite:global`, the one key
// carrying neither a hostname nor a UUID, is spent by both at once.
//
// Only the literal "production" opens the bare keyspace. A misspelling, a
// new Vercel environment name, or a VERCEL_ENV that never arrived because
// the project stopped exposing system environment variables all land
// somewhere else instead. That direction is the point: the failure to avoid
// is a non-production deployment silently writing production's keys, and
// nothing outside this function can notice that happening.
func New(redisURL, environment string) (*Client, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("cache: parse redis url: %w", err)
	}
	return &Client{prefix: keyPrefix(environment), rdb: redis.NewClient(opts)}, nil
}

// keyPrefix maps an environment to the prefix every key of this client
// carries. An empty environment is deliberately not production; see New.
func keyPrefix(environment string) string {
	switch environment {
	case productionEnvironment:
		return ""
	case "":
		return "unknown:"
	default:
		return environment + ":"
	}
}

// Key reports the actual Redis key this client uses for a logical key. Every
// method below applies it already; this exists for the two callers that go
// around them — Raw() in tests asserting on exact keys, and nothing else.
func (c *Client) Key(key string) string { return c.prefix + key }

// Close releases the underlying Redis connection pool.
func (c *Client) Close() error {
	return c.rdb.Close()
}

// Raw exposes the underlying client. It exists for tests that need to assert
// on exact keys, and for the health check's PING; handlers must use the
// methods above. A caller reaching a key through here gets no prefix — pass
// it through Key first, or the read looks in production's keyspace.
func (c *Client) Raw() *redis.Client { return c.rdb }

// Allow applies a sliding-window rate limit to key. Costs one Redis command
// (a single EVAL, regardless of how many operations the script performs).
// WithinLimit and Increment below count differently — two commands each,
// the operations inside their scripts rather than the EVAL wrapping them —
// deliberately the more conservative reading, since Upstash does not
// document which of the two a Lua EVAL is billed as.
//
// A limit of 0 refuses everything: the script compares `>= limit`, so an
// empty window already satisfies it. That is the opposite of this codebase's
// convention, where 0 means an axis is not enforced, and it inverts rather
// than degrades — so every caller that treats 0 as off guards for it before
// calling. `allowInvite`'s global half is the one deliberate exception: 0
// there refuses every invitation, which is why it has no guard.
func (c *Client) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, int, error) {
	res, err := rateLimitScript.Run(ctx, c.rdb,
		[]string{c.Key(key)},
		limit,
		int(window.Seconds()),
		time.Now().UnixMilli(),
	).Int64Slice()
	if err != nil {
		return false, 0, fmt.Errorf("cache: rate limit: %w", err)
	}
	if len(res) != 2 {
		return false, 0, fmt.Errorf("cache: rate limit: unexpected reply length %d", len(res))
	}
	return res[0] == 1, int(res[1]), nil
}

// WithinLimit reports whether one more event on this key would stay inside
// limit over window, without recording one. Two Redis commands, no writes.
//
// It is the read half of the pair Allow collapses into a single step. Use
// Allow wherever every attempt should count; use this with Increment where
// only some attempts should — the password interstitial charges failures and
// lets a visitor who knows the password through for free.
//
// Like Allow, it has no notion of "disabled": a limit of 0 evaluates
// `0 >= 0` and refuses everything. Its one caller, the password-failure
// counter in verify.go, guards for that before calling.
func (c *Client) WithinLimit(
	ctx context.Context, key string, limit int, window time.Duration,
) (bool, error) {
	res, err := rateLimitPeekScript.Run(ctx, c.rdb,
		[]string{c.Key(key)},
		limit,
		int(window.Seconds()),
		time.Now().UnixMilli(),
	).Int64()
	if err != nil {
		return false, fmt.Errorf("cache: within limit: %w", err)
	}
	return res == 1, nil
}

// Increment records one event on this key, in the same sliding window
// WithinLimit reads. Two Redis commands.
func (c *Client) Increment(ctx context.Context, key string, window time.Duration) error {
	if err := rateLimitCountScript.Run(ctx, c.rdb,
		[]string{c.Key(key)},
		int(window.Seconds()),
		time.Now().UnixMilli(),
	).Err(); err != nil {
		return fmt.Errorf("cache: increment: %w", err)
	}
	return nil
}

// Lookup is the result of a redirect-path cache read.
type Lookup struct {
	// Found reports whether a live link record was cached.
	Found bool
	// NegativelyCached reports that a recent lookup already established there
	// is no such link — the caller must not hit Postgres again.
	NegativelyCached bool
	Link             link.Cached
	// UniqueVisit is true when this visitor hash had not been seen for this
	// link today. Always false for a link that has a password or whose click
	// counting is off. Meaningless unless Found is true.
	UniqueVisit bool
}

// LookupForRedirect reads the cached link and deduplicates the visitor in one
// Redis command. visitorHash must be the daily-rotating hash from
// analytics.VisitorHash — a raw IP must never reach this method.
func (c *Client) LookupForRedirect(
	ctx context.Context,
	cacheKey, visitorHash, day string,
	uniqueTTL time.Duration,
) (Lookup, error) {
	res, err := redirectLookupScript.Run(ctx, c.rdb,
		[]string{c.Key(cacheKey)},
		// Prefixed too: the script concatenates this with the link id and the
		// day to build the unique-visitor set key itself, so leaving it bare
		// while MarkUniqueVisit prefixes would put the two paths in different
		// sets and count every returning visitor as new — with no error.
		c.Key(link.UniqueSetPrefix),
		visitorHash,
		day,
		int(uniqueTTL.Seconds()),
	).Slice()
	if err != nil {
		return Lookup{}, fmt.Errorf("cache: redirect lookup: %w", err)
	}
	if len(res) != 2 {
		return Lookup{}, fmt.Errorf("cache: redirect lookup: unexpected reply length %d", len(res))
	}

	raw, ok := res[0].(string)
	if !ok {
		return Lookup{}, nil // nil reply: cache miss
	}
	if raw == link.NotFoundSentinel {
		return Lookup{NegativelyCached: true}, nil
	}

	_, rest, found := strings.Cut(raw, "|")
	if !found {
		return Lookup{}, fmt.Errorf("cache: redirect lookup: malformed cached value")
	}
	_, payload, found := strings.Cut(rest, "|")
	if !found {
		return Lookup{}, fmt.Errorf("cache: redirect lookup: malformed cached value")
	}

	var cached link.Cached
	if err := json.Unmarshal([]byte(payload), &cached); err != nil {
		return Lookup{}, fmt.Errorf("cache: redirect lookup: decode: %w", err)
	}

	unique, _ := res[1].(int64)
	return Lookup{Found: true, Link: cached, UniqueVisit: unique == 1}, nil
}

// PutLink caches a link record. The stored value is
// "<link id>|<0 or 1>|<json>" so the lookup script can extract the id and the
// has-password flag without parsing JSON. The flag lets the script skip
// marking a visitor unique for a password-protected link, whose click is only
// ever recorded once the password verifies.
func (c *Client) PutLink(ctx context.Context, cacheKey string, l link.Cached, ttl time.Duration) error {
	payload, err := json.Marshal(l)
	if err != nil {
		return fmt.Errorf("cache: encode link: %w", err)
	}
	hasPassword := "0"
	if l.HasPassword {
		hasPassword = "1"
	}
	value := l.ID.String() + "|" + hasPassword + "|" + string(payload)
	if err := c.rdb.Set(ctx, c.Key(cacheKey), value, ttl).Err(); err != nil {
		return fmt.Errorf("cache: put link: %w", err)
	}
	return nil
}

// PutNotFound negatively caches an unresolvable key for a short TTL.
func (c *Client) PutNotFound(ctx context.Context, cacheKey string, ttl time.Duration) error {
	if err := c.rdb.Set(ctx, c.Key(cacheKey), link.NotFoundSentinel, ttl).Err(); err != nil {
		return fmt.Errorf("cache: put not-found: %w", err)
	}
	return nil
}

// MarkUniqueVisit records a visitor against a link's daily set, for the
// cache-miss path where LookupForRedirect had no link id to work with.
func (c *Client) MarkUniqueVisit(
	ctx context.Context,
	linkID, day, visitorHash string,
	ttl time.Duration,
) (bool, error) {
	key := c.Key(link.UniqueSetPrefix + linkID + ":" + day)
	added, err := c.rdb.SAdd(ctx, key, visitorHash).Result()
	if err != nil {
		return false, fmt.Errorf("cache: mark unique visit: %w", err)
	}
	if added == 1 {
		if err := c.rdb.Expire(ctx, key, ttl).Err(); err != nil {
			return false, fmt.Errorf("cache: mark unique visit: expire: %w", err)
		}
	}
	return added == 1, nil
}

// InvalidateLink drops a cached link. Every mutation of a link in plan 2 must
// call this, or a 302's "destination changes take effect immediately" promise
// is only true after LinkCacheTTL elapses.
func (c *Client) InvalidateLink(ctx context.Context, cacheKey string) error {
	if err := c.rdb.Del(ctx, c.Key(cacheKey)).Err(); err != nil {
		return fmt.Errorf("cache: invalidate link: %w", err)
	}
	return nil
}
