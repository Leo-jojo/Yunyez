<template>
  <el-dialog v-model="dialogVisible" :title="title" width="680px" draggable class="device-form-dialog">
    <el-form :model="formInline" label-width="100px" label-position="top" class="device-form">
      <div class="form-grid">
        <el-form-item label="设备序列号">
          <el-input v-model="formInline.sn" placeholder="请输入设备序列号" :disabled="handleDeviceActions.action === 'edit'" clearable />
        </el-form-item>
        <el-form-item label="设备类型">
          <el-select v-model="formInline.deviceType" placeholder="请选择设备类型" clearable>
            <el-option label="AI 对话机器人" value="chatbot" />
            <el-option label="语音助手" value="voice" />
            <el-option label="监控设备" value="monitor" />
          </el-select>
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="formInline.vendorName" placeholder="请选择供应商" clearable>
            <el-option label="云也子科技" value="yunyez" />
            <el-option label="合作伙伴 A" value="partner-a" />
            <el-option label="合作伙伴 B" value="partner-b" />
          </el-select>
        </el-form-item>
        <el-form-item label="产品型号">
          <el-select v-model="formInline.productModel" placeholder="请选择产品型号" clearable>
            <el-option label="YYZ-1000" value="yyz-1000" />
            <el-option label="YYZ-2000" value="yyz-2000" />
            <el-option label="YYZ-3000" value="yyz-3000" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="formInline.status" placeholder="请选择状态" clearable>
            <el-option label="已激活" value="activated" />
            <el-option label="未激活" value="deactivated" />
          </el-select>
        </el-form-item>
      </div>
    </el-form>

    <template #footer>
      <div class="dialog-footer-custom">
        <el-button @click="dialogVisible = false" size="large" class="btn-cancel">取消</el-button>
        <el-button type="primary" @click="dialogVisible = false" size="large" class="btn-confirm">
          {{ handleDeviceActions.action === 'edit' ? '保存修改' : '确认添加' }}
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup>
import { ref, computed, reactive, watch } from 'vue'

const title = ref('')

const props = defineProps({
  handleDeviceActions: {
    type: Object,
    default: () => ({ moduleVisible: false, action: '', deviceSn: '', actionName: '' }),
  },
})

const emit = defineEmits(['update:moduleVisible'])

const dialogVisible = computed({
  get: () => props.handleDeviceActions.moduleVisible,
  set: (val) => { if (!val) emit('update:moduleVisible', false) },
})

const formInline = reactive({ sn: '', deviceType: '', vendorName: '', productModel: '', status: '' })

watch(
  () => props.handleDeviceActions,
  (newVal) => {
    if (newVal.action === 'add') {
      title.value = newVal.actionName || '添加设备'
      formInline.sn = ''; formInline.deviceType = ''; formInline.vendorName = ''; formInline.productModel = ''; formInline.status = ''
    }
    if (newVal.action === 'edit') {
      title.value = newVal.actionName || '编辑设备'
      formInline.sn = newVal.deviceData?.sn || ''
      formInline.deviceType = newVal.deviceData?.deviceType || ''
      formInline.vendorName = newVal.deviceData?.vendorName || ''
      formInline.productModel = newVal.deviceData?.productModel || ''
      formInline.status = newVal.deviceData?.status || ''
    }
  },
  { deep: true }
)
</script>

<style scoped lang="scss">
.device-form-dialog :deep(.el-dialog) {
  border-radius: var(--radius-xl) !important;
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 24px;

  :deep(.el-form-item) { margin-bottom: 4px; }
  :deep(.el-form-item__label) { color: var(--text-secondary); font-weight: 500; font-size: 13px; }
  :deep(.el-select) { width: 100%; }
}

.dialog-footer-custom {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
}

.btn-cancel {
  background: var(--bg-deep) !important;
  border: 1px solid var(--border-default) !important;
  color: var(--text-secondary) !important;
  border-radius: var(--radius-sm) !important;
  &:hover {
    background: var(--bg-elevated) !important;
    border-color: var(--border-strong) !important;
    color: var(--text-primary) !important;
  }
}

.btn-confirm { border-radius: var(--radius-sm) !important; }
</style>
