# Open items

Not decided yet — do not silently invent an answer, flag it instead. Moved verbatim out of the root `AGENTS.md`.

- **Free-tier capacity** — whether 5,000 Sentry events a month holds once more than a handful of Vereine participate, and how close the Supabase database is to its size limit: check both before the third Verein (#213). Also unmeasured is the share the three-minute monitor interval takes of the daily Redis command budget. It is 480 polls a day, and `/health/deep` spends a `PING`, which is on Upstash's published list of commands it does not charge for; whether the free tier's command _limit_ excludes them too is undocumented, so the real figure is between 0% and 3% of ~16.7K commands.

- **Legal texts** (Impressum, Datenschutzerklärung, AVV) need a lawyer before the instance opens to real Vereine; three specific questions are flagged in doc 08, the third (added 2026-10-03) being whether a hash prefix of a destination URL, which is all Safe Browsing receives, is personal data at all.
