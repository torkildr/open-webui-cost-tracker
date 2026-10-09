// Grafana-style time range expressions, resolved in the runtime's timezone.
//
//   now                      the current instant
//   now-7d, now+1h           offsets: s m h d w M y (M = month)
//   now/d, now-1M/M          rounding to the start of a unit, or for `to`, to
//                            its end; weeks start on Monday
//   2026-01-31               a local day: its start for `from`, its end for `to`
//   2026-01-31 12:00[:ss]    a local time (a `T` separator also works)

export type Unit = 's' | 'm' | 'h' | 'd' | 'w' | 'M' | 'y';
export type Role = 'from' | 'to';

export interface TimeRange {
	from: string;
	to: string;
}

export interface ResolvedRange {
	from: Date;
	to: Date;
}

export const defaultRange: TimeRange = { from: 'now-30d', to: 'now' };

const unitNames: Record<Unit, [string, string]> = {
	s: ['second', 'seconds'],
	m: ['minute', 'minutes'],
	h: ['hour', 'hours'],
	d: ['day', 'days'],
	w: ['week', 'weeks'],
	M: ['month', 'months'],
	y: ['year', 'years']
};

function add(d: Date, n: number, unit: Unit): Date {
	const r = new Date(d);
	switch (unit) {
		case 's':
			r.setSeconds(r.getSeconds() + n);
			break;
		case 'm':
			r.setMinutes(r.getMinutes() + n);
			break;
		case 'h':
			r.setHours(r.getHours() + n);
			break;
		case 'd':
			r.setDate(r.getDate() + n);
			break;
		case 'w':
			r.setDate(r.getDate() + 7 * n);
			break;
		case 'M':
			r.setMonth(r.getMonth() + n);
			break;
		case 'y':
			r.setFullYear(r.getFullYear() + n);
			break;
	}
	return r;
}

function startOf(d: Date, unit: Unit): Date {
	const r = new Date(d);
	switch (unit) {
		case 'y':
			r.setMonth(0, 1);
			r.setHours(0, 0, 0, 0);
			break;
		case 'M':
			r.setDate(1);
			r.setHours(0, 0, 0, 0);
			break;
		case 'w':
			r.setDate(r.getDate() - ((r.getDay() + 6) % 7));
			r.setHours(0, 0, 0, 0);
			break;
		case 'd':
			r.setHours(0, 0, 0, 0);
			break;
		case 'h':
			r.setMinutes(0, 0, 0);
			break;
		case 'm':
			r.setSeconds(0, 0);
			break;
		case 's':
			r.setMilliseconds(0);
			break;
	}
	return r;
}

const endOf = (d: Date, unit: Unit) => new Date(add(startOf(d, unit), 1, unit).getTime() - 1);

const relative = /^now((?:[+-]\d+[smhdwMy]|\/[smhdwMy])*)$/;
const op = /([+-])(\d+)([smhdwMy])|\/([smhdwMy])/g;
const absolute = /^(\d{4})-(\d{2})-(\d{2})(?:[ T](\d{2}):(\d{2})(?::(\d{2}))?)?$/;

export const isRelative = (expr: string) => relative.test(expr.trim());

/** Resolves one end of a range; null when the expression is invalid. */
export function resolve(expr: string, role: Role, now: Date = new Date()): Date | null {
	const e = expr.trim();
	const rel = relative.exec(e);
	if (rel) {
		let d = new Date(now);
		for (const m of rel[1].matchAll(op)) {
			if (m[4]) d = role === 'to' ? endOf(d, m[4] as Unit) : startOf(d, m[4] as Unit);
			else d = add(d, (m[1] === '-' ? -1 : 1) * Number(m[2]), m[3] as Unit);
		}
		return d;
	}
	const abs = absolute.exec(e);
	if (!abs) return null;
	const [y, mo, day, h, mi, s] = abs.slice(1).map((v) => (v === undefined ? undefined : Number(v)));
	const d = new Date(y!, mo! - 1, day!, h ?? 0, mi ?? 0, s ?? 0);
	// Reject overflow such as 2026-02-31 or 25:00.
	if (d.getMonth() !== mo! - 1 || d.getDate() !== day || (h !== undefined && d.getHours() !== h)) return null;
	if ((mi ?? 0) > 59 || (s ?? 0) > 59) return null;
	if (h === undefined) return role === 'to' ? endOf(d, 'd') : d;
	return s === undefined && role === 'to' ? endOf(d, 'm') : d;
}

