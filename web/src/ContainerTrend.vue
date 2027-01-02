<script lang="ts">
import { init, use, type ECharts } from "echarts/core";
import { LineChart } from "echarts/charts";
import { GridComponent, TooltipComponent } from "echarts/components";
import { SVGRenderer } from "echarts/renderers";
use([LineChart, GridComponent, TooltipComponent, SVGRenderer]);
</script>
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
const props = defineProps<{
  metric: "cpu" | "memory";
  points: [number, number | null][];
}>();
const canvas = ref<HTMLElement>();
let chart: ECharts | undefined;
let resize: ResizeObserver | undefined;
function draw() {
  if (!canvas.value || !chart || !props.points.length) return;
  const style = getComputedStyle(canvas.value);
  const text = style.getPropertyValue("--muted").trim(),
    line = style.getPropertyValue("--line").trim();
  const color = style
    .getPropertyValue(props.metric === "cpu" ? "--blue" : "--good")
    .trim();
  const end = props.points[props.points.length - 1][0];
  chart.setOption({
    animation: false,
    grid: { left: 4, right: 10, top: 12, bottom: 8, containLabel: true },
    tooltip: {
      trigger: "axis",
      renderMode: "richText",
      confine: true,
      valueFormatter: (v: unknown) => {
        const value = Array.isArray(v) ? v[1] : v;
        return value == null ? "—" : String(value) + "%";
      },
    },
    xAxis: {
      type: "time",
      min: Math.min(end - 60000, props.points[0][0]),
      max: end,
      boundaryGap: false,
      splitNumber: 3,
      axisLine: { lineStyle: { color: line } },
      axisLabel: {
        color: text,
        fontSize: 11,
        formatter: "{HH}:{mm}:{ss}",
        hideOverlap: true,
      },
      axisTick: { show: false },
    },
    yAxis: {
      type: "value",
      min: 0,
      max: ({ max }: { max: number }) =>
        Math.ceil(Math.max(100, max) / 25) * 25,
      splitNumber: 4,
      axisLabel: { color: text, fontSize: 11, formatter: "{value}%" },
      splitLine: { lineStyle: { color: line, type: "dashed" } },
    },
    series: [
      {
        type: "line",
        name: props.metric === "cpu" ? "CPU" : "内存",
        data: props.points,
        symbol: "circle",
        symbolSize: props.points.length < 3 ? 6 : 3,
        clip: false,
        itemStyle: { color },
        lineStyle: { width: 2 },
        areaStyle: { opacity: 0.09 },
      },
    ],
  });
}
onMounted(() => {
  chart = init(canvas.value!, undefined, { renderer: "svg" });
  resize = new ResizeObserver(() => chart?.resize());
  resize.observe(canvas.value!);
  draw();
});
watch(() => props.points, draw);
onBeforeUnmount(() => {
  resize?.disconnect();
  chart?.dispose();
});
</script>
<template>
  <div
    ref="canvas"
    role="img"
    :aria-label="(metric === 'cpu' ? 'CPU' : '内存') + '使用率趋势'"
  ></div>
</template>
<style scoped>
div {
  height: 185px;
  width: 100%;
  min-width: 0;
}
</style>
