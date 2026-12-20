export interface Totals {
	cost: number;
	input_tokens: number;
	output_tokens: number;
	total_tokens: number;
	requests: number;
	users: number;
	chats: number;
	/** Requests without a numeric usage.cost; counted as $0. */
	uncosted_requests: number;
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
	metric?: string;
	/** Echo of the `user` filter; absent for all users. */
	user?: string;
}

export interface UserRef {
	id: string;
	label: string;
}

export interface UsageResponse {
	range: RangeInfo;
	totals: Totals;
	rows: GroupRow[];
	timeseries: SeriesPoint[];
	series_keys: string[];
}

export type GroupBy = 'model' | 'user' | 'day';
export type ChatMetric = 'cost' | 'tokens';

export interface ChatStats {
	count: number;
	mean: number;
	median: number;
	p90: number;
	p99: number;
	max: number;
	top_1pct_share: number;
	top_10pct_share: number;
}

/** Chats with min <= value < max; max null = open-ended, min == max == 0 = zero bucket. */
export interface ChatBucket {
	min: number;
	max: number | null;
	chats: number;
	requests: number;
	cost: number;
	input_tokens: number;
	output_tokens: number;
	total_tokens: number;
}

export interface ChatDistributionResponse {
	range: RangeInfo;
	totals: Totals;
	stats: ChatStats;
	buckets: ChatBucket[];
}

interface RangeQuery {
	from: string;
	to: string;
	tz?: string;
	/** Open WebUI user id; omitted for all users. */
	user?: string;
}

export interface UsageQuery extends RangeQuery {
	groupBy: GroupBy;
	interval?: string;
	limit?: number;
}

export interface ChatDistributionQuery extends RangeQuery {
	metric: ChatMetric;
}

async function getJSON<T>(path: string, params: Record<string, string | number | undefined>): Promise<T> {
	const search = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') search.set(k, String(v));

	// Relative: resolves against <base href> (BASE_PATH).
	const res = await fetch(`${path}?${search.toString()}`, {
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
	return (await res.json()) as T;
}

export function fetchUsage(q: UsageQuery): Promise<UsageResponse> {
	return getJSON('api/usage', { ...q });
}

export function fetchChatDistribution(q: ChatDistributionQuery): Promise<ChatDistributionResponse> {
	return getJSON('api/chat-distribution', { ...q });
}

export function fetchUsers(q: RangeQuery): Promise<{ users: UserRef[] }> {
	return getJSON('api/users', { ...q });
}

export interface MeResponse {
	/** AUTH_HEADER value; null without an identity. */
	identity: string | null;
	/** The Open WebUI user matching the identity by id or email. */
	user: UserRef | null;
	/** 'self': restricted to this user; 'all': unrestricted or authorized for the cost group. */
	scope: 'self' | 'all';
}

export function fetchMe(): Promise<MeResponse> {
	return getJSON('api/me', {});
}

/** Profile image from Open WebUI's model table; 404 when there is none. */
export function modelImageURL(id: string): string {
	return `api/model-image?${new URLSearchParams({ id })}`;
}
