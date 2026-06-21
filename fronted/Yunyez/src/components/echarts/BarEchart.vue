<template>
  <!--
    BarEchart — 柱状图组件
    基于 BaseChart 封装，专注于柱状图场景的 props → option 转换。
    如需折线图/饼图，可参照此模式新建 LineEchart / PieEchart。
  -->
  <BaseChart :option="chartOption" :height="height" :emptyText="emptyText" />
</template>

<script setup>
/**
 * BarEchart — 柱状图业务组件
 *
 * 职责：将业务语义的 props（labels、values、title）转换为 ECharts option，
 *       然后交由通用 BaseChart 渲染。
 *
 * 使用示例：
 *   <BarEchart :labels="['A','B','C']" :data="[10,20,30]" title="周活跃" />
 */
import { computed } from "vue";
import BaseChart from "./BaseChart.vue";

// ==================== Props ====================
const props = defineProps({
  /** X 轴类目数据，如 ['周一','周二','周三'] */
  labels: {
    type: Array,
    default: () => [],
  },
  /** 系列数据，目前只做单系列柱状图 */
  data: {
    type: Array,
    default: () => [],
  },
  /** 图表标题 */
  title: {
    type: String,
    default: "",
  },
  /** 容器高度 */
  height: {
    type: String,
    default: "300px",
  },
  /** 数据为空提示 */
  emptyText: {
    type: String,
    default: "暂无数据",
  },
  /** 柱状图颜色 */
  barColor: {
    type: String,
    default: "#337DF5",
  },
});

// ==================== option 构建 ====================
const chartOption = computed(() => ({
  title: props.title
    ? {
        text: props.title,
        left: "center",
        textStyle: { fontSize: 15, fontWeight: 500 },
      }
    : undefined,
  tooltip: { trigger: "axis" },
  grid: {
    left: "3%", // 与左侧边距
    right: "4%", // 与右侧边距
    bottom: "1%", // 与底部边距
    top: props.title ? "15%" : "5%", // 有标题时增加顶部留白
    containLabel: true, // 防止坐标轴标签溢出
  },
  xAxis: {
    type: "category",
    data: props.labels,
    axisTick: { alignWithLabel: true },
  },
  yAxis: { type: "value" },
  series: [
    {
      type: "bar",
      data: props.data,
      itemStyle: {
        color: props.barColor,
        borderRadius: [4, 4, 0, 0],
      },
    },
  ],
}));
</script>
