// Package redirectchain finds out where a URL's HTTP redirects lead, for the
// Safe Browsing check. It is the one place in this module that fetches a host
// a user chose freely, and that host's owner chooses every one after it, so
// all of it is written against a hostile server:
//
//   - Every connection is checked at the moment it is dialed, against the
//     address actually being dialed. That covers a hostname that resolves to a
//     private address, and one that resolved to a public address a moment
//     ago.
//   - Every hop is a request of its own, through that same dialer. net/http
//     never follows anything by itself.
//   - Nothing of a response is used except its status and its Location header,
//     the header is capped, and the body is never read. Nothing fetched is
//     logged or returned to a user.
//   - Hops, time per URL, requests at once and requests at once per host are
//     all bounded.
//
// It sees HTTP redirects only. A page that forwards with a meta refresh or
// with JavaScript is the end of the chain here, and so is a server that shows
// this service something else than it shows a browser.
package redirectchain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mheob/kurze-url/apps/api/internal/destination"
	"github.com/mheob/kurze-url/apps/api/internal/scanning"
)

const (
	// maxHops is how many redirects are followed. Real chains are one to four
	// long; browsers give up at twenty.
	maxHops = 10

	// urlTimeout bounds one URL's whole chain, all hops together.
	urlTimeout = 2 * time.Second

	// maxConcurrent is how many URLs are followed at once. With urlTimeout it
	// gets a full sweep batch of 200 through the ten seconds the check allows
	// for following, even when every one of them hangs until its timeout.
	maxConcurrent = 40

	// maxPerHost is how many of those may start at the same host. A Verein's
	// links mostly point at its own small website, which must not get the
	// whole batch at once.
	maxPerHost = 8

	// maxHeaderBytes caps a response's header. net/http's default is 10 MB.
	maxHeaderBytes = 32 << 10
)

// Follower is the production scanning.ChainFollower. Safe for concurrent use;
// build one per process.
type Follower struct {
	transport http.RoundTripper
	// ownHosts are this instance's hostnames, where a chain ends: a short link
	// of this instance is checked on its own account.
	ownHosts   map[string]bool
	urlTimeout time.Duration
	log        *slog.Logger
}

// New builds a Follower. ownHostnames are the hostnames this instance answers
// on, with or without a port.
func New(log *slog.Logger, ownHostnames ...string) *Follower {
	return newFollower(log, destination.CheckDialAddress, ownHostnames...)
}

// newFollower takes the address check as an argument only so that this
// package's tests can reach their own loopback servers.
func newFollower(log *slog.Logger, checkAddress func(address string) error, ownHostnames ...string) *Follower {
	own := make(map[string]bool, len(ownHostnames))
	for _, name := range ownHostnames {
		name = strings.TrimSpace(name)
		if host, _, err := net.SplitHostPort(name); err == nil {
			name = host
		}
		own[normalizeHost(name)] = true
	}

	dialer := &net.Dialer{
		// Control runs after the name was resolved and before the socket
		// connects, once per address tried, with that address. There is no
		// second resolution for a rebinding DNS server to answer differently.
		Control: func(_, address string, _ syscall.RawConn) error {
			return checkAddress(address)
		},
	}
	return &Follower{
		ownHosts:   own,
		urlTimeout: urlTimeout,
		log:        log,
		transport: &http.Transport{
			// Proxy and DialTLSContext stay unset: either one would open
			// connections that never pass the Control above.
			DialContext: dialer.DialContext,
			// The next request to the same host may be a day away, and a kept
			// connection would be one nobody closes.
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: maxHeaderBytes,
		},
	}
}

