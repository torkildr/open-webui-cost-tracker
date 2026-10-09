<script lang="ts">
	// Grafana-style time picker: shift/zoom/refresh buttons, and a panel with
	// absolute From/To (expressions or calendar), recent ranges, and searchable
	// quick ranges.
	import Calendar from './Calendar.svelte';
	import {
		describeRange,
		quickRanges,
		reachesNow,
		resolve,
		resolveRange,
		shiftRange,
		zoomOut,
		type TimeRange
	} from './timerange';

	interface Props {
		value: TimeRange;
		onchange: (r: TimeRange) => void;
		onrefresh: () => void;
	}
	let { value, onchange, onrefresh }: Props = $props();

	const recentKey = 'costTracker.recentRanges';
	const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;

	let open = $state(false);
	let draft = $state<TimeRange>({ from: '', to: '' });
	let showCalendar = $state(false);
	let search = $state('');
	let recent = $state<TimeRange[]>(loadRecent());
	let root: HTMLDivElement;

	const label = $derived(describeRange(value));
	const check = $derived(resolveRange(draft));
	const errors = $derived<{ from?: string; to?: string }>(check.ok ? {} : check);
	const ends = ['from', 'to'] as const;
	const atNow = $derived(reachesNow(value));
	const filtered = $derived.by(() => {
		const q = search.trim().toLowerCase();
		return q ? quickRanges.filter((r) => `${r.label} ${r.from} ${r.to}`.toLowerCase().includes(q)) : quickRanges;
	});

	function loadRecent(): TimeRange[] {
		try {
			const v = JSON.parse(localStorage.getItem(recentKey) ?? '[]');
			return Array.isArray(v) ? v.filter((r) => typeof r?.from === 'string' && typeof r?.to === 'string').slice(0, 4) : [];
		} catch {
			return [];
		}
	}

	function remember(r: TimeRange) {
		recent = [r, ...recent.filter((x) => x.from !== r.from || x.to !== r.to)].slice(0, 4);
		try {
			localStorage.setItem(recentKey, JSON.stringify(recent));
		} catch {
			/* storage unavailable */
		}
	}

	function toggle() {
		open = !open;
		if (open) {
			draft = { ...value };
			showCalendar = false;
			search = '';
		}
	}

	function choose(r: TimeRange) {
		open = false;
		onchange({ from: r.from.trim(), to: r.to.trim() });
	}

	function apply(e?: SubmitEvent) {
		e?.preventDefault();
		if (!check.ok) return;
		const r = { from: draft.from.trim(), to: draft.to.trim() };
		if (!quickRanges.some((q) => q.from === r.from && q.to === r.to)) remember(r);
		choose(r);
	}

	const move = (r: TimeRange | null) => r && onchange(r);

	const pad = (n: number) => String(n).padStart(2, '0');
	const day = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

	function onWindowPointer(e: PointerEvent) {
		if (open && !root.contains(e.target as Node)) open = false;
	}
	function onWindowKey(e: KeyboardEvent) {
		if (open && e.key === 'Escape') open = false;
	}

	const iconButton =
		'p-1.5 rounded-lg text-gray-500 hover:text-gray-900 hover:bg-gray-50 dark:text-gray-400 dark:hover:text-white dark:hover:bg-gray-850 transition disabled:opacity-30 disabled:pointer-events-none';
	const input =
		'w-full rounded-lg px-2.5 py-1.5 bg-gray-50 dark:bg-gray-900 outline-hidden border font-mono text-[0.6875rem]';
</script>

<svelte:window onpointerdown={onWindowPointer} onkeydown={onWindowKey} />

