<template>
  <div class="device-status-card">
    <div class="cardLeft">
      <el-statistic
        :title="props.cardData.title"
        :value="outputValue"
        :formatter="formatValue"
      />
      <div class="change">
        <!-- 箭头图标 -->
        <transition name="fade" v-if="change">
          <i
            :class="[
              'iconfont',
              props.cardData.trendType === 'up'
                ? 'icon-iconset0414'
                : 'icon-iconset0413',
            ]"
            :style="{
              color:
                props.cardData.trendType === 'up'
                  ? 'var(--success)'
                  : 'var(--danger)',
            }"
          ></i>
        </transition>
        <!-- 趋势标签 -->
        <p :style="{ color: tabColor }">
          {{ props.cardData.trendLabel || props.cardData.subText }}
        </p>
      </div>
    </div>
    <div class="cardRight">
      <i
        :class="`iconfont ${cardData.icon}`"
        :style="{
          backgroundColor: props.color.iconBackgroundColor,
          color: props.color.iconColor,
        }"
      ></i>
    </div>
  </div>
</template>
<script setup>
import { ref, watch, computed } from "vue";
import { defineProps } from "vue";
import { useTransition } from "@vueuse/core";

const props = defineProps({
  cardData: {
    type: Object,
    default: () => {},
  },
  color: {
    type: Object,
    default: () => {},
  },
});

const tabColor = computed(() => {
  if (props.cardData.trendType === "up") return "var(--success)";
  if (props.cardData.trendType === "down") return "var(--danger)";
  if (!props.cardData.trendType) return props.color.textColor;
});

const change = ref(props.cardData.trendType || "");

// ========== 解析 mainValue — 分离数字与单位 ==========
function parseMainValue(val) {
  if (typeof val === "number") return { num: val, suffix: "", decimals: 0 };
  if (!val) return { num: 0, suffix: "", decimals: 0 };
  // 先去千分位逗号，再匹配：数字部分 + 可选空格 + 单位部分
  const cleaned = String(val).replace(/,/g, "").trim();
  const match = cleaned.match(/^(-?[\d.]+)\s*(.*)$/);
  if (!match) return { num: 0, suffix: "", decimals: 0 };
  const numStr = match[1];
  const decimals = numStr.includes(".") ? numStr.split(".")[1].length : 0;
  return { num: parseFloat(numStr), suffix: match[2] || "", decimals };
}

const parsed = ref(parseMainValue(props.cardData.mainValue));

// ========== 数字过渡动画 ==========
const source = ref(0);
const outputValue = useTransition(source, { duration: 1500 });

watch(
  () => props.cardData.mainValue,
  (val) => {
    parsed.value = parseMainValue(val);
    // 每次变化先归零再跳目标，触发完整的 0→target 滚动
    source.value = 0;
    requestAnimationFrame(() => {
      source.value = parsed.value.num;
    });
  },
  { immediate: true }
);

// ========== 格式化输出 — 千分位 + 单位 ==========
function formatValue(val) {
  const { suffix, decimals } = parsed.value;
  const fixed = val.toFixed(decimals);
  const [intPart, decPart] = fixed.split(".");
  // 千分位逗号
  const formatted = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  const result = decimals > 0 ? `${formatted}.${decPart}` : formatted;
  return suffix ? `${result} ${suffix}` : result;
}
</script>
<style scoped lang="scss">
.device-status-card {
  background-color: var(--bg-elevated);
  padding: 20px 24px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border-subtle);
  box-shadow: var(--shadow-sm);
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  flex: 1;
  transition: box-shadow var(--duration-normal) var(--ease-out);

  &:hover {
    box-shadow: var(--shadow-md);
  }

  .change {
    font-size: 12px;
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 4px;

    .iconfont {
      font-size: 12px;
    }
  }
}

.cardRight {
  i {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 44px;
    height: 44px;
    font-size: 22px;
    border-radius: var(--radius-sm);
    flex-shrink: 0;
  }
}
</style>
