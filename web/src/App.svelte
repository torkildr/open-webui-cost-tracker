<script lang="ts">
	import Chart from './lib/Chart.svelte';
	import ChatDistribution from './lib/ChatDistribution.svelte';
	import {
		fetchChatDistribution,
		fetchMe,
		fetchUsage,
		fetchUsers,
		modelImageURL,
		type ChatDistributionResponse,
		type GroupBy,
		type GroupRow,
		type UsageResponse,
		type UserRef
	} from './lib/api';
	import {
		formatAxisCost,
		formatCost,
		formatInt,
		formatTimeBucket,
		formatTokens
	} from './lib/format';
	import { otherColor, seriesColors, theme, type ChartTheme } from './lib/theme.svelte';
	import { listNames, seriesKeyFor, sumRows } from './lib/series';
	import TimePicker from './lib/TimePicker.svelte';
	import { defaultRange, resolveRange, type TimeRange } from './lib/timerange';
	import { timeBuckets } from './lib/timeline';
	import {
		allUsers,
		defaultSort,
		formatRoute,
		parseRoute,
		type Metric,
		type Route,
		type SortDir,
		type SortKey,
		type View
	} from './lib/route';

	// 'chat' is a distribution view, not a grouping: chats are never listed.
	const groupOptions: { id: View; noun: string; title: string }[] = [
		{ id: 'model', noun: 'Model', title: 'Models' },
		{ id: 'user', noun: 'User', title: 'Users' },
		{ id: 'day', noun: 'Date', title: 'Days' },
		{ id: 'chat', noun: 'Chat', title: 'Chats' }
	];

	// Last-used route (relative to the base path), resumed when landing on the
	// root. Namespaced: when served from Open WebUI's origin, localStorage is
	// shared.
	const storageKey = 'costTracker.lastRoute';
	const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;


	function complete(p: Partial<Route>): Route {
		const view = p.view ?? 'model';
		return {
			view,
			from: p.from ?? defaultRange.from,
			to: p.to ?? defaultRange.to,
			metric: p.metric ?? 'cost',
			...defaultSort(view),
			...(p.sort && { sort: p.sort }),
			...(p.dir && { dir: p.dir }),
			...(p.user && { user: p.user })
		};
	}

	function initialRoute(): Route {
		const fromUrl = parseRoute(window.location);
		if (fromUrl.view || window.location.search) return complete(fromUrl);
		try {
			const saved = localStorage.getItem(storageKey);
			if (saved) return complete(parseRoute(new URL(saved, document.baseURI)));
		} catch {
			/* storage unavailable */
		}
		return complete({});
	}

	// Opened from Open WebUI as a page (narrow screens, new tab) rather than
	// inline: link back to where the user came from. Inline, Open WebUI's own
	// sidebar is the way back.
	const backHref = (() => {
		if (window.self !== window.top) return null;
		try {
			const from = new URL(document.referrer);
			const base = new URL(document.baseURI).pathname;
			return from.origin === location.origin && !from.pathname.startsWith(base) ? from.href : null;
		} catch {
			return null;
		}
	})();

	const initial = initialRoute();
	let view = $state<View>(initial.view);
	let timeRange = $state<TimeRange>({ from: initial.from, to: initial.to });
	// Bumped by the refresh button to re-resolve relative ranges.
	let refreshTick = $state(0);
	let metric = $state<Metric>(initial.metric);
	let sortKey = $state<SortKey>(initial.sort);
	let sortDir = $state<SortDir>(initial.dir);
	// Route.user: undefined is the default (the caller, else all users).
	let userParam = $state<string | undefined>(initial.user);
	// Users with usage in the range, for the filter menu.
	let users = $state<UserRef[]>([]);

	// Series keys selected via the table; empty means all are shown.
	// Cleared when the view changes.
	let selected = $state<Set<string>>(new Set());
	// Models whose image 404'd (none, deleted, or not servable); shown as a
	// placeholder so names stay aligned.
	let missingImages = $state<Set<string>>(new Set());

	let loading = $state(false);
	let error = $state<string | null>(null);
	let data = $state<UsageResponse | null>(null);
	let dist = $state<ChatDistributionResponse | null>(null);

	const route = $derived<Route>({
		view,
		from: timeRange.from,
		to: timeRange.to,
		metric,
		sort: sortKey,
		dir: sortDir,
		user: userParam
	});

	// The caller's Open WebUI user; undefined until /api/me answers, null when
	// there is none. Requests wait for it so the default filter is known.
	let me = $state<UserRef | null | undefined>(undefined);
	fetchMe()
		.then((res) => (me = res.user))
		.catch(() => (me = null));
	const defaultUser = $derived(me?.id ?? allUsers);
	const userFilter = $derived(userParam ?? defaultUser);
	// The user view groups by user, so the filter does not apply there.
	const filtersUser = $derived(view !== 'user');
	// `user` request parameter for the current view; undefined for everyone.
	const requestUser = $derived(filtersUser && userFilter !== allUsers ? userFilter : undefined);
	function setUser(id: string) {
		userParam = id === defaultUser ? undefined : id;
	}

	// Keep the URL in sync. Switching view, range, or metric adds a history
	// entry; sorting replaces it so Back stays useful.
	let committed = initial;
	$effect(() => {
		const r = route;
		const href = formatRoute(r);
		if (href !== window.location.href) {
			const push =
				r.view !== committed.view ||
				r.from !== committed.from ||
				r.to !== committed.to ||
				r.metric !== committed.metric ||
				r.user !== committed.user;
			history[push ? 'pushState' : 'replaceState'](null, '', href);
		}
		committed = r;
		document.title = `${groupOptions.find((g) => g.id === r.view)!.title} · Cost · Open WebUI`;
		try {
			localStorage.setItem(storageKey, href.slice(document.baseURI.length));
		} catch {
			/* storage unavailable */
		}
	});

	function applyRoute(r: Route) {
		if (r.view !== view) selected = new Set();
		view = r.view;
		if (r.from !== timeRange.from || r.to !== timeRange.to) timeRange = { from: r.from, to: r.to };
		metric = r.metric;
		sortKey = r.sort;
		sortDir = r.dir;
		userParam = r.user;
		committed = r;
	}

	$effect(() => {
		const onPop = () => applyRoute(complete(parseRoute(window.location)));
		window.addEventListener('popstate', onPop);
		return () => window.removeEventListener('popstate', onPop);
	});

	function onViewChange() {
		({ sort: sortKey, dir: sortDir } = defaultSort(view));
		selected = new Set();
	}

	// Tabs are real links (new tab, copy link); a plain click switches in place.
	const tabHref = (id: View) => formatRoute({ ...route, view: id, ...defaultSort(id) });
	function openTab(id: View, e: MouseEvent) {
		if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		e.preventDefault();
		if (id === view) return;
		view = id;
		onViewChange();
	}

	// Reload whenever the query inputs change. Metric only affects the request
	// in the chat view; elsewhere it, like sorting, is client-side.
	let requestId = 0;
	$effect(() => {
		void refreshTick;
		if (me === undefined) return;
		const resolved = resolveRange(timeRange);
		if (!resolved.ok) {
			error = 'Invalid time range';
			return;
		}
		const base = {
			from: resolved.range.from.toISOString(),
			to: resolved.range.to.toISOString(),
			tz: timezone,
			user: requestUser
		};
		const id = ++requestId;
		loading = true;
		error = null;
		const request =
			view === 'chat'
				? fetchChatDistribution({ ...base, metric }).then((res) => {
						if (id === requestId) dist = res;
					})
				: fetchUsage({ ...base, groupBy: view }).then((res) => {
						if (id === requestId) data = res;
					});
		request
			.catch((e) => {
				if (id === requestId) error = e instanceof Error ? e.message : String(e);
			})
			.finally(() => {
				if (id === requestId) loading = false;
			});
	});

	// Filter menu entries follow the range only.
	let usersRequestId = 0;
	$effect(() => {
		void refreshTick;
		const resolved = resolveRange(timeRange);
		if (!resolved.ok) return;
		const id = ++usersRequestId;
		fetchUsers({ from: resolved.range.from.toISOString(), to: resolved.range.to.toISOString() })
			.then((res) => {
				if (id === usersRequestId) users = res.users;
			})
			.catch(() => {
				/* the menu keeps its previous entries; the main request reports errors */
			});
	});

	// The caller and the selected user stay selectable without usage in the
	// range.
	const userOptions = $derived.by(() => {
		const out = me ? [{ ...me, label: `${me.label} (you)` }] : [];
		out.push(...users.filter((u) => u.id !== me?.id));
		if (userFilter !== allUsers && !out.some((u) => u.id === userFilter))
			out.push({ id: userFilter, label: userFilter });
		return out;
	});

	function toggleSort(key: SortKey) {
		if (sortKey === key) sortDir = sortDir === 'asc' ? 'desc' : 'asc';
		else {
			sortKey = key;
			sortDir = key === 'label' ? 'asc' : 'desc';
		}
	}

	// The last response may still belong to the previous view while the next
	// request is in flight; never render it against the new view.
	const usage = $derived(
		view !== 'chat' && data?.range.groupBy === view && data.range.user === requestUser ? data : null
	);
	const chats = $derived(
		view === 'chat' && dist?.range.metric === metric && dist.range.user === requestUser ? dist : null
	);

	const rows = $derived.by(() => {
		if (!usage) return [];
		const dir = sortDir === 'asc' ? 1 : -1;
		return [...usage.rows].sort((a: GroupRow, b: GroupRow) => {
			const av = a[sortKey];
			const bv = b[sortKey];
			const cmp = typeof av === 'string' ? av.localeCompare(bv as string) : av - (bv as number);
			return cmp * dir || a.key.localeCompare(b.key);
		});
	});

	const group = $derived(groupOptions.find((g) => g.id === view)!);
	// A single user's usage always has one user.
	const showUsers = $derived(view !== 'user' && !requestUser);
	const hourly = $derived(usage?.range.interval === 'hour');

	const dayFormat = new Intl.DateTimeFormat(undefined, { month: 'numeric', day: 'numeric' });
	const hourFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric' });
	const longFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });
	const longHourFormat = new Intl.DateTimeFormat(undefined, {
		month: 'short',
		day: 'numeric',
		hour: 'numeric'
	});

	// Buckets are calendar labels in `timezone`; parse them as local wall time.
	const axisLabel = (t: string) => formatTimeBucket(t, dayFormat, hourFormat);
	const tooltipLabel = (t: string) => formatTimeBucket(t, longFormat, longHourFormat);

	function escapeHtml(s: string) {
		return s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
	}

	interface Series {
		key: string;
		name: string;
		color: string;
		data: number[];
	}

	function buildSeries(d: UsageResponse | null, m: Metric, g: GroupBy) {
		if (!d) return { times: [] as string[], series: [] as Series[] };
		const pick = (p: { cost: number; total_tokens: number }) => (m === 'cost' ? p.cost : p.total_tokens);
		let series: Series[];
		const present = g === 'day' ? d.rows.map((r) => r.key) : d.timeseries.map((p) => p.time);
		// Fill empty buckets so bars keep a true time scale. Only possible when
		// the buckets are in our own timezone (always, from this UI).
		const filled =
			d.range.timezone === timezone
				? timeBuckets(new Date(d.range.from), new Date(d.range.to), g === 'day' ? 'day' : (d.range.interval as 'day' | 'hour'))
				: [];
		const times = [...new Set([...filled, ...present])].sort();

		if (g === 'day') {
			const byTime = new Map(d.rows.map((r) => [r.key, r]));
			series = [
				{
					key: 'total',
					name: m === 'cost' ? 'Cost' : 'Tokens',
					color: seriesColors[0],
					data: times.map((k) => {
						const r = byTime.get(k);
						return r ? pick(r) : 0;
					})
				}
			];
		} else {
			const idx = new Map(times.map((k, i) => [k, i]));
			const labels = new Map(d.rows.map((r) => [r.key, r.label]));
			const values = new Map(d.series_keys.map((k) => [k, new Array(times.length).fill(0)]));
			for (const p of d.timeseries) values.get(p.key)![idx.get(p.time)!] += pick(p);
			series = d.series_keys.map((k, i) => ({
				key: k,
				name: k === 'other' ? 'Other' : (labels.get(k) ?? k),
				color: k === 'other' ? otherColor : seriesColors[i % seriesColors.length],
				data: values.get(k)!
			}));
		}
		return { times, series };
	}

	function buildTimeOption(
		times: string[],
		all: Series[],
		only: Set<string>,
		m: Metric,
		t: ChartTheme
	) {
		if (!times.length) return null;
		const series = only.size ? all.filter((s) => only.has(s.key)) : all;
		const fmtValue = (v: number) => (m === 'cost' ? formatCost(v) : formatInt(v));
		const small = { color: t.muted, fontSize: 10 };

		return {
			animationDuration: 300,
			textStyle: { fontFamily: getComputedStyle(document.body).fontFamily },
			grid: { left: 0, right: 4, top: 8, bottom: 0, containLabel: true },
			xAxis: {
				type: 'category',
				data: times,
				axisLine: { lineStyle: { color: t.line } },
				axisTick: { show: false },
				axisLabel: { ...small, formatter: axisLabel, hideOverlap: true }
			},
			yAxis: {
				type: 'value',
				splitNumber: 3,
				axisLabel: { ...small, formatter: m === 'cost' ? formatAxisCost : formatTokens },
				splitLine: { lineStyle: { color: t.line, type: 'dashed' } }
			},
			tooltip: {
				trigger: 'axis',
				backgroundColor: t.tooltipBg,
				borderColor: t.tooltipBorder,
				borderWidth: 1,
				padding: [6, 10],
				textStyle: { color: t.tooltipText, fontSize: 11 },
				extraCssText: 'border-radius:4px;box-shadow:0 1px 2px rgb(0 0 0 / 0.05);',
				axisPointer: {
					type: 'shadow',
					shadowStyle: { color: t.dark ? 'rgb(255 255 255 / 0.04)' : 'rgb(0 0 0 / 0.03)' }
				},
				formatter: (items: { axisValue: string; seriesName: string; value: number; color: string }[]) => {
					if (!items.length) return '';
					const shown = items.filter((i) => i.value > 0).sort((a, b) => b.value - a.value);
					const total = items.reduce((s, i) => s + i.value, 0);
					const row = (color: string | null, name: string, value: number) =>
						`<div style="display:flex;gap:12px;justify-content:space-between;align-items:center">` +
						`<span style="display:flex;gap:6px;align-items:center">` +
						(color ? `<span style="width:6px;height:6px;border-radius:9999px;background:${color}"></span>` : '') +
						`${escapeHtml(name)}</span><span style="font-variant-numeric:tabular-nums">${fmtValue(value)}</span></div>`;
					return (
						`<div style="color:${t.muted};font-size:10px;margin-bottom:4px">${tooltipLabel(items[0].axisValue)}</div>` +
						shown.map((i) => row(i.color, i.seriesName, i.value)).join('') +
						(shown.length > 1
							? `<div style="border-top:1px solid ${t.tooltipBorder};margin-top:4px;padding-top:4px">${row(null, 'Total', total)}</div>`
							: '')
					);
				}
			},
			dataZoom: [{ type: 'inside', zoomOnMouseWheel: 'ctrl', moveOnMouseWheel: false }],
			series: series.map((s) => ({
				name: s.name,
				type: 'bar',
				stack: 'total',
				data: s.data,
				color: s.color,
				barCategoryGap: '30%',
				barMaxWidth: 32,
				emphasis: { focus: 'series' }
			}))
		};
	}

	const chartData = $derived(buildSeries(usage, metric, view as GroupBy));
	// Ignore selected names that are absent from the current data (e.g. after a
	// range change), so a stale selection never empties the chart.
	const active = $derived(
		new Set(chartData.series.map((s) => s.key).filter((k) => selected.has(k)))
	);
	// Rows are only linked to series when there is more than one to pick from.
	const seriesByKey = $derived(
		chartData.series.length > 1 ? new Map(chartData.series.map((s) => [s.key, s])) : new Map<string, Series>()
	);
	const rowSeries = (rowKey: string) =>
		seriesByKey.get(seriesKeyFor(rowKey, usage?.series_keys ?? []) ?? '') ?? null;
	const timeOption = $derived(
		buildTimeOption(chartData.times, chartData.series, active, metric, theme.current)
	);

	// Click focuses one series (again to show all); Shift/Cmd/Ctrl+click adds or
	// removes it from a multi-selection. An empty selection shows everything.
	function selectSeries(key: string, e: MouseEvent) {
		if (e.shiftKey || e.metaKey || e.ctrlKey) {
			const next = new Set(selected);
			if (!next.delete(key)) next.add(key);
			selected = next;
		} else {
			selected = active.size === 1 && active.has(key) ? new Set() : new Set([key]);
		}
	}
	const isShown = (key: string) => active.size === 0 || active.has(key);
	const selectHint = 'Click to focus · Shift+click to select multiple';
	// Keep Shift+click from selecting text.
	const noShiftSelect = (e: MouseEvent) => e.shiftKey && e.preventDefault();
	const totals = $derived(view === 'chat' ? chats?.totals : usage?.totals);
	const totalCost = $derived(totals?.cost ?? 0);

	// Rows in the selected series; the headline shows their sum.
	const selection = $derived.by(() => {
		if (!active.size) return null;
		const picked = rows.filter((r) => {
			const s = rowSeries(r.key);
			return s !== null && active.has(s.key);
		});
		return picked.length ? sumRows(picked) : null;
	});
	const selectionLabel = $derived(
		listNames(chartData.series.filter((s) => active.has(s.key)).map((s) => s.name))
	);
	// Whose usage the headline covers.
	const scopeLabel = $derived.by(() => {
		if (!requestUser) return 'All users';
		if (requestUser === me?.id) return 'You';
		return users.find((u) => u.id === requestUser)?.label ?? requestUser;
	});
	const shown = $derived(selection ?? totals);
