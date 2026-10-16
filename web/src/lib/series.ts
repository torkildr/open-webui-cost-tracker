import type { GroupRow } from './api';

/**
 * The chart series a table row is drawn in: its own, or "other" when the
 * server folded it into the overflow series. Null when it is in neither.
 */
export function seriesKeyFor(rowKey: string, seriesKeys: string[]): string | null {
	if (seriesKeys.includes(rowKey)) return rowKey;
	return seriesKeys.includes('other') ? 'other' : null;
}

export interface RowSum {
	rows: number;
	cost: number;
	input_tokens: number;
	output_tokens: number;
	total_tokens: number;
	requests: number;
	/** Distinct counts can only be read off a single row; null otherwise. */
	users: number | null;
	chats: number | null;
}

/** Totals over table rows, e.g. the ones selected in the table. */
export function sumRows(rows: GroupRow[]): RowSum {
	const sum = (k: 'cost' | 'input_tokens' | 'output_tokens' | 'total_tokens' | 'requests') =>
		rows.reduce((s, r) => s + r[k], 0);
	const single = rows.length === 1 ? rows[0] : null;
	return {
		rows: rows.length,
		cost: sum('cost'),
		input_tokens: sum('input_tokens'),
		output_tokens: sum('output_tokens'),
		total_tokens: sum('total_tokens'),
		requests: sum('requests'),
		users: single?.users ?? null,
		chats: single?.chats ?? null
	};
}

/** "A", "A and B", "A, B and 3 more". */
export function listNames(names: string[], max = 2): string {
	if (names.length <= max) return names.join(' and ');
	return `${names.slice(0, max).join(', ')} and ${names.length - max} more`;
}
