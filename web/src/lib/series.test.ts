import { describe, expect, it } from 'vitest';
import type { GroupRow } from './api';
import { listNames, seriesKeyFor, sumRows } from './series';

describe('seriesKeyFor', () => {
	it('maps rows to their own series, or to other', () => {
		expect(seriesKeyFor('a', ['a', 'b', 'other'])).toBe('a');
		expect(seriesKeyFor('z', ['a', 'b', 'other'])).toBe('other');
		expect(seriesKeyFor('z', ['a', 'b'])).toBeNull();
	});
});

const row = (key: string, cost: number, users: number, chats: number): GroupRow => ({
	key,
	label: key,
	cost,
	input_tokens: 10,
	output_tokens: 5,
	total_tokens: 15,
	requests: 2,
	users,
	chats
});

describe('sumRows', () => {
	it('sums additive fields and keeps distinct counts only for one row', () => {
		expect(sumRows([row('a', 1.5, 3, 4)])).toEqual({
			rows: 1,
			cost: 1.5,
			input_tokens: 10,
			output_tokens: 5,
			total_tokens: 15,
			requests: 2,
			users: 3,
			chats: 4
		});
		const two = sumRows([row('a', 1.5, 3, 4), row('b', 0.5, 2, 2)]);
		expect(two).toMatchObject({ rows: 2, cost: 2, total_tokens: 30, requests: 4, users: null, chats: null });
	});
});

describe('listNames', () => {
	it('joins up to max names and counts the rest', () => {
		expect(listNames(['A'])).toBe('A');
		expect(listNames(['A', 'B'])).toBe('A and B');
		expect(listNames(['A', 'B', 'C', 'D'])).toBe('A, B and 2 more');
	});
});
