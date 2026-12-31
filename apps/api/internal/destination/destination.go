// Package destination validates where a short link points. It is deliberately
// creation-time only: no DNS is resolved here, because a record can change
// between validation and the first click. The DNS-rebinding re-check belongs
// wherever the service itself fetches a URL: CheckDialAddress, which
// internal/domainverify and internal/redirectchain install in their dialers.
package destination

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/mheob/kurze-url/apps/api/internal/scanning"
)

// MaxLength caps a destination, in bytes. Long enough for any real campaign
// URL, short enough that a row stays small.
const MaxLength = 2048

var (
	// ErrMalformed means the value is not a parseable absolute URL.
	ErrMalformed = errors.New("destination: not an absolute URL")

	// ErrScheme means the scheme is not https.
	ErrScheme = errors.New("destination: only https:// destinations are allowed")

	// ErrPrivateAddress means the host is a literal address inside a range
	// that is not reachable from the public internet.
	ErrPrivateAddress = errors.New("destination: private and local addresses are not allowed")

	// ErrSelfReference means the destination points back at this service.
	ErrSelfReference = errors.New("destination: a link may not point at this service")

	// ErrTooLong means the URL exceeds MaxLength.
	ErrTooLong = errors.New("destination: url is too long")
)

// Reason names the sentinel behind a Validate refusal with the token the API
// sends at body.destination_url, so a client can word the refusal in its own
// language instead of showing this package's English. The tokens are a wire
// contract read by apps/web and apps/cli, and destination_test.go pins each
// one. An error that is none of the sentinels gives "", and the caller then
// sends no detail rather than an invented one.
func Reason(err error) string {
	switch {
	case errors.Is(err, ErrMalformed):
		return "malformed"
	case errors.Is(err, ErrScheme):
		return "scheme"
	case errors.Is(err, ErrPrivateAddress):
		return "private_address"
	case errors.Is(err, ErrSelfReference):
		return "self_reference"
	case errors.Is(err, ErrTooLong):
		return "too_long"
	}
	return ""
}

// Validate checks a destination URL. selfHostnames is the set of hostnames
// this instance answers on; a destination naming any of them is a loop.
func Validate(raw string, selfHostnames []string) error {
	if len(raw) > MaxLength {
		return fmt.Errorf("%w: %d bytes, limit is %d", ErrTooLong, len(raw), MaxLength)
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMalformed, err)
	}

	// The scheme is checked by allowlist, never by blocklist. A blocklist is a
	// promise to enumerate every dangerous scheme forever.
	if parsed.Scheme != "https" {
		return fmt.Errorf("%w: got %q", ErrScheme, parsed.Scheme)
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("%w: no host", ErrMalformed)
	}
	// net/url finds a host in "https://./" and in IDNA's ideographic and
	// full-width dots; Safe Browsing's rules strip them all and find none. A
	// link no check can judge would sit at the head of the sweep's
	// never-checked list forever, so it is refused here, by the scanner's own
	// reading rather than a second copy of it.
	if !scanning.HasLookupHost(raw) {
		return fmt.Errorf("%w: %q is not a host a Safe Browsing check can read", ErrMalformed, host)
	}

	if ip := net.ParseIP(host); ip != nil && !IsPublic(ip) {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
	}

	for _, own := range selfHostnames {
		if host == strings.ToLower(strings.TrimSpace(own)) {
			return fmt.Errorf("%w: %s", ErrSelfReference, host)
		}
	}

	return nil
}

