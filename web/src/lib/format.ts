import type { ChatBucket, ChatMetric } from './api';

const usd = new Intl.NumberFormat(undefined, {
	style: 'currency',
	currency: 'USD',
	minimumFractionDigits: 2,
	maximumFractionDigits: 2
});

// Sub-dollar: three significant digits ($0.0186).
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

/** Unknown formats are returned unchanged: throwing in chart rendering aborts the UI update. */
export function formatTimeBucket(t: string, day: Intl.DateTimeFormat, hour: Intl.DateTimeFormat) {
	// Date parsing is too lenient (":00" parses).
	const m = /^(\d{4})-(\d{2})-(\d{2})(?:T(\d{2}):00)?$/.exec(t);
	if (!m) return t;
	const d = new Date(+m[1], +m[2] - 1, +m[3], m[4] ? +m[4] : 0);
	if (Number.isNaN(d.getTime())) return t;
	return (m[4] ? hour : day).format(d);
}

function bucketEdge(v: number, m: ChatMetric) {
	if (m === 'tokens') return formatTokens(v);
	return `$${v.toLocaleString(undefined, { maximumFractionDigits: 4 })}`;
}

/** Label for a chat-distribution bucket, e.g. `$0.01–0.02`, `< $0.0001`, `≥ 1K`. */
export function chatBucketLabel(b: ChatBucket, m: ChatMetric) {
	if (b.max === 0) return m === 'cost' ? 'No cost' : 'No tokens';
	if (b.max === null) return `≥ ${bucketEdge(b.min, m)}`;
	if (b.min === 0) return `< ${bucketEdge(b.max, m)}`;
	return `${bucketEdge(b.min, m)}–${bucketEdge(b.max, m).replace('$', '')}`;
}
