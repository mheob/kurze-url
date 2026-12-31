package scanning_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mheob/kurze-url/apps/api/internal/scanning"
)

// lookup is a Checker made of a function, and chains a ChainFollower made of
// its answers.
type lookup func(ctx context.Context, urls []string) (map[string]scanning.Result, error)

func (l lookup) Check(ctx context.Context, urls []string) (map[string]scanning.Result, error) {
	return l(ctx, urls)
}

type chains map[string]scanning.Chain

func (c chains) Follow(context.Context, []string) map[string]scanning.Chain { return c }

type followerFunc func(ctx context.Context) map[string]scanning.Chain

func (f followerFunc) Follow(ctx context.Context, _ []string) map[string]scanning.Chain {
	return f(ctx)
}

const (
	start = "https://verein.test/a"
	hop   = "https://kurz.test/b"
	end   = "http://ziel.test/c"
)

// listing answers every URL, clean for ten minutes unless listed says more.
func listing(listed map[string]scanning.Result) lookup {
	return func(_ context.Context, urls []string) (map[string]scanning.Result, error) {
		answer := map[string]scanning.Result{}
		for _, raw := range urls {
			result, ok := listed[raw]
			if !ok {
				result = scanning.Result{ValidFor: 10 * time.Minute}
			}
			answer[raw] = result
		}
		return answer, nil
	}
}

func check(t *testing.T, checker scanning.Checker, follower scanning.ChainFollower) scanning.Result {
	t.Helper()
	results, err := scanning.FollowRedirects(checker, follower).Check(t.Context(), []string{start})
	require.NoError(t, err)
	require.Len(t, results, 1, "only the URLs asked about are answered")
	return results[start]
}

func TestAListedRedirectTargetCountsAgainstTheURL(t *testing.T) {
	result := check(t,
		listing(map[string]scanning.Result{end: {ThreatTypes: []string{"MALWARE"}, ValidFor: 5 * time.Minute}}),
		chains{start: {Hops: []string{hop, end}, Complete: true}})

	require.Equal(t, scanning.Result{
		ThreatTypes: []string{"MALWARE"}, ValidFor: 5 * time.Minute, ViaRedirect: true,
	}, result)
}

func TestACleanChainIsClean(t *testing.T) {
	result := check(t,
		listing(map[string]scanning.Result{hop: {ValidFor: time.Minute}}),
		chains{start: {Hops: []string{hop, end}, Complete: true}})

	require.Equal(t, scanning.Result{ValidFor: time.Minute}, result, "valid only as long as the shortest part")
}

func TestAChainNotFollowedToItsEndIsIncomplete(t *testing.T) {
	noVerdictForTheHop := lookup(func(_ context.Context, urls []string) (map[string]scanning.Result, error) {
		if urls[0] == hop {
			return nil, nil
		}
		return map[string]scanning.Result{start: {}}, nil
	})
	for name, tc := range map[string]struct {
		checker  scanning.Checker
		follower scanning.ChainFollower
	}{
		"cut off":               {listing(nil), chains{start: {Hops: []string{hop}}}},
		"never followed":        {listing(nil), chains{}},
		"no verdict on the hop": {noVerdictForTheHop, chains{start: {Hops: []string{hop}, Complete: true}}},
	} {
		t.Run(name, func(t *testing.T) {
			result := check(t, tc.checker, tc.follower)
			require.True(t, result.Incomplete)
			require.Empty(t, result.ThreatTypes)
		})
	}
}

func TestAThreatFoundOnACutOffChainStillCounts(t *testing.T) {
	result := check(t,
		listing(map[string]scanning.Result{hop: {ThreatTypes: []string{"MALWARE"}}}),
		chains{start: {Hops: []string{hop}}})
	require.Equal(t, []string{"MALWARE"}, result.ThreatTypes)
}

// A visitor may be waiting for this answer, and no redirect can change it.
func TestAListedURLDoesNotWaitForItsRedirects(t *testing.T) {
	cancelled := make(chan struct{})
	result := check(t,
		listing(map[string]scanning.Result{start: {ThreatTypes: []string{"MALWARE"}, ValidFor: time.Minute}}),
		followerFunc(func(ctx context.Context) map[string]scanning.Chain {
			<-ctx.Done()
			close(cancelled)
			return nil
		}))

	require.Equal(t, scanning.Result{ThreatTypes: []string{"MALWARE"}, ValidFor: time.Minute}, result)
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("the following went on after the check was over")
	}
}

