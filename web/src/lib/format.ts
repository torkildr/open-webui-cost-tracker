import type { ChatBucket, ChatMetric } from './api';

const usd = new Intl.NumberFormat(undefined, {
	style: 'currency',
	currency: 'USD',
	minimumFractionDigits: 2,
	maximumFractionDigits: 2
});

// Sub-dollar amounts keep three significant digits so per-request costs stay
// readable ($0.0186) without padding larger values ($23.10).
const usdSmall = new Intl.NumberFormat(undefined, {
	style: 'currency',
	currency: 'USD',
	maximumSignificantDigits: 3
});

export function formatCost(value: number | null | undefined): string {
	if (value == null || Number.isNaN(value)) return '—';
	if (value === 0 || Math.abs(value) >= 1) return usd.format(value);
	return usdSmall.format(value);
}

const compact = new Intl.NumberFormat(undefined, {
	notation: 'compact',
	maximumFractionDigits: 1
});

const plain = new Intl.NumberFormat();

export function formatTokens(value: number | null | undefined): string {
	if (value == null) return '—';
	return compact.format(value);
}

export function formatInt(value: number | null | undefined): string {
	if (value == null) return '—';
	return plain.format(value);
}

export function formatAxisCost(value: number): string {
	if (value === 0) return '$0';
	if (Math.abs(value) >= 1000) return `$${(value / 1000).toFixed(1)}k`;
	if (Math.abs(value) >= 1) return `$${value.toFixed(2)}`;
	if (Math.abs(value) >= 0.01) return `$${value.toFixed(3)}`;
	return `$${value.toFixed(4)}`;
}

/**
 * Formats a time-series bucket label (`YYYY-MM-DD` or `YYYY-MM-DDTHH:00`, wall
 * time in the request timezone). Anything else is returned unchanged: this runs
 * inside chart rendering, where an exception would abort the whole UI update.
 */
export function formatTimeBucket(t: string, day: Intl.DateTimeFormat, hour: Intl.DateTimeFormat) {
	// Match the format explicitly: Date parsing is lenient (e.g. ":00" parses).
	const m = /^(\d{4})-(\d{2})-(\d{2})(?:T(\d{2}):00)?$/.exec(t);
	if (!m) return t;
	const d = new Date(+m[1], +m[2] - 1, +m[3], m[4] ? +m[4] : 0);
	if (Number.isNaN(d.getTime())) return t;
	return (m[4] ? hour : day).format(d);
}

function bucketEdge(v: number, m: ChatMetric) {
	if (m === 'tokens') return formatTokens(v);
	// Bucket edges are exact 1-2-5 values; show them unpadded ($0.005, $20).
	return `$${v.toLocaleString(undefined, { maximumFractionDigits: 4 })}`;
}

/** Label for a chat-distribution bucket, e.g. `$0.01–0.02`, `< $0.0001`, `≥ 1K`. */
export function chatBucketLabel(b: ChatBucket, m: ChatMetric) {
	if (b.max === 0) return m === 'cost' ? 'No cost' : 'No tokens';
	if (b.max === null) return `≥ ${bucketEdge(b.min, m)}`;
	if (b.min === 0) return `< ${bucketEdge(b.max, m)}`;
	return `${bucketEdge(b.min, m)}–${bucketEdge(b.max, m).replace('$', '')}`;
}
