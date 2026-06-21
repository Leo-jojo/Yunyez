<template>
  <div class="sidebar-container">
    <!-- Logo 区域 -->
    <div class="brand-area" :class="{ collapsed: isFold }">
      <div class="brand-icon">
        <svg class="icon" aria-hidden="true" :style="{ fontSize: '35px' }">
          <use xlink:href="#icon-xianluomao"></use>
        </svg>
      </div>
      <transition name="brand-text">
        <div class="brand-text" v-show="!isFold">
          <span class="brand-name">云也子</span>
          <span class="brand-subtitle">后台管理系统</span>
        </div>
      </transition>
    </div>

    <div class="sidebar-divider"></div>

    <!-- 菜单 -->
    <el-menu
      :collapse="isFold"
      :default-active="defaultActive + ''"
      class="nav-menu"
    >
      <template v-for="item in userMenus" :key="item.id">
        <el-menu-item
          :index="item.id + ''"
          @click="handleItemClick(item)"
          class="nav-item"
        >
          <i class="iconfont nav-icon" :class="`${item.icon}`"></i>
          <template #title>
            <span class="nav-label">{{ item.name }}</span>
          </template>
        </el-menu-item>
      </template>
    </el-menu>

    <!-- 底部状态 -->
    <transition name="footer">
      <div class="sidebar-footer" v-show="!isFold">
        <div class="status-dot"></div>
        <span class="status-text">系统运行中</span>
      </div>
    </transition>
  </div>
</template>

<script setup>
import { computed } from "vue";
import { useRouter, useRoute } from "vue-router";
import { mapPathToMenu } from "@/utils/map-menus.js";

defineProps({ isFold: Boolean });

const router = useRouter();
const route = useRoute();
const userMenus = JSON.parse(localStorage.getItem("menuData")) || [];

const defaultActive = computed(() => {
  const pathMenu = mapPathToMenu(route.path, userMenus);
  return pathMenu?.id ? pathMenu.id + "" : "";
});

const handleItemClick = (item) => {
  router.push(item.url);
};
</script>

<style scoped lang="scss">
.sidebar-container {
  height: 100%;
  background: #faf8f5;
  display: flex;
  flex-direction: column;
  border-right: 1px solid var(--border-subtle);
  position: relative;
}

// ============ Logo ============
.brand-area {
  display: flex;
  align-items: center;
  padding: 22px 20px;
  gap: 14px;
  flex-shrink: 0;
  transition: all var(--duration-normal) var(--ease-out);

  &.collapsed {
    justify-content: center;
    padding: 22px 12px;
  }
}

.brand-icon {
  flex-shrink: 0;
  i {
    font-size: 30px;
    color: var(--accent-500);
    filter: drop-shadow(0 1px 3px rgba(92, 130, 184, 0.25));
  }
}

.brand-text {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  white-space: nowrap;
}

.brand-name {
  font-family: "DM Serif Display", "Georgia", serif;
  font-size: 20px;
  font-weight: 400;
  color: var(--text-primary);
  line-height: 1.2;
  letter-spacing: 0.02em;
}

.brand-subtitle {
  font-size: 12px;
  color: var(--text-muted);
  font-weight: 400;
  letter-spacing: 0.05em;
}

// ============ 分割线 ============
.sidebar-divider {
  height: 1px;
  margin: 0 20px 8px;
  background: linear-gradient(
    90deg,
    transparent 0%,
    var(--border-default) 20%,
    var(--border-default) 80%,
    transparent 100%
  );
  flex-shrink: 0;
}

// ============ 菜单 ============
.nav-menu {
  flex: 1;
  overflow-y: auto;
  overflow-x: hidden;
  border-right: none !important;
  background: transparent !important;
}

:deep(.el-menu) {
  --el-menu-bg-color: transparent;
  --el-menu-text-color: var(--text-secondary);
  --el-menu-hover-bg-color: rgba(92, 130, 184, 0.04);
  --el-menu-active-color: var(--accent-500);
}

:deep(.el-menu-item) {
  margin: 3px 0;
  border-radius: var(--radius-md) !important;
  height: 44px !important;
  line-height: 44px !important;
  transition: all var(--duration-normal) var(--ease-out) !important;
  font-size: 14px;

  &:hover {
    background: rgba(92, 130, 184, 0.06) !important;

    .nav-icon {
      transform: scale(1.08);
    }
  }

  &.is-active {
    background: var(--accent-50) !important;
    font-weight: 600;
    &::before {
      content: "";
      position: absolute;
      left: 0;
      top: 50%;
      transform: translateY(-50%);
      width: 3px;
      height: 20px;
      background: var(--accent-500);
      border-radius: 0 3px 3px 0;
    }
    .nav-icon {
      color: var(--accent-500) !important;
    }
  }
}

:deep(.el-menu--collapse) {
  .el-menu-item {
    display: flex;
    justify-content: center;
    padding: 0 !important;
    &.is-active::before {
      left: 4px;
      height: 16px;
    }
  }
}

.nav-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  margin-right: 6px;
  font-size: 18px;
  transition: all var(--duration-normal) var(--ease-out);
  color: #000000;
  flex-shrink: 0;
}

.nav-label {
  font-weight: inherit;
  letter-spacing: 0.02em;
}

// ============ 底部状态 ============
.sidebar-footer {
  flex-shrink: 0;
  padding: 16px 20px;
  display: flex;
  align-items: center;
  gap: 10px;
  border-top: 1px solid var(--border-subtle);
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--success);
  animation: pulse-dot 2s ease-in-out infinite;
}

.status-text {
  font-size: 12px;
  color: var(--text-muted);
  letter-spacing: 0.03em;
}

@keyframes pulse-dot {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.4;
  }
}

.brand-text-enter-active {
  transition: all var(--duration-slow) var(--ease-out);
}
.brand-text-leave-active {
  transition: all 150ms var(--ease-in);
}
.brand-text-enter-from {
  opacity: 0;
  transform: translateX(-8px);
}
.brand-text-leave-to {
  opacity: 0;
}
.footer-enter-active,
.footer-leave-active {
  transition: all var(--duration-normal) var(--ease-out);
}
.footer-enter-from,
.footer-leave-to {
  opacity: 0;
  transform: translateY(8px);
}
</style>

