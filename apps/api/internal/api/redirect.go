package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/mheob/kurze-url/apps/api/internal/analytics"
	"github.com/mheob/kurze-url/apps/api/internal/cache"
	"github.com/mheob/kurze-url/apps/api/internal/db"
	"github.com/mheob/kurze-url/apps/api/internal/link"
	"github.com/mheob/kurze-url/apps/api/internal/pages"
	slugpkg "github.com/mheob/kurze-url/apps/api/internal/slug"
)

// HandleRedirect serves GET /{slug} on a short-link hostname. This is the hot
// path: it never waits on anything optional. Click recording goes into an
// in-memory buffer, and a Redis failure degrades the response rather than
// failing it.
func (d Deps) HandleRedirect(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := pages.Negotiate(r.Header.Get("Accept-Language"))

	// Slugs are case-insensitive: they are stored lowercase, so the incoming
	// one is folded before it becomes a cache key or a query parameter. This
	// is a string operation on a short string — no extra Redis command, no
	// extra query, so the hot path's cost is unchanged.
	slug := slugpkg.Normalize(chi.URLParam(r, "slug"))
	hostname := Hostname(r.Host)
	ip := ClientIP(r)
	now := d.now()

	if !d.allowRedirect(ctx, ip) {
		w.Header().Set("Retry-After", "60")
		pages.RenderError(w, http.StatusTooManyRequests, locale, pages.KindRateLimited)
		return
	}

	cacheKey := link.CacheKey(hostname, slug)
	visitor := analytics.VisitorHash(d.Config.VisitorSalt, ip, r.UserAgent(), now)
	day := analytics.Day(now)

	lookup, err := d.Cache.LookupForRedirect(ctx, cacheKey, visitor, day, d.Config.UniqueVisitorTTL)
	if err != nil {
		// Degrade to Postgres rather than failing the redirect.
		d.Log.Error("redirect cache lookup failed", "error", err, "hostname", hostname)
		lookup = cache.Lookup{}
	}

	if lookup.NegativelyCached {
		pages.RenderError(w, http.StatusNotFound, locale, pages.KindNotFound)
		return
	}

	resolved := lookup.Link
	unique := lookup.UniqueVisit

	if !lookup.Found {
		resolved, unique, err = d.resolveFromDatabase(ctx, hostname, slug, cacheKey, visitor, day)
		if errors.Is(err, pgx.ErrNoRows) {
			pages.RenderError(w, http.StatusNotFound, locale, pages.KindNotFound)
			return
		}
		if err != nil {
			d.Log.Error("redirect database lookup failed", "error", err, "hostname", hostname, "slug", slug)
			pages.RenderError(w, http.StatusInternalServerError, locale, pages.KindServerError)
			return
		}
	}

	if !d.admit(w, r, locale, resolved, hostname, slug, now) {
		return
	}

	if resolved.HasPassword {
		// Not a click yet — the click is recorded when the password verifies.
		pages.RenderPasswordPrompt(w, http.StatusOK, locale, "/"+slug+"/verify", false)
		return
	}

	if resolved.AnalyticsEnabled {
		d.Recorder.Record(resolved.ID, now, analytics.ExtractDimensions(r), unique)
	}
	d.writeRedirect(w, r, resolved)
}

// allowRedirect applies the per-IP redirect rate limit. It fails open: if
// Redis is unreachable the redirect still works, because availability of the
// redirect is the product. The failure is logged loudly instead.
func (d Deps) allowRedirect(ctx context.Context, ip string) bool {
	// Zero means the axis is off, the convention every other per-subject
	// limit follows. Without this the meaning inverts rather than degrades:
	// Allow's script compares `>= limit`, so a zero refuses every redirect on
	// the instance instead of none, and an operator setting it is far likelier
	// to mean "no limit" than "serve nothing".
	if d.Cache == nil || d.Config.RedirectRateLimitPerMin <= 0 {
		return true
	}

	allowed, _, err := d.Cache.Allow(ctx, "rl:redirect:"+analytics.RateLimitKey(d.Config.VisitorSalt, ip),
		d.Config.RedirectRateLimitPerMin, time.Minute)
	if err != nil {
		d.Log.Error("redirect rate limit unavailable, failing open", "error", err)
		return true
	}
	return allowed
}

