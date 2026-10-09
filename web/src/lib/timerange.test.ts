import { describe, expect, it } from 'vitest';
import {
	describeRange,
	formatAbsolute,
	isRelative,
	reachesNow,
	resolve,
	resolveRange,
	shiftRange,
	zoomOut
} from './timerange';

// Local-time constructors keep expectations valid in any timezone.
// Friday 2026-10-09 15:30:00.
const now = new Date(2026, 9, 9, 15, 30, 0);
const at = (...a: [number, number, number, number?, number?, number?, number?]) =>
	new Date(a[0], a[1], a[2], a[3] ?? 0, a[4] ?? 0, a[5] ?? 0, a[6] ?? 0);
const endOfDay = (y: number, m: number, d: number) => at(y, m, d, 23, 59, 59, 999);

describe('resolve', () => {
	it('handles now with offsets', () => {
		expect(resolve('now', 'from', now)).toEqual(now);
		expect(resolve('now-7d', 'from', now)).toEqual(at(2026, 9, 2, 15, 30));
		expect(resolve('now+2h', 'to', now)).toEqual(at(2026, 9, 9, 17, 30));
		expect(resolve('now-1M', 'from', now)).toEqual(at(2026, 8, 9, 15, 30));
		expect(resolve(' now-1y ', 'from', now)).toEqual(at(2025, 9, 9, 15, 30));
	});

	it('rounds to the start for from and the end for to', () => {
		expect(resolve('now/d', 'from', now)).toEqual(at(2026, 9, 9));
		expect(resolve('now/d', 'to', now)).toEqual(endOfDay(2026, 9, 9));
		expect(resolve('now-1d/d', 'to', now)).toEqual(endOfDay(2026, 9, 8));
		expect(resolve('now/M', 'to', now)).toEqual(endOfDay(2026, 9, 31));
		expect(resolve('now-1M/M', 'from', now)).toEqual(at(2026, 8, 1));
		expect(resolve('now/y', 'from', now)).toEqual(at(2026, 0, 1));
	});

	it('starts weeks on Monday', () => {
		expect(resolve('now/w', 'from', now)).toEqual(at(2026, 9, 5));
		expect(resolve('now/w', 'to', now)).toEqual(endOfDay(2026, 9, 11));
		// Sunday belongs to the week that started six days earlier.
		expect(resolve('now/w', 'from', at(2026, 9, 11, 12))).toEqual(at(2026, 9, 5));
	});

	it('parses absolute dates and times', () => {
		expect(resolve('2026-01-31', 'from', now)).toEqual(at(2026, 0, 31));
		expect(resolve('2026-01-31', 'to', now)).toEqual(endOfDay(2026, 0, 31));
		expect(resolve('2026-01-31 12:05', 'from', now)).toEqual(at(2026, 0, 31, 12, 5));
		expect(resolve('2026-01-31T12:05', 'to', now)).toEqual(at(2026, 0, 31, 12, 5, 59, 999));
		expect(resolve('2026-01-31 12:05:07', 'to', now)).toEqual(at(2026, 0, 31, 12, 5, 7));
	});

	it('rejects invalid input', () => {
		for (const e of ['', 'yesterday', 'now-', 'now-7x', 'now/7d', '2026-02-31', '2026-1-5', '2026-01-01 24:00', '2026-01-01 12:60', 'now - 7d']) {
			expect(resolve(e, 'from', now), e).toBeNull();
		}
	});

	it('detects relative expressions', () => {
		expect(isRelative('now-7d/d')).toBe(true);
		expect(isRelative('2026-01-01')).toBe(false);
	});
});

describe('resolveRange', () => {
	it('reports which end is invalid', () => {
		expect(resolveRange({ from: 'nope', to: 'now' }, now)).toEqual({ ok: false, from: 'Invalid date or expression', to: undefined });
	});

	it('requires from before to', () => {
		const r = resolveRange({ from: 'now', to: 'now-1h' }, now);
		expect(r.ok).toBe(false);
	});

	it('accepts a single day', () => {
		expect(resolveRange({ from: '2026-01-05', to: '2026-01-05' }, now)).toEqual({
			ok: true,
			range: { from: at(2026, 0, 5), to: endOfDay(2026, 0, 5) }
		});
	});
});