/** Resolves a range, or returns an error message per invalid end. */
export function resolveRange(
	r: TimeRange,
	now: Date = new Date()
): { ok: true; range: ResolvedRange } | { ok: false; from?: string; to?: string } {
	const from = resolve(r.from, 'from', now);
	const to = resolve(r.to, 'to', now);
	if (!from || !to) {
		return {
			ok: false,
			from: from ? undefined : 'Invalid date or expression',
			to: to ? undefined : 'Invalid date or expression'
		};
	}
	if (from >= to) return { ok: false, from: '"From" must be before "To"' };
	return { ok: true, range: { from, to } };
}

export const isValidRange = (r: TimeRange) => resolveRange(r).ok;

export interface QuickRange extends TimeRange {
	label: string;
}

export const quickRanges: QuickRange[] = [
	{ label: 'Last 6 hours', from: 'now-6h', to: 'now' },
	{ label: 'Last 12 hours', from: 'now-12h', to: 'now' },
	{ label: 'Last 24 hours', from: 'now-24h', to: 'now' },
	{ label: 'Last 2 days', from: 'now-2d', to: 'now' },
	{ label: 'Last 7 days', from: 'now-7d', to: 'now' },
	{ label: 'Last 30 days', from: 'now-30d', to: 'now' },
	{ label: 'Last 90 days', from: 'now-90d', to: 'now' },
	{ label: 'Last 6 months', from: 'now-6M', to: 'now' },
	{ label: 'Last 1 year', from: 'now-1y', to: 'now' },
	{ label: 'Today', from: 'now/d', to: 'now/d' },
	{ label: 'Today so far', from: 'now/d', to: 'now' },
	{ label: 'Yesterday', from: 'now-1d/d', to: 'now-1d/d' },
	{ label: 'This week', from: 'now/w', to: 'now/w' },
	{ label: 'This week so far', from: 'now/w', to: 'now' },
	{ label: 'Previous week', from: 'now-1w/w', to: 'now-1w/w' },
	{ label: 'This month', from: 'now/M', to: 'now/M' },
	{ label: 'This month so far', from: 'now/M', to: 'now' },
	{ label: 'Previous month', from: 'now-1M/M', to: 'now-1M/M' },
	{ label: 'This year', from: 'now/y', to: 'now/y' },
	{ label: 'This year so far', from: 'now/y', to: 'now' },
	{ label: 'Previous year', from: 'now-1y/y', to: 'now-1y/y' }
];

const pad = (n: number) => String(n).padStart(2, '0');
const dayString = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

