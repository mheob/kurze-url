package redirectchain

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mheob/kurze-url/apps/api/internal/destination"
	"github.com/mheob/kurze-url/apps/api/internal/scanning"
)

// This file is package redirectchain, not redirectchain_test: every test
// server listens on loopback, which New's address check refuses, so the tests
// that need an answer use newFollower with a check of their own.

func anyAddress(string) error { return nil }

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

func openFollower(own ...string) *Follower { return newFollower(discard(), anyAddress, own...) }

func serve(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

func followOne(t *testing.T, f *Follower, raw string) scanning.Chain {
	t.Helper()
	chain, ok := f.Follow(t.Context(), []string{raw})[raw]
	require.True(t, ok, "no chain for %s", raw)
	return chain
}

// redirects answers each path in the map with a redirect, everything else 200.
func redirects(status int, targets map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if target, ok := targets[r.URL.Path]; ok {
			w.Header().Set("Location", target)
			w.WriteHeader(status)
		}
	}
}

func TestFollowListsEveryHopInOrder(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			end := serve(t, func(http.ResponseWriter, *http.Request) {})
			// A relative target, then an absolute one with a fragment.
			base := serve(t, redirects(status, map[string]string{"/a": "b?x=1", "/b": end + "/c#top"}))

			chain := followOne(t, openFollower(), base+"/a")

			require.Equal(t, scanning.Chain{Hops: []string{base + "/b?x=1", end + "/c"}, Complete: true}, chain)
		})
	}
}

func TestFollowEndsWhereNothingRedirects(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"ok":              func(http.ResponseWriter, *http.Request) {},
		"not found":       http.NotFound,
		"300 with target": redirects(300, map[string]string{"/": "/elsewhere"}),
		"302 without one": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(302) },
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, scanning.Chain{Complete: true}, followOne(t, openFollower(), serve(t, handler)+"/"))
		})
	}
}

func TestFollowNamesItselfAndReadsNoBody(t *testing.T) {
	var agent atomic.Value
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		agent.Store(r.UserAgent())
		// A body without end. Reading it would run into the timeout.
		w.WriteHeader(http.StatusOK)
		for r.Context().Err() == nil {
			if _, err := w.Write(make([]byte, 1<<10)); err != nil {
				return
			}
		}
	})

	started := time.Now()
	require.True(t, followOne(t, openFollower(), base+"/").Complete)
	require.Less(t, time.Since(started), time.Second)
	require.Equal(t, scanning.UserAgent, agent.Load())
}

// The production check, against a server that is really listening: without the
// check these requests would arrive.
func TestNewNeverConnectsToANonPublicAddress(t *testing.T) {
	var requests atomic.Int32
	base := serve(t, func(http.ResponseWriter, *http.Request) { requests.Add(1) })
	port := base[strings.LastIndex(base, ":")+1:]

	for name, host := range map[string]string{
		"address literal": "127.0.0.1",
		// Only resolution shows where this one leads, which is a rebinding
		// attack's situation: the name says nothing, the dialed address does.
		"name that resolves to loopback": "localhost",
		"ipv4-mapped ipv6":               "[::ffff:127.0.0.1]",
	} {
		t.Run(name, func(t *testing.T) {
			chain := followOne(t, New(discard()), "http://"+host+":"+port+"/")
			require.Equal(t, scanning.Chain{Complete: true}, chain)
			require.Zero(t, requests.Load(), "a request reached a loopback server")
		})
	}
}

// The first hop may be public; the check has to hold for each one after it.
func TestFollowChecksTheAddressOfEveryHop(t *testing.T) {
	var requests atomic.Int32
	inside := serve(t, func(http.ResponseWriter, *http.Request) { requests.Add(1) })
	outside := serve(t, redirects(302, map[string]string{"/": inside + "/secret"}))
	insideAddress := strings.TrimPrefix(inside, "http://")

	var dialed []string
	f := newFollower(discard(), func(address string) error {
		dialed = append(dialed, address)
		if address == insideAddress {
			return destination.CheckDialAddress(address)
		}
		return nil
	})

	chain := followOne(t, f, outside+"/")

	require.Equal(t, scanning.Chain{Hops: []string{inside + "/secret"}, Complete: true}, chain)
	require.Equal(t, []string{strings.TrimPrefix(outside, "http://"), insideAddress}, dialed)
	require.Zero(t, requests.Load())
}

// A name that answered with a public address before is resolved and checked
// again for the next connection to it. Kept connections and a cached "this
// host is fine" would both break that.
func TestFollowChecksTheSameHostAgainOnItsNextRequest(t *testing.T) {
	base := serve(t, redirects(302, map[string]string{"/a": "/b", "/b": "/c"}))
	calls := 0
	f := newFollower(discard(), func(string) error {
		calls++
		if calls > 1 {
			return destination.ErrPrivateAddress
		}
		return nil
	})

	require.Equal(t, []string{base + "/b"}, followOne(t, f, base+"/a").Hops)
	require.Equal(t, 2, calls)
}

func TestTheTransportHasNoWayAroundTheAddressCheck(t *testing.T) {
	transport, ok := New(discard()).transport.(*http.Transport)
	require.True(t, ok)
	require.Nil(t, transport.Proxy)
	require.Nil(t, transport.DialTLSContext)
	_, err := transport.DialContext(t.Context(), "tcp", "169.254.169.254:80")
	require.ErrorIs(t, err, destination.ErrPrivateAddress)
}

