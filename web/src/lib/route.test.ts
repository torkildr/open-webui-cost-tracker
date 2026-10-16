import { describe, expect, it } from 'vitest';
import { defaultSort, formatRoute, parseRoute, type Route } from './route';

const BASE = 'http://host.test/cost/';
const loc = (path: string) => new URL(path, BASE);
const parse = (path: string) => parseRoute(loc(path), BASE);

const route = (r: Partial<Route> = {}): Route => ({
	view: 'model',
	from: 'now-30d',
	to: 'now',
	metric: 'cost',
	...defaultSort(r.view ?? 'model'),
	...r
});

describe('parseRoute', () => {
	it('reads the user filter, ignoring blanks', () => {
		expect(parse('/cost/models?user=u-1').user).toBe('u-1');
		expect(parse('/cost/models?user=all').user).toBe('all');
		expect(parse('/cost/models?user=+').user).toBeUndefined();
	});

	it('leaves view undefined at the root and on unknown paths', () => {
		expect(parse('/cost/')).toEqual({});
		expect(parse('/cost/nonsense')).toEqual({});
		expect(parse('/elsewhere/users')).toEqual({});
	});

	it('maps slugs to views, tolerating a trailing slash', () => {
		expect(parse('/cost/models').view).toBe('model');
		expect(parse('/cost/users/').view).toBe('user');
		expect(parse('/cost/days').view).toBe('day');
		expect(parse('/cost/chats').view).toBe('chat');
	});

	it('works at the root base path', () => {
		expect(parseRoute(new URL('http://h.test/users'), 'http://h.test/').view).toBe('user');
	});

	it('reads range, metric and sort', () => {
		expect(parse('/cost/users?from=now-7d&to=now&metric=tokens&sort=requests&dir=asc')).toEqual({
			view: 'user',
			from: 'now-7d',
			to: 'now',
			metric: 'tokens',
			sort: 'requests',
			dir: 'asc'
		});
	});

	it('accepts absolute and rounded expressions', () => {
		expect(parse('/cost/days?from=2026-09-01&to=2026-09-15+12%3A00')).toEqual({
			view: 'day',
			from: '2026-09-01',
			to: '2026-09-15 12:00'
		});
		expect(parse('/cost/days?from=now-1M%2FM&to=now-1M%2FM')).toMatchObject({ from: 'now-1M/M', to: 'now-1M/M' });
	});

	it('ignores invalid values', () => {
		expect(parse('/cost/models?period=1y&metric=bytes&sort=name&dir=up&from=2026-9-1&to=now')).toEqual({
			view: 'model'
		});
		// One end alone is not a range.
		expect(parse('/cost/models?from=2026-09-01').from).toBeUndefined();
	});
});

describe('formatRoute', () => {
	it('omits defaults', () => {
		expect(formatRoute(route(), BASE)).toBe('http://host.test/cost/models');
		expect(formatRoute(route({ view: 'day' }), BASE)).toBe('http://host.test/cost/days');
	});

	it('writes non-default values', () => {
		expect(formatRoute(route({ view: 'user', from: 'now-24h', metric: 'tokens', sort: 'chats', dir: 'asc' }), BASE)).toBe(
			'http://host.test/cost/users?from=now-24h&to=now&metric=tokens&sort=chats&dir=asc'
		);
		expect(formatRoute(route({ view: 'chat', from: '2026-09-01', to: '2026-09-30' }), BASE)).toBe(
			'http://host.test/cost/chats?from=2026-09-01&to=2026-09-30'
		);
	});

	it('writes the user filter only when set', () => {
		expect(formatRoute(route({ user: 'u 1' }), BASE)).toBe('http://host.test/cost/models?user=u+1');
		expect(formatRoute(route({ user: undefined }), BASE)).toBe('http://host.test/cost/models');
	});

	it('uses the per-view default sort', () => {
		// cost desc is the default for models but not for days.
		expect(formatRoute(route({ view: 'day', sort: 'cost', dir: 'desc' }), BASE)).toContain('sort=cost');
		expect(formatRoute(route({ view: 'model', sort: 'cost', dir: 'desc' }), BASE)).not.toContain('sort=');
	});

	it('never puts sort on the chat view', () => {
		expect(formatRoute(route({ view: 'chat', sort: 'requests', dir: 'asc' }), BASE)).toBe(
			'http://host.test/cost/chats'
		);
	});

	it('round-trips through parseRoute', () => {
		const cases: Partial<Route>[] = [
			{},
			{ view: 'user', from: 'now-7d' },
			{ view: 'day', from: '2026-01-01', to: '2026-01-31 12:00:00', metric: 'tokens' },
			{ view: 'model', sort: 'label', dir: 'asc' },
			{ view: 'model', user: 'u-1' },
			{ view: 'day', user: 'all' },
			{ view: 'chat', from: 'now/w', to: 'now/w', metric: 'tokens' }
		];
		for (const c of cases) {
			const r = route(c);
			const back = parseRoute(new URL(formatRoute(r, BASE)), BASE);
			const merged = { ...route({ view: back.view }), ...back };
			if (r.view === 'chat') Object.assign(merged, { sort: r.sort, dir: r.dir });
			expect(merged).toEqual(r);
		}
	});
});
