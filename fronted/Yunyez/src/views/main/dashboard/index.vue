<template>
  <div class="dashboard">
    <div class="head">
      <h3>你好！欢迎使用云也子3D设备管理系统</h3>
      <p>采集运动数据 · 立体旅行记忆 · 全链路空间数据管理</p>
    </div>

    <div class="card">
      <DeviceStatusCard
        v-if="overViewInfo?.[0]"
        :cardData="overViewInfo[0]"
        :color="iconColor[0]"
      />
      <DeviceStatusCard
        v-if="overViewInfo?.[1]"
        :cardData="overViewInfo[1]"
        :color="iconColor[1]"
      />
      <DeviceStatusCard
        v-if="overViewInfo?.[2]"
        :cardData="overViewInfo[2]"
        :color="iconColor[2]"
      />
      <DeviceStatusCard
        v-if="overViewInfo?.[3]"
        :cardData="overViewInfo[3]"
        :color="iconColor[3]"
      />
    </div>

    <div class="echarts">
      <BarLineChart
        title="设备周活跃统计"
        :labels="weekLabels"
        :barSeries="weekBarSeries"
        :lineSeries="weekLineSeries"
        height="360px"
        class="BarLineChart"
      />
      <MapEchart
        class="MapEchart"
        title="设备分布信息"
        :data="mapChartData"
        height="360px"
      />
    </div>
  </div>
</template>
<script setup>
import DeviceStatusCard from "@/components/card/DeviceStatusCard.vue";
import { ref, onMounted } from "vue";
import { useOverViewInfoStore } from "@/store/overViewInfo.js";
import { storeToRefs } from "pinia";
import MapEchart from "@/components/echarts/MapEcahrt.vue";
import BarLineChart from "@/components/echarts/BarLineChart.vue";

const overViewInfoStore = useOverViewInfoStore();
const { overViewInfo } = storeToRefs(overViewInfoStore);

// ========== 混合图（柱状+折线）一周模拟数据 ==========
const weekLabels = ref([
  "周一",
  "周二",
  "周三",
  "周四",
  "周五",
  "周六",
  "周日",
]);
// 柱状系列 — 设备激活数(台) / 离线设备数(台)
const weekBarSeries = ref([
  { name: "激活数", data: [45, 52, 38, 60, 55, 72, 68] },
  { name: "离线数", data: [8, 5, 12, 7, 6, 9, 4] },
]);
// 折线系列 — 活跃率(%) / 故障率(%)
const weekLineSeries = ref([
  { name: "活跃率(%)", data: [85, 88, 82, 91, 87, 93, 90] },
  { name: "故障率(%)", data: [3.2, 2.8, 4.1, 2.5, 3.0, 2.2, 2.6] },
]);

/**
 * 地图 Mock 数据 — 各省份设备安装量
 * name 必须和 china.json (GeoJSON) 中的省份名称完全一致
 */
const mapChartData = ref([
  { name: "北京市", value: 320 },
  { name: "天津市", value: 180 },
  { name: "河北省", value: 210 },
  { name: "山西省", value: 170 },
  { name: "内蒙古自治区", value: 110 },
  { name: "辽宁省", value: 230 },
  { name: "吉林省", value: 145 },
  { name: "黑龙江省", value: 165 },
  { name: "上海市", value: 410 },
  { name: "江苏省", value: 480 },
  { name: "浙江省", value: 440 },
  { name: "安徽省", value: 175 },
  { name: "福建省", value: 310 },
  { name: "江西省", value: 155 },
  { name: "山东省", value: 350 },
  { name: "河南省", value: 195 },
  { name: "湖北省", value: 280 },
  { name: "湖南省", value: 200 },
  { name: "广东省", value: 520 },
  { name: "广西壮族自治区", value: 130 },
  { name: "海南省", value: 115 },
  { name: "重庆市", value: 260 },
  { name: "四川省", value: 330 },
  { name: "贵州省", value: 105 },
  { name: "云南省", value: 140 },
  { name: "西藏自治区", value: 45 },
  { name: "陕西省", value: 220 },
  { name: "甘肃省", value: 90 },
  { name: "青海省", value: 60 },
  { name: "宁夏回族自治区", value: 75 },
  { name: "新疆维吾尔自治区", value: 120 },
  { name: "香港特别行政区", value: 200 },
  { name: "澳门特别行政区", value: 85 },
]);

const iconColor = ref([
  {
    // 设备总数 — 主题蓝色
    iconColor: "rgb(51, 125, 245)",
    iconBackgroundColor: "rgb(235, 242, 254)",
    textColor: "rgb(12, 184, 127)",
  },
  {
    // 在线设备 — 绿
    iconColor: "rgb(12, 184, 127)",
    iconBackgroundColor: "rgb(231, 248, 242)",
    textColor: "rgb(12, 184, 127)",
  },
  {
    // 3d空间数量
    iconColor: "rgb(245, 156, 7)",
    iconBackgroundColor: "rgb(254, 245, 230)",
    textColor: "rgb(245, 156, 7)",
  },
  {
    // 存储使用量
    iconColor: "rgb(138, 91, 246)",
    iconBackgroundColor: "rgb(243, 238, 254)",
    textColor: "rgb(138, 91, 246)",
  },
]);
onMounted(async () => {
  await overViewInfoStore.fetchOverViewInfo();
});
</script>
<style scoped lang="scss">
.head {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 28px 32px;
  border-radius: var(--radius-md);
  background: linear-gradient(
    180deg,
    rgb(230, 239, 249) 0%,
    rgb(245, 245, 245) 100%
  );
  position: relative;
  overflow: hidden;

  // 背景装饰光晕
  &::after {
    content: "";
    position: absolute;
    right: -40px;
    top: -30px;
    width: 160px;
    height: 160px;
    border-radius: 50%;
    background: rgba(255, 255, 255, 0.06);
    pointer-events: none;
  }

  h3 {
    color: rgb(30, 64, 175);
    font-size: 20px;
    font-weight: 600;
    letter-spacing: 0.03em;
    position: relative;
    z-index: 1;
  }

  p {
    color: rgba(167, 167, 167, 0.7);
    font-size: 13px;
    font-weight: 400;
    letter-spacing: 0.04em;
    position: relative;
    z-index: 1;
  }
}

.card {
  display: flex;
  justify-content: space-between;
  gap: 20px;
  margin-top: 20px;
  min-height: 104px; // 预留卡片高度，数据加载后不撑开布局
}

.echarts {
  margin-top: 20px;
  display: flex;
  gap: 20px;

  // 通用卡片样式 + 均分宽度
  > * {
    flex: 1;
    min-width: 0;
    background: var(--bg-elevated);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    padding: 16px;
    box-shadow: var(--shadow-sm);
  }

  // :deep() 穿透 scoped 样式到子组件根元素
  :deep(.BarLineChart) {
    flex: 0 1 calc(65% - 10px); // 减去一半 gap
  }
  :deep(.MapEchart) {
    flex: 0 1 calc(35% - 10px);
  }
}
</style>
