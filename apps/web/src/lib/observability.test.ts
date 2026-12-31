import type { ErrorEvent } from '@sentry/tanstackstart-react';
import type * as SentryTanstackStart from '@sentry/tanstackstart-react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { isReportable, scrubEvent, sentryOptions } from './observability';

const sentryMocks = vi.hoisted(() => ({ init: vi.fn() }));

vi.mock('@sentry/tanstackstart-react', async (importOriginal) => ({
	...(await importOriginal<typeof SentryTanstackStart>()),
	init: sentryMocks.init,
}));

/**
 * Narrows an optional value for an assertion below without an inline `??` —
 * `vitest/no-conditional-in-test` flags a fallback even where it can never
 * actually be reached, and moving the check into a helper outside the `it`
 * block is what the rule stops looking past, not a workaround for it.
 *
 * @param value - The optional value under test.
 * @returns `value`, narrowed to its defined type.
 */
function assertDefined<T>(value: T | undefined): T {
	if (value === undefined) throw new Error('expected a defined value');
	return value;
}

/**
 * Every category of request data this project must not send.
 *
 * @returns An `ErrorEvent` carrying one example of every category of data that must be scrubbed.
 */
function eventWithEverything(): ErrorEvent {
	return {
		breadcrumbs: [
			{ category: 'console', message: 'user typed a password' },
			{ category: 'fetch', message: 'GET /v1/me' },
		],
		request: {
			cookies: { 'sb-access-token': 'eyJhbGci' },
			data: 'password=hunter2',
			headers: {
				authorization: 'Bearer eyJhbGci',
				cookie: 'sb-access-token=eyJhbGci',
				'user-agent': 'Mozilla/5.0',
				'x-forwarded-for': '203.0.113.7',
			},
			query_string: 'token=secret',
			url: 'https://kurze-url.app/teams/sv-gruenwald/links?token=secret',
		},
		type: undefined,
		user: { ip_address: '203.0.113.7' },
	};
}

describe(scrubEvent, () => {
	it('removes the client address, cookies, body and query', () => {
		const got = scrubEvent(eventWithEverything());

		expect(got.user?.ip_address).toBeUndefined();
		expect(got.request?.cookies).toBeUndefined();
		expect(got.request?.data).toBeUndefined();
		expect(got.request?.query_string).toBeUndefined();
		expect(got.request?.url).toBe('https://kurze-url.app/teams/sv-gruenwald/links');
	});

	it('keeps only the user-agent header', () => {
		const got = scrubEvent(eventWithEverything());

		expect(got.request?.headers).toStrictEqual({ 'user-agent': 'Mozilla/5.0' });
	});

	/**
	 * Console breadcrumbs capture whatever any code logged, which on this app
	 * includes values a person typed. Dropped here rather than by disabling
	 * an integration, so the guarantee does not depend on an integration
	 * name staying stable across SDK majors.
	 */
	it('drops console breadcrumbs and keeps the rest', () => {
		const got = scrubEvent(eventWithEverything());

		expect(got.breadcrumbs).toStrictEqual([{ category: 'fetch', message: 'GET /v1/me' }]);
	});
});

/**
 * `@sentry/browser`'s fetch/xhr/navigation instrumentation attaches a
 * breadcrumb to every event, independent of `tracesSampleRate` — and builds
 * `data.url` (fetch/xhr) or `data.to`/`data.from` (navigation) straight from
 * the raw request, with no sanitization step anywhere in the SDK. A token
 * this app's own fetch calls carry in a query string (an invite or
 * verification token) would otherwise ride along in the breadcrumb trail of
 * whatever error gets reported next.
 */
