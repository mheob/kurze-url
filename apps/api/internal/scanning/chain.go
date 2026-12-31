package scanning

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// UserAgent names this service on the requests it makes to follow a
// destination's redirects. It says what it is and where to read about it
// rather than posing as a browser, and "Bot" is what makes this API's own
// redirect surface count such a request as a bot's click.
const UserAgent = "KurzeUrlBot/1.0 (+https://github.com/mheob/kurze-url)"

const (
	// followTimeout caps the time spent following redirects in one Check. The
	// sweep is what it is for: 10 of its 25 seconds, overlapping the lookup of
	// the stored destinations.
	followTimeout = 10 * time.Second

	// followShare and lookupShare divide what is left of the caller's own
	// deadline: redirects may take the first half, and the lookup of what they
	// led to has to be done by four fifths. The rest is the caller's, for
	// writing the verdicts down. Without that reserve a batch of slow
	// destinations would use up the sweep's budget before anything was
	// applied, and the same links would head the next batch, run after run.
	followShare = 0.5
	lookupShare = 0.8

	// hopsPerLookup is how many redirect targets one lookup asks about. The
	// lookup happens in slices so that running out of time keeps the slices
	// already answered.
	hopsPerLookup = 50
)

// Chain is where one URL's redirects lead.
type Chain struct {
	// Hops are the URLs redirected to, in order, without the first URL.
	Hops []string
	// Complete says the chain was followed to its end. False means there may
	// be more hops than these: a server did not answer, the time ran out, or
	// the chain was longer than the follower goes.
	Complete bool
}

// ChainFollower follows redirects. internal/redirectchain is the production
// one; it lives outside this package because it needs internal/destination's
// address rules, and internal/destination imports this package.
type ChainFollower interface {
	// Follow returns a Chain per URL. A URL missing from the map counts as
	// not followed. It returns once ctx ends.
	Follow(ctx context.Context, urls []string) map[string]Chain
}

// chainChecker is the Checker FollowRedirects builds.
type chainChecker struct {
	checker  Checker
	follower ChainFollower
}

// FollowRedirects wraps checker so that a URL is judged by everything it
// redirects to as well as by itself. Google calls checking the redirected URL
// appropriate, and without it a listed page hides behind any second shortener.
//
// Following can only add to a verdict, never cost one: whatever goes wrong on
// the way leaves the URL's own verdict in place, marked Incomplete. Google
// failing is different, and fails the whole check here as it does without
// following.
func FollowRedirects(checker Checker, follower ChainFollower) Checker {
	return &chainChecker{checker: checker, follower: follower}
}

func (c *chainChecker) Check(ctx context.Context, urls []string) (map[string]Result, error) {
	followCtx, cancelFollow := context.WithTimeout(ctx, min(followTimeout, shareOfDeadline(ctx, followShare)))
	defer cancelFollow()
	lookupCtx, cancelLookup := context.WithTimeout(ctx, shareOfDeadline(ctx, lookupShare))
	defer cancelLookup()

	// Side by side, because the redirect path's re-check has two seconds for
	// all of it. Buffered, so the goroutine ends even when nobody waits.
	followed := make(chan map[string]Chain, 1)
	go func() { followed <- c.follower.Follow(followCtx, urls) }()

	results, err := c.checker.Check(ctx, urls)
	if err != nil {
		return nil, err
	}
	if !anyClean(results) {
		// Nothing a redirect leads to could change these verdicts, and a
		// visitor may be waiting for this one.
		return results, nil
	}

	chains := <-followed
	hops, err := c.lookUpHops(ctx, lookupCtx, urls, results, chains)
	if err != nil {
		return nil, err
	}
	for raw, result := range results {
		results[raw] = withChain(result, chains[raw], hops)
	}
	return results, nil
}

// lookUpHops asks the checker about the redirect targets of every URL that is
// clean so far. Running out of lookupCtx is not a failure: what was answered
// by then is returned, and withChain treats the rest as unknown. Whose clock
// ran out is what tells that from Google failing, not the error, for the
// reason sweep gives in internal/api.
func (c *chainChecker) lookUpHops(
	ctx, lookupCtx context.Context,
	urls []string, results map[string]Result, chains map[string]Chain,
) (map[string]Result, error) {
	var targets []string
	seen := map[string]bool{}
	for _, raw := range urls {
		if result, ok := results[raw]; !ok || len(result.ThreatTypes) > 0 {
			continue
		}
		for _, hop := range chains[raw].Hops {
			if !seen[hop] {
				seen[hop] = true
				targets = append(targets, hop)
			}
		}
	}

	answers := make(map[string]Result, len(targets))
	for part := range slices.Chunk(targets, hopsPerLookup) {
		if lookupCtx.Err() != nil {
			break
		}
		answer, err := c.checker.Check(lookupCtx, part)
		if err != nil {
			if lookupCtx.Err() != nil && ctx.Err() == nil {
				break
			}
			return nil, fmt.Errorf("look up redirect targets: %w", err)
		}
		for hop, result := range answer {
			answers[hop] = result
		}
	}
	return answers, nil
}

// withChain is one URL's own verdict joined with those of its hops. The
// joined verdict may be relied on only as long as the shortest-lived of them.
func withChain(own Result, chain Chain, hops map[string]Result) Result {
	if len(own.ThreatTypes) > 0 {
		return own
	}
	joined := own
	joined.Incomplete = !chain.Complete
	var threats []string
	for _, hop := range chain.Hops {
		result, ok := hops[hop]
		if !ok {
			joined.Incomplete = true
			continue
		}
		joined.ValidFor = min(joined.ValidFor, result.ValidFor)
		threats = append(threats, result.ThreatTypes...)
	}
	joined.ThreatTypes = uniqueSorted(threats)
	joined.ViaRedirect = len(threats) > 0
	return joined
}

func anyClean(results map[string]Result) bool {
	for _, result := range results {
		if len(result.ThreatTypes) == 0 {
			return true
		}
	}
	return false
}

// shareOfDeadline is the given share of the time ctx has left. Without a
// deadline it is that share of a budget as long as the sweep's.
func shareOfDeadline(ctx context.Context, share float64) time.Duration {
	left := 25 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		left = time.Until(deadline)
	}
	return time.Duration(float64(left) * share)
}
