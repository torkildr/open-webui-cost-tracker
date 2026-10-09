const usd = new Intl.NumberFormat(undefined, {
	style: 'currency',
	currency: 'USD',
	minimumFractionDigits: 2,
	maximumFractionDigits: 4
});

const usdPrecise = new Intl.NumberFormat(undefined, {
	style: 'currency',
	currency: 'USD',
	minimumFractionDigits: 4,
	maximumFractionDigits: 6
});

export function formatCost(value: number | null | undefined, precise = false): string {
	if (value == null || Number.isNaN(value)) return '—';
	if (precise && Math.abs(value) < 1) return usdPrecise.format(value);
	return usd.format(value);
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
	if (Math.abs(value) >= 1000) return `$${(value / 1000).toFixed(1)}k`;
	if (Math.abs(value) >= 1) return `$${value.toFixed(2)}`;
	if (Math.abs(value) >= 0.01) return `$${value.toFixed(3)}`;
	return `$${value.toFixed(4)}`;
}
