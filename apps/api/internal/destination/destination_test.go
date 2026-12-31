package destination_test

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mheob/kurze-url/apps/api/internal/destination"
)

var self = []string{"kurze.url", "api.kurze.url"}

func TestValidateAcceptsOrdinaryHTTPSURLs(t *testing.T) {
	for _, ok := range []string{
		"https://example.org",
		"https://example.org/sommerfest?utm_source=flyer#anfahrt",
		"https://sub.example.org:8443/path",
		"https://xn--grsse-loa.example",
	} {
		require.NoError(t, destination.Validate(ok, self), "%q must be accepted", ok)
	}
}

func TestValidateRejectsEverySchemeButHTTPS(t *testing.T) {
	for name, raw := range map[string]string{
		"plain http":      "http://example.org",
		"javascript":      "javascript:alert(1)",
		"data":            "data:text/html,<script>alert(1)</script>",
		"file":            "file:///etc/passwd",
		"ftp":             "ftp://example.org/x",
		"mailto":          "mailto:vorstand@verein.test",
		"scheme-relative": "//example.org/x",
		"relative":        "/sommerfest",
	} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, destination.Validate(raw, self))
		})
	}
}

func TestValidateRejectsPrivateAndLocalAddresses(t *testing.T) {
	for name, raw := range map[string]string{
		"loopback v4":             "https://127.0.0.1/admin",
		"loopback v6":             "https://[::1]/admin",
		"private 10":              "https://10.0.0.1/",
		"private 172":             "https://172.16.4.9/",
		"private 192":             "https://192.168.1.1/",
		"link-local":              "https://169.254.169.254/latest/meta-data/",
		"unique-local":            "https://[fd00::1]/",
		"multicast":               "https://224.0.0.1/",
		"unspecified":             "https://0.0.0.0/",
		"cgnat":                   "https://100.64.0.1/",
		"cgnat upper bound":       "https://100.127.255.254/",
		"ietf protocol assign.":   "https://192.0.0.8/",
		"benchmarking":            "https://198.18.0.1/",
		"reserved class e":        "https://240.0.0.1/",
		"broadcast (class e)":     "https://255.255.255.254/",
		"nat64 well-known prefix": "https://[64:ff9b::93.184.216.34]/",
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, destination.Validate(raw, self), destination.ErrPrivateAddress)
		})
	}
}

func TestValidateRejectsOurOwnHostnames(t *testing.T) {
	for _, raw := range []string{
		"https://kurze.url/abcd",
		"https://KURZE.URL/abcd",
		"https://api.kurze.url/v1/links",
		"https://kurze.url:443/abcd",
	} {
		require.ErrorIs(t, destination.Validate(raw, self), destination.ErrSelfReference,
			"%q is a redirect loop", raw)
	}
}

func TestValidateRejectsAnOverlongURL(t *testing.T) {
	long := "https://example.org/" + strings.Repeat("a", destination.MaxLength)

	require.ErrorIs(t, destination.Validate(long, self), destination.ErrTooLong)
}

// The limit is in bytes, as the API documents it: a URL of fewer than
// MaxLength characters is still too long once its UTF-8 bytes pass the limit,
// and the error says which unit it counted.
func TestValidateCountsTheLimitInBytes(t *testing.T) {
	// 20 bytes of prefix and 1015 two-byte characters: 1035 characters, 2050 bytes.
	long := "https://example.org/" + strings.Repeat("\u00e4", 1015)

	err := destination.Validate(long, self)

	require.ErrorIs(t, err, destination.ErrTooLong)
	require.ErrorContains(t, err, "2050 bytes, limit is 2048")
}

func TestValidateRejectsAHostlessURL(t *testing.T) {
	require.Error(t, destination.Validate("https://", self))
	require.Error(t, destination.Validate("", self))
}

// net/url reads a host in each of these, and Safe Browsing reads none: its
// rules strip every dot, and IDNA turns the ideographic and full-width dots
// into dots first. A link to one would never get a verdict and would sit at the
// head of the sweep's never-checked list forever, so it is no destination.
func TestValidateRefusesAHostSafeBrowsingCannotRead(t *testing.T) {
	for _, raw := range []string{
		"https://./",
		"https://.../x",
		"https://.:443/",
		"https://\u3002/",
		"https://\uff0e/",
		"https://%E3%80%82/",
	} {
		require.ErrorIs(t, destination.Validate(raw, self), destination.ErrMalformed,
			"%q must be refused", raw)
	}
}

// The other side of the refusal above: hosts whose spelling the two readings
// treat differently, but in both of which a host survives.
func TestValidateStillAcceptsHostsSafeBrowsingReadsDifferently(t *testing.T) {
	for _, ok := range []string{
		"https://b\u00fccher.example/katalog",
		"https://example.org:8443/x",
		"https://[2606:4700:4700::1111]/",
		"https://mitglied:geheim@example.org/intern",
		"https://example.org./",
	} {
		require.NoError(t, destination.Validate(ok, self), "%q must be accepted", ok)
	}
}