// Follow implements scanning.ChainFollower. It returns when every chain has
// ended or ctx has; a URL whose turn never came is reported as not followed.
func (f *Follower) Follow(ctx context.Context, urls []string) map[string]scanning.Chain {
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		chains = make(map[string]scanning.Chain, len(urls))
		slots  = make(chan struct{}, maxConcurrent)
		hosts  = map[string]chan struct{}{}
	)
	for _, raw := range urls {
		start, err := url.Parse(raw)
		if err != nil {
			continue
		}
		host := normalizeHost(start.Hostname())
		if hosts[host] == nil {
			hosts[host] = make(chan struct{}, maxPerHost)
		}
		hostSlots := hosts[host]

		wg.Go(func() {
			// The host's slot first: waiting for it while holding one of the
			// shared ones would let one busy host hold up all the others.
			for _, gate := range []chan struct{}{hostSlots, slots} {
				select {
				case gate <- struct{}{}:
					defer func() { <-gate }()
				case <-ctx.Done():
					return
				}
			}
			chain := f.follow(ctx, start)
			mu.Lock()
			defer mu.Unlock()
			chains[raw] = chain
		})
	}
	wg.Wait()
	return chains
}

// follow walks one chain. An end nothing lies behind is a complete chain: an
// answer that is no redirect, a target no browser on the internet could open,
// one of this instance's own links, or a URL already visited. A failed
// request, a chain past maxHops and a target too long to look up are not,
// because there the chain may well go on.
func (f *Follower) follow(ctx context.Context, start *url.URL) (chain scanning.Chain) {
	// This runs on a goroutine of its own, where an unrecovered panic would
	// take the process down, the redirect surface included.
	defer func() {
		if r := recover(); r != nil {
			f.log.Error("following a redirect chain panicked", "error", fmt.Errorf("panic: %v", r))
			chain.Complete = false
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, f.urlTimeout)
	defer cancel()

	current := withoutFragment(start)
	seen := map[string]bool{current.String(): true}
	for {
		if !f.fetchable(current) {
			chain.Complete = true
			return chain
		}
		next, err := f.next(ctx, current)
		switch {
		case errors.Is(err, destination.ErrPrivateAddress):
			chain.Complete = true
			return chain
		case err != nil:
			return chain
		case next == nil:
			chain.Complete = true
			return chain
		}

		raw := next.String()
		switch {
		case len(raw) > destination.MaxLength || len(chain.Hops) == maxHops:
			return chain
		case seen[raw] || !isWeb(next) || !scanning.HasLookupHost(raw):
			chain.Complete = true
			return chain
		}
		seen[raw] = true
		chain.Hops = append(chain.Hops, raw)
		current = next
	}
}

// next requests one URL and returns where it redirects to, or nil when it does
// not. The body is closed unread. GET rather than HEAD, because servers answer
// HEAD differently often enough to matter, some with a 405.
func (f *Follower) next(ctx context.Context, current *url.URL) (*url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", scanning.UserAgent)
	req.Header.Set("Accept", "text/html,*/*;q=0.8")
	if current.User != nil {
		// http.Client would do this; RoundTrip does not.
		password, _ := current.User.Password()
		req.SetBasicAuth(current.User.Username(), password)
	}

	// RoundTrip rather than http.Client, so there is no redirect policy to get
	// wrong: this cannot follow anything.
	resp, err := f.transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return nil, nil
	}
	location := resp.Header.Get("Location")
	if location == "" {
		return nil, nil
	}
	target, err := current.Parse(location)
	if err != nil {
		return nil, fmt.Errorf("unreadable redirect target: %w", err)
	}
	return withoutFragment(target), nil
}

// fetchable reports whether a hop may be requested at all. Ports below 1024
// other than the web's own belong to other protocols, where a browser refuses
// to go and where this service must not be sent to knock on someone's behalf.
func (f *Follower) fetchable(u *url.URL) bool {
	if !isWeb(u) || f.ownHosts[normalizeHost(u.Hostname())] {
		return false
	}
	if u.Port() == "" {
		return true
	}
	port, err := strconv.Atoi(u.Port())
	return err == nil && (port == 80 || port == 443 || port >= 1024)
}

// isWeb allows http as well as https. A destination must be https, but what it
// redirects to is up to its owner, and a browser follows it to http.
func isWeb(u *url.URL) bool {
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}

func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func withoutFragment(u *url.URL) *url.URL {
	out := *u
	out.Fragment, out.RawFragment = "", ""
	return &out
}
