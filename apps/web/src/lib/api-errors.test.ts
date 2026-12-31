import { describe, expect, it } from 'vite-plus/test';

import { createI18n } from '../i18n';
import {
	classifyApiError,
	inviteRateLimitTokenOf,
	linkFieldErrorsOf,
	statusOf,
	type DestinationRejectionReason,
} from './api-errors';

/**
 * Shapes copied from what Huma/the generated client actually produce, not
 * from the task brief's `problem()` helper.
 *
 * `apps/api/openapi.json` declares every operation's error response as a
 * single `default: ErrorModel` (RFC 9457 `application/problem+json`) — there
 * is no per-status-code schema to diverge from. The generated client
 * (`packages/api-client/src/generated/client/client.gen.ts`, `throw
 * jsonError ?? textError`) throws that parsed body directly when
 * `throwOnError: true` — the convention already used in
 * `src/server/health.ts` and `src/routes/_authed.tsx` — with no
 * `.response`/`.error` wrapper around it. `status` and `errors` sit at the
 * top level of the thrown value itself.
 */
interface FakeProblemDetail {
	readonly location?: string;
	readonly message?: string;
	readonly value?: unknown;
}

interface FakeProblem {
	readonly detail?: string;
	readonly errors?: readonly FakeProblemDetail[];
	readonly status: number;
	readonly title: string;
}

function problem(
	status: number,
	errors?: readonly FakeProblemDetail[],
	detail?: string,
): FakeProblem {
	return { detail, errors, status, title: 'x' };
}

