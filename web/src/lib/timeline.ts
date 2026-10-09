// Every time bucket in a range, so bar charts show empty periods instead of
// silently skipping them. Labels match the server's (`YYYY-MM-DD`,
// `YYYY-MM-DDTHH:00`) and are wall time in the runtime's timezone, which is
// the `tz` the dashboard sends.

const pad = (n: number) => String(n).padStart(2, '0');

export function bucketLabel(d: Date, interval: 'day' | 'hour'): string {
	const day = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
	return interval === 'day' ? day : `${day}T${pad(d.getHours())}:00`;
}

/** Bucket labels from `from` to `to`, inclusive, oldest first. */
export function timeBuckets(from: Date, to: Date, interval: 'day' | 'hour', limit = 10_000): string[] {
	const out: string[] = [];
	const cur = new Date(from);
	if (interval === 'day') cur.setHours(0, 0, 0, 0);
	else cur.setMinutes(0, 0, 0);
	while (cur <= to && out.length < limit) {
		const label = bucketLabel(cur, interval);
		// The repeated hour when DST ends maps to one label, as in Postgres.
		if (out[out.length - 1] !== label) out.push(label);
		if (interval === 'day') cur.setDate(cur.getDate() + 1);
		else cur.setTime(cur.getTime() + 3600_000);
	}
	return out;
}
