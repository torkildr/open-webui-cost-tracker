<script lang="ts">
	import { onMount } from 'svelte';
	import * as echarts from 'echarts/core';
	import { BarChart, LineChart } from 'echarts/charts';
	import {
		DataZoomComponent,
		GridComponent,
		LegendComponent,
		TooltipComponent
	} from 'echarts/components';
	import { CanvasRenderer } from 'echarts/renderers';

	echarts.use([
		BarChart,
		LineChart,
		GridComponent,
		TooltipComponent,
		LegendComponent,
		DataZoomComponent,
		CanvasRenderer
	]);

	let { option, height = '360px' }: { option: any; height?: string } = $props();

	let el: HTMLDivElement;
	let chart: ReturnType<typeof echarts.init> | undefined;

	onMount(() => {
		chart = echarts.init(el, undefined, { renderer: 'canvas' });
		const onResize = () => chart?.resize();
		window.addEventListener('resize', onResize);
		return () => {
			window.removeEventListener('resize', onResize);
			chart?.dispose();
		};
	});

	$effect(() => {
		if (chart && option) {
			chart.setOption(option, true);
		}
	});
</script>

<div class="chart" style="height:{height}" bind:this={el}></div>

<style>
	.chart {
		width: 100%;
	}
</style>
