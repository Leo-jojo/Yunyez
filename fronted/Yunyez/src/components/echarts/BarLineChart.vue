<template>
  <BaseChart :option="chartOption" :height="height" :emptyText="emptyText" />
</template>

<script setup>
/**
 * BarLineChart — 柱状+折线混合图
 * 简约高级风格：淡色系、无线条装饰、数据本身即是视觉焦点。
 *
 * 使用示例：
 *   <BarLineChart
 *     :labels="['周一','周二','周三','周四','周五','周六','周日']"
 *     :barSeries="[{ name: '激活数', data: [45,52,38,60,55,72,68] }]"
 *     :lineSeries="[{ name: '活跃率(%)', data: [85,88,82,91,87,93,90] }]"
 *     title="设备周活跃统计"
 *   />
 */
import { computed } from "vue";
import BaseChart from "./BaseChart.vue";

// ==================== Props ====================
const props = defineProps({
  labels: { type: Array, default: () => [] },
  barSeries: { type: Array, default: () => [] },
  lineSeries: { type: Array, default: () => [] },
  title: { type: String, default: "" },
  height: { type: String, default: "360px" },
  emptyText: { type: String, default: "暂无数据" },
});

// ==================== 设计令牌 ====================
const palette = {
  bar: ["#6CB4EE", "#5EC4B0"], // 晴空蓝 / 薄荷绿
  line: ["#F0826E", "#9B8EC4"], // 珊瑚橙 / 暮光紫
  grid: "#F2F4F8", // 极淡网格
  axis: "#DDE2E8", // 轴线
  label: "#8C99A8", // 坐标标签
  title: "#2C3E50", // 标题
  tipBg: "#FFFFFF",
  tipBorder: "#EEF1F5",
  tipText: "#3D4F5F",
  tipMuted: "#8C99A8",
};

// ==================== ECharts option ====================
const chartOption = computed(() => {
  const hasBar = props.barSeries.length > 0;
  const hasLine = props.lineSeries.length > 0;

  // ---------- 柱状系列 ----------
  const bars = props.barSeries.map((s, i) => ({
    name: s.name,
    type: "bar",
    data: s.data,
    barMaxWidth: 28,
    barGap: "40%",
    itemStyle: {
      color: palette.bar[i % palette.bar.length],
      borderRadius: [3, 3, 0, 0],
    },
    emphasis: {
      itemStyle: { color: palette.bar[i % palette.bar.length], opacity: 0.75 },
    },
  }));

  // ---------- 折线系列 ----------
  const lines = props.lineSeries.map((s, i) => ({
    name: s.name,
    type: "line",
    yAxisIndex: 1,
    data: s.data,
    smooth: 0.35,
    symbol: "circle",
    symbolSize: 5,
    lineStyle: {
      color: palette.line[i % palette.line.length],
      width: 2,
    },
    itemStyle: {
      color: palette.line[i % palette.line.length],
      borderColor: "#fff",
      borderWidth: 1.5,
    },
    emphasis: {
      scale: 2,
      itemStyle: { borderWidth: 2.5 },
    },
  }));

  // ---------- 图例 ----------
  const legendData = [
    ...props.barSeries.map((s) => s.name),
    ...props.lineSeries.map((s) => s.name),
  ];

  return {
    // ---------- 标题 ----------
    title: props.title
      ? {
          text: props.title,
          left: "center",
          top: 6,
          textStyle: {
            fontSize: 15,
            fontWeight: 500,
            color: palette.title,
            fontFamily:
              '"PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif',
          },
        }
      : undefined,

    // ---------- 提示框 ----------
    tooltip: {
      trigger: "axis",
      backgroundColor: palette.tipBg,
      borderColor: palette.tipBorder,
      borderWidth: 1,
      borderRadius: 8,
      padding: [12, 16],
      textStyle: {
        color: palette.tipText,
        fontSize: 13,
        fontFamily:
          '"PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif',
      },
      extraCssText: "box-shadow:0 4px 16px rgba(0,0,0,0.06);",
      axisPointer: {
        type: "shadow",
        shadowStyle: { color: "rgba(0,0,0,0.03)" },
      },
      formatter: (params) => {
        if (!Array.isArray(params)) return "";
        const title = `<div style="margin-bottom:6px;font-size:12px;color:${palette.tipMuted}">${params[0].axisValue}</div>`;
        const rows = params
          .map(
            (p) => `
            <div style="display:flex;align-items:center;justify-content:space-between;gap:20px;margin-bottom:3px">
              <span style="display:flex;align-items:center;gap:6px">
                <span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${p.color}"></span>
                <span style="font-size:13px">${p.seriesName}</span>
              </span>
              <span style="font-weight:600;font-variant-numeric:tabular-nums">${p.value}</span>
            </div>`
          )
          .join("");
        return title + rows;
      },
    },

    // ---------- 图例 ----------
    legend:
      legendData.length > 1
        ? {
            data: legendData,
            bottom: 4,
            itemWidth: 12,
            itemHeight: 6,
            itemGap: 28,
            borderRadius: 2,
            textStyle: {
              fontSize: 12,
              color: palette.label,
              fontFamily:
                '"PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif',
            },
          }
        : undefined,

    // ---------- 网格 ----------
    grid: {
      left: 48,
      right: hasLine ? 56 : 48,
      top: props.title ? 56 : 32,
      bottom: legendData.length > 1 ? 40 : 24,
    },

    // ---------- X 轴 ----------
    xAxis: {
      type: "category",
      data: props.labels,
      axisTick: { show: false },
      axisLine: { lineStyle: { color: palette.axis } },
      axisLabel: {
        color: palette.label,
        fontSize: 11,
        fontFamily:
          '"PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif',
      },
    },

    // ---------- Y 轴 ----------
    yAxis: [
      {
        type: "value",
        name: hasBar ? props.barSeries[0]?.name : "",
        nameTextStyle: { fontSize: 10, color: palette.label },
        axisLabel: {
          color: palette.label,
          fontSize: 10,
          fontFamily:
            '"PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif',
        },
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { lineStyle: { color: palette.grid, width: 1 } },
      },
      ...(hasLine
        ? [
            {
              type: "value",
              name: props.lineSeries[0]?.name || "",
              nameTextStyle: { fontSize: 10, color: palette.label },
              axisLabel: {
                color: palette.label,
                fontSize: 10,
                fontFamily:
                  '"PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif',
              },
              axisLine: { show: false },
              axisTick: { show: false },
              splitLine: { show: false },
            },
          ]
        : []),
    ],

    series: [...bars, ...lines],
  };
});
</script>