describe('scrubEvent breadcrumb URLs', () => {
	it('strips the query string from a fetch breadcrumb URL', () => {
		const event: ErrorEvent = {
			breadcrumbs: [
				{
					category: 'fetch',
					data: {
						method: 'GET',
						status_code: 200,
						url: 'https://api.kurze-url.app/v1/teams/1/invite?token=secret',
					},
				},
			],
			type: undefined,
		};

		const got = scrubEvent(event);

		expect(got.breadcrumbs?.[0]?.data?.url).toBe('https://api.kurze-url.app/v1/teams/1/invite');
	});

	it('strips the query string from an xhr breadcrumb URL', () => {
		const event: ErrorEvent = {
			breadcrumbs: [
				{
					category: 'xhr',
					data: {
						method: 'GET',
						status_code: 200,
						url: 'https://api.kurze-url.app/v1/teams/1/invite?token=secret',
					},
				},
			],
			type: undefined,
		};

		const got = scrubEvent(event);

		expect(got.breadcrumbs?.[0]?.data?.url).toBe('https://api.kurze-url.app/v1/teams/1/invite');
	});

	it('strips the query string from navigation breadcrumb from/to', () => {
		const event: ErrorEvent = {
			breadcrumbs: [
				{
					category: 'navigation',
					data: {
						from: '/teams/sv-gruenwald/invite?token=secret',
						to: '/teams/sv-gruenwald/verify?token=secret',
					},
				},
			],
			type: undefined,
		};

		const got = scrubEvent(event);

		expect(got.breadcrumbs?.[0]?.data?.from).toBe('/teams/sv-gruenwald/invite');
		expect(got.breadcrumbs?.[0]?.data?.to).toBe('/teams/sv-gruenwald/verify');
	});

	/**
	 * A fragment is as private as a query string: a browser navigation
	 * breadcrumb's `from`/`to` carries `location`'s path, search and hash, and
	 * the hash is where a client-side route or a token can sit. Cut at
	 * whichever of `?` and `#` comes first, so the order they appear in does not
	 * decide what survives.
	 */
	it.each([
		[
			'a fragment and no query',
			'/teams/sv-gruenwald/members#token=secret',
			'/teams/sv-gruenwald/members',
		],
		[
			'a query before a fragment',
			'/teams/sv-gruenwald/members?q=Schmidt#top',
			'/teams/sv-gruenwald/members',
		],
		[
			'a fragment before a query',
			'/teams/sv-gruenwald/members#top?q=Schmidt',
			'/teams/sv-gruenwald/members',
		],
		[
			'a query and no fragment',
			'/teams/sv-gruenwald/members?q=Schmidt',
			'/teams/sv-gruenwald/members',
		],
		[
			'neither a query nor a fragment',
			'/teams/sv-gruenwald/members',
			'/teams/sv-gruenwald/members',
		],
		['a bare fragment', '#top', ''],
	])('cuts a breadcrumb URL with %s', (_name: string, input: string, expected: string) => {
		const event: ErrorEvent = {
			breadcrumbs: [
				{ category: 'fetch', data: { url: input } },
				{ category: 'navigation', data: { from: input, to: input } },
			],
			type: undefined,
		};

		const got = scrubEvent(event);

		expect(got.breadcrumbs?.[0]?.data?.url).toBe(expected);
		expect(got.breadcrumbs?.[1]?.data?.from).toBe(expected);
		expect(got.breadcrumbs?.[1]?.data?.to).toBe(expected);
	});

	it('cuts a fragment off the request URL too', () => {
		const event: ErrorEvent = {
			request: { url: 'https://kurze-url.app/teams/sv-gruenwald/links#access_token=secret' },
			type: undefined,
		};

		const got = scrubEvent(event);

		expect(got.request?.url).toBe('https://kurze-url.app/teams/sv-gruenwald/links');
	});

	/**
	 * On the server (the SSR bundle's outgoing `http` and `fetch` calls), v11
	 * splits the query string and fragment off the URL into keys of their
	 * own, beside an already query-free `url`. Stripping `url` alone leaves a
	 * search term like this one on its way to Sentry.
	 */
	it('drops the query and fragment keys from a server-side breadcrumb', () => {
		const event: ErrorEvent = {
			breadcrumbs: [
				{
					category: 'http',
					data: {
						'http.request.method': 'GET',
						status_code: 200,
						url: 'https://api.kurze-url.app/v1/me',
						'url.fragment': 'members',
						'url.query': 'q=Schmidt',
					},
					level: 'info',
					type: 'http',
				},
			],
			type: undefined,
		};

		const got = scrubEvent(event);

		expect(got.breadcrumbs).toStrictEqual([
			{
				category: 'http',
				data: {
					'http.request.method': 'GET',
					status_code: 200,
					url: 'https://api.kurze-url.app/v1/me',
				},
				level: 'info',
				type: 'http',
			},
		]);
	});

	/**
	 * v10 wrote the same two values under `http.query` and `http.fragment`.
	 * Swept as well, so a breadcrumb of either shape loses them.
	 */
	it('drops the v10 query and fragment keys from a server-side breadcrumb', () => {
		const event: ErrorEvent = {
			breadcrumbs: [
				{
					category: 'fetch',
					data: {
						'http.fragment': '#members',
						'http.method': 'GET',
						'http.query': '?token=secret',
						url: 'https://api.kurze-url.app/v1/teams/1/invite?token=secret',
					},
					type: 'http',
				},
			],
			type: undefined,
		};

		const got = scrubEvent(event);

		expect(got.breadcrumbs).toStrictEqual([
			{
				category: 'fetch',
				data: {
					'http.method': 'GET',
					url: 'https://api.kurze-url.app/v1/teams/1/invite',
				},
				type: 'http',
			},
		]);
	});
});

