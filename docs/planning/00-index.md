# URL Shortener — Planning Index

Status as of **2026-09-01**: initial planning pass complete. All nine documents in this folder are consistent with each other; cross-references between them are current.

The condensed, agent-facing version of everything below lives in the code repo's `AGENTS.md`. This index is the human-facing map.

## What the project is

An open-source, multi-tenant URL shortener for German non-profit associations ("Vereine"), run as **one shared instance** operated by the maintainer(s) rather than self-hosted per Verein. MIT licensed. Built free-tier-first: Supabase, Upstash, Vercel, Google Safe Browsing, Resend, Sentry, Better Stack — every service chosen has a permanent free tier, and every decision was checked against staying inside it.

## The documents

| # | Document | What it settles |
| --- | --- | --- |
| 01 | `01-architecture.md` | System components, redirect data flow (incl. the password-protected branch), per-link 301/302, security-by-design MVP list, privacy-first analytics, CLI OAuth/PKCE |
| 02 | `02-external-services-and-hosting.md` | Every external service and its free-tier ceiling: Supabase, Upstash, Vercel, Cloudflare (rejected), Safe Browsing, Vercel Domain API, Resend, alert thresholds, Sentry, Better Stack |
| 03 | `03-frontend.md` | TanStack Start stack, primitive-layer reasoning (Radix, then Base UI), shadcn `chart` on Recharts, self-hosted fonts, server-side QR, i18n EN+DE, WCAG 2.1 AA, dark/light, Storybook, full testing strategy |
| 04 | `04-backend-architecture.md` | Vercel Go Framework Preset, chi, Huma (code-first OpenAPI), sqlc (not GORM), Supabase-CLI-only migrations, custom Redis rate limiting, project layout |
| 05 | `05-database-schema.md` | Complete schema, `team` naming, analytics rollup model, Redis-based unique-visitor dedup, audit log, the RLS decision, indexes, password protection |
| 06 | `06-api-design.md` | `/v1` versioning, JWKS auth, pagination/filtering conventions, the public redirect surface, team invitations, full endpoint list |
| 07 | `07-repo-structure-and-tooling.md` | Monorepo layout, two Vercel projects from one repo, build skipping, Related Projects, migrations in CD, CI workflows, secrets, goreleaser |
| 08 | `08-legal-and-compliance.md` | Impressum (DDG §5), Datenschutzerklärung, AVV with participating Vereine, EU region selection, cookie/consent note |
| — | `planning-url-shortener.md` | The original feature list (Dev / Core / Advanced tiers) everything traces back to |
| — | `planning-feedback-2026-08-14.md` | First-pass feedback on that original list; superseded by docs 01–08, kept for history |

## Decisions worth remembering

Findings from research that actually changed a decision, rather than just confirming one:

- **Cloudflare was dropped** because Containers require the paid Workers plan — Vercel it is.
- **Supabase supports OAuth 2.1 but not the Device Authorization Grant**, so CLI auth is Authorization Code + PKCE with a loopback redirect.
- **Tremor being built on Radix is why shadcn/ui ran on Radix here from 2026-09-01 — reversed 2026-09-13.** Once Tremor was dropped for shadcn's own `chart` component (bare Recharts v3, no primitive dependency of its own), the reason for choosing Radix over shadcn's own Base UI default no longer applied; see `03-frontend.md`'s "Primitive layer: Radix, then Base UI" for the measurements that made the switch cheap.
- **Supabase's built-in mail sender caps at 2 emails/hour**, which is why Resend (custom SMTP) entered the stack at all.
- **Supabase Branching is billed per hour** and isn't covered by the Spend Cap, so per-PR preview databases are out; migrations run on merge to `main`.
- **Vercel's Pro plan keeps runtime logs for one day** (Hobby: one hour; 30-day retention needs the paid Observability Plus add-on). This project is on Pro, so the "one hour" figure this line used to carry was wrong — the conclusion it supported is not: a day is short for an infrequently-checked side project, which is what turns Sentry from optional into necessary.
- **UptimeRobot's free tier became personal/non-commercial-only in Dec 2024**, so uptime monitoring goes to Better Stack instead.
- **Password protection was moved back into MVP scope** after being briefly mis-tiered as advanced — it's Core in the original feature list, and retrofitting security later is worse than designing it now.
- **RLS is deliberately off**: a service-role connection bypasses it anyway, so authorization lives in the Go backend where it can actually be enforced.
- **The Supabase free tier has no backups at all**, which was an open item from the first planning pass until 2026-09-07. It is now closed: a nightly `age`-encrypted dump runs from a separate private repository, and the restore procedure in `docs/restore.md` was proved by running it rather than by writing it down.
- **Rate-limit values were settled on 2026-09-08 by deciding what the limiters are for**, rather than by picking numbers. Each one caps a single subject inside a single window, which stops one runaway client and cannot bound a shared free-tier quota — so the redirect limit is set for what NAT'd traffic needs and explicitly does not defend Upstash's monthly command budget, which moves to monitoring. The one quota that could not be left to monitoring got a second, instance-wide limit: invitations are capped globally over a rolling 30 days, because sign-in is a magic link with no password fallback and running Resend's quota dry would lock every Verein out at once. Per-limit reasoning lives in `apps/api/.env.example`.
- **The shared instance stays invitation-only** (decided 2026-09-08). The deciding argument is not abuse in general but the shape of it here: `go.kurze-url.app` is one shared slug namespace, and a domain's reputation cannot be divided between its tenants — a single spammer who self-registers gets the hostname blocklisted and every Verein's links stop working at once. Open self-service would hand that risk to Vereine who have no way to influence it. Two gates enforce the decision, `shouldCreateUser: false` on sign-in and `MAINTAINER_USER_IDS` on team creation; see `AGENTS.md`. Revisit when Vereine start arriving that the maintainer does not already know, or when the legal texts are written and the instance goes public.
- **Supabase's OAuth server matches a redirect URI exactly, port included**, so the CLI's loopback login uses three fixed, registered ports rather than an ephemeral one (measured 2026-10-23).

## What is not settled

Carried into implementation as explicit open items — all also listed in `AGENTS.md`:

1. `audit_log.action` taxonomy.
2. Alert notification channel (decided 2026-12-31: email), and with it the Redis command budget the redirect rate limit provably cannot defend.
3. Legal texts, plus three flagged questions for a lawyer (interstitial-page Impressum; controller role for click analytics; whether a Safe Browsing hash prefix of a destination URL is personal data).
4. `public.profile` table — decided 2026-12-31: not needed (`docs/decisions/members-and-alerts.md`).
5. Notification for the "existing user added to a second team" path — decided 2026-12-31: none for now (same file).

## Next step

Implementation in Claude Code, starting from `AGENTS.md` in the code repo. Suggested order is in that file — in short: schema and migrations first, then the redirect path (the architectural spine), then CRUD, then the frontend.
