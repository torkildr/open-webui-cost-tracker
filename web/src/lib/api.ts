export interface Totals {
	cost: number;
	input_tokens: number;
	output_tokens: number;
	total_tokens: number;
	requests: number;
	users: number;
	chats: number;
}

export interface GroupRow {
	key: string;
	label: string;
	cost: number;
	input_tokens: number;
	output_tokens: number;
	total_tokens: number;
	requests: number;
	users: number;
	chats: number;
}

export interface SeriesPoint {
	time: string;
	key: string;
	cost: number;
	input_tokens: number;
	output_tokens: number;
	total_tokens: number;
	requests: number;
}

export interface RangeInfo {
	from: string;
	to: string;
	from_unix: number;
	to_unix: number;
	timezone: string;
	interval?: string;
	groupBy?: string;
}

export interface UsageResponse {
	range: RangeInfo;
	totals: Totals;
	rows: GroupRow[];
	timeseries: SeriesPoint[];
	series_keys: string[];
}

export type GroupBy = 'model' | 'user' | 'chat' | 'day';

export interface UsageQuery {
	from: string;
	to: string;
	groupBy: GroupBy;
	tz?: string;
	interval?: string;
	limit?: number;
}

export async function fetchUsage(query: UsageQuery): Promise<UsageResponse> {
	const params = new URLSearchParams({
		from: query.from,
		to: query.to,
		groupBy: query.groupBy
	});
	if (query.tz) params.set('tz', query.tz);
	if (query.interval) params.set('interval', query.interval);
	if (query.limit) params.set('limit', String(query.limit));

	// Relative so it resolves against <base href> when mounted under BASE_PATH.
	const res = await fetch(`api/usage?${params.toString()}`, {
		headers: { Accept: 'application/json' }
	});
	if (!res.ok) {
		let message = res.statusText;
		try {
			const body = await res.json();
			if (body?.error) message = body.error;
		} catch {
			/* ignore */
		}
		throw new Error(message || `request failed (${res.status})`);
	}
	return (await res.json()) as UsageResponse;
}
