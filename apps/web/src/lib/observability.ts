import { captureException, type ErrorEvent, init } from '@sentry/tanstackstart-react';

import { classifyApiError } from './api-errors';

/** The complete set of request headers permitted to leave the browser. */
const ALLOWED_HEADERS = new Set(['user-agent']);

/**
 * Substrings of key names `dataCollection`'s deny lists reject below —
 * covers `x-forwarded-for`, `x-real-ip`, `cf-connecting-ip`, `remote-addr`,
 * `via`, `x-forwarded-user`, and their cookie/query-param equivalents.
 * Belt-and-braces alongside `scrubEvent`: this only matters if a header,
 * cookie, or query param reaches Sentry through a path `beforeSend` above
 * does not see.
 */
const IP_OR_USER_LIKE_KEYS = ['forwarded', '-ip', 'remote-', 'via', '-user'];

/**
 * Breadcrumb `data` keys that carry a URL. `@sentry/browser`'s breadcrumbs
 * integration builds `fetch`/`xhr` breadcrumb data as
 * `{ ...fetchData, status_code }` / `{ method, url, status_code }` — both
 * `url` — and navigation breadcrumb data as `{ from, to }`. None of these
 * three go through any sanitization step in the SDK.
 *
 * Swept unconditionally on every breadcrumb rather than gated by
 * `category`: a category allowlist would need to track the SDK's breadcrumb
 * category names across majors (the same reason `console` filtering below
 * matches on data shape, not on the integration that produced it), and
 * these three key names are specific enough that stripping a query string
 * and fragment off whatever they hold is safe even on a breadcrumb category
 * that turns out not to carry a URL after all.
 */
const BREADCRUMB_URL_KEYS = ['from', 'to', 'url'] as const;

/**
 * Breadcrumb `data` keys that hold a URL's query string or fragment on their
 * own. The server SDK (the SSR bundle's outgoing `http` and `fetch` calls)
 * splits both off the URL, writes an already query-free `url`, and keeps
 * them beside it: as `url.query` and `url.fragment` since v11, as
 * `http.query` and `http.fragment` in v10. Its own filter only masks the
 * values of query parameters whose names look sensitive, so a search term
 * such as `q=Schmidt` would pass. Stripping `url` alone misses them, so they
 * are dropped outright, from every breadcrumb, by name — both generations,
 * for the same reason `BREADCRUMB_URL_KEYS` ignores `category`.
 */
const BREADCRUMB_QUERY_KEYS = new Set(['http.fragment', 'http.query', 'url.fragment', 'url.query']);

/**
 * `init`'s `dataCollection` option, read off the SDK this file imports:
 * `@sentry/core`, which declares it, is not a direct dependency.
 */
type DataCollection = NonNullable<Parameters<typeof init>[0]['dataCollection']>;

/**
 * `DataCollection` with every field required, and the fields of its nested
 * `genAI`, `graphQL` and `httpHeaders` objects too, since v11 resolves an
 * unset nested field to its permissive default exactly as it does a
 * top-level one. `sentryOptions` checks its object against this with
 * `satisfies`, so a field a future SDK release adds fails `pnpm typecheck`
 * instead of silently defaulting to "collect".
 */
type ExplicitDataCollection = {
	[Field in keyof DataCollection]-?: Required<NonNullable<DataCollection[Field]>>;
};

/**
 * Strips the query string and the fragment off a URL. Shared by `request.url`
 * and every breadcrumb field that carries a URL.
 *
 * A fragment is cut as well because the browser SDK reads these values from
 * `location`, hash included, and a client-side route or a token can sit
 * there. The cut is at whichever of `?` and `#` comes first: a `?` after a
 * `#` is part of the fragment, not a query, so cutting at `?` alone would
 * leave it behind.
 *
 * @param url - The URL (or breadcrumb field value) to strip.
 * @returns `url` with everything from the first `?` or `#` onward removed.
 */
