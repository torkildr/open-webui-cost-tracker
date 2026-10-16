// URL <-> view state; see spec/frontend.md.

import type { GroupBy } from './api';
import { defaultRange, resolve } from './timerange';

export type View = GroupBy | 'chat';
export type Metric = 'cost' | 'tokens';
export type SortKey = 'label' | 'cost' | 'requests' | 'total_tokens' | 'users' | 'chats';
export type SortDir = 'asc' | 'desc';

export interface Route {
	view: View;
	/** Time range expressions (see timerange.ts), e.g. now-30d and now. */
	from: string;
	to: string;
	metric: Metric;
	sort: SortKey;
	dir: SortDir;
	/** Open WebUI user id or `all`; undefined is the default. */
	user?: string;
}

/** Value of `Route.user` that explicitly selects every user. */
export const allUsers = 'all';

export const slugs: Record<View, string> = {
	model: 'models',
	user: 'users',
	day: 'days',
	chat: 'chats'
};

const views = Object.fromEntries(Object.entries(slugs).map(([v, s]) => [s, v as View]));
const sortKeys: SortKey[] = ['label', 'cost', 'requests', 'total_tokens', 'users', 'chats'];

/** Dates read best newest-first; everything else by cost. */
export function defaultSort(view: View): { sort: SortKey; dir: SortDir } {
	return view === 'day' ? { sort: 'label', dir: 'desc' } : { sort: 'cost', dir: 'desc' };
}

/** `view` is undefined at the root or an unknown path. */
export function parseRoute(
	loc: { pathname: string; search: string },
	baseURI: string = document.baseURI
): Partial<Route> {
	const base = new URL(baseURI).pathname;
	const rel = loc.pathname.startsWith(base) ? loc.pathname.slice(base.length) : '';
	const q = new URLSearchParams(loc.search);
	const out: Partial<Route> = {};

	const view = views[rel.replace(/\/+$/, '')];
	if (view) out.view = view;

	// Both ends or neither.
	const from = q.get('from');
	const to = q.get('to');
	if (from && to && resolve(from, 'from') && resolve(to, 'to')) Object.assign(out, { from, to });

	if (q.get('metric') === 'tokens') out.metric = 'tokens';
	const sort = q.get('sort') as SortKey | null;
	if (sort && sortKeys.includes(sort)) out.sort = sort;
	const dir = q.get('dir');
	if (dir === 'asc' || dir === 'desc') out.dir = dir;
	const user = q.get('user')?.trim();
	if (user) out.user = user;
	return out;
}

export function formatRoute(r: Route, baseURI: string = document.baseURI): string {
	const q = new URLSearchParams();
	if (r.from !== defaultRange.from || r.to !== defaultRange.to) {
		q.set('from', r.from);
		q.set('to', r.to);
	}
	if (r.metric !== 'cost') q.set('metric', r.metric);
	if (r.user) q.set('user', r.user);
	if (r.view !== 'chat') {
		const d = defaultSort(r.view);
		if (r.sort !== d.sort || r.dir !== d.dir) {
			q.set('sort', r.sort);
			q.set('dir', r.dir);
		}
	}
	const search = q.toString();
	return new URL(slugs[r.view] + (search ? `?${search}` : ''), baseURI).href;
}
