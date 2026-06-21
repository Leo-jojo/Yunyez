<template>
  <div ref="chartDom" class="base-chart" :style="{ height: height }">
    <!-- 数据为空时的占位提示 -->
    <div v-if="isEmpty" class="chart-empty">
      <slot name="empty">
        <span>{{ emptyText }}</span>
      </slot>
    </div>
  </div>
</template>

<script setup>
/**
 * BaseChart — 通用 ECharts 图表壳子
 *
 * 职责：封装 ECharts 实例的创建、option 更新、自适应 resize 与销毁。
 *       业务层（BarEchart / MapEchart / ...）只需传入 option 即可，无需关心底层细节。
 *
 * 使用示例：
 *   <BaseChart :option="myOption" height="360px" />
 *
 * @props option    — ECharts 配置项（必传，支持响应式）
 * @props height    — 容器高度（CSS 值），默认 300px
 * @props theme     — ECharts 主题名，默认无
 * @props emptyText — 数据为空时的提示文案，默认 "暂无数据"
 */
import { ref, onMounted, onUnmounted, watch, computed, nextTick } from "vue";
import echarts from "@/utils/echarts";

// ==================== Props ====================
const props = defineProps({
  /** ECharts 配置项，支持响应式变化 */
  option: {
    type: Object,
    required: true,
  },
  /** 图表容器高度（CSS 值） */
  height: {
    type: String,
    default: "300px",
  },
  /** ECharts 主题名称，需通过 echarts.registerTheme() 提前注册 */
  theme: {
    type: String,
    default: null,
  },
  /** 数据为空时的提示文案 */
  emptyText: {
    type: String,
    default: "暂无数据",
  },
});

// ==================== 响应式状态 ====================
const chartDom = ref(null);
let chartInstance = null;
let resizeTimer = null;

/** 判断当前 option 是否存在有效数据 */
const isEmpty = computed(() => {
  const opt = props.option;
  if (!opt) return true;
  const seriesList = Array.isArray(opt.series) ? opt.series : [opt.series];
  return seriesList.every((s) => {
    const d = s?.data;
    return !d || (Array.isArray(d) && d.length === 0);
  });
});

// ==================== 方法 ====================

/** 初始化图表实例 */
async function initChart() {
  if (!chartDom.value) return;

  // 防御：销毁可能残留的旧实例
  if (chartInstance) {
    chartInstance.dispose();
    chartInstance = null;
  }

  // 等待 Vue DOM 更新完成，确保 flex 布局已计算
  await nextTick();

  // 显式指定宽高为 'auto'，让 ECharts 跟随容器尺寸
  chartInstance = echarts.init(chartDom.value, props.theme, {
    width: "auto",
    height: "auto",
  });
  chartInstance.setOption(props.option);

  // 延迟一帧再次 resize，确保 flex/grid 布局完全稳定后再校准一次
  requestAnimationFrame(() => {
    chartInstance?.resize();
  });
}

/** 窗口 resize 防抖处理（100ms），避免拖拽时高频重绘 */
function handleResize() {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => {
    chartInstance?.resize();
  }, 100);
}

// ==================== 生命周期 ====================

onMounted(() => {
  initChart();
  window.addEventListener("resize", handleResize);
});

/**
 * 监听 option 变化，自动刷新图表。
 * 使用 notMerge 确保完整替换，避免残留上一份配置。
 */
watch(
  () => props.option,
  (newOption) => {
    if (!chartInstance || !newOption) return;
    chartInstance.setOption(newOption, { notMerge: true });
  },
  { deep: true }
);

/**
 * 卸载时彻底清理，避免内存泄漏：
 * 1. 移除 resize 监听器
 * 2. 销毁 ECharts 实例（释放内部 DOM / 事件 / 定时器）
 */
onUnmounted(() => {
  window.removeEventListener("resize", handleResize);
  clearTimeout(resizeTimer);
  resizeTimer = null;

  if (chartInstance) {
    chartInstance.dispose();
    chartInstance = null;
  }
});

// ==================== 暴露给父组件 ====================
defineExpose({
  /** 获取 ECharts 实例，用于高级定制（如 getDataURL / dispatchAction） */
  getInstance: () => chartInstance,
  /** 手动触发 resize（侧边栏折叠、tab 切换等场景） */
  resize: () => chartInstance?.resize(),
  /** 暴露 DOM 容器引用，供上层组件（如 MapEchart）使用 ResizeObserver */
  getDom: () => chartDom.value,
});
</script>

<style scoped lang="scss">
.base-chart {
  position: relative;
}

.chart-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted, #999);
  font-size: 14px;
  user-select: none;
  pointer-events: none; // 不阻挡图表交互
}
</style>
