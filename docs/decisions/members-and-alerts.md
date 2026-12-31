Status: decided 2026-12-31; reopen only under the conditions named below.

- **No `public.profile` table** (#207). The members list and the audit log work with the email address, and a display name would be more personal data. Reopen when a real Verein asks for names.

- **No mail to an existing account that is added to a further team** (#206). The web app says at the time of adding that the person is not notified. A mail would need a Resend credential in the API, templates in two languages and a rate limit; a magic link instead would not mention the new team, and it expires. Reopen when people are actually members of several teams.

- **Alerts stay on email** (#210), to the maintainer's address, for Sentry, Better Stack and the Vercel resource thresholds. There is a single recipient, and a webhook would only add a service. Reopen with a second maintainer, or when an alert goes unnoticed for more than a day.