describe(classifyApiError, () => {
	it('maps 401 to unauthenticated', () => {
		expect(classifyApiError(problem(401))).toStrictEqual({ kind: 'unauthenticated' });
	});

	it('maps 403 to notFound, not to a forbidden state', () => {
		// The API answers 404 for a non-member, but a link inside a team you
		// were just removed from can still return 403. Both must render the
		// same thing, or the UI reintroduces the disclosure authz avoids.
		expect(classifyApiError(problem(403))).toStrictEqual({ kind: 'notFound' });
		expect(classifyApiError(problem(404))).toStrictEqual({ kind: 'notFound' });
	});

	it('maps 429 to rateLimited', () => {
		expect(classifyApiError(problem(429))).toStrictEqual({ kind: 'rateLimited' });
	});

	it('maps a 409 with a blocking link count onto domainHasLinks', () => {
		// apps/api/internal/api/domains.go's deleteDomain attaches this exact
		// shape via `&huma.ErrorDetail{Location: "path.domain_id", Value:
		// linkCount}` alongside the free-text `detail` — the typed `value` is
		// what this reads, not any digit inside `detail`'s prose (that prose can
		// be reworded freely; see the "does not depend on the message wording"
		// test below).
		const failure = classifyApiError(
			problem(
				409,
				[{ location: 'path.domain_id', value: 3 }],
				'3 link(s) still use this domain; delete them first',
			),
		);

		expect(failure).toStrictEqual({ count: 3, kind: 'domainHasLinks' });
	});

	it('reads a singular blocking link count the same way', () => {
		const failure = classifyApiError(
			problem(
				409,
				[{ location: 'path.domain_id', value: 1 }],
				'1 link(s) still use this domain; delete them first',
			),
		);

		expect(failure).toStrictEqual({ count: 1, kind: 'domainHasLinks' });
	});

	it('does not depend on the message wording, only the typed value', () => {
		// Falsifies the coupling the prior, regex-based implementation had: the
		// same typed `errors` entry classifies the same way no matter how
		// `detail`'s prose is worded, reordered, or missing entirely.
		const failure = classifyApiError(
			problem(409, [{ location: 'path.domain_id', value: 3 }], 'only 3 more links to go'),
		);

		expect(failure).toStrictEqual({ count: 3, kind: 'domainHasLinks' });
	});

	it('falls back to unknown for a 409 with no typed value at all', () => {
		// The verify endpoint has its own, unrelated 409 — "another team has
		// already verified this hostname" — and attaches no ErrorDetail at all.
		// That must not be misread as a domainHasLinks failure with an invented
		// count of zero or one.
		const failure = classifyApiError(
			problem(409, undefined, 'another team has already verified this hostname'),
		);

		expect(failure).toStrictEqual({ kind: 'unknown' });
	});

	it('ignores an errors entry at an unrelated location', () => {
		const failure = classifyApiError(problem(409, [{ location: 'body.hostname', value: 3 }]));

		expect(failure).toStrictEqual({ kind: 'unknown' });
	});

	it('ignores a path.domain_id entry whose value is not a number', () => {
		const failure = classifyApiError(problem(409, [{ location: 'path.domain_id', value: '3' }]));

		expect(failure).toStrictEqual({ kind: 'unknown' });
	});

	it('maps 422 field errors onto field names', () => {
		const failure = classifyApiError(
			problem(422, [{ location: 'body.expires_at', message: 'must be in the future' }]),
		);

		expect(failure).toStrictEqual({
			fields: { expires_at: 'must be in the future' },
			kind: 'fields',
		});
	});

	it('collects more than one field error', () => {
		const failure = classifyApiError(
			problem(422, [
				{ location: 'body.expires_at', message: 'must be in the future' },
				{ location: 'body.slug', message: 'already taken' },
			]),
		);

		expect(failure).toStrictEqual({
			fields: { expires_at: 'must be in the future', slug: 'already taken' },
			kind: 'fields',
		});
	});

	it('does not mistake a bare "body" location for a field named body', () => {
		// Huma's validateBody emits exactly this for a request body that failed
		// to parse as JSON at all — location "body", no dot, no field-level
		// validation ever ran. A naive `location.split('.').pop()` (the task
		// brief's version) would read that as a field literally named "body",
		// silently misfiling a whole-request problem as a per-field one that no
		// form input is ever named after. With no field to attach to and no
		// form-level slot in ApiFailure, this must fall through to `unknown`.
		const failure = classifyApiError(
			problem(400, [{ location: 'body', message: 'invalid character } looking for value' }]),
		);

		expect(failure).toStrictEqual({ kind: 'unknown' });
	});

	it('treats a 400 with a proper field location the same as a 422', () => {
		const failure = classifyApiError(
			problem(400, [{ location: 'body.slug', message: 'required' }]),
		);

		expect(failure).toStrictEqual({ fields: { slug: 'required' }, kind: 'fields' });
	});

	it('ignores a field error with no message', () => {
		const failure = classifyApiError(problem(422, [{ location: 'body.slug' }]));

		expect(failure).toStrictEqual({ kind: 'unknown' });
	});

	it('handles a null errors array (ErrorModel.errors is nullable)', () => {
		expect(classifyApiError({ errors: null, status: 422 })).toStrictEqual({ kind: 'unknown' });
	});

	it('falls back to unknown for anything else', () => {
		expect(classifyApiError(new Error('network'))).toStrictEqual({ kind: 'unknown' });
	});

	it('falls back to unknown for a non-object error', () => {
		expect(classifyApiError('fetch failed')).toStrictEqual({ kind: 'unknown' });
	});

	/**
	 * `getLinkQR` (apps/api/internal/api/link_qr.go) answers both of its
	 * refusals with a typed detail on the query parameter at fault, the same
	 * convention the password policy and `deleteDomain` already use. Reading
	 * `location` rather than matching the message means a reworded message
	 * cannot silently turn a precise reason into a generic failure.
	 */
	it('reads a QR contrast refusal off query.fg', () => {
		expect(
			classifyApiError({
				errors: [{ location: 'query.fg', message: 'too close', value: 'low_contrast' }],
				status: 422,
			}),
		).toStrictEqual({ kind: 'qrRejected', reason: 'low_contrast' });
	});

	it('reads a QR size refusal off query.size', () => {
		expect(
			classifyApiError({
				errors: [{ location: 'query.size', message: 'PNG only', value: 'size_requires_png' }],
				status: 422,
			}),
		).toStrictEqual({ kind: 'qrRejected', reason: 'size_requires_png' });
	});

	it('falls back to a generic QR rejection for a token this build does not know', () => {
		expect(
			classifyApiError({
				errors: [{ location: 'query.fg', message: 'nope', value: 'invented_by_a_newer_server' }],
				status: 422,
			}),
		).toStrictEqual({ kind: 'qrRejected', reason: 'rejected' });
	});

	it('leaves a 422 on some other query parameter to the field path', () => {
		expect(
			classifyApiError({
				errors: [{ location: 'query.per_page', message: 'too large' }],
				status: 422,
			}),
		).toStrictEqual({ fields: { per_page: 'too large' }, kind: 'fields' });
	});
});

