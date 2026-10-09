import { describe, expect, it } from 'vitest';
import { timeBuckets } from './timeline';

// Dates are built with local-time constructors so expectations hold in any
// timezone the tests run in.

describe('timeBuckets', () => {
	it('lists every hour, truncating the start', () => {
		expect(timeBuckets(new Date(2026, 0, 10, 22, 30), new Date(2026, 0, 11, 1, 10), 'hour')).toEqual([
			'2026-01-10T22:00',
			'2026-01-10T23:00',
			'2026-01-11T00:00',
			'2026-01-11T01:00'
		]);
	});

	it('lists every day, including the partial first and last', () => {
		expect(timeBuckets(new Date(2026, 0, 30, 15), new Date(2026, 1, 2, 1), 'day')).toEqual([
			'2026-01-30',
			'2026-01-31',
			'2026-02-01',
			'2026-02-02'
		]);
	});

	it('returns a single bucket for a range within one bucket', () => {
		expect(timeBuckets(new Date(2026, 0, 1, 9), new Date(2026, 0, 1, 9, 59), 'hour')).toEqual(['2026-01-01T09:00']);
	});

	it('returns nothing for an inverted range and respects the limit', () => {
		expect(timeBuckets(new Date(2026, 0, 2), new Date(2026, 0, 1), 'day')).toEqual([]);
		expect(timeBuckets(new Date(2026, 0, 1), new Date(2027, 0, 1), 'day', 5)).toHaveLength(5);
	});
});
