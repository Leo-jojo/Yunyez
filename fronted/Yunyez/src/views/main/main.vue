<template>
  <div class="common-layout">
    <el-container class="app-shell">
      <el-aside :width="isFold ? '64px' : '220px'" class="app-aside">
        <MainMenu :isFold="isFold" />
      </el-aside>
      <el-container class="app-body">
        <el-header class="app-header">
          <MainHeader @fold-change="handleFoldChange" />
        </el-header>
        <MainTabs />
        <el-main class="app-main">
          <router-view v-slot="{ Component }">
            <keep-alive :include="cachedViewNames">
              <component :is="Component" />
            </keep-alive>
          </router-view>
        </el-main>
      </el-container>
    </el-container>
  </div>
</template>

<script setup>
import { ref, computed } from "vue";
import MainMenu from "@/components/MainMenu.vue";
import MainTabs from "@/components/MainTabs.vue";
import MainHeader from "@/components/MainHeader.vue";
import { useTabsStore } from "@/store/tabs";

const tabsStore = useTabsStore();
const isFold = ref(false);
const handleFoldChange = (flag) => {
  isFold.value = flag;
};
const cachedViewNames = computed(() =>
  tabsStore.visitedViews.map((v) => v.name).filter(Boolean)
);
</script>

<style lang="scss">
.app-shell {
  height: 100vh;
  overflow: hidden;
}

.app-aside {
  transition: width var(--duration-normal) var(--ease-out);
  flex-shrink: 0;
  box-shadow: 2px 0 24px rgba(0, 0, 0, 0.04);
  z-index: 20;
}

.app-body {
  flex-direction: column;
  background: var(--bg-deep);
}

.app-header {
  --el-header-padding: 0;
  --el-header-height: 56px;
  padding: 0;
  height: 56px;
  flex-shrink: 0;
}

.app-main {
  flex: 1;
  overflow-y: auto;

  background: radial-gradient(
      ellipse at 20% 50%,
      rgba(92, 130, 184, 0.025) 0%,
      transparent 50%
    ),
    radial-gradient(
      ellipse at 80% 20%,
      rgba(92, 130, 184, 0.02) 0%,
      transparent 50%
    ),
    var(--bg-deep);
}
</style>
