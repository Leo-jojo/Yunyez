<template>
  <div class="person-page">
    <div class="profile-card">
      <div class="profile-hero">
        <div class="avatar-wrapper">
          <el-avatar :src="userInfo.avatar" :size="88" class="hero-avatar" />
          <div class="avatar-ring"></div>
        </div>
        <div class="hero-info">
          <h2 class="hero-name">{{ userInfo.name }}</h2>
          <span class="hero-role">{{ userInfo.role }}</span>
        </div>
      </div>

      <div class="section-divider">
        <span class="divider-label">基本信息</span>
      </div>

      <div class="info-grid">
        <div class="info-item" v-for="field in infoFields" :key="field.label">
          <span class="info-icon">
            <i class="iconfont" :class="field.icon"></i>
          </span>
          <div class="info-content">
            <span class="info-label">{{ field.label }}</span>
            <span class="info-value">{{ field.value }}</span>
          </div>
        </div>
      </div>

      <div class="profile-actions">
        <button class="btn-change-pwd" @click="openChangePwdModal">
          <i
            class="iconfont icon-tuichu"
            style="font-size: 18px; margin-right: 6px"
          ></i>
          修改密码
        </button>
      </div>
    </div>

    <FixPassword
      :modalVisible="modalVisible"
      @closeModal="modalVisible = false"
    />
  </div>
</template>

<script setup>
import { ref, computed } from "vue";
import FixPassword from "./assets/fix-password.vue";

const userInfo = JSON.parse(localStorage.getItem("userInfo")) || {};
const modalVisible = ref(false);
const openChangePwdModal = () => {
  modalVisible.value = true;
};

const infoFields = computed(() => [
  {
    label: "手机号",
    value: userInfo.phone || "未设置",
    icon: "icon-shouji-copy",
  },
  { label: "邮箱", value: userInfo.email || "未设置", icon: "icon-youxiang" },
  { label: "部门", value: userInfo.department || "未设置", icon: "icon-bumen" },
]);
</script>

<style scoped lang="scss">
.person-page {
  max-width: 640px;
  margin: 0 auto;
  padding-top: 8px;
}

.profile-card {
  background: var(--bg-elevated);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-xl);
  overflow: hidden;
  box-shadow: var(--shadow-sm);
  transition: border-color var(--duration-normal);
  &:hover {
    border-color: var(--border-default);
  }
}

// ============ 头像区 ============
.profile-hero {
  display: flex;
  align-items: center;
  gap: 28px;
  padding: 36px 36px 28px;
  background: linear-gradient(180deg, var(--accent-50), transparent);
}

.avatar-wrapper {
  position: relative;
  flex-shrink: 0;
}

.hero-avatar {
  border: 3px solid var(--border-subtle);
  box-shadow: var(--shadow-sm);
}

.avatar-ring {
  position: absolute;
  inset: -6px;
  border-radius: 50%;
  border: 2px solid transparent;
  border-top-color: var(--accent-500);
  border-right-color: var(--accent-500);
  animation: ring-spin 4s linear infinite;
  opacity: 0.4;
}

@keyframes ring-spin {
  to {
    transform: rotate(360deg);
  }
}

.hero-info {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.hero-name {
  font-family: "DM Serif Display", "Georgia", serif;
  font-size: 28px;
  font-weight: 400;
  font-style: italic;
  color: var(--text-primary);
  margin: 0;
  letter-spacing: 0.02em;
}

.hero-role {
  display: inline-block;
  width: fit-content;
  font-size: 12px;
  font-weight: 600;
  color: var(--accent-600);
  padding: 4px 14px;
  background: var(--accent-50);
  border-radius: var(--radius-full);
  letter-spacing: 0.04em;
}

// ============ 分割 ============
.section-divider {
  display: flex;
  align-items: center;
  padding: 0 36px;
  margin-bottom: 8px;
  &::after {
    content: "";
    flex: 1;
    height: 1px;
    background: var(--border-subtle);
    margin-left: 16px;
  }
}

.divider-label {
  font-size: 11px;
  font-weight: 600;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.08em;
}

// ============ 信息列表 ============
.info-grid {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 0 36px 24px;
}

.info-item {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 16px 20px;
  border-radius: var(--radius-sm);
  transition: background var(--duration-fast);
  &:hover {
    background: var(--bg-deep);
  }
}

.info-icon {
  width: 40px;
  height: 40px;
  border-radius: var(--radius-sm);
  background: var(--bg-deep);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  i {
    font-size: 18px;
    color: var(--text-muted);
  }
}

.info-content {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.info-label {
  font-size: 11px;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.05em;
}

.info-value {
  font-size: 15px;
  color: var(--text-primary);
  font-weight: 500;
}

// ============ 操作 ============
.profile-actions {
  padding: 24px 36px;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  justify-content: center;
}

.btn-change-pwd {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  padding: 14px 24px;
  background: var(--bg-deep);
  border: 1px solid var(--border-default);
  border-radius: var(--radius-md);
  color: var(--text-secondary);
  font-size: 15px;
  font-weight: 600;
  cursor: pointer;
  letter-spacing: 0.02em;
  transition: all var(--duration-normal) var(--ease-out);

  &:hover {
    background: var(--accent-50);
    border-color: var(--accent-500);
    color: var(--accent-600);
  }
}
</style>