describe('describeRange', () => {
	it('names quick and relative ranges', () => {
		expect(describeRange({ from: 'now-7d', to: 'now' }, now)).toBe('Last 7 days');
		expect(describeRange({ from: 'now-1M/M', to: 'now-1M/M' }, now)).toBe('Previous month');
		expect(describeRange({ from: 'now-5d', to: 'now' }, now)).toBe('Last 5 days');
		expect(describeRange({ from: 'now-1h', to: 'now' }, now)).toBe('Last 1 hour');
	});

	it('formats absolute ranges', () => {
		const fmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });
		expect(describeRange({ from: '2026-01-05', to: '2026-01-05' }, now)).toBe(fmt.format(at(2026, 0, 5)));
		expect(describeRange({ from: '2026-01-01', to: '2026-01-31' }, now)).toBe(fmt.formatRange(at(2026, 0, 1), at(2026, 0, 31)));
	});
});

describe('formatAbsolute', () => {
	it('collapses whole days', () => {
		expect(formatAbsolute(at(2026, 0, 5), 'from')).toBe('2026-01-05');
		expect(formatAbsolute(endOfDay(2026, 0, 5), 'to')).toBe('2026-01-05');
		expect(formatAbsolute(at(2026, 0, 5, 9, 3, 2), 'to')).toBe('2026-01-05 09:03:02');
	});
});

describe('shiftRange', () => {
	it('moves whole-day ranges by days', () => {
		expect(shiftRange({ from: '2026-01-01', to: '2026-01-07' }, -1, now)).toEqual({ from: '2025-12-25', to: '2025-12-31' });
		expect(shiftRange({ from: 'now-1d/d', to: 'now-1d/d' }, -1, now)).toEqual({ from: '2026-10-07', to: '2026-10-07' });
	});

	it('returns to a relative range when reaching the present', () => {
		const back = shiftRange({ from: 'now-7d', to: 'now' }, -1, now)!;
		expect(back).toEqual({ from: '2026-09-25 15:30:00', to: '2026-10-02 15:30:00' });
		expect(shiftRange(back, 1, now)).toEqual({ from: 'now-7d', to: 'now' });
		expect(shiftRange({ from: 'now-90m', to: 'now' }, 1, now)).toEqual({ from: 'now-90m', to: 'now' });
	});

	it('rejects invalid ranges', () => {
		expect(shiftRange({ from: 'x', to: 'now' }, 1, now)).toBeNull();
	});
});

describe('zoomOut', () => {
	it('doubles relative ranges', () => {
		expect(zoomOut({ from: 'now-7d', to: 'now' }, now)).toEqual({ from: 'now-14d', to: 'now' });
	});

	it('widens absolute ranges around their center', () => {
		expect(zoomOut({ from: '2026-01-10', to: '2026-01-11' }, now)).toEqual({ from: '2026-01-09', to: '2026-01-12' });
		expect(zoomOut({ from: '2026-01-10', to: '2026-01-14' }, now)).toEqual({ from: '2026-01-07', to: '2026-01-17' });
		expect(zoomOut({ from: '2026-01-10 10:00', to: '2026-01-10 12:00:00' }, now)).toEqual({
			from: '2026-01-10 09:00:00',
			to: '2026-01-10 13:00:00'
		});
	});
});

describe('reachesNow', () => {
	it('is true for ranges ending now or later', () => {
		expect(reachesNow({ from: 'now-7d', to: 'now' }, now)).toBe(true);
		expect(reachesNow({ from: 'now/d', to: 'now/d' }, now)).toBe(true);
		expect(reachesNow({ from: '2026-01-01', to: '2026-01-02' }, now)).toBe(false);
	});
});
