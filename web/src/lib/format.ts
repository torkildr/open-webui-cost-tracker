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