function stripQueryAndFragment(url: string): string {
	// `split` always yields at least one element; the `?? url` only satisfies
	// `noUncheckedIndexedAccess`, it is never hit.
	return url.split(/[?#]/u)[0] ?? url;
}

/**
 * Errors already reported. A router error component can render more than
 * once for one error, and on the server it renders again on the client after
 * hydration — without this, one failure becomes several events out of the
 * monthly 5,000.
 */
const reported = new WeakSet();

/**
 * `Sentry.init` is process-global, and `getRouter` runs once per request on
 * the server — so this guards against re-initialising the client on every
 * page view.
 */
let initialized = false;

/**
 * Filters out console breadcrumbs — which carry whatever any code logged —
 * strips the query string and fragment from every URL-shaped breadcrumb field, and
 * deletes the fields that hold a query string or fragment on their own.
 * Split out of `scrubEvent` only to keep that function's own statement count
 * down; the in-place mutation contract is the same one documented there.
 *
 * @param event - The event being scrubbed, mutated in place.
 */
// oxlint-disable-next-line typescript/prefer-readonly-parameter-types -- `event` is mutated in place, the same documented contract `scrubEvent` itself carries.
function scrubBreadcrumbs(event: ErrorEvent): void {
	if (!event.breadcrumbs) return;

	// Console breadcrumbs carry whatever any code logged. Filtered here
	// rather than by disabling the breadcrumbs integration, so the
	// guarantee survives an SDK major renaming that integration.
	// oxlint-disable-next-line typescript/prefer-readonly-parameter-types -- Sentry's `Breadcrumb.data` carries a mutable `{ [key: string]: any }` index signature no wrapper reaches.
	event.breadcrumbs = event.breadcrumbs.filter((crumb) => crumb.category !== 'console');

	for (const crumb of event.breadcrumbs) {
		if (crumb.data) {
			const data = Object.fromEntries(
				Object.entries(crumb.data).filter(
					([key]: readonly [string, unknown]) => !BREADCRUMB_QUERY_KEYS.has(key),
				),
			);
			for (const key of BREADCRUMB_URL_KEYS) {
				// `Breadcrumb.data` is typed `{ [key: string]: any }` by the
				// SDK; the annotation narrows the read to `unknown` so it is
				// checked below instead of trusted.
				const value: unknown = data[key];
				if (typeof value === 'string') data[key] = stripQueryAndFragment(value);
			}
			crumb.data = data;
		}
	}
}

/**
 * Strips cookies, the request body, the query string and fragment, and every header
 * outside `ALLOWED_HEADERS` from `event.request`. Split out of `scrubEvent`
 * only to keep that function's own statement count down; the in-place
 * mutation contract is the same one documented there.
 *
 * @param event - The event being scrubbed, mutated in place.
 */
// oxlint-disable-next-line typescript/prefer-readonly-parameter-types -- `event` is mutated in place, the same documented contract `scrubEvent` itself carries.
function scrubRequest(event: ErrorEvent): void {
	const { request } = event;
	if (!request) return;

	delete request.cookies;
	delete request.data;
	delete request.query_string;
	if (request.url !== undefined && request.url !== '')
		request.url = stripQueryAndFragment(request.url);
	if (request.headers) {
		request.headers = Object.fromEntries(
			Object.entries(request.headers).filter(([name]: readonly [string, string]) =>
				ALLOWED_HEADERS.has(name.toLowerCase()),
			),
		);
	}
}

/**
 * Whether the browser is driven by automation — Playwright, Selenium or any
 * other WebDriver client — which sets `navigator.webdriver`. The e2e suite
 * drives every preview this way, and a test that ends or navigates while a
 * server function is still loading aborts that fetch: Sentry read each one as
 * `TypeError: Failed to fetch`, 63 events in six weeks, every one from
 * HeadlessChrome on a preview and none from a person (2026-10-17). Nothing
 * such a browser reports is a visitor's problem. On the server there is no
 * such flag.
 *
 * @returns Whether events from this browser should be dropped.
 */
function isAutomatedBrowser(): boolean {
	return 'navigator' in globalThis && navigator.webdriver;
}

/**
 * `beforeSend`, and the thing that actually enforces this project's rule
 * about what may leave a visitor's browser. `dataCollection` below reduces
 * what is collected; this guarantees what is sent.
 *
 * Golden rule 5 — never store a full IP address, ever — has a second half
 * that no code can cover: browser events reach Sentry over the visitor's own
 * connection, so Sentry's ingest sees the address regardless. The project
 * setting "Prevent Storing of IP Addresses" is the other switch, and both
 * are required.
 *
 * @param event - The event Sentry is about to send, mutated in place.
 * @returns `event`, with IP address, cookies, request body, query strings and fragments
 * (including the query and fragment keys server-side breadcrumbs carry beside their URL),
 * and disallowed headers removed.
 */
// oxlint-disable-next-line typescript/prefer-readonly-parameter-types -- `scrubEvent` deletes the IP address from `event` in place; that mutation is its documented contract, not an oversight.
export function scrubEvent(event: ErrorEvent): ErrorEvent {
	// `ErrorEvent`'s own `request`/`user`/`breadcrumbs` fields already carry
	// the shapes read and written by the two helpers below, so no cast is
	// needed to reach into them.
	if (event.user) delete event.user.ip_address;
	scrubBreadcrumbs(event);
	scrubRequest(event);

	return event;
}

/**
 * `classifyApiError` names every failure this app deliberately renders as
 * UI. `unknown` is what is left: a 500, a network failure, a render error —
 * the things nobody chose to handle, and the only things worth an event.
 *
 * @param error - Whatever was thrown or caught.
 * @returns Whether `error` is worth reporting to Sentry.
 */
export function isReportable(error: unknown): boolean {
	return classifyApiError(error).kind === 'unknown';
}

export function reportUnexpected(error: unknown): void {
	if (!isReportable(error)) return;

	if (typeof error === 'object' && error !== null) {
		if (reported.has(error)) return;
		reported.add(error);
	}

	captureException(error);
}

/**
 * `dataCollection` is what replaced `sendDefaultPii`, which SDK v11 removed.
 * It is defence in depth next to `scrubEvent`, not a substitute for it.
 *
 * No tracing and no replay: `tracesSampleRate` stays unset, and replay would
 * be PII capture by design.
 *
 * `@sentry/core`'s `resolveDataCollectionOptions` resolves every field this
 * object does not set to its own permissive `DEFAULTS`
 * (`dc.<field> ?? DEFAULTS.<field>`) — the same values v11 uses when
 * `dataCollection` is left out altogether, and they collect. A partial
 * object here does not narrow collection, it silently widens whatever it
 * leaves out — `databaseQueryData` defaults to `true`, and `@sentry/core`
 * ships a Supabase integration this app uses, so a field left unset today
 * can start attaching query values and returned rows tomorrow with nobody
 * having touched this file.
 *
 * So every field of `DataCollection` (`@sentry/core`'s
 * `types/datacollection.d.ts`) is set explicitly below, to the value v10's
 * `sendDefaultPii: false` resolved to (`defaultPiiToCollectionOptions(false)`,
 * gone in v11 along with the option) unless a comment says otherwise, and
 * `satisfies ExplicitDataCollection` refuses an object that leaves one out.
 *
 * @param dsn - The Sentry DSN to send events to.
 * @returns The options object to pass to `Sentry.init`.
 */
export function sentryOptions(dsn: string): Parameters<typeof init>[0] {
	const environment = import.meta.env.VITE_SENTRY_ENVIRONMENT;
	const release = import.meta.env.VITE_SENTRY_RELEASE;

	return {
		// Nothing from an automated browser (see isAutomatedBrowser), and
		// everything else scrubbed.
		// oxlint-disable-next-line typescript/prefer-readonly-parameter-types -- `scrubEvent` mutates `event` in place, its documented contract.
		beforeSend: (event) => (isAutomatedBrowser() ? null : scrubEvent(event)),
		dataCollection: {
			cookies: { deny: IP_OR_USER_LIKE_KEYS },
			// The off-state's `false` (Supabase, Postgres, MySQL, ORMs …). No
			// such integration is in use, but this is the field the DEFAULTS
			// fallback would otherwise flip to `true` unnoticed.
			databaseQueryData: false,
			// v10's off-state resolved this to 7, the ContextLines
			// integration's own default; v11's `DEFAULTS` say 5. Kept at 7,
			// so stack traces show the same source context as before.
			frameContextLines: 7,
			genAI: { inputs: false, outputs: false },
			// The off-state's `true`: the SDK redacts literal values out of
			// the GraphQL document at collection time, so this was always
			// sent regardless of `sendDefaultPii`. No GraphQL integration is
			// enabled here either way.
			graphQL: { document: true, variables: true },
			// New in v11.30 and on by default: the machine's host name as `server_name`. Off,
			// because `initSentry` names the server itself and that name is sent either way.
			hostName: false,
			httpBodies: [],
			httpHeaders: {
				request: { deny: IP_OR_USER_LIKE_KEYS },
				response: { deny: IP_OR_USER_LIKE_KEYS },
			},
			// New in v11.11 and on by default: MCP tool and prompt content. Off, like `genAI`,
			// because v10's off-state recorded no AI request or response content at all.
			mcp: { inputs: false, outputs: false },
			// New in v11 and on by default; v10's off-state never collected queue task arguments.
			queues: false,
			// The off-state's `true`: stack-frame local variables are not
			// gated by `sendDefaultPii` either. Left matching the off-state
			// rather than narrowed further, since that narrowing belongs to
			// a decision about this field specifically, not to closing the
			// DEFAULTS trap this fix targets.
			stackFrameVariables: true,
			urlQueryParams: { deny: IP_OR_USER_LIKE_KEYS },
			userInfo: false,
		} satisfies ExplicitDataCollection,
		dsn,
		// Vercel's own VERCEL_ENV and VERCEL_GIT_COMMIT_SHA exist only at
		// build time and carry no VITE_ prefix, so the browser bundle cannot
		// see them. Step 6 defines these two from them instead of asking the
		// maintainer to duplicate two more variables in the dashboard.
		environment: environment === undefined || environment === '' ? 'development' : environment,
		release: release === undefined || release === '' ? undefined : release,
	};
}

/**
 * Called from `getRouter`, which is the one place that exists in both
 * bundles. Sentry's own documentation prefers an `instrument.server.mjs`
 * loaded with node's `--import`, which this deployment cannot arrange: the
 * server bundle is built by Nitro and run by Vercel, and neither exposes the
 * node command line. With tracing off, plain `Sentry.init` is enough for
 * error capture, which is all this project asked for. If auto-instrumentation
 * is ever wanted, v11's build-time route needs no command line: the
 * `sentryTanstackStart` Vite plugin injects it into the server bundle
 * (`router.tsx` has the details).
 *
 * @param isServer - Whether this call runs in the server bundle; tags the event's `serverName`.
 */
export function initSentry(isServer: boolean): void {
	if (initialized) return;

	const dsn = import.meta.env.VITE_SENTRY_DSN;
	if (dsn === undefined || dsn === '') return;

	initialized = true;
	init({ ...sentryOptions(dsn), serverName: isServer ? 'web-ssr' : undefined });
}