// nonPublicRanges lists CIDR blocks IsPublic must reject that net.IP's own
// IsPrivate/IsLinkLocalUnicast/etc. predicates do not cover. Each is real,
// assigned address space a resolver can legitimately hand back — not merely
// reserved-on-paper — which is exactly what makes leaving it out dangerous:
// this predicate stopped being link-validation-only the day
// refuseNonPublicAddress (internal/domainverify) started relying on it to
// decide what the verification probe may connect to.
var nonPublicRanges = mustParseCIDRs(
	// RFC 6598 — carrier-grade NAT (CGNAT). Several large ISPs and cloud
	// providers route real internal traffic here; it is not unused space
	// reserved "just in case".
	"100.64.0.0/10",
	// RFC 6890 — IETF Protocol Assignments, including the DNS64/NAT64
	// discovery prefix's own host range. Not routed on the public internet.
	"192.0.0.0/24",
	// RFC 2544 — benchmarking. Reserved for device test labs, never routed
	// on the public internet.
	"198.18.0.0/15",
	// RFC 1112 — reserved for future use ("Class E"). No public route has
	// ever existed for it.
	"240.0.0.0/4",
	// RFC 6052 — the well-known NAT64 prefix. An address here embeds an
	// IPv4 address that a NAT64 gateway translates and connects to on this
	// instance's behalf, so it must be judged by the same rule as an IPv4
	// literal above it — otherwise a gateway mapping it to a private v4
	// address would dial straight past every check this package does.
	"64:ff9b::/96",
	// RFC 8215 — the NAT64 prefix for local use, for the same reason.
	"64:ff9b:1::/48",
	// RFC 3056 and RFC 4380 — 6to4 and Teredo. Both embed an IPv4 address a
	// relay connects to, and both are retired on the public internet.
	"2002::/16",
	"2001::/32",
	// RFC 4291 — IPv4-compatible addresses, deprecated, which embed an IPv4
	// address as well.
	"::/96",
	// RFC 3879 — site-local addresses, fc00::/7's deprecated predecessor.
	"fec0::/10",
	// RFC 1122 — "this network". IsUnspecified covers only 0.0.0.0 itself.
	"0.0.0.0/8",
)

func mustParseCIDRs(cidrs ...string) []*net.IPNet {
	nets := make([]*net.IPNet, len(cidrs))
	for i, cidr := range cidrs {
		_, ipNet, err := net.ParseCIDR(cidr)
		if err != nil {
			// Only ever reachable via a typo in the literals above, at
			// package init — never with attacker-controlled input.
			panic(fmt.Sprintf("destination: invalid CIDR literal %q: %v", cidr, err))
		}
		nets[i] = ipNet
	}
	return nets
}

// CheckDialAddress refuses an address this service must not connect to on a
// user's behalf, with an error wrapping ErrPrivateAddress. It takes the
// "host:port" a net.Dialer's Control func is handed: the address about to be
// dialed, after resolution, which is what makes it a defense against DNS
// rebinding. Whatever fetches a URL a user chose installs it there.
func CheckDialAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: unparseable dial address %q", ErrPrivateAddress, address)
	}
	if ip := net.ParseIP(host); ip == nil || !IsPublic(ip) {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
	}
	return nil
}

// IsPublic reports whether an address literal is one a browser could
// meaningfully be sent to across the internet. Exported because
// internal/domainverify applies the same predicate to the address a
// verification probe is about to connect to — the same question, so the same
// answer, rather than a second copy that drifts.
func IsPublic(ip net.IP) bool {
	switch {
	case ip.IsLoopback(),
		ip.IsPrivate(),
		ip.IsLinkLocalUnicast(),
		ip.IsLinkLocalMulticast(),
		ip.IsInterfaceLocalMulticast(),
		ip.IsMulticast(),
		ip.IsUnspecified():
		return false
	}
	// fc00::/7 — unique local addresses. net.IP.IsPrivate covers fc00::/7
	// already, but only for 16-byte forms; the explicit check costs nothing
	// and documents the intent.
	if v6 := ip.To16(); v6 != nil && ip.To4() == nil && v6[0]&0xfe == 0xfc {
		return false
	}
	for _, r := range nonPublicRanges {
		if r.Contains(ip) {
			return false
		}
	}
	return true
}
