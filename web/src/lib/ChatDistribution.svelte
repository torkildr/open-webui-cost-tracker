<script lang="ts">
	import Chart from './Chart.svelte';
	import type { ChatBucket, ChatDistributionResponse, ChatMetric } from './api';
	import { formatCost, formatInt, formatTokens } from './format';
	import { otherColor, seriesColors, theme, type ChartTheme } from './theme.svelte';

	let { data, metric }: { data: ChatDistributionResponse; metric: ChatMetric } = $props();

	const isZero = (b: ChatBucket) => b.max === 0;

	function edge(v: number, m: ChatMetric) {
		if (m === 'tokens') return formatTokens(v);
		// Bucket edges are exact 1-2-5 values; show them unpadded ($0.005, $20).
		return `$${v.toLocaleString(undefined, { maximumFractionDigits: 4 })}`;
	}

	function bucketLabel(b: ChatBucket, m: ChatMetric) {
		if (isZero(b)) return m === 'cost' ? 'No cost' : 'No tokens';
		if (b.max === null) return `≥ ${edge(b.min, m)}`;
		if (b.min === 0) return `< ${edge(b.max, m)}`;
		return `${edge(b.min, m)}–${edge(b.max, m).replace('$', '')}`;
	}

	const value = (b: ChatBucket, m: ChatMetric) => (m === 'cost' ? b.cost : b.total_tokens);
	const fmtMetric = (v: number, m: ChatMetric) => (m === 'cost' ? formatCost(v) : formatTokens(v));
	const pct = (part: number, whole: number) => (whole > 0 ? (part / whole) * 100 : 0);

	const totalChats = $derived(data.stats.count);
	const totalValue = $derived(
		metric === 'cost' ? data.totals.cost : data.totals.total_tokens
	);
	const noun = $derived(metric === 'cost' ? 'cost' : 'tokens');

	function buildOption(d: ChatDistributionResponse, m: ChatMetric, t: ChartTheme) {
		const labels = d.buckets.map((b) => bucketLabel(b, m));
		const total = m === 'cost' ? d.totals.cost : d.totals.total_tokens;
		const small = { color: t.muted, fontSize: 10 };
		const share = d.buckets.map((b) => pct(value(b, m), total));

		return {
			animationDuration: 300,
			textStyle: { fontFamily: getComputedStyle(document.body).fontFamily },
			grid: { left: 0, right: 0, top: 12, bottom: 0, containLabel: true },
			xAxis: {
				type: 'category',
				data: labels,
				axisLine: { lineStyle: { color: t.line } },
				axisTick: { show: false },
				axisLabel: { ...small, interval: 0, rotate: labels.length > 8 ? 35 : 0 }
			},
			yAxis: [
				{
					type: 'value',
					splitNumber: 3,
					minInterval: 1,
					axisLabel: { ...small, formatter: (v: number) => formatTokens(v) },
					splitLine: { lineStyle: { color: t.line, type: 'dashed' } }
				},
				{
					type: 'value',
					splitNumber: 3,
					axisLabel: { ...small, formatter: '{value}%' },
					splitLine: { show: false }
				}
			],
			tooltip: {
				trigger: 'axis',
				backgroundColor: t.tooltipBg,
				borderColor: t.tooltipBorder,
				borderWidth: 1,
				padding: [6, 10],
				textStyle: { color: t.tooltipText, fontSize: 11 },
				extraCssText: 'border-radius:4px;box-shadow:0 1px 2px rgb(0 0 0 / 0.05);',
				axisPointer: { type: 'shadow', shadowStyle: { color: t.dark ? 'rgb(255 255 255 / 0.04)' : 'rgb(0 0 0 / 0.03)' } },
				formatter: (items: { dataIndex: number }[]) => {
					if (!items.length) return '';
					const b = d.buckets[items[0].dataIndex];
					const row = (k: string, v: string) =>
						`<div style="display:flex;gap:12px;justify-content:space-between"><span>${k}</span><span style="font-variant-numeric:tabular-nums">${v}</span></div>`;
					return (
						`<div style="color:${t.muted};font-size:10px;margin-bottom:4px">${labels[items[0].dataIndex]} per chat</div>` +
						row('Chats', `${formatInt(b.chats)} (${pct(b.chats, d.stats.count).toFixed(1)}%)`) +
						row(`Share of ${m === 'cost' ? 'cost' : 'tokens'}`, `${share[items[0].dataIndex].toFixed(1)}%`)
					);
				}
			},
			series: [
				{
					name: 'Chats',
					type: 'bar',
					data: d.buckets.map((b) => ({
						value: b.chats,
						itemStyle: { color: isZero(b) ? otherColor : seriesColors[0] }
					})),
					barCategoryGap: '20%',
					itemStyle: { borderRadius: [3, 3, 0, 0] }
				},
				{
					name: `Share of ${m}`,
					type: 'line',
					yAxisIndex: 1,
					data: share,
					color: seriesColors[2],
					symbol: 'circle',
					symbolSize: 4,
					lineStyle: { width: 1.5 }
				}
			]
		};
	}

	const option = $derived(buildOption(data, metric, theme.current));