/** Absolute expression for an instant; whole days collapse to the date. */
export function formatAbsolute(d: Date, role: Role): string {
	const day = dayString(d);
	if (role === 'from' ? d.getTime() === startOf(d, 'd').getTime() : d.getTime() === endOf(d, 'd').getTime()) return day;
	return `${day} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export const toAbsolute = (r: ResolvedRange): TimeRange => ({
	from: formatAbsolute(r.from, 'from'),
	to: formatAbsolute(r.to, 'to')
});

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });
const dateTimeFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

/** Human label: a quick range name, "Last 5 days", or the absolute dates. */
export function describeRange(r: TimeRange, now: Date = new Date()): string {
	const from = r.from.trim();
	const to = r.to.trim();
	const quick = quickRanges.find((q) => q.from === from && q.to === to);
	if (quick) return quick.label;
	const last = /^now-(\d+)([smhdwMy])$/.exec(from);
	if (last && to === 'now') {
		const n = Number(last[1]);
		return `Last ${n} ${unitNames[last[2] as Unit][n === 1 ? 0 : 1]}`;
	}
	const res = resolveRange(r, now);
	if (!res.ok) return `${from} to ${to}`;
	const a = res.range.from;
	const b = res.range.to;
	const wholeDays = formatAbsolute(a, 'from').length === 10 && formatAbsolute(b, 'to').length === 10;
	if (wholeDays) {
		return dayString(a) === dayString(b) ? dateFormat.format(a) : dateFormat.formatRange(a, b);
	}
	return dateTimeFormat.formatRange(a, b);
}

/**
 * Moves the range by its own length (Grafana's arrows). The result is
 * absolute, except that a range reaching the present keeps `to=now`.
 */
export function shiftRange(r: TimeRange, direction: -1 | 1, now: Date = new Date()): TimeRange | null {
	const res = resolveRange(r, now);
	if (!res.ok) return null;
	const span = res.range.to.getTime() - res.range.from.getTime();
	// Whole-day ranges move by whole days so they stay aligned across DST.
	const abs = toAbsolute(res.range);
	if (abs.from.length === 10 && abs.to.length === 10) {
		const days = Math.round((span + 1) / 86400_000) * direction;
		const from = add(res.range.from, days, 'd');
		const to = endOf(add(from, Math.abs(days) - 1, 'd'), 'd');
		return toAbsolute({ from, to });
	}
	return clampToNow(
		{ from: new Date(res.range.from.getTime() + direction * span), to: new Date(res.range.to.getTime() + direction * span) },
		now
	);
}

/** Doubles the range around its center (Grafana's zoom out). */
export function zoomOut(r: TimeRange, now: Date = new Date()): TimeRange | null {
	const res = resolveRange(r, now);
	if (!res.ok) return null;
	const rel = /^now-(\d+)([smhdwMy])$/.exec(r.from.trim());
	if (rel && r.to.trim() === 'now') return { from: `now-${Number(rel[1]) * 2}${rel[2]}`, to: 'now' };
	const abs = toAbsolute(res.range);
	if (abs.from.length === 10 && abs.to.length === 10) {
		// Whole days stay whole: pad each side by half the days, rounded up.
		const pad = Math.ceil(Math.round((res.range.to.getTime() - res.range.from.getTime() + 1) / 86400_000) / 2);
		return clampToNow({ from: add(res.range.from, -pad, 'd'), to: endOf(add(res.range.to, pad, 'd'), 'd') }, now);
	}
	// +1: inclusive ends (23:59:59.999) make whole days one ms short.
	const half = Math.floor((res.range.to.getTime() - res.range.from.getTime() + 1) / 2);
	return clampToNow(
		{ from: new Date(res.range.from.getTime() - half), to: new Date(res.range.to.getTime() + half) },
		now
	);
}

// A range past the present becomes "the last <span>", in the largest unit
// that divides it, so shifting back and forth returns to e.g. now-7d.
function clampToNow(r: ResolvedRange, now: Date): TimeRange {
	if (r.to.getTime() < now.getTime() - 60_000) return toAbsolute(r);
	const span = Math.round((r.to.getTime() - r.from.getTime()) / 1000);
	const [n, unit] = ([[86400, 'd'], [3600, 'h'], [60, 'm']] as const)
		.filter(([sec]) => span % sec === 0)
		.map(([sec, u]) => [span / sec, u] as const)[0] ?? [span, 's'];
	return { from: `now-${n}${unit}`, to: 'now' };
}

/** Whether the range ends at (or after) the present, so it cannot move forward. */
export function reachesNow(r: TimeRange, now: Date = new Date()): boolean {
	const res = resolveRange(r, now);
	return res.ok && res.range.to.getTime() >= now.getTime() - 1000;
}
