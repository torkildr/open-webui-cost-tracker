import { describe, expect, it } from 'vitest';
import {
	chatBucketLabel,
	formatAxisCost,
	formatCost,
	formatTimeBucket,
	formatTokens
} from './format';
import type { ChatBucket } from './api';

// format.ts formats with the runtime's default locale; the test runtime (Node
// in the dev/build containers) uses en-US.

describe('formatCost', () => {
	it.each([
		[0, '$0.00'],
		[23.1, '$23.10'],
		[1234.5, '$1,234.50'],
		[0.0186, '$0.0186'],
		[0.568274, '$0.568'],
		[0.000393, '$0.000393'],
		[null, '—'],
		[Number.NaN, '—']
	])('%s → %s', (v, want) => {
		expect(formatCost(v)).toBe(want);
	});
});

describe('formatAxisCost', () => {
	it.each([
		[0, '$0'],
		[1500, '$1.5k'],
		[2, '$2.00'],
		[0.042, '$0.042'],
		[0.0042, '$0.0042']
	])('%s → %s', (v, want) => {
		expect(formatAxisCost(v)).toBe(want);
	});
});

describe('formatTokens', () => {
	it('uses compact notation', () => {
		expect(formatTokens(1_200_000)).toBe('1.2M');
		expect(formatTokens(950)).toBe('950');
		expect(formatTokens(null)).toBe('—');
	});
});

describe('formatTimeBucket', () => {
	const day = new Intl.DateTimeFormat('en-US', { month: 'numeric', day: 'numeric' });
	const hour = new Intl.DateTimeFormat('en-US', { hour: 'numeric' });

	it('formats day and hour buckets as wall time', () => {
		expect(formatTimeBucket('2026-01-10', day, hour)).toBe('1/10');
		expect(formatTimeBucket('2026-01-10T23:00', day, hour)).toBe('11 PM');
	});

	it('returns non-date labels unchanged instead of throwing', () => {
		// Regression: model keys rendered as day buckets crashed the UI update.
		expect(formatTimeBucket('gpt-4o', day, hour)).toBe('gpt-4o');
		expect(formatTimeBucket('', day, hour)).toBe('');
	});
});

describe('chatBucketLabel', () => {
	const b = (min: number, max: number | null): ChatBucket => ({
		min,
		max,
		chats: 1,
		requests: 1,
		cost: 0,
		input_tokens: 0,
		output_tokens: 0,
		total_tokens: 0
	});

	it.each([
		[b(0, 0), 'cost', 'No cost'],
		[b(0, 0), 'tokens', 'No tokens'],
		[b(0, 0.0001), 'cost', '< $0.0001'],
		[b(0.01, 0.02), 'cost', '$0.01–0.02'],
		[b(2, 5), 'cost', '$2–5'],
		[b(1000, null), 'cost', '≥ $1,000'],
		[b(1000, 2000), 'tokens', '1K–2K'],
		[b(5_000_000, null), 'tokens', '≥ 5M']
	] as const)('%o (%s) → %s', (bucket, metric, want) => {
		expect(chatBucketLabel(bucket, metric)).toBe(want);
	});
});
