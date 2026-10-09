<script lang="ts">
	import { onMount } from 'svelte';
	import * as echarts from 'echarts/core';
	import { BarChart, LineChart } from 'echarts/charts';
	import { DataZoomComponent, GridComponent, TooltipComponent } from 'echarts/components';
	import { CanvasRenderer } from 'echarts/renderers';

	echarts.use([
		BarChart,
		LineChart,
		GridComponent,
		TooltipComponent,
		DataZoomComponent,
		CanvasRenderer
	]);

	let { option, height = '360px' }: { option: any; height?: string } = $props();

	let el: HTMLDivElement;
	let chart: ReturnType<typeof echarts.init> | undefined = $state();

	onMount(() => {
		chart = echarts.init(el, undefined, { renderer: 'canvas' });
		const observer = new ResizeObserver(() => chart?.resize());
		observer.observe(el);
		return () => {
			observer.disconnect();
			chart?.dispose();
		};
	});

	$effect(() => {
		if (chart && option) {
			chart.setOption(option, true);
		}
	});
</script>

<div class="w-full" style="height:{height}" bind:this={el}></div>