// The tokens are a wire contract: apps/web and apps/cli each key a translated
// message off these exact strings, so a renamed token turns a precise reason
// back into a generic one in both clients without failing anything there.
// Each sentinel is wrapped the way Validate wraps it, because that is the
// shape Reason is handed.
func TestReasonNamesEverySentinelWithItsWireToken(t *testing.T) {
	for _, tc := range []struct {
		sentinel error
		token    string
	}{
		{destination.ErrMalformed, "malformed"},
		{destination.ErrScheme, "scheme"},
		{destination.ErrPrivateAddress, "private_address"},
		{destination.ErrSelfReference, "self_reference"},
		{destination.ErrTooLong, "too_long"},
	} {
		t.Run(tc.token, func(t *testing.T) {
			require.Equal(t, tc.token, destination.Reason(fmt.Errorf("%w: detail", tc.sentinel)))
		})
	}
}

// Reason is handed exactly what Validate returns, so this pins that every
// refusal there still unwraps to its sentinel, including the two that wrap
// ErrMalformed with their own words (no host, and no host Safe Browsing can
// read). One that stopped would reach the client as a 422 with no reason.
func TestReasonNamesWhatValidateRefuses(t *testing.T) {
	for raw, token := range map[string]string{
		"https://":               "malformed",
		"https://./":             "malformed",
		"http://example.org":     "scheme",
		"https://10.0.0.1/":      "private_address",
		"https://kurze.url/abcd": "self_reference",
		"https://example.org/" + strings.Repeat("a", destination.MaxLength): "too_long",
	} {
		require.Equal(t, token, destination.Reason(destination.Validate(raw, self)), "%q", raw)
	}
}

func TestReasonIsEmptyForAnythingElse(t *testing.T) {
	require.Empty(t, destination.Reason(nil))
	require.Empty(t, destination.Reason(errors.New("destination: something new")))
}

func TestValidateAcceptsAPublicIPLiteral(t *testing.T) {
	require.NoError(t, destination.Validate("https://93.184.216.34/", self),
		"only private and local ranges are refused, not IP literals as such")
}

func TestIsPublicIsReachableByOtherPackages(t *testing.T) {
	// internal/domainverify checks the address a probe is about to connect to
	// with this same predicate. Two copies of "is this address routable" would
	// drift, and the copy that drifts is the one that stops rejecting
	// link-local addresses.
	require.False(t, destination.IsPublic(net.ParseIP("169.254.169.254")))
	require.False(t, destination.IsPublic(net.ParseIP("127.0.0.1")))
	require.False(t, destination.IsPublic(net.ParseIP("10.0.0.1")))
	require.False(t, destination.IsPublic(net.ParseIP("::1")))
	require.True(t, destination.IsPublic(net.ParseIP("93.184.216.34")))
}

func TestIsPublicRejectsRoutableLookingButNonPublicRanges(t *testing.T) {
	// These ranges are real, assigned address space — a DNS answer or a NAT64
	// gateway can legitimately hand one back — which is exactly what makes
	// them dangerous to miss, unlike loopback/RFC1918/link-local, which no
	// resolver returns for a real destination by accident.
	for name, ip := range map[string]string{
		"cgnat (RFC 6598)":               "100.64.0.1",
		"cgnat upper bound":              "100.127.255.254",
		"ietf protocol assignments":      "192.0.0.8",
		"benchmarking (RFC 2544)":        "198.18.0.1",
		"reserved class e (RFC 1112)":    "240.0.0.1",
		"broadcast, inside class e":      "255.255.255.254",
		"nat64 well-known prefix v4 end": "64:ff9b::5db8:d822", // ::93.184.216.34
		"nat64 local use (RFC 8215)":     "64:ff9b:1::a00:1",   // 10.0.0.1
		"6to4 of a private address":      "2002:a00:1::1",      // 10.0.0.1
		"teredo":                         "2001:0:a00:1::1",
		"ipv4-compatible loopback":       "::127.0.0.1",
		"ipv4-mapped private":            "::ffff:10.0.0.1",
		"site-local (RFC 3879)":          "fec0::1",
		"this network (RFC 1122)":        "0.1.2.3",
	} {
		t.Run(name, func(t *testing.T) {
			require.False(t, destination.IsPublic(net.ParseIP(ip)), "%s must not be public", ip)
		})
	}

	require.True(t, destination.IsPublic(net.ParseIP("64:ff9c::1")),
		"one bit past the NAT64 prefix must not be swept in by an off-by-one mask")
}

func TestCheckDialAddress(t *testing.T) {
	for _, address := range []string{
		"127.0.0.1:443", "169.254.169.254:80", "[::1]:443", "[fe80::1%en0]:443", "[::ffff:10.0.0.1]:443",
		"verein.test:443", "not-an-address",
	} {
		require.ErrorIs(t, destination.CheckDialAddress(address), destination.ErrPrivateAddress, address)
	}
	require.NoError(t, destination.CheckDialAddress("93.184.216.34:443"))
	require.NoError(t, destination.CheckDialAddress("[2606:4700::1111]:443"))
}