</script>

{#snippet sortHeader(key: SortKey, label: string, right = true)}
	<th scope="col" class="px-2.5 py-2 cursor-pointer select-none" onclick={() => toggleSort(key)}>
		<div class="flex gap-1.5 items-center {right ? 'justify-end' : ''}">
			{label}
			<svg
				class="size-2 {sortKey === key ? '' : 'invisible'}"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="3"
				aria-hidden="true"
			>
				<path
					stroke-linecap="round"
					stroke-linejoin="round"
					d={sortKey === key && sortDir === 'asc' ? 'm4.5 15.75 7.5-7.5 7.5 7.5' : 'm19.5 8.25-7.5 7.5-7.5-7.5'}
				/>
			</svg>
		</div>
	</th>
{/snippet}

{#snippet stat(value: string, label: string, title = '')}
	<span {title} class={title ? 'cursor-help' : ''}
		><span class="font-normal text-gray-900 dark:text-gray-300 tabular-nums">{value}</span>
		{label}</span
	>
{/snippet}

<main class="mx-auto w-full max-w-6xl px-4 py-4 md:px-6">
	<div class="flex items-center justify-between gap-2">
		<div class="flex items-center gap-1 shrink-0">
			{#if backHref}
				<a
					href={backHref}
					class="-ml-1.5 p-1 rounded-lg text-gray-500 hover:text-gray-900 hover:bg-gray-100 dark:hover:text-white dark:hover:bg-gray-850 transition"
					aria-label="Back to Open WebUI"
					title="Back to Open WebUI"
				>
					<svg class="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
						<path stroke-linecap="round" stroke-linejoin="round" d="M15.75 19.5 8.25 12l7.5-7.5" />
					</svg>
				</a>
			{/if}
			<h1 class="text-xl font-medium text-gray-900 dark:text-white">Cost</h1>
		</div>
		<div class="flex items-center gap-1 flex-wrap justify-end min-w-0">
			{#if loading}
				<svg class="size-3.5 animate-spin text-gray-400 mr-1" viewBox="0 0 24 24" fill="none" aria-label="Loading">
					<circle cx="12" cy="12" r="9" stroke="currentColor" stroke-width="3" class="opacity-25" />
					<path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" stroke-width="3" stroke-linecap="round" />
				</svg>
			{/if}
			{#if filtersUser}
				<select
					value={userFilter}
					onchange={(e) => setUser(e.currentTarget.value)}
					class="w-fit max-w-[12rem] truncate pr-1 rounded-sm px-2 text-xs bg-transparent outline-none text-right"
					aria-label="User"
				>
					<option value={allUsers}>All users</option>
					{#each userOptions as u (u.id)}
						<option value={u.id}>{u.label}</option>
					{/each}
				</select>
			{/if}
			<TimePicker value={timeRange} onchange={(r) => (timeRange = r)} onrefresh={() => refreshTick++} />
			<select bind:value={metric} class="w-fit pr-1 rounded-sm px-2 text-xs bg-transparent outline-none text-right">
				<option value="cost">Cost</option>
				<option value="tokens">Tokens</option>
			</select>
		</div>
	</div>

	<!-- Open WebUI's workspace tab style. -->
	<nav class="flex gap-1 -mx-1.5 mt-1 mb-3 scrollbar-hidden overflow-x-auto text-sm font-medium" aria-label="Views">
		{#each groupOptions as o (o.id)}
			<a
				href={tabHref(o.id)}
				class="min-w-fit p-1.5 transition {view === o.id
					? 'text-gray-900 dark:text-white'
					: 'text-gray-300 dark:text-gray-600 hover:text-gray-700 dark:hover:text-white'}"
				aria-current={view === o.id ? 'page' : undefined}
				onclick={(e) => openTab(o.id, e)}>{o.title}</a
			>
		{/each}
	</nav>

	{#if error}
		<div class="mb-3 rounded-lg border border-red-500/20 bg-red-500/5 px-3 py-2 text-xs text-red-600 dark:text-red-400">
			{error}
		</div>
	{/if}

	{#if totals && shown}
		<div class="px-0.5 pb-4">
			<div class="flex flex-wrap items-center gap-x-1.5 text-xs text-gray-500 dark:text-gray-400">
				<span class="text-gray-700 dark:text-gray-300">{scopeLabel}</span>
				{#if selection}
					<span aria-hidden="true">›</span>
					<span class="truncate max-w-[24rem] text-gray-700 dark:text-gray-300">{selectionLabel}</span>
					<button
						type="button"
						class="ml-1 text-gray-400 hover:text-gray-900 dark:hover:text-white"
						onclick={() => (selected = new Set())}>Show all</button
					>
				{/if}
			</div>
			<div class="flex flex-wrap items-baseline gap-x-2">
				<span class="text-3xl font-medium text-gray-900 dark:text-white tabular-nums tracking-tight">
					{formatCost(shown.cost)}
				</span>
				{#if selection}
					<span class="text-sm text-gray-500 dark:text-gray-400 tabular-nums">
						{totalCost > 0 ? ((selection.cost / totalCost) * 100).toFixed(1) : '0.0'}% of {formatCost(totalCost)}
					</span>
				{/if}
			</div>
			<div class="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
				{@render stat(formatInt(shown.requests), 'requests')}
				{@render stat(
					formatTokens(shown.total_tokens),
					'tokens',
					`${formatInt(shown.input_tokens)} input · ${formatInt(shown.output_tokens)} output`
				)}
				{#if shown.users !== null && !requestUser && !(selection && view === 'user')}
					{@render stat(formatInt(shown.users), 'users')}
				{/if}
				{#if shown.chats !== null}{@render stat(formatInt(shown.chats), 'chats')}{/if}
				{@render stat(formatCost(shown.requests ? shown.cost / shown.requests : 0), 'per request')}
			</div>
		</div>
	{/if}

	{#if view === 'chat'}
		{#if chats}
			<ChatDistribution data={chats} {metric} />
			<div class="text-gray-500 text-xs mt-3 text-right">
				ⓘ Per-chat totals within the selected range. Individual chats are never listed.
			</div>
		{/if}
	{:else if usage}
			<div class="mb-5">
				<div class="text-xs font-normal text-gray-600 dark:text-gray-400 mb-2 px-0.5">
					{hourly ? 'Hourly' : 'Daily'} {metric === 'cost' ? 'cost' : 'tokens'}
				</div>
				<Chart option={timeOption} height="240px" />
			</div>

		<div>
			<div class="text-xs font-normal text-gray-700 dark:text-gray-300 mb-1 px-0.5">
				{view === 'day' ? 'Daily breakdown' : `${group.noun} usage`}
			</div>
			<div class="scrollbar-hidden relative whitespace-nowrap overflow-x-auto max-w-full">
				<table class="w-full text-sm text-left text-gray-500 dark:text-gray-400 table-auto">
					<thead class="text-xs text-gray-800 uppercase bg-transparent dark:text-gray-200">
						<tr class="border-b-[1.5px] border-gray-50 dark:border-gray-850/30">
							<th scope="col" class="px-2.5 py-2 w-8">#</th>
							{@render sortHeader('label', group.noun, false)}
							{@render sortHeader('cost', 'Cost')}
							<th scope="col" class="px-2.5 py-2 text-right w-16">%</th>
							{@render sortHeader('requests', 'Requests')}
							{@render sortHeader('total_tokens', 'Tokens')}
							{#if showUsers}{@render sortHeader('users', 'Users')}{/if}
							{@render sortHeader('chats', 'Chats')}
						</tr>
					</thead>
					<tbody>
						{#each rows as row, idx (row.key)}
							{@const s = rowSeries(row.key)}
							<tr
								class="text-xs hover:bg-gray-50 dark:hover:bg-gray-850 transition-[background-color,opacity] {s
									? 'cursor-pointer select-none'
									: ''} {s && !isShown(s.key) ? 'opacity-40' : ''}"
								title={s ? selectHint : undefined}
								onmousedown={s ? noShiftSelect : undefined}
								onclick={s ? (e) => selectSeries(s.key, e) : undefined}
							>
								<td class="px-3 py-1 text-gray-400">{idx + 1}</td>
								<td class="px-3 py-1 font-normal text-gray-900 dark:text-white">
									<div class="flex items-center gap-2 max-w-[20rem]">
										{#if s}
											<!-- Keyboard access to the same action as a click on the row. -->
											<button
												type="button"
												class="size-1.5 shrink-0 rounded-full outline-offset-2"
												style="background:{s.color}"
												aria-label="Focus {s.name}"
												aria-pressed={active.has(s.key)}
											></button>
										{/if}
										{#if view === 'model'}
											{#if row.key === 'unknown' || missingImages.has(row.key)}
												<span class="size-4 shrink-0 rounded-full bg-gray-100 dark:bg-gray-850"></span>
											{:else}
												<img
													class="size-4 rounded-full object-cover shrink-0"
													src={modelImageURL(row.key)}
													alt=""
													loading="lazy"
													onerror={() => (missingImages = new Set(missingImages).add(row.key))}
												/>
											{/if}
										{/if}
										<span class="truncate" title={row.label === row.key ? row.key : `${row.label} (${row.key})`}
											>{row.label}</span
										>
									</div>
								</td>
								<td class="px-3 py-1 text-right tabular-nums text-gray-900 dark:text-gray-200"
									>{formatCost(row.cost)}</td
								>
								<td class="px-3 py-1 text-right tabular-nums text-gray-400"
									>{totalCost > 0 ? ((row.cost / totalCost) * 100).toFixed(1) : '0.0'}%</td
								>
								<td class="px-3 py-1 text-right tabular-nums">{formatInt(row.requests)}</td>
								<td
									class="px-3 py-1 text-right tabular-nums cursor-help"
									title="{formatInt(row.input_tokens)} input · {formatInt(row.output_tokens)} output"
									>{formatTokens(row.total_tokens)}</td
								>
								{#if showUsers}<td class="px-3 py-1 text-right tabular-nums">{formatInt(row.users)}</td>{/if}
								<td class="px-3 py-1 text-right tabular-nums">{formatInt(row.chats)}</td>
							</tr>
						{:else}
							<tr><td colspan="8" class="px-3 py-2 text-center text-xs text-gray-400">No data</td></tr>
						{/each}
					</tbody>
				</table>
			</div>
		</div>

		{#if usage.totals.uncosted_requests > 0}
			<div class="text-gray-500 text-xs mt-3 text-right">
				ⓘ {formatInt(usage.totals.uncosted_requests)} of {formatInt(usage.totals.requests)} responses
				had no reported cost (e.g. local models) and count as $0; their tokens are included.
			</div>
		{/if}
	{/if}

	{#if !totals && !error}
		<div class="my-10 flex justify-center">
			<svg class="size-5 animate-spin text-gray-400" viewBox="0 0 24 24" fill="none" aria-label="Loading">
				<circle cx="12" cy="12" r="9" stroke="currentColor" stroke-width="3" class="opacity-25" />
				<path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" stroke-width="3" stroke-linecap="round" />
			</svg>
		</div>
	{/if}
</main>
