/**
 * The chart series a table row is drawn in: its own, or "other" when the
 * server folded it into the overflow series. Null when it is in neither.
 */
export function seriesKeyFor(rowKey: string, seriesKeys: string[]): string | null {
	if (seriesKeys.includes(rowKey)) return rowKey;
	return seriesKeys.includes('other') ? 'other' : null;
}