describe(statusOf, () => {
	it('reads the numeric status off a thrown problem body', () => {
		expect(statusOf(problem(409))).toBe(409);
	});

	it('returns undefined for a non-object error', () => {
		expect(statusOf(new Error('network'))).toBeUndefined();
	});

	it('returns undefined when status is missing or not a number', () => {
		expect(statusOf({ status: '409' })).toBeUndefined();
		expect(statusOf({})).toBeUndefined();
	});
});

describe('a slug conflict', () => {
	it('is its own kind, not the generic unknown failure', () => {
		expect(
			classifyApiError(
				problem(
					409,
					[{ location: 'body.slug', message: 'this slug is already taken' }],
					'a team with that slug already exists',
				),
			),
		).toStrictEqual({ kind: 'slugTaken' });
	});

	/**
	 * Keyed on the typed location, never on the prose: a 409 that carries no
	 * recognised detail — the domain verify endpoint's "another team already
	 * verified this hostname" — must keep collapsing into `unknown`, or every
	 * such call site would start rendering a message about slugs.
	 */
	it('does not swallow a conflict that carries no field detail', () => {
		expect(classifyApiError(problem(409, undefined, 'already verified elsewhere'))).toStrictEqual({
			kind: 'unknown',
		});
	});

	/**
	 * Falsifies message-text matching directly: this 409's prose mentions
	 * "slug", but the typed `location` is `body.hostname`, not `body.slug`. An
	 * implementation that classified on `detail`'s wording instead of the typed
	 * location would misfile this as `slugTaken` — it must stay `unknown`.
	 */
	it('does not classify on message wording when the location is unrelated', () => {
		expect(
			classifyApiError(
				problem(
					409,
					[{ location: 'body.hostname', message: 'hostname already claimed' }],
					'the requested slug conflicts with an existing team',
				),
			),
		).toStrictEqual({ kind: 'unknown' });
	});
});

describe('a rejected link password', () => {
	// A 422 on the password field carries a typed reason, and it has to be
	// read BEFORE the generic field-error branch: `fieldsOf` would otherwise
	// swallow it into `{ kind: 'fields' }` and the card would render the
	// API's English prose instead of the German the policy deserves.
	it('classifies a rejected link password by its typed reason', () => {
		const failure = classifyApiError(
			problem(422, [{ location: 'body.password', value: 'derived_from_context' }]),
		);

		expect(failure).toStrictEqual({ kind: 'passwordRejected', reason: 'derived_from_context' });
	});

	it('still classifies other 422s as field errors', () => {
		const failure = classifyApiError(
			problem(422, [{ location: 'body.slug', message: 'must be lowercase' }]),
		);

		expect(failure.kind).toBe('fields');
	});

	/**
	 * A server ahead of this build may send a reason token this build's
	 * `LinkPasswordReason` union doesn't (yet) list. The failure must still
	 * classify as `passwordRejected`, with the deliberately generic fallback
	 * reason, rather than passing an unrecognized string straight through as
	 * if it were a token the UI has a translation for.
	 */
	it('falls back to a generic reason for an unrecognized token', () => {
		const failure = classifyApiError(
			problem(422, [{ location: 'body.password', value: 'too_predictable' }]),
		);

		expect(failure).toStrictEqual({ kind: 'passwordRejected', reason: 'rejected' });
	});

	/**
	 * Same fallback when the detail carries no usable value at all. This must
	 * not fall through to `fieldsOf` (there's no `message` here either) and
	 * collapse into a bare `unknown` that renders no message at all.
	 */
	it('falls back to a generic reason when the value is missing', () => {
		const failure = classifyApiError(problem(422, [{ location: 'body.password' }]));

		expect(failure).toStrictEqual({ kind: 'passwordRejected', reason: 'rejected' });
	});
});