{#snippet icon(d: string)}
	<svg class="size-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" aria-hidden="true"
		><path stroke-linecap="round" stroke-linejoin="round" {d} /></svg
	>
{/snippet}

<div class="relative flex items-center gap-0.5 text-xs" bind:this={root}>
	<button type="button" class={iconButton} title="Move back" aria-label="Move range back" onclick={() => move(shiftRange(value, -1))}>
		{@render icon('M15.75 19.5 8.25 12l7.5-7.5')}
	</button>
	<button
		type="button"
		class="flex items-center gap-1.5 rounded-lg px-2 py-1 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-850 transition {open
			? 'bg-gray-50 dark:bg-gray-850'
			: ''}"
		aria-haspopup="dialog"
		aria-expanded={open}
		title="{value.from} to {value.to}"
		onclick={toggle}
	>
		{@render icon('M12 6v6h4.5m4.5 0a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z')}
		<span class="whitespace-nowrap">{label}</span>
		<svg class="size-2.5 transition-transform {open ? 'rotate-180' : ''}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" aria-hidden="true"
			><path stroke-linecap="round" stroke-linejoin="round" d="m19.5 8.25-7.5 7.5-7.5-7.5" /></svg
		>
	</button>
	<button type="button" class={iconButton} title="Move forward" aria-label="Move range forward" disabled={atNow} onclick={() => move(shiftRange(value, 1))}>
		{@render icon('m8.25 4.5 7.5 7.5-7.5 7.5')}
	</button>
	<button type="button" class={iconButton} title="Zoom out" aria-label="Zoom out" onclick={() => move(zoomOut(value))}>
		{@render icon('m21 21-5.197-5.197m0 0A7.5 7.5 0 1 0 5.196 5.196a7.5 7.5 0 0 0 10.607 10.607ZM13.5 10.5h-6')}
	</button>
	<button type="button" class={iconButton} title="Refresh" aria-label="Refresh" onclick={onrefresh}>
		{@render icon(
			'M16.023 9.348h4.992v-.001M2.985 19.644v-4.992m0 0h4.992m-4.993 0 3.181 3.183a8.25 8.25 0 0 0 13.803-3.7M4.031 9.865a8.25 8.25 0 0 1 13.803-3.7l3.181 3.182m0-4.991v4.99'
		)}
	</button>

	{#if open}
		<div
			class="absolute right-0 top-full mt-1 z-30 w-[min(34rem,calc(100vw-2rem))] rounded-xl border border-gray-100 dark:border-gray-800 bg-white dark:bg-gray-850 shadow-lg text-gray-700 dark:text-gray-200"
			role="dialog"
			aria-label="Time range"
		>
			<div class="grid sm:grid-cols-[1fr_13rem]">
				<form class="p-3 flex flex-col gap-2 border-b sm:border-b-0 sm:border-r border-gray-100 dark:border-gray-800" onsubmit={apply}>
					<div class="font-medium text-gray-900 dark:text-white">Absolute time range</div>
					{#each ends as end (end)}
						<label class="flex flex-col gap-1">
							<span class="text-gray-500">{end === 'from' ? 'From' : 'To'}</span>
							<div class="flex gap-1">
								<input
									class="{input} {errors[end] ? 'border-red-500/60' : 'border-transparent focus:border-gray-200 dark:focus:border-gray-700'}"
									bind:value={draft[end]}
									spellcheck="false"
									autocomplete="off"
									placeholder={end === 'from' ? 'now-30d' : 'now'}
								/>
								<button
									type="button"
									class="{iconButton} {showCalendar ? 'bg-gray-50 dark:bg-gray-900' : ''}"
									title="Calendar"
									aria-label="Toggle calendar"
									aria-pressed={showCalendar}
									onclick={() => (showCalendar = !showCalendar)}
								>
									{@render icon(
										'M6.75 3v2.25M17.25 3v2.25M3 18.75V7.5a2.25 2.25 0 0 1 2.25-2.25h13.5A2.25 2.25 0 0 1 21 7.5v11.25m-18 0A2.25 2.25 0 0 0 5.25 21h13.5A2.25 2.25 0 0 0 21 18.75m-18 0v-7.5A2.25 2.25 0 0 1 5.25 9h13.5A2.25 2.25 0 0 1 21 11.25v7.5'
									)}
								</button>
							</div>
							{#if errors[end]}<span class="text-red-600 dark:text-red-400">{errors[end]}</span>{/if}
						</label>
					{/each}
					{#if showCalendar}
						<Calendar
							from={resolve(draft.from, 'from')}
							to={resolve(draft.to, 'to')}
							onpick={(a, b) => (draft = { from: day(a), to: day(b) })}
						/>
					{/if}
					<div class="flex items-center justify-between gap-2 mt-1">
						<span class="text-[0.625rem] text-gray-400 leading-tight">e.g. now-7d, now/M, 2026-01-31 12:00</span>
						<button
							type="submit"
							class="shrink-0 px-3 py-1.5 rounded-full font-medium bg-black text-white hover:bg-gray-900 dark:bg-white dark:text-black dark:hover:bg-gray-100 transition disabled:opacity-40"
							disabled={!check.ok}>Apply time range</button
						>
					</div>
					{#if recent.length}
						<div class="mt-2 font-medium text-gray-900 dark:text-white">Recently used</div>
						<ul class="flex flex-col">
							{#each recent as r (r.from + '|' + r.to)}
								<li>
									<button
										type="button"
										class="w-full text-left px-2 py-1 -mx-2 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-900"
										title="{r.from} to {r.to}"
										onclick={() => choose(r)}>{describeRange(r)}</button
									>
								</li>
							{/each}
						</ul>
					{/if}
				</form>

				<div class="p-3 flex flex-col gap-2 min-h-0">
					<input class="{input} border-transparent font-sans text-xs" placeholder="Search quick ranges" bind:value={search} />
					<ul class="flex flex-col max-h-72 overflow-y-auto scrollbar-hidden">
						{#each filtered as r (r.label)}
							{@const active = r.from === value.from && r.to === value.to}
							<li>
								<button
									type="button"
									class="w-full text-left px-2 py-1 rounded-lg {active
										? 'bg-gray-100 dark:bg-gray-900 font-medium text-gray-900 dark:text-white'
										: 'hover:bg-gray-50 dark:hover:bg-gray-900'}"
									title="{r.from} to {r.to}"
									onclick={() => choose(r)}>{r.label}</button
								>
							</li>
						{:else}
							<li class="px-2 py-1 text-gray-400">No matches</li>
						{/each}
					</ul>
				</div>
			</div>
			<div class="px-3 py-2 border-t border-gray-100 dark:border-gray-800 text-[0.625rem] text-gray-400">
				Browser time · {timezone}
			</div>
		</div>
	{/if}
</div>
