<template>
  <div class="tabs-wrapper">
    <el-tabs
      v-model="activeTabPath"
      class="tab-bar"
      type="card"
      closable
      @tab-remove="handleRemove"
      @tab-click="handleTabClick"
    >
      <el-tab-pane v-for="tab in visitedViews" :key="tab.path" :name="tab.path">
        <template #label>
          <div class="tab-label">
            <span class="tab-dot"></span>
            <span>{{ tab.title }}</span>
          </div>
        </template>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup>
import { computed } from "vue";
import { useRouter } from "vue-router";
import { useTabsStore } from "@/store/tabs";

const tabsStore = useTabsStore();
const router = useRouter();
const visitedViews = computed(() => tabsStore.visitedViews);

const activeTabPath = computed({
  get: () => tabsStore.activeTabPath,
  set: (path) => tabsStore.setActiveTab(path),
});

const handleRemove = (path) => {
  tabsStore.removeView(path);
};
const handleTabClick = (pane) => {
  router.push(pane.paneName);
};
</script>

<style scoped lang="scss">
.tabs-wrapper {
  background: var(--bg-elevated);
  border-bottom: 1px solid var(--border-subtle);
  padding: 0 16px;
}

.tab-bar {
  :deep(.el-tabs__content) {
    display: none;
  }
  :deep(.el-tabs__header) {
    margin: 0;
    border-bottom: none !important;
  }
  :deep(.el-tabs__nav-wrap) {
    &::after {
      display: none;
    }
  }
  :deep(.el-tabs__nav) {
    border: none !important;
  }

  :deep(.el-tabs__item) {
    height: 38px !important;
    line-height: 38px !important;
    padding: 0 16px !important;
    border: none !important;
    border-radius: var(--radius-sm) !important;
    color: var(--text-muted) !important;
    font-size: 13px;
    font-weight: 500;
    margin-right: 2px;
    transition: all var(--duration-fast) var(--ease-out);

    &:hover {
      color: var(--text-secondary) !important;
      background: var(--bg-deep);
    }

    &.is-active {
      color: var(--accent-600) !important;
      background: var(--accent-50);
      .tab-dot {
        background: var(--accent-500);
      }
    }

    .el-tabs__close-icon {
      color: var(--text-muted);
      font-size: 12px;
      &:hover {
        color: var(--danger);
        background: transparent;
      }
    }
  }
}

.tab-label {
  display: flex;
  align-items: center;
  gap: 8px;
}

.tab-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: transparent;
  transition: all var(--duration-normal) var(--ease-out);
}
</style>
