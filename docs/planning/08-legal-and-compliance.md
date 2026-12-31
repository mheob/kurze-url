# URL Shortener — Legal & Compliance Planning

Status: draft, reflecting decisions made through 2026-09-01. Intended to be refined further in Claude Code — and, unlike the other planning docs, this one should also be reviewed by an actual lawyer before the shared instance goes live. Everything below is a reasonable-fit engineering assessment, not legal advice, in the same spirit as the Safe Browsing licensing note and the BFSG accessibility note already flagged in `02-external-services-and-hosting.md` and `03-frontend.md`.

Project context: one shared multi-tenant instance (see `01-architecture.md`) operated by the maintainer(s) on behalf of multiple German non-profit associations ("Vereine"). That shape — one operator, multiple organizational customers, German/EU audience — is what drives every decision below.

## Decided

| Concern | Choice | Notes |
| --- | --- | --- |
| Impressum | The maintainer(s), as operator of the shared instance, publish one Impressum for the app itself | Required under DDG §5 (successor to TMG §5 — substantively unchanged); doesn't replace each Verein's own existing Impressum obligation for their own separate website |
| Datenschutzerklärung | The maintainer(s) publish one privacy policy covering the platform's own data processing | Must name every third-party processor in the stack — see below |
| Processor relationship | Standard AVV (Auftragsverarbeitungsvertrag / DPA), concluded with each Verein outside the application, before the maintainer creates their team | Maintainer(s) act as Auftragsverarbeiter for Verein-controlled data; the in-app acceptance checkbox this row used to describe cannot work while team creation is maintainer-only — see below. One specific nuance flagged, not resolved, for click analytics |
| Cloud provider region | **Frankfurt/EU region**, selected wherever the provider offers it (confirmed available on Supabase's free tier) | Addresses data _residency_, not full data _sovereignty_ — see "Data processor locations" below |

## Impressum

Decided: the shared instance itself (the app the Vereine log into — marketing/login pages, dashboard) needs its own Impressum, published by whoever operates it. This is unchanged in substance from the old TMG §5 requirement under the renamed Digitale-Dienste-Gesetz (DDG) — name/address (no PO box), a working contact method, reachable within one or two clicks from anywhere on the site.

This is a **separate** obligation from each Verein's own Impressum on their own existing website — that's each Verein's problem already, not something this project introduces or solves.

**A specific edge case worth flagging, arising directly from the redirect/password design in `06-api-design.md`**: the password-verification interstitial page (`GET/POST /{slug}/verify`) is a real page a visitor sees and interacts with, served on a team's own custom domain — arguably a "Telemedium" in its own right for the moment someone is looking at it, not just a transparent redirect. Whether that specific page needs its own Impressum link (and whose — the maintainer's, since they built and operate the page, even though it's rendered under the Verein's domain) isn't resolved here; flagging it as a concrete question for the eventual legal review rather than guessing at an answer that could be wrong in either direction.

## Datenschutzerklärung (privacy policy)

Decided: the maintainer(s) publish one privacy policy for the platform, covering:

- Account/auth data (Supabase-managed `auth.users`, team membership) — per `05-database-schema.md`.
- Click analytics — the hashed-IP+UA unique-visitor counting, GeoIP, 90-day retention, already designed privacy-first in `01-architecture.md`; the policy documents what's _already_ the minimal-collection design, rather than that design needing to change for this doc.
- The audit log — kept for **two years**, then deleted by the same daily retention job (decided 2026-10-03, `AuditRetentionYears` in the API). Its entries for invited and added members carry that member's email address in their metadata, so this is personal data with a storage period of its own, and the lawyer's Datenschutzerklärung has to state it.
- Every third-party processor in the stack, since each one is a place data actually flows to: Supabase, Upstash, Vercel, Google Safe Browsing, Resend (per `02-external-services-and-hosting.md`).
- A note on scanning: link destinations are checked against Google Safe Browsing through its v5 `hashes.search` method, which receives only 4-byte SHA-256 prefixes of the destination's canonicalized forms — never the URL itself, and never anything about visitors. Google still sees the server's IP address and the time of each check. The Datenschutzerklärung should name Google as the provider of the check and say what is, and is not, sent; whether a hash prefix of a URL is personal data at all is a question for the lawyer. To find out where a destination redirects, the server also requests the destination itself, about once a day (every 30 minutes for a blocked link); its operator, and that of every redirect target, sees the server's IP address and the requested URL, and nothing about visitors.

## Processor relationships & the AVV

Decided: a standard AVV/DPA concluded with each Verein before their team exists.

**Corrected 2026-09-08.** This section used to say the AVV would be "presented to and accepted by each Verein at team-creation time", as an acceptance checkbox in the `POST /v1/teams` flow. That mechanism cannot work on this instance, and the reason is the signup decision made the same day: the instance is invitation-only, `MAINTAINER_USER_IDS` gates team creation, and so **the only person who ever sees the create form is the maintainer**. A checkbox there would record the maintainer agreeing to a contract on the Verein's behalf, which is not the Verein accepting it — and a lawyer reading the old text would have been specifying a screen nobody reaches.

