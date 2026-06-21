<template>
  <div class="header">
    <div class="header-left">
      <button
        class="fold-btn"
        @click="handleFoldChange(!isFold)"
        :title="isFold ? '展开菜单' : '折叠菜单'"
      >
        <i
          class="iconfont"
          :class="isFold ? 'icon-zhedie' : 'icon-zhedie2'"
        ></i>
      </button>
      <span class="page-title">{{ currentPageTitle }}</span>
    </div>

    <div class="header-right">
      <el-dropdown
        trigger="click"
        placement="bottom-end"
        popper-class="user-dropdown"
      >
        <div class="user-trigger">
          <el-avatar :src="userData.avatar" :size="34" class="user-avatar" />
          <span class="user-name">{{ userData.name }}</span>
          <el-icon class="dropdown-arrow"><arrow-down /></el-icon>
        </div>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item @click="handlePersonPage">
              <i class="iconfont icon-gerenxinxi_o dropdown-item-icon"></i>
              <span>个人信息</span>
            </el-dropdown-item>
            <el-dropdown-item @click="handleLogout" divided>
              <i class="iconfont icon-tuichu dropdown-item-icon"></i>
              <span>退出登录</span>
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </div>
  </div>
</template>

<script setup>
import { ref, computed } from "vue";
import { ArrowDown } from "@element-plus/icons-vue";
import { useRouter, useRoute } from "vue-router";
import { useTabsStore } from "@/store/tabs";

const tabStore = useTabsStore();
const router = useRouter();
const route = useRoute();
const userData = JSON.parse(localStorage.getItem("userInfo")) || {};

const emit = defineEmits(["fold-change"]);
const isFold = ref(false);
const handleFoldChange = (flag) => {
  isFold.value = flag;
  emit("fold-change", flag);
};

const currentPageTitle = computed(() => route.meta?.title || "工作台");

const handleLogout = () => {
  localStorage.removeItem("menuData");
  localStorage.removeItem("userInfo");
  tabStore.clearTabs();
  router.replace("/login");
};

const handlePersonPage = () => {
  router.push("/main/personpage");
};
</script>

<style scoped lang="scss">
.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  height: 56px;
  padding: 0 24px;
  background: var(--bg-glass);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border-bottom: 1px solid var(--border-subtle);
  position: relative;
  z-index: 10;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 14px;
}

.fold-btn {
  width: 36px;
  height: 36px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: transparent;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  cursor: pointer;
  color: var(--text-muted);
  transition: all var(--duration-fast) var(--ease-out);

  i {
    font-size: 18px;
  }

  &:hover {
    background: var(--accent-50);
    border-color: var(--accent-500);
    color: var(--accent-500);
  }
}

.page-title {
  font-family: "DM Serif Display", "Georgia", serif;
  font-size: 18px;
  font-weight: 400;
  color: var(--text-primary);
  font-style: italic;
  letter-spacing: 0.01em;
}

// ============ 用户区 ============
.header-right {
  display: flex;
  align-items: center;
}

.user-trigger {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 14px;
  border-radius: var(--radius-full);
  cursor: pointer;
  background: transparent;
  border: 1px solid transparent;
  transition: all var(--duration-normal) var(--ease-out);
  user-select: none;

  &:hover {
    background: var(--bg-deep);
    border-color: var(--border-default);
  }
}

.user-avatar {
  flex-shrink: 0;
  border: 2px solid var(--border-subtle);
  transition: border-color var(--duration-normal);
  .user-trigger:hover & {
    border-color: var(--accent-400);
  }
}

.user-name {
  font-size: 14px;
  font-weight: 500;
  color: var(--text-secondary);
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  .user-trigger:hover & {
    color: var(--text-primary);
  }
}

.dropdown-arrow {
  font-size: 12px;
  color: var(--text-muted);
  .user-trigger:hover & {
    color: var(--text-secondary);
  }
}
</style>

<style lang="scss">
.user-dropdown {
  background: var(--bg-elevated) !important;
  border: 1px solid var(--border-subtle) !important;
  border-radius: var(--radius-md) !important;
  box-shadow: var(--shadow-lg) !important;
  padding: 6px !important;
  margin-top: 6px !important;

  .el-dropdown-menu__item {
    display: flex !important;
    align-items: center;
    gap: 10px;

    border-radius: var(--radius-sm) !important;
    color: var(--text-secondary) !important;
    font-size: 14px !important;
    transition: all var(--duration-fast) var(--ease-out);

    &:hover {
      background: var(--accent-50) !important;
      color: var(--text-primary) !important;
    }
  }

  .dropdown-item-icon {
    font-size: 18px;
  }
}
</style>