func (d Deps) resolveFromDatabase(
	ctx context.Context,
	hostname, slug, cacheKey, visitor, day string,
) (link.Cached, bool, error) {
	row, err := d.Queries.GetLinkForRedirect(ctx, db.GetLinkForRedirectParams{
		Hostname: hostname,
		Slug:     slug,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if putErr := d.Cache.PutNotFound(ctx, cacheKey, d.Config.NotFoundCacheTTL); putErr != nil {
			d.Log.Error("negative cache write failed", "error", putErr)
		}
		return link.Cached{}, false, err
	}
	if err != nil {
		return link.Cached{}, false, err
	}

	resolved := link.Cached{
		ID:             row.ID,
		TeamID:         row.TeamID,
		DestinationURL: row.DestinationURL,
		RedirectType:   int(row.RedirectType),
		State:          row.State,
		ExpiresAt:      row.ExpiresAt,
		HasPassword:    row.HasPassword,

		AnalyticsEnabled: row.AnalyticsEnabled,
	}

	if err := d.Cache.PutLink(ctx, cacheKey, resolved, d.Config.LinkCacheTTL); err != nil {
		// Warn, not Error, so this does not become a Sentry event. Reaching
		// this line at all means the lookup above already missed, and the
		// only thing that makes a write fail while the read succeeded is
		// Redis being unreachable — which "redirect cache lookup failed"
		// has already reported. During an outage this fires on every single
		// redirect, and it says nothing the lookup failure did not.
		d.Log.Warn("link cache write failed", "error", err)
	}

	// The lookup script had no link id to deduplicate against on a miss, so
	// the visitor is recorded here instead — unless the link is password
	// protected, in which case the click (and its uniqueness) is only ever
	// recorded once the password verifies, or its click counting is off, in
	// which case no visitor hash may be stored at all.
	var unique bool
	if resolved.AnalyticsEnabled && !resolved.HasPassword {
		unique, err = d.Cache.MarkUniqueVisit(ctx, resolved.ID.String(), day, visitor, d.Config.UniqueVisitorTTL)
		if err != nil {
			// Warn for the same reason as the cache write above: during a
			// Redis outage this is the fourth error-level log of one
			// redirect, and the first of them already named the cause. The
			// cost of getting it wrong is an undercounted unique visitor,
			// not a broken redirect.
			d.Log.Warn("unique-visitor dedup failed", "error", err)
		}
	}

	return resolved, unique, nil
}

// unavailable reports whether a link must not be followed, and with what.
func unavailable(l link.Cached, now time.Time) (int, pages.Kind, bool) {
	if l.ExpiresAt != nil && !now.Before(*l.ExpiresAt) {
		return http.StatusGone, pages.KindExpired, true
	}

	switch l.State {
	case "active":
		return 0, "", false
	case "disabled":
		return http.StatusGone, pages.KindDisabled, true
	case "expired":
		return http.StatusGone, pages.KindExpired, true
	case "flagged":
		return http.StatusForbidden, pages.KindFlagged, true
	default:
		return http.StatusGone, pages.KindDisabled, true
	}
}

// isSafeRedirectTarget is read-side defence in depth. Creation-time
// validation (the HTTPS-only allowlist, SSRF guards) belongs to the next
// plan and is correctly absent here — but a stored destination must never be
// handed to the browser unless it is at least an absolute http or https URL.
func isSafeRedirectTarget(destination string) bool {
	parsed, err := url.Parse(destination)
	if err != nil || !parsed.IsAbs() {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func (d Deps) writeRedirect(w http.ResponseWriter, r *http.Request, l link.Cached) {
	if !isSafeRedirectTarget(l.DestinationURL) {
		d.Log.Error("stored destination is not a safe absolute http(s) URL", "link_id", l.ID)
		locale := pages.Negotiate(r.Header.Get("Accept-Language"))
		pages.RenderError(w, http.StatusInternalServerError, locale, pages.KindServerError)
		return
	}

	status := http.StatusFound
	if l.RedirectType == http.StatusMovedPermanently {
		status = http.StatusMovedPermanently
	} else {
		// A 302 promises a fresh lookup every time; say so explicitly rather
		// than leaving it to an intermediary's heuristics.
		w.Header().Set("Cache-Control", "no-store")
	}

	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, l.DestinationURL, status)
}