</script>

{#snippet stat(value: string, label: string)}
	<span
		><span class="font-normal text-gray-900 dark:text-gray-300 tabular-nums">{value}</span>
		{label}</span
	>
{/snippet}

<div class="mb-5">
	<div class="flex flex-wrap gap-x-3 gap-y-1 mb-1 px-0.5 text-xs text-gray-500 dark:text-gray-400">
		<span class="text-gray-600 dark:text-gray-400">Per chat:</span>
		{@render stat(fmtMetric(data.stats.median, metric), 'median')}
		{@render stat(fmtMetric(data.stats.mean, metric), 'mean')}
		{@render stat(fmtMetric(data.stats.p90, metric), 'p90')}
		{@render stat(fmtMetric(data.stats.p99, metric), 'p99')}
		{@render stat(fmtMetric(data.stats.max, metric), 'max')}
	</div>
	{#if data.stats.count > 0}
		<div class="px-0.5 mb-3 text-xs text-gray-500 dark:text-gray-400">
			The top 10% of chats account for
			<span class="text-gray-900 dark:text-gray-300 tabular-nums"
				>{(data.stats.top_10pct_share * 100).toFixed(0)}%</span
			>
			of {noun}; the top 1% for
			<span class="text-gray-900 dark:text-gray-300 tabular-nums"
				>{(data.stats.top_1pct_share * 100).toFixed(0)}%</span
			>.
		</div>
	{/if}

	<div class="flex items-center justify-between mb-2 px-0.5">
		<div class="text-xs font-normal text-gray-600 dark:text-gray-400">
			Chats by {noun} per chat
		</div>
		<div class="flex gap-3.5 text-[0.6875rem] text-gray-500 dark:text-gray-400">
			<span class="flex items-center gap-1.5"
				><span class="size-1.5 rounded-full" style="background:{seriesColors[0]}"></span>Chats</span
			>
			<span class="flex items-center gap-1.5"
				><span class="size-1.5 rounded-full" style="background:{seriesColors[2]}"></span>Share of {noun}</span
			>
		</div>
	</div>
	{#if data.buckets.length}
		<Chart {option} height="240px" />
	{/if}
</div>

<div>
	<div class="text-xs font-normal text-gray-700 dark:text-gray-300 mb-1 px-0.5">Distribution</div>
	<div class="scrollbar-hidden relative whitespace-nowrap overflow-x-auto max-w-full">
		<table class="w-full text-sm text-left text-gray-500 dark:text-gray-400 table-auto">
			<thead class="text-xs text-gray-800 uppercase bg-transparent dark:text-gray-200">
				<tr class="border-b-[1.5px] border-gray-50 dark:border-gray-850/30">
					<th scope="col" class="px-2.5 py-2">{metric === 'cost' ? 'Cost' : 'Tokens'} per chat</th>
					<th scope="col" class="px-2.5 py-2 text-right">Chats</th>
					<th scope="col" class="px-2.5 py-2 text-right w-16">%</th>
					<th scope="col" class="px-2.5 py-2 text-right">{metric === 'cost' ? 'Cost' : 'Tokens'}</th>
					<th scope="col" class="px-2.5 py-2 text-right w-16">%</th>
					<th scope="col" class="px-2.5 py-2 text-right">Requests</th>
					<th scope="col" class="px-2.5 py-2 text-right">Avg requests</th>
				</tr>
			</thead>
			<tbody>
				{#each data.buckets as b (`${b.min}-${b.max}`)}
					<tr class="text-xs hover:bg-gray-50 dark:hover:bg-gray-850 transition-colors {b.chats ? '' : 'opacity-50'}">
						<td class="px-3 py-1 font-normal text-gray-900 dark:text-white tabular-nums">{bucketLabel(b, metric)}</td>
						<td class="px-3 py-1 text-right tabular-nums text-gray-900 dark:text-gray-200">{formatInt(b.chats)}</td>
						<td class="px-3 py-1 text-right tabular-nums text-gray-400">{pct(b.chats, totalChats).toFixed(1)}%</td>
						<td class="px-3 py-1 text-right tabular-nums">{fmtMetric(value(b, metric), metric)}</td>
						<td class="px-3 py-1 text-right tabular-nums text-gray-400">{pct(value(b, metric), totalValue).toFixed(1)}%</td>
						<td class="px-3 py-1 text-right tabular-nums">{formatInt(b.requests)}</td>
						<td class="px-3 py-1 text-right tabular-nums">{b.chats ? (b.requests / b.chats).toFixed(1) : '—'}</td>
					</tr>
				{:else}
					<tr><td colspan="7" class="px-3 py-2 text-center text-xs text-gray-400">No data</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>