func TestAURLWithoutAVerdictGetsNoneFromItsRedirects(t *testing.T) {
	results, err := scanning.FollowRedirects(
		lookup(func(context.Context, []string) (map[string]scanning.Result, error) { return nil, nil }),
		chains{start: {Hops: []string{hop}, Complete: true}},
	).Check(t.Context(), []string{start})
	require.NoError(t, err)
	require.Empty(t, results)
}

func TestGoogleFailingFailsTheCheckWithRedirectsToo(t *testing.T) {
	for _, failing := range []string{start, hop} {
		checker := lookup(func(ctx context.Context, urls []string) (map[string]scanning.Result, error) {
			if urls[0] == failing {
				return nil, fmt.Errorf("search: %w", scanning.ErrQuotaExceeded)
			}
			return listing(nil)(ctx, urls)
		})
		_, err := scanning.FollowRedirects(checker, chains{start: {Hops: []string{hop}, Complete: true}}).
			Check(t.Context(), []string{start})
		require.True(t, scanning.QuotaExceeded(err), "failing on %s", failing)
	}
}

// The caller needs time to write the verdicts down. Slow destinations and a
// slow second lookup must leave it some, and must not cost it the verdicts
// the first lookup already gave.
func TestFollowingLeavesTheCallerPartOfItsTime(t *testing.T) {
	const budget = time.Second
	untilItsDeadline := followerFunc(func(ctx context.Context) map[string]scanning.Chain {
		<-ctx.Done()
		return map[string]scanning.Chain{start: {Hops: []string{hop}}}
	})
	slowOnHops := lookup(func(ctx context.Context, urls []string) (map[string]scanning.Result, error) {
		if urls[0] == hop {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return listing(nil)(ctx, urls)
	})
	ctx, cancel := context.WithTimeout(t.Context(), budget)
	defer cancel()

	started := time.Now()
	results, err := scanning.FollowRedirects(slowOnHops, untilItsDeadline).Check(ctx, []string{start})

	require.NoError(t, err)
	require.NoError(t, ctx.Err(), "the caller's budget is spent")
	require.Less(t, time.Since(started), budget*9/10)
	require.Equal(t, scanning.Result{ValidFor: 10 * time.Minute, Incomplete: true}, results[start])
}

// Hops are looked up in slices; the ones answered before the time ran out
// keep their answer.
func TestALateSliceOfHopsDoesNotCostTheEarlierOnes(t *testing.T) {
	var urls []string
	followed := chains{}
	for i := range scanning.HopsPerLookupForTest + 1 {
		raw := fmt.Sprintf("https://verein.test/%d", i)
		urls = append(urls, raw)
		followed[raw] = scanning.Chain{Hops: []string{fmt.Sprintf("https://ziel.test/%d", i)}, Complete: true}
	}
	calls := 0
	checker := lookup(func(ctx context.Context, asked []string) (map[string]scanning.Result, error) {
		if calls++; calls == 3 {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return listing(map[string]scanning.Result{"https://ziel.test/0": {ThreatTypes: []string{"MALWARE"}}})(ctx, asked)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	results, err := scanning.FollowRedirects(checker, followed).Check(ctx, urls)

	require.NoError(t, err)
	require.Equal(t, []string{"MALWARE"}, results[urls[0]].ThreatTypes)
	require.False(t, results[urls[1]].Incomplete)
	require.True(t, results[urls[len(urls)-1]].Incomplete)
}

func TestTheCallersOwnDeadlineIsStillAnError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	checker := lookup(func(inner context.Context, urls []string) (map[string]scanning.Result, error) {
		if urls[0] == hop {
			cancel()
			return nil, errors.Join(errors.New("search"), inner.Err())
		}
		return listing(nil)(inner, urls)
	})
	_, err := scanning.FollowRedirects(checker, chains{start: {Hops: []string{hop}}}).Check(ctx, []string{start})
	require.ErrorIs(t, err, context.Canceled)
}
