<script lang="ts">
	import { onMount } from 'svelte';
	import Chart from './lib/Chart.svelte';
	import { fetchUsage, type GroupBy, type SeriesPoint, type UsageResponse } from './lib/api';
	import { formatAxisCost, formatCost, formatInt, formatTokens } from './lib/format';

	type Preset = '24h' | '7d' | '30d' | '90d' | 'custom';
	type Metric = 'cost' | 'tokens';

	const presets: { id: Preset; label: string }[] = [
		{ id: '24h', label: '24h' },
		{ id: '7d', label: '7d' },
		{ id: '30d', label: '30d' },
		{ id: '90d', label: '90d' }
	];

	const groupOptions: { id: GroupBy; label: string }[] = [
		{ id: 'model', label: 'Model' },
		{ id: 'user', label: 'User' },
		{ id: 'chat', label: 'Chat' },
		{ id: 'day', label: 'Day' }
	];

	let preset = $state<Preset>('30d');
	let groupBy = $state<GroupBy>('model');
	let metric = $state<Metric>('cost');
	let from = $state('');
	let to = $state('');
	let loading = $state(false);
	let error = $state<string | null>(null);
	let data = $state<UsageResponse | null>(null);

	function computeRange(p: Preset) {
		const to = new Date();
		const from = new Date(to);
		if (p === '24h') from.setTime(to.getTime() - 24 * 3600 * 1000);
		else if (p === '7d') from.setDate(from.getDate() - 7);
		else if (p === '30d') from.setDate(from.getDate() - 30);
		else if (p === '90d') from.setDate(from.getDate() - 90);
		return { from: from.toISOString(), to: to.toISOString() };
	}

	async function load() {
		if (!from || !to) return;
		loading = true;
		error = null;
		try {
			data = await fetchUsage({ from, to, groupBy });
		} catch (e) {
			error = e instanceof Error ? e.message : String(e);
		} finally {
			loading = false;
		}
	}

	function applyPreset(p: Preset) {
		preset = p;
		const r = computeRange(p);
		from = r.from;
		to = r.to;
		load();
	}

	onMount(() => {
		const r = computeRange('30d');
		from = r.from;
		to = r.to;
		load();
	});

	function valueOf(p: SeriesPoint, m: Metric) {
		return m === 'cost' ? p.cost : p.total_tokens;
	}

	function buildTimeOption(d: UsageResponse | null, m: Metric, g: GroupBy) {
		if (!d) return {};
		let times: string[];
		let series: Record<string, unknown>[];

		if (g === 'day') {
			times = [...d.rows.map((r) => r.key)].sort();
			const byTime = new Map(d.rows.map((r) => [r.key, r]));
			series = [
				{
					name: m === 'cost' ? 'Cost' : 'Tokens',
					type: 'line',
					areaStyle: {},
					showSymbol: false,
					smooth: false,
					data: times.map((t) => {
						const r = byTime.get(t);
						return r ? (m === 'cost' ? r.cost : r.total_tokens) : 0;
					})
				}
			];
		} else {
			times = [...new Set(d.timeseries.map((p) => p.time))].sort();
			const idx = new Map<string, number>();
			times.forEach((t, i) => idx.set(t, i));
			const byKey = new Map<string, number[]>();
			for (const k of d.series_keys) byKey.set(k, new Array(times.length).fill(0));
			for (const p of d.timeseries) {
				const arr = byKey.get(p.key);
				const i = idx.get(p.time);
				if (arr && i !== undefined) arr[i] += valueOf(p, m);
			}
			const labels = new Map(d.rows.map((r) => [r.key, r.label]));
			series = d.series_keys.map((k) => ({
				name: labels.get(k) ?? k,
				type: 'line',
				stack: 'total',
				areaStyle: {},
				emphasis: { focus: 'series' },
				showSymbol: false,
				smooth: false,
				data: byKey.get(k) ?? []
			}));
		}

		const fmt = (v: number) => (m === 'cost' ? formatAxisCost(v) : formatTokens(v));
		return {
			tooltip: {
				trigger: 'axis',
				valueFormatter: (v: number) => (m === 'cost' ? formatCost(v, true) : formatInt(v))
			},
			legend: { type: 'scroll', top: 0, textStyle: { color: '#cbd5e1' } },
			grid: { left: 70, right: 24, top: 40, bottom: 56 },
			xAxis: { type: 'category', data: times, boundaryGap: false },
			yAxis: { type: 'value', axisLabel: { formatter: fmt } },
			dataZoom: [
				{ type: 'inside' },
				{ type: 'slider', height: 18, bottom: 12 }
			],
			series
		};
	}

	function buildBarOption(d: UsageResponse | null) {
		if (!d) return {};
		const top = [...d.rows]
			.sort((a, b) => b.cost - a.cost)
			.slice(0, 15)
			.reverse();
		return {
			tooltip: {
				trigger: 'axis',
				axisPointer: { type: 'shadow' },
				valueFormatter: (v: number) => formatCost(v, true)
			},
			grid: { left: 150, right: 30, top: 10, bottom: 24 },
			xAxis: { type: 'value', axisLabel: { formatter: formatAxisCost } },
			yAxis: {
				type: 'category',
				data: top.map((r) => r.label),
				axisLabel: { width: 140, overflow: 'truncate' }
			},
			series: [
				{
					type: 'bar',
					data: top.map((r) => r.cost),
					itemStyle: { borderRadius: [0, 4, 4, 0] },
					barMaxWidth: 22
				}
			]
		};
	}

	const rows = $derived(data ? [...data.rows].sort((a, b) => b.cost - a.cost) : []);
	const timeOption = $derived(buildTimeOption(data, metric, groupBy));
	const barOption = $derived(buildBarOption(data));
