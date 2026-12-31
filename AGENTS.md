# URL Shortener — Project Instructions

Open-source, multi-tenant URL shortener for German non-profit associations ("Vereine"). **One shared instance** run by the maintainer, not per-Verein self-hosting. MIT license, private side project, unaffiliated with any employer.

This file is the short, load-bearing version. The reasoning lives in `docs/planning/` (start at `00-index.md`; the copies in this repo are canonical), the detail in the topic files listed at the end.

## Golden rules

1. **The tenant is called `team`** in every identifier — tables, columns, Go types, API paths, TS types. "Verein" appears only in user-facing German copy. Never `verein_id`.
2. **The redirect path is the hot path.** `GET /<slug>` never waits on anything optional; click recording is async. Two bounded exceptions, both on an already unusual request: a `flagged` link with no Safe Browsing confirmation younger than thirty minutes waits up to 2 s for a new check (Google, and the destination's redirects), and a request that logged an error waits up to 2 s for Sentry. An `active` link never waits for Safe Browsing.
3. **Security is MVP scope, not "later"**: HTTPS-only scheme allowlist, SSRF protection with DNS-rebinding re-checks at fetch time, rate limiting, async Safe Browsing scanning, Argon2id link passwords.
4. **There is no RLS.** The service-role connection bypasses Postgres tenancy. Every query path filters by `team_id` and checks `team_member.role` in Go; a query without a tenancy filter is a data-leak bug.
5. **Never store a full IP address.** Unique visitors come from a daily-rotating salted hash of IP+UA, deduplicated in Redis; Postgres only receives aggregate counts, never the hash or a raw click row. Never log a link password or its hash.
6. **i18n from the first component.** English default, German alongside; no hardcoded user-facing string, not even temporarily.
7. **Free-tier limits are a design constraint.** Redis commands bind first (~16.7K/day): every redirect costs at least one GET.
8. **Accessibility is a requirement** (WCAG 2.1 AA), checked in CI at two levels.

## Stack and layout

Go API (**chi** + **Huma**, OpenAPI 3.1, one `net/http` server), **sqlc** (no ORM), Supabase Postgres (Frankfurt) with migrations written by the Supabase CLI and applied by its GitHub integration on merge to `main` (one owner of schema state; preview branches stay off), Upstash Redis, TanStack Start, **shadcn/ui on Base UI** (style `base-sera`, preset `b39ODpImW`), Go CLI as a thin HTTP client, two Vercel projects, Supabase OAuth 2.1 (the backend only verifies JWTs), Resend as custom SMTP, Sentry + Better Stack.

`apps/api` (Go), `apps/web` (TanStack Start), `apps/cli` (Go, goreleaser on tag), `packages/api-client` (generated from `apps/api/openapi.json`), `supabase/` (migrations). `apps/api` and `apps/cli` are separate Go modules, no `go.work`; the CLI imports nothing from the backend. In `apps/api/internal`, Redis lives only behind `cache`, Sentry only behind `observability` (the sole importer of `sentry-go`), Google Safe Browsing only behind `scanning`. A URL a user chose is fetched only by `domainverify` and `redirectchain`, whose dialers check every address with `destination.CheckDialAddress`.

## Commands

- `pnpm dev` starts Supabase, Redis, the API and the web app; `pnpm dev:stop` stops them; `pnpm db:reset` drops the local database.
- `pnpm check` (Vite+), `pnpm lint`, `pnpm typecheck`, `pnpm test`; run `pnpm format` before committing.
- `pnpm generate:api` after changing a `/v1` operation; `cd apps/api && sqlc generate` after changing queries or schema.
- `go test ./...` in `apps/api` and in `apps/cli`; Playwright + axe-core in `apps/web` (`playwright.config.ts` builds the app itself).

## Conventions

- **API**: `/v1` prefix. The public redirect surface (`GET /{slug}`, `/{slug}/verify`) is unversioned, hostname-routed, plain chi outside Huma and not in the OpenAPI spec. Errors are Huma's RFC 9457 problem+json, no custom model. Pagination is `page`/`per_page` (≤ 100) in a typed `Page[T]`, never headers. Filters are flat typed query params. Operations that need auth declare `Security: {"bearerAuth": {}}`.
- **Data that rides on an error** (a blocking count on a 409, a refused destination's reason) travels as `huma.ErrorDetail.Value` keyed by the operation's `Location`, never in the free-text `detail`. Reuse it; do not "clean it up".
- **JWT**: ES256 against Supabase's cached JWKS, never the legacy HS256 secret. The cache refreshes inside `Verify`, never in a background goroutine (no `keyfunc.NewDefault*`).
- **Entity-scoped routes** authorize through `internal/authz` scope structs; a non-member gets 404, never 403.
- **Data**: slug uniqueness is `(domain_id, slug)`, slugs stored lowercase; `link.team_id` is denormalized from `domain.team_id`; `domain.team_id IS NULL` is the shared hostname; analytics is a daily rollup `(link_id, bucket_start, dimension_type, dimension_value)`, and no raw click table exists or should be added. The API addresses teams by UUID, never by slug.
- **Commits** are Conventional Commits. Tests: Vitest + RTL (+ MSW), Playwright, `go test`; E2E runs against Vercel previews, not every push.

## Traps that stay silent

- `apps/api/vercel.json` has no `ignoreCommand` on purpose; do not add one.
- Keep the `toolchain` line in `apps/api/go.mod`; deleting it silently downgrades Go for Vercel and CI.
- A branch that adds a migration cannot pass e2e until the migration is applied to the Preview database by hand.
- Preview and production share one Redis; `cache.New` prefixes every key outside `production`, and `Client.Raw()` is unprefixed.
- Creating or changing a link, or setting or removing its password, must invalidate the redirect cache.
- `audit_log.action` is a closed list: a new action goes in `internal/audit`'s constant block **and** `knownActions`.
- Never hand-edit `apps/web/src/components/ui/` (shadcn output). `routeTree.gen.ts` is regenerated only by the Vite plugin (`pnpm --filter @kurze-url/web run build`), never by `tsr`.
- `signOut` passes an explicit `scope`, default `local`; dropping it ends the CLI's session on every web sign-out.
- `major ⚠️` is what holds a major update back from Kodiak; never put that label on anything else.
- The `packages/api-client` generator needs TypeScript 6 (`typescript6` catalog); TypeScript 7 crashes it.
- `unique_visitors` is a daily figure, and summing days is not a distinct count; no analytics breakdown can be filtered by bot status.

Deferred, leave room but do not build: geotargeting, click-count expiration, query-parameter rules, link health monitoring, reporting and domain blocklist, bulk create, import/export, `/abcd+` previews, browser extension, Homebrew/Scoop, passkeys/MFA.

## Read when you touch…

- Safe Browsing, `scanning`, flagged links, `/internal/scan`: [docs/agents/safe-browsing.md](docs/agents/safe-browsing.md)
- Links, slugs, QR codes, link passwords: [docs/agents/links-qr-passwords.md](docs/agents/links-qr-passwords.md)
- Click stats, retention, the audit log: [docs/agents/analytics-and-audit.md](docs/agents/analytics-and-audit.md)
- Redis, rate limits, the command budget: [docs/agents/redis-and-rate-limits.md](docs/agents/redis-and-rate-limits.md)
- Hostnames, custom domains, DNS: [docs/agents/domains.md](docs/agents/domains.md)
- Sentry, health checks, logging: [docs/agents/observability.md](docs/agents/observability.md)
- `/v1` operations, errors, JWT, Huma types: [docs/agents/api-conventions.md](docs/agents/api-conventions.md)
- Vercel, Supabase, migrations, previews, backups: [docs/agents/hosting-and-deploy.md](docs/agents/hosting-and-deploy.md) (restore: [docs/restore.md](docs/restore.md))
- Renovate, Kodiak, pnpm catalogs, toolchain pins: [docs/agents/dependencies.md](docs/agents/dependencies.md)
- `apps/cli` and `apps/web`: their own `AGENTS.md`, loaded when you work there
- Why a rule exists: [docs/decisions/](docs/decisions/); questions still undecided, which you flag instead of answering: [docs/decisions/open-items.md](docs/decisions/open-items.md)
