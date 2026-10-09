import { describe, expect, it } from 'vitest';
import { seriesKeyFor } from './series';

describe('seriesKeyFor', () => {
	it('maps rows to their own series, or to other', () => {
		expect(seriesKeyFor('a', ['a', 'b', 'other'])).toBe('a');
		expect(seriesKeyFor('z', ['a', 'b', 'other'])).toBe('other');
		expect(seriesKeyFor('z', ['a', 'b'])).toBeNull();
	});
});
