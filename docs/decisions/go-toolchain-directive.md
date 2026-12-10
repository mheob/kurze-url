# Decision: the API's Go version lives in `go.mod`'s `toolchain` line

Status: in force since 2026-10-22. Moved verbatim out of the root `AGENTS.md`.

- **The API is built with the Go version in `apps/api/go.mod`'s `toolchain` line, and deleting that line silently downgrades it.** Vercel builds with the `go` directive's version unless a `toolchain` directive is present, and CI's `setup-go` (`go-version-file`) reads `go.mod` the same way. Until 2026-10-22 the file carried only `go 1.27.0`, written by the foundation commit, and Renovate by design never proposes updates to a `go` directive. So production and CI both stayed on 1.27.0 while 1.27.1 to 1.27.3 shipped, and govulncheck counted 12 standard-library vulnerabilities this code reaches (net/http, HTTP/2, crypto/tls, crypto/x509, html/template). `toolchain go1.27.3` fixed both builds, and Renovate proposes `toolchain` updates by default, patches included. Keep `go` at the language minimum and let `toolchain` carry the release.