func TestFollowStopsAtTheHopLimit(t *testing.T) {
	var requests atomic.Int32
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fmt.Sprintf("/%d", requests.Add(1)), http.StatusFound)
	})

	chain := followOne(t, openFollower(), base+"/")

	require.False(t, chain.Complete)
	require.Len(t, chain.Hops, maxHops)
	require.EqualValues(t, maxHops+1, requests.Load())
}

func TestFollowEndsALoop(t *testing.T) {
	base := serve(t, redirects(302, map[string]string{"/a": "/b", "/b": "/a#again"}))
	require.Equal(t, scanning.Chain{Hops: []string{base + "/b"}, Complete: true},
		followOne(t, openFollower(), base+"/a"))
}

func TestFollowEndsAtATargetItMustNotOpen(t *testing.T) {
	own := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("requested our own link") })
	ownPort := own[strings.LastIndex(own, ":")+1:]

	for name, tc := range map[string]struct {
		target string
		hops   []string
	}{
		"another scheme":       {"javascript:alert(1)", nil},
		"file":                 {"file:///etc/passwd", nil},
		"no host":              {"https://./", nil},
		"another service":      {"http://127.0.0.1:25/", []string{"http://127.0.0.1:25/"}},
		"this instance itself": {"http://LOCALHOST:" + ownPort + "/x", []string{"http://LOCALHOST:" + ownPort + "/x"}},
	} {
		t.Run(name, func(t *testing.T) {
			base := serve(t, redirects(302, map[string]string{"/": tc.target}))
			chain := followOne(t, openFollower("localhost:8080"), base+"/")
			require.Equal(t, scanning.Chain{Hops: tc.hops, Complete: true}, chain)
		})
	}
}

func TestFollowReportsWhatItCouldNotFollow(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	refused := "http://" + listener.Addr().String() + "/"
	require.NoError(t, listener.Close())

	for name, handler := range map[string]http.HandlerFunc{
		"next server down":  redirects(302, map[string]string{"/": refused}),
		"unreadable target": redirects(302, map[string]string{"/": "http://[::1/"}),
		"overlong target":   redirects(302, map[string]string{"/": "/" + strings.Repeat("a", destination.MaxLength)}),
		"oversized header": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Padding", strings.Repeat("a", 2*maxHeaderBytes))
		},
	} {
		t.Run(name, func(t *testing.T) {
			require.False(t, followOne(t, openFollower(), serve(t, handler)+"/").Complete)
		})
	}
}

func TestFollowGivesOneChainItsOwnTimeOnly(t *testing.T) {
	slow := serve(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	quick := serve(t, func(http.ResponseWriter, *http.Request) {})
	base := serve(t, redirects(302, map[string]string{"/": slow + "/"}))
	f := openFollower()
	f.urlTimeout = 200 * time.Millisecond

	chains := f.Follow(t.Context(), []string{base + "/", quick + "/"})

	require.Equal(t, scanning.Chain{Hops: []string{slow + "/"}}, chains[base+"/"])
	require.True(t, chains[quick+"/"].Complete)
}

// The follower's caller counts on getting its answer when the context ends,
// with whatever is known by then.
func TestFollowReturnsWhenItsContextEnds(t *testing.T) {
	var arrived atomic.Int32
	slow := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		arrived.Add(1)
		<-r.Context().Done()
	})
	urls := make([]string, 50)
	for i := range urls {
		urls[i] = fmt.Sprintf("%s/%d", slow, i)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	started := time.Now()
	chains := openFollower().Follow(ctx, urls)

	require.Less(t, time.Since(started), time.Second)
	for raw, chain := range chains {
		require.False(t, chain.Complete, raw)
	}
	require.LessOrEqual(t, arrived.Load(), int32(maxPerHost))
}

func TestFollowBoundsTheRequestsToOneHost(t *testing.T) {
	var (
		mu            sync.Mutex
		running, most int
	)
	base := serve(t, func(http.ResponseWriter, *http.Request) {
		mu.Lock()
		running++
		most = max(most, running)
		mu.Unlock()
		time.Sleep(10 * time.Millisecond)
		mu.Lock()
		running--
		mu.Unlock()
	})
	urls := make([]string, 40)
	for i := range urls {
		urls[i] = fmt.Sprintf("%s/%d", base, i)
	}

	require.Len(t, openFollower().Follow(t.Context(), urls), len(urls))
	require.LessOrEqual(t, most, maxPerHost)
	require.Greater(t, most, 1, "nothing ran side by side, so the limit was not tested")
}

type panickingTransport struct{}

func (panickingTransport) RoundTrip(*http.Request) (*http.Response, error) { panic("boom") }

func TestFollowSurvivesAPanic(t *testing.T) {
	var logs strings.Builder
	f := New(slog.New(slog.NewTextHandler(&logs, nil)))
	f.transport = panickingTransport{}

	require.False(t, followOne(t, f, "https://example.org/").Complete)
	require.Contains(t, logs.String(), "level=ERROR")
}

func TestFetchableAllowsOnlyWebPorts(t *testing.T) {
	f := New(discard())
	for raw, want := range map[string]bool{
		"https://example.org/":      true,
		"http://example.org:80/":    true,
		"https://example.org:8443/": true,
		"http://example.org:22/":    false,
		"http://example.org:0/":     false,
		"ftp://example.org/":        false,
	} {
		u, err := url.Parse(raw)
		require.NoError(t, err)
		require.Equal(t, want, f.fetchable(u), raw)
	}
}