</script>

<main>
	<header>
		<div>
			<h1>Open WebUI Cost Tracker</h1>
			<p class="sub">Token usage and cost from the Open WebUI Postgres database.</p>
		</div>
		<div class="controls">
			<div class="presets">
				{#each presets as p (p.id)}
					<button
						class:active={preset === p.id}
						onclick={() => applyPreset(p.id)}
						type="button">{p.label}</button
					>
				{/each}
			</div>
			<label>
				Group by
				<select bind:value={groupBy} onchange={load}>
					{#each groupOptions as o (o.id)}
						<option value={o.id}>{o.label}</option>
					{/each}
				</select>
			</label>
			<label>
				Metric
				<select bind:value={metric}>
					<option value="cost">Cost</option>
					<option value="tokens">Tokens</option>
				</select>
			</label>
			<button class="refresh" onclick={load} disabled={loading} type="button">
				{loading ? 'Loading…' : 'Refresh'}
			</button>
		</div>
	</header>

	{#if error}
		<div class="error">{error}</div>
	{/if}

	{#if data}
		<section class="cards">
			<div class="card">
				<span class="label">Total cost</span>
				<span class="value">{formatCost(data.totals.cost, true)}</span>
			</div>
			<div class="card">
				<span class="label">Total tokens</span>
				<span class="value">{formatTokens(data.totals.total_tokens)}</span>
				<span class="hint"
					>{formatTokens(data.totals.input_tokens)} in · {formatTokens(
						data.totals.output_tokens
					)} out</span
				>
			</div>
			<div class="card">
				<span class="label">Requests</span>
				<span class="value">{formatInt(data.totals.requests)}</span>
			</div>
			<div class="card">
				<span class="label">Active users</span>
				<span class="value">{formatInt(data.totals.users)}</span>
			</div>
			<div class="card">
				<span class="label">Avg cost / request</span>
				<span class="value"
					>{formatCost(
						data.totals.requests ? data.totals.cost / data.totals.requests : 0,
						true
					)}</span
				>
			</div>
		</section>

		<section class="panel">
			<h2>{metric === 'cost' ? 'Cost' : 'Token'} over time</h2>
			<Chart option={timeOption} height="380px" />
		</section>

		<section class="grid">
			<div class="panel">
				<h2>Top by cost</h2>
				<Chart option={barOption} height="380px" />
			</div>
			<div class="panel">
				<h2>{groupBy === 'day' ? 'Daily breakdown' : 'Breakdown'}</h2>
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>{groupBy === 'day' ? 'Date' : groupBy}</th>
								<th class="num">Cost</th>
								<th class="num">Requests</th>
								<th class="num">Tokens</th>
								{#if groupBy === 'model' || groupBy === 'day'}
									<th class="num">Users</th>
								{/if}
							</tr>
						</thead>
						<tbody>
							{#each rows as row (row.key)}
								<tr>
									<td class="key" title={row.label}>{row.label}</td>
									<td class="num">{formatCost(row.cost, true)}</td>
									<td class="num">{formatInt(row.requests)}</td>
									<td class="num">{formatTokens(row.total_tokens)}</td>
									{#if groupBy === 'model' || groupBy === 'day'}
										<td class="num">{formatInt(row.users)}</td>
									{/if}
								</tr>
							{:else}
								<tr><td colspan={groupBy === 'model' || groupBy === 'day' ? 5 : 4} class="empty">No usage in this range.</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
			</div>
		</section>
	{/if}
</main>