describe('a refused link destination', () => {
	// `destinationRejected` (apps/api/internal/api/links.go) answers a refused
	// destination on create and on edit with one typed detail on the field,
	// carrying `destination.Reason`'s token. It has to be read BEFORE the
	// generic field-error branch, the same as the password's: `fieldsOf` would
	// otherwise file it as `{ kind: 'fields' }` and show the API's English.
	it.each(['malformed', 'private_address', 'scheme', 'self_reference', 'too_long'])(
		'classifies the %s token as a destination rejection',
		(token: string) => {
			const failure = classifyApiError(
				problem(422, [{ location: 'body.destination_url', message: 'refused', value: token }]),
			);

			expect(failure).toStrictEqual({ kind: 'destinationRejected', reason: token });
		},
	);

	/**
	 * A server ahead of this build may send a token this build does not list.
	 * It is still a refused destination, so it keeps that kind with the
	 * generic reason rather than passing an untranslatable string through.
	 */
	it('falls back to a generic reason for an unrecognized token', () => {
		const failure = classifyApiError(
			problem(422, [{ location: 'body.destination_url', value: 'too_suspicious' }]),
		);

		expect(failure).toStrictEqual({ kind: 'destinationRejected', reason: 'rejected' });
	});

	it('falls back to a generic reason when the value is missing', () => {
		const failure = classifyApiError(
			problem(422, [{ location: 'body.destination_url', message: 'must be https' }]),
		);

		expect(failure).toStrictEqual({ kind: 'destinationRejected', reason: 'rejected' });
	});

	// What the API answered before it sent a reason, and what any 422 without
	// a detail still is: nothing names the field, so there is nothing to show
	// at it.
	it('is not a destination rejection when the 422 carries no detail at all', () => {
		const failure = classifyApiError(
			problem(422, undefined, 'destination: only https:// destinations are allowed: got "http"'),
		);

		expect(failure).toStrictEqual({ kind: 'unknown' });
	});
});

describe(linkFieldErrorsOf, () => {
	const english = createI18n('en').getFixedT('en');

	it.each([
		['malformed', 'Enter a complete address such as https://example.org.'],
		['scheme', 'Only https:// addresses are allowed.'],
		['private_address', 'Private and local network addresses are not allowed.'],
		['self_reference', 'A short link may not point at kurze-url itself.'],
		['too_long', 'This address is too long.'],
		['rejected', 'This destination was refused.'],
	] as const)(
		'words the %s reason at the destination field',
		(reason: DestinationRejectionReason | 'rejected', message: string) => {
			expect(linkFieldErrorsOf({ kind: 'destinationRejected', reason }, english)).toStrictEqual({
				destination_url: message,
			});
		},
	);

	it('words it in German for a German reader', () => {
		const german = createI18n('de').getFixedT('de');

		expect(
			linkFieldErrorsOf({ kind: 'destinationRejected', reason: 'scheme' }, german),
		).toStrictEqual({ destination_url: 'Nur https://-Adressen sind erlaubt.' });
	});

	it('passes field errors through as the API worded them', () => {
		expect(
			linkFieldErrorsOf({ fields: { slug: 'already taken' }, kind: 'fields' }, english),
		).toStrictEqual({ slug: 'already taken' });
	});

	// Everything else is the page banner's, and must not also appear at a field.
	it('leaves every other failure, and no failure at all, to the banner', () => {
		expect(linkFieldErrorsOf({ kind: 'rateLimited' }, english)).toBeUndefined();
		expect(linkFieldErrorsOf(null, english)).toBeUndefined();
	});
});

describe(inviteRateLimitTokenOf, () => {
	// `allowInvite` (apps/api/internal/api/members.go) attaches this exact
	// shape via `&huma.ErrorDetail{Location: "path.team_id", Value:
	// "team_hourly"}` — the typed value, not any digit or word inside
	// `detail`'s prose, which stays free to reword.
	it('reads the team-hourly token off path.team_id', () => {
		expect(
			inviteRateLimitTokenOf(problem(429, [{ location: 'path.team_id', value: 'team_hourly' }])),
		).toBe('team_hourly');
	});

	it('reads the instance-monthly token off path.team_id', () => {
		expect(
			inviteRateLimitTokenOf(
				problem(429, [{ location: 'path.team_id', value: 'instance_monthly' }]),
			),
		).toBe('instance_monthly');
	});

	it('returns undefined for a 429 with no detail at all', () => {
		expect(inviteRateLimitTokenOf(problem(429))).toBeUndefined();
	});

	// A server ahead of this build could send a token this build's union
	// doesn't (yet) list; that must not be passed through as if it were one
	// of the two known ones.
	it('returns undefined for a token this build does not recognize', () => {
		expect(
			inviteRateLimitTokenOf(problem(429, [{ location: 'path.team_id', value: 'something_else' }])),
		).toBeUndefined();
	});

	it('ignores a detail at an unrelated location', () => {
		expect(
			inviteRateLimitTokenOf(problem(429, [{ location: 'body.email', value: 'team_hourly' }])),
		).toBeUndefined();
	});
});
