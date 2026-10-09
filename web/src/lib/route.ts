// URL <-> view state. The view is the path (relative to <base href>, i.e.
// BASE_PATH), everything else is query parameters; defaults are omitted so
// URLs stay short. The server answers any non-file path with index.html, so
// every URL here survives a reload.

import type { GroupBy } from './api';

export type View = GroupBy | 'chat';
export type Period = '24h' | '7d' | '30d' | '90d' | 'custom';
export type Metric = 'cost' | 'tokens';
export type SortKey = 'label' | 'cost' | 'requests' | 'total_tokens' | 'users' | 'chats';
export type SortDir = 'asc' | 'desc';

export interface Route {
	view: View;
	period: Period;
	/** YYYY-MM-DD, only for period 'custom'. */
	from: string;
	to: string;
	metric: Metric;
	sort: SortKey;
	dir: SortDir;
}

export const slugs: Record<View, string> = {
	model: 'models',
	user: 'users',
	day: 'days',
	chat: 'chats'
};

const views = Object.fromEntries(Object.entries(slugs).map(([v, s]) => [s, v as View]));
const periods: Period[] = ['24h', '7d', '30d', '90d'];
const sortKeys: SortKey[] = ['label', 'cost', 'requests', 'total_tokens', 'users', 'chats'];
const isDate = (v: string | null): v is string => !!v && /^\d{4}-\d{2}-\d{2}$/.test(v);

/** Dates read best newest-first; everything else by cost. */
export function defaultSort(view: View): { sort: SortKey; dir: SortDir } {
	return view === 'day' ? { sort: 'label', dir: 'desc' } : { sort: 'cost', dir: 'desc' };
}

/**
 * Parses the current location. `view` is undefined at the root (or an unknown
 * path) so the caller can fall back to the last-used view.
 */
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

	const from = q.get('from');
	const to = q.get('to');
	const period = q.get('period') as Period | null;
	if (isDate(from) && isDate(to)) Object.assign(out, { period: 'custom', from, to });
	else if (period && periods.includes(period)) out.period = period;

	if (q.get('metric') === 'tokens') out.metric = 'tokens';
	const sort = q.get('sort') as SortKey | null;
	if (sort && sortKeys.includes(sort)) out.sort = sort;
	const dir = q.get('dir');
	if (dir === 'asc' || dir === 'desc') out.dir = dir;
	return out;
}

/** Absolute URL for a route, under the current base path. */
export function formatRoute(r: Route, baseURI: string = document.baseURI): string {
	const q = new URLSearchParams();
	if (r.period === 'custom') {
		q.set('from', r.from);
		q.set('to', r.to);
	} else if (r.period !== '30d') {
		q.set('period', r.period);
	}
	if (r.metric !== 'cost') q.set('metric', r.metric);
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
