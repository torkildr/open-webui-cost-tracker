<script lang="ts">
	import { untrack } from 'svelte';

	// One-month range calendar: the first click picks a day, the second
	// completes the range (in either order).
	interface Props {
		from: Date | null;
		to: Date | null;
		onpick: (from: Date, to: Date) => void;
	}
	let { from, to, onpick }: Props = $props();

	const dayKey = (d: Date) => d.getFullYear() * 10000 + d.getMonth() * 100 + d.getDate();
	const today = dayKey(new Date());

	// Show the month of the range end initially.
	const initial = untrack(() => to ?? from ?? new Date());
	let month = $state(new Date(initial.getFullYear(), initial.getMonth(), 1));
	let pending = $state<Date | null>(null);
	let hover = $state<Date | null>(null);

	const monthFormat = new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' });
	const weekdayFormat = new Intl.DateTimeFormat(undefined, { weekday: 'narrow' });
	// Monday-first, matching now/w.
	const weekdays = Array.from({ length: 7 }, (_, i) => weekdayFormat.format(new Date(2026, 0, 5 + i)));

	const days = $derived.by(() => {
		const first = new Date(month);
		first.setDate(1 - ((first.getDay() + 6) % 7));
		return Array.from({ length: 42 }, (_, i) => new Date(first.getFullYear(), first.getMonth(), first.getDate() + i));
	});

	// While picking, preview the range up to the hovered day.
	const bounds = $derived.by(() => {
		const a = pending ?? from;
		const b = pending ? (hover ?? pending) : to;
		if (!a || !b) return null;
		const [x, y] = [dayKey(a), dayKey(b)].sort((p, q) => p - q);
		return { start: x, end: y };
	});

	function pick(d: Date) {
		if (!pending) {
			pending = d;
			return;
		}
		const [a, b] = pending <= d ? [pending, d] : [d, pending];
		pending = null;
		onpick(a, b);
	}

	const shiftMonth = (n: number) => (month = new Date(month.getFullYear(), month.getMonth() + n, 1));
</script>

<div class="select-none">
	<div class="flex items-center justify-between mb-1">
		<button type="button" class="p-1 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-800" aria-label="Previous month" onclick={() => shiftMonth(-1)}>
			<svg class="size-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"
				><path stroke-linecap="round" stroke-linejoin="round" d="M15.75 19.5 8.25 12l7.5-7.5" /></svg
			>
		</button>
		<div class="font-medium text-gray-900 dark:text-gray-100">{monthFormat.format(month)}</div>
		<button type="button" class="p-1 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-800" aria-label="Next month" onclick={() => shiftMonth(1)}>
			<svg class="size-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"
				><path stroke-linecap="round" stroke-linejoin="round" d="m8.25 4.5 7.5 7.5-7.5 7.5" /></svg
			>
		</button>
	</div>
	<div class="grid grid-cols-7 text-center text-[0.625rem] text-gray-400 mb-0.5">
		{#each weekdays as w, i (i)}<div>{w}</div>{/each}
	</div>
	<div class="grid grid-cols-7" role="presentation" onmouseleave={() => (hover = null)}>
		{#each days as d (d.getTime())}
			{@const k = dayKey(d)}
			{@const inRange = bounds && k >= bounds.start && k <= bounds.end}
			{@const edge = bounds && (k === bounds.start || k === bounds.end)}
			<button
				type="button"
				class="h-7 text-center tabular-nums transition-colors
					{d.getMonth() !== month.getMonth() ? 'text-gray-300 dark:text-gray-700' : ''}
					{edge
					? 'bg-black text-white dark:bg-white dark:text-black rounded-lg'
					: inRange
						? 'bg-gray-100 dark:bg-gray-800'
						: 'hover:bg-gray-50 dark:hover:bg-gray-800 rounded-lg'}
					{k === today && !edge ? 'font-semibold underline underline-offset-2' : ''}"
				onclick={() => pick(d)}
				onmouseenter={() => (hover = d)}>{d.getDate()}</button
			>
		{/each}
	</div>
	<div class="mt-1 text-[0.625rem] text-gray-400 h-3">{pending ? 'Pick the other end of the range' : ''}</div>
</div>