So for as long as the maintainer creates the teams, the AVV is concluded outside the system: signed by the Verein's board, by paper or by email, before the maintainer creates their team. The application records nothing about it. That is deliberate rather than lazy — the legal texts do not exist yet, and storing an acceptance date for a document that has no version is worse than storing nothing, because it looks like evidence.

The checkbox becomes the right mechanism again the moment either half changes: if the instance is ever opened so that Vereine create their own teams, or once the texts exist and are versioned. At that point `team` gains the accepted version and a timestamp, and it belongs in the same change as the texts, not before them.

For most of the data in this system, the relationship is the standard SaaS shape: the Verein is **Verantwortlicher** (controller) — they decide to use the tool, create links, add members — and the maintainer(s) are **Auftragsverarbeiter** (processor), acting only on the Verein's instructions per Art. 28 DSGVO.

**Nuance flagged, not resolved**: for the _anonymous end-visitor click analytics_ specifically (someone clicking a short link, who is not a Vereinsmitglied and never interacts with the app directly), the "who decides purposes and means" question is less clean. The Verein didn't choose _what_ gets tracked or how long it's retained — the platform's own product design did (the hashed-IP+UA scheme, the 90-day window, the dimension set). That's a real argument for the maintainer being at least a joint controller for that one specific processing activity, not a pure processor acting on Verein instructions. This matters in practice for who's responsible for responding to a data-subject request about click data, and isn't something to guess at here — a concrete item to put in front of the eventual legal review, alongside the interstitial-page Impressum question above.

## Data processor locations (US CLOUD Act exposure)

Both Supabase and Upstash are US (Delaware) companies. Choosing their Frankfurt/`eu-central-1` region — confirmed available on Supabase's free tier — keeps the actual data physically in the EU (data _residency_), but doesn't remove the companies' own exposure to the US CLOUD Act as US legal entities (data _sovereignty_ is a different, unsolved property). This is the same shape of trade-off as the Safe Browsing licensing decision already made: a real, non-zero residual risk, accepted rather than eliminated, because the alternative (EU-native providers, or self-hosting) was already deliberately ruled out elsewhere for cost and developer-experience reasons (`02-external-services-and-hosting.md`, `04-backend-architecture.md`).

Practical, zero-cost action to take now rather than revisit later: **select the Frankfurt/EU region explicitly** when creating the Supabase project (and Upstash database, if it offers the same choice) — this is a one-time setup decision worth getting right from the start rather than migrating a live database's region later. All of these providers publish a standard DPA/SCCs for EU customers as a matter of course (this is a well-trodden path for any EU business using US-headquartered SaaS), which covers the legal mechanism for the transfer even though it doesn't remove the CLOUD Act point above.

## Cookies / consent banner

Worth a brief, deliberately narrow note rather than a full section: `01-architecture.md` already decided "no cookies, no fingerprinting beyond the [analytics] hash" for the _analytics_ side, which needs no consent banner regardless (it isn't cookie-based to begin with). Whatever mechanism ends up holding the _auth session_ (a cookie vs. browser storage — not yet pinned down at the implementation level, since Supabase's OAuth 2.1 Server flow supports either) matters here: a strictly-necessary session cookie is exempt from consent under TTDSG §25(2) regardless, so no banner is needed purely for login state either — but this is worth reconfirming once the actual session-storage mechanism is implemented, not assumed permanently settled from a planning doc.

## Not yet decided / to revisit

The briefing for the lawyer, in German, collects these questions and the facts behind them: [`docs/legal/anwaltsbriefing.md`](../legal/anwaltsbriefing.md).

- Actual legal text for the Impressum, Datenschutzerklärung, and AVV — this doc identifies what's needed and why, not the text itself, which needs a lawyer familiar with German/EU non-profit and data-protection law before the shared instance is opened to real Vereine.
- Whether the password-interstitial page needs its own Impressum reference (flagged above).
- Who is the responsible party (controller vs. joint controller) for click-analytics data-subject requests (flagged above).
- Whether a hash prefix of a destination URL, which is all Safe Browsing receives, is personal data at all (flagged above, in the note on scanning).
- Whether Upstash's free tier offers the same EU-region selection Supabase's does — not yet confirmed, worth checking at setup time.
- **GitHub is now a processor**, holding nightly encrypted database dumps in a private repository (`docs/superpowers/specs/2026-09-07-backups-design.md`). The dumps contain personal data — member email addresses in `auth.users`, and Argon2id link password hashes — encrypted at rest with a key GitHub does not hold. Two consequences for the legal texts a lawyer still has to write: GitHub belongs in the processor list of the AVV and the Datenschutzerklärung, and the **three-month backup retention** has to be stated, because a Verein's data survives a deletion for that long. Three months is a defensible period rather than an arbitrary one, but it is the number that has to appear.
