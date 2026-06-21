<template>
  <!--
    MapEchart — 中国地图组件
    基于 BaseChart 封装，负责 GeoJSON 注册 + 业务 props → option 转换。
  -->
  <BaseChart :option="chartOption" :height="height" :emptyText="emptyText" />
</template>

<script setup>
/**
 * MapEchart — 中国地图业务组件
 *
 * 职责：注册中国地图 GeoJSON，将业务 props 转换为 ECharts map option，
 *       然后交由通用 BaseChart 渲染。
 *
 * 使用示例：
 *   <MapEchart :data="[{ name: '北京', value: 100 }, ...]" title="设备分布" />
 *
 * @props data      — 省份数据，格式 [{ name: '北京', value: 100 }, ...]
 * @props title     — 图表标题
 * @props height    — 容器高度
 * @props roam      — 是否允许缩放/拖拽
 * @props emptyText — 数据为空时的提示文案
 */
import { computed } from "vue";
import echarts from "@/utils/echarts";
import BaseChart from "./BaseChart.vue";
// GeoJSON 地图数据
import chinaGeoJson from "@/assets/china.json";

// ==================== Props ====================
const props = defineProps({
  /** 省份数据，格式 [{ name: '北京', value: 100, ... }, ...] */
  data: {
    type: Array,
    default: () => [],
  },
  /** 图表标题 */
  title: {
    type: String,
    default: "",
  },
  /** 容器高度（CSS 值） */
  height: {
    type: String,
    default: "360px",
  },
  /** 是否允许鼠标缩放及拖拽 */
  roam: {
    type: Boolean,
    default: false,
  },
  /** 数据为空时的提示文案 */
  emptyText: {
    type: String,
    default: "暂无地图数据",
  },
});

// ==================== 注册地图（模块级，仅执行一次） ====================
echarts.registerMap("china", chinaGeoJson);

// ==================== ECharts option ====================
const chartOption = computed(() => ({
  // ---------- 标题 ----------
  title: props.title
    ? {
        text: props.title, // 标题文本
        left: "center", // 水平居中
        textStyle: { fontSize: 16, fontWeight: 500 },
      }
    : undefined,

  // ---------- 提示框 ----------
  tooltip: {
    trigger: "item", // 鼠标悬浮到省份时触发
    formatter: (params) => {
      if (!params.data) return params.name;
      // 显示格式：省份名 + 数据值
      return `${params.name}<br/>${params.marker} 数量：${params.value ?? "—"}`;
    },
  },

  // ---------- 视觉映射（全百分比定位 + 尺寸）----------
  // 参考系：chartDom（BaseChart 的根 div <div ref="chartDom" class="base-chart">）
  visualMap: {
    orient: "horizontal",
    left: "3%", // 水平位置：距容器左边 3%

    bottom: "0", // 垂直终点：距容器底部 15%，渐变条高度 = 容器高度 * 70%
    width: "6%", // 整体宽度：容器宽度的 6%，窗口缩放自动等比
    min: 0,
    max: Math.max(...props.data.map((d) => d.value || 0), 1) || 100,
    text: ["高", "低"],
    inRange: {
      color: ["#e0f3ff", "#b3d8ff", "#66a3ff", "#337df5", "#1a56db"],
    },
    outOfRange: {
      color: ["#f0f0f0"],
    },
    calculable: true,
  },

  // ---------- 地理坐标系（负责渲染 + 居中定位）----------
  geo: {
    map: "china",
    roam: props.roam,
    // 显式居中：水平 50%，垂直 55%（为顶部标题留空间）
    layoutCenter: ["50%", "70%"],
    layoutSize: "100%",
    // 悬浮高亮
    emphasis: {
      label: { show: true, fontSize: 13, fontWeight: "bold" },
      itemStyle: { areaColor: "#f5a623" },
    },
    // 区域样式
    itemStyle: {
      borderColor: "#ffffff",
      borderWidth: 1.5,
    },
  },

  // ---------- 数据系列（只挂数据，渲染由 geo 负责）----------
  series: [
    {
      type: "map",
      geoIndex: 0,
      data: props.data,
    },
  ],
}));
</script>
