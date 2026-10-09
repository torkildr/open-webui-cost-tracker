import { describe, expect, it } from 'vitest';
import { defaultSort, formatRoute, parseRoute, type Route } from './route';

const BASE = 'http://host.test/cost/';
const loc = (path: string) => new URL(path, BASE);
const parse = (path: string) => parseRoute(loc(path), BASE);

const route = (r: Partial<Route> = {}): Route => ({
	view: 'model',
	period: '30d',
	from: '2026-09-01',
	to: '2026-09-30',
	metric: 'cost',
	...defaultSort(r.view ?? 'model'),
	...r
});

describe('parseRoute', () => {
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

	it('reads period, metric and sort', () => {
		expect(parse('/cost/users?period=7d&metric=tokens&sort=requests&dir=asc')).toEqual({
			view: 'user',
			period: '7d',
			metric: 'tokens',
			sort: 'requests',
			dir: 'asc'
		});
	});

	it('treats from/to as a custom range taking precedence over period', () => {
		expect(parse('/cost/days?period=7d&from=2026-09-01&to=2026-09-15')).toEqual({
			view: 'day',
			period: 'custom',
			from: '2026-09-01',
			to: '2026-09-15'
		});
	});

	it('ignores invalid values', () => {
		expect(parse('/cost/models?period=1y&metric=bytes&sort=name&dir=up&from=2026-9-1&to=x')).toEqual({
			view: 'model'
		});
		// One date alone is not a range.
		expect(parse('/cost/models?from=2026-09-01').period).toBeUndefined();
	});
});

describe('formatRoute', () => {
	it('omits defaults', () => {
		expect(formatRoute(route(), BASE)).toBe('http://host.test/cost/models');
		expect(formatRoute(route({ view: 'day' }), BASE)).toBe('http://host.test/cost/days');
	});

	it('writes non-default values', () => {
		expect(formatRoute(route({ view: 'user', period: '24h', metric: 'tokens', sort: 'chats', dir: 'asc' }), BASE)).toBe(
			'http://host.test/cost/users?period=24h&metric=tokens&sort=chats&dir=asc'
		);
		expect(formatRoute(route({ view: 'chat', period: 'custom' }), BASE)).toBe(
			'http://host.test/cost/chats?from=2026-09-01&to=2026-09-30'
		);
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
			{ view: 'user', period: '7d' },
			{ view: 'day', period: 'custom', from: '2026-01-01', to: '2026-01-31', metric: 'tokens' },
			{ view: 'model', sort: 'label', dir: 'asc' },
			{ view: 'chat', period: '90d', metric: 'tokens' }
		];
		for (const c of cases) {
			const r = route(c);
			const back = parseRoute(new URL(formatRoute(r, BASE)), BASE);
			const merged = { ...route({ view: back.view }), ...back };
			if (r.period !== 'custom') Object.assign(merged, { from: r.from, to: r.to });
			if (r.view === 'chat') Object.assign(merged, { sort: r.sort, dir: r.dir });
			expect(merged).toEqual(r);
		}
	});
});
