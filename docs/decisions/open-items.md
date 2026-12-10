# Open items

Not decided yet — do not silently invent an answer, flag it instead. Moved verbatim out of the root `AGENTS.md`.

- **Alert notification channel** is email, to the maintainer's address, for all three of Sentry, Better Stack and the Vercel resource thresholds — chosen because it needs no further service. A webhook into whatever the maintainers actually watch remains the obvious upgrade. Still genuinely open: whether 5,000 Sentry events a month holds once more than a handful of Vereine participate, and whether the three-minute monitor interval is worth its share of the daily Redis command budget. The "roughly 3%" this line used to claim was 480 polls a day against ~16.7K commands — but `/health/deep` spends a `PING`, and `PING` is on Upstash's published list of commands it does not charge for. Whether the free tier's command _limit_ excludes them too is undocumented, so the real figure is between 0% and 3% and nobody has measured it.

- **Legal texts** (Impressum, Datenschutzerklärung, AVV) need a lawyer before the instance opens to real Vereine; three specific questions are flagged in doc 08, the third (added 2026-10-03) being whether a hash prefix of a destination URL, which is all Safe Browsing receives, is personal data at all.

- **`public.profile` table** — only if the frontend needs display fields beyond `auth.users`.

- Existing-user-invited-to-a-second-team path (no email; they just see the new team on next login).