describe(isReportable, () => {
	/**
	 * The quota trap. This app renders API failures as UI on purpose —
	 * classifyApiError turns 403, 422 and field errors into copy in two
	 * languages. One Verein mistyping a hostname repeatedly would otherwise
	 * spend the monthly event budget on events carrying nothing the person
	 * was not already shown.
	 */
	it.each([
		['unauthenticated', 401],
		['not found', 404],
		['rate limited', 429],
		['field errors', 422],
	])('does not report an expected %s failure', (_label, status) => {
		expect(isReportable({ errors: [{ location: 'body.hostname', message: 'bad' }], status })).toBe(
			false,
		);
	});

	it('reports a server failure', () => {
		expect(isReportable({ status: 500 })).toBe(true);
	});

	it('reports something that is not an API failure at all', () => {
		expect(isReportable(new TypeError('cannot read properties of undefined'))).toBe(true);
	});
});

describe(sentryOptions, () => {
	/**
	 * `@sentry/core`'s `resolveDataCollectionOptions` resolves every field a
	 * supplied `dataCollection` object does not set to its own permissive
	 * `DEFAULTS`. This reads the keys of `sentryOptions`' own object, so it
	 * catches a field deleted from there; a field a future SDK release adds
	 * is the type guard's job in `observability.ts`, which this test cannot
	 * see.
	 */
	it('sets every DataCollectionOptions field explicitly', () => {
		const { dataCollection } = sentryOptions('https://public@o0.ingest.sentry.io/0');
		const dc = assertDefined(dataCollection);
		const httpHeaders = assertDefined(dc.httpHeaders);
		const graphQL = assertDefined(dc.graphQL);
		const genAI = assertDefined(dc.genAI);
		const mcp = assertDefined(dc.mcp);

		// `toEqual` on two `Set`s compares membership, not insertion order —
		// this pins which fields are set, not the order they are written in.
		expect(new Set(Object.keys(dc))).toStrictEqual(
			new Set([
				'cookies',
				'databaseQueryData',
				'frameContextLines',
				'genAI',
				'graphQL',
				'hostName',
				'httpBodies',
				'httpHeaders',
				'mcp',
				'queues',
				'stackFrameVariables',
				'urlQueryParams',
				'userInfo',
			]),
		);
		expect(new Set(Object.keys(httpHeaders))).toStrictEqual(new Set(['request', 'response']));
		expect(new Set(Object.keys(graphQL))).toStrictEqual(new Set(['document', 'variables']));
		expect(new Set(Object.keys(genAI))).toStrictEqual(new Set(['inputs', 'outputs']));
		expect(new Set(Object.keys(mcp))).toStrictEqual(new Set(['inputs', 'outputs']));
	});

	/**
	 * The type guard only checks that every field is present, not what it
	 * holds: `queues: true` or `userInfo: true` type-checks just as well and
	 * quietly widens collection. Every value here is what v10's
	 * `sendDefaultPii: false` resolved to, plus `queues` and `mcp` switched off,
	 * the fields v11 added, whose content that off-state never collected, and `hostName`.
	 */
	it('keeps every dataCollection field at the v10 sendDefaultPii off-state', () => {
		const { dataCollection } = sentryOptions('https://public@o0.ingest.sentry.io/0');
		const deny = { deny: ['forwarded', '-ip', 'remote-', 'via', '-user'] };

		expect(dataCollection).toStrictEqual({
			cookies: deny,
			databaseQueryData: false,
			frameContextLines: 7,
			genAI: { inputs: false, outputs: false },
			graphQL: { document: true, variables: true },
			hostName: false,
			httpBodies: [],
			httpHeaders: { request: deny, response: deny },
			mcp: { inputs: false, outputs: false },
			queues: false,
			stackFrameVariables: true,
			urlQueryParams: deny,
			userInfo: false,
		});
	});
});

describe('sentryOptions beforeSend', () => {
	afterEach(() => {
		vi.unstubAllGlobals();
	});

	/**
	 * The e2e suite drives every preview through Playwright, which sets
	 * `navigator.webdriver`. A test that ends or navigates while a server
	 * function is still loading aborts that fetch, and Sentry read each one
	 * as `TypeError: Failed to fetch`: 63 events in six weeks, every one from
	 * HeadlessChrome on a preview, none from a person (2026-10-17).
	 */
	it('sends nothing from a browser driven by automation', () => {
		vi.stubGlobal('navigator', { webdriver: true });
		const { beforeSend } = sentryOptions('https://public@o0.ingest.sentry.io/0');

		expect(assertDefined(beforeSend)(eventWithEverything(), {})).toBeNull();
	});

	it('scrubs and sends an event from a browser a person is using', () => {
		vi.stubGlobal('navigator', { webdriver: false });
		const { beforeSend } = sentryOptions('https://public@o0.ingest.sentry.io/0');

		const sent = assertDefined(beforeSend)(eventWithEverything(), {});

		expect(sent).toStrictEqual(scrubEvent(eventWithEverything()));
	});
});

/**
 * `initSentry` keeps its own module-level `initialized` flag, so each case
 * here imports a fresh instance of the module via `resetModules` — otherwise
 * the first test to run would set the flag and every later one would find
 * it already tripped, regardless of what it does itself.
 */
describe('initSentry', () => {
	afterEach(() => {
		vi.unstubAllEnvs();
		sentryMocks.init.mockClear();
	});

	it('does not initialise Sentry when no DSN is configured', async () => {
		vi.resetModules();
		vi.stubEnv('VITE_SENTRY_DSN', '');
		const { initSentry } = await import('./observability');

		initSentry(false);

		expect(sentryMocks.init).not.toHaveBeenCalled();
	});

	/**
	 * `getRouter` (Task 7's `router.tsx`) runs once per request on the
	 * server, so a real deployment calls this many times over a process's
	 * lifetime. Without the module-level guard, each call would hand
	 * Sentry's process-global client a fresh configuration.
	 */
	it('initialises Sentry only once across repeated calls', async () => {
		vi.resetModules();
		vi.stubEnv('VITE_SENTRY_DSN', 'https://public@o0.ingest.sentry.io/0');
		const { initSentry } = await import('./observability');

		initSentry(false);
		initSentry(false);
		initSentry(true);

		expect(sentryMocks.init).toHaveBeenCalledOnce();
	});
});
