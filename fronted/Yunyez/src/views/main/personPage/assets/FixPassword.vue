<template>
  <el-dialog
    v-model="dialogVisible"
    title="修改密码"
    width="460px"
    :close-on-click-modal="false"
    :close-on-press-escape="true"
    @close="closeModal"
    class="fix-pwd-dialog"
  >
    <div class="dialog-inner">
      <el-form ref="formRef" :model="pwdForm" label-position="top" :rules="rules" class="pwd-form">
        <el-form-item label="当前密码" prop="oldPassword">
          <el-input type="password" v-model="pwdForm.oldPassword" placeholder="请输入当前密码" show-password size="large" />
        </el-form-item>
        <el-form-item label="新密码" prop="newPassword">
          <el-input type="password" v-model="pwdForm.newPassword" placeholder="请输入新密码（至少 6 位）" show-password size="large" />
        </el-form-item>
        <el-form-item label="确认新密码" prop="confirmPassword">
          <el-input type="password" v-model="pwdForm.confirmPassword" placeholder="请再次输入新密码" show-password size="large" />
        </el-form-item>
      </el-form>
    </div>

    <template #footer>
      <div class="dialog-footer-custom">
        <el-button @click="closeModal" size="large" class="btn-cancel">取消</el-button>
        <el-button type="primary" @click="submitPassword" size="large" class="btn-confirm">确认修改</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup>
import { reactive, computed, ref } from 'vue'
import { ERROR_CODES } from '@/utils/codes'
import { useLoginStore } from '@/store/login'
import { encryptRsa } from '@/utils/encrypt'

const props = defineProps({ modalVisible: { type: Boolean, default: false } })
const formRef = ref(null)
const emit = defineEmits(['closeModal'])
const loginStore = useLoginStore()

const dialogVisible = computed({
  get: () => props.modalVisible,
  set: (val) => { if (!val) emit('closeModal') }
})

const pwdForm = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' })

const validateConfirmPassword = (_rule, value, callback) => {
  if (value === '') { callback(new Error('请再次输入新密码')) }
  else if (value !== pwdForm.newPassword) { callback(new Error('两次输入的密码不一致')) }
  else { callback() }
}

const rules = reactive({
  oldPassword: [
    { required: true, message: '请输入当前密码', trigger: 'blur' },
    { min: 6, message: '密码长度不少于 6 个字符', trigger: 'blur' }
  ],
  newPassword: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 6, message: '密码长度不少于 6 个字符', trigger: 'blur' }
  ],
  confirmPassword: [
    { required: true, message: '请输入确认新密码', trigger: 'blur' },
    { validator: validateConfirmPassword, trigger: 'blur' }
  ]
})

const closeModal = () => {
  emit('closeModal')
  pwdForm.oldPassword = ''; pwdForm.newPassword = ''; pwdForm.confirmPassword = ''
}

const submitPassword = async () => {
  if (!formRef.value) return
  try {
    const valid = await formRef.value.validate()
    if (!valid) return
    const transportData = {
      oldPassword: encryptRsa(pwdForm.oldPassword),
      newPassword: encryptRsa(pwdForm.newPassword),
      confirmPassword: encryptRsa(pwdForm.confirmPassword)
    }
    const res = await loginStore.fixPassword(transportData)
    if (res.code === ERROR_CODES.SUCCESS) { ElMessage.success('密码修改成功') }
    else { ElMessage.error(res.msg || '密码修改失败') }
    pwdForm.oldPassword = ''; pwdForm.newPassword = ''; pwdForm.confirmPassword = ''
    closeModal()
  } catch (error) { console.log('表单校验失败', error) }
}
</script>

<style scoped lang="scss">
.dialog-inner { padding: 0; }

.pwd-form :deep(.el-form-item__label) {
  color: var(--text-secondary);
  font-weight: 500;
  font-size: 13px;
  padding-bottom: 4px;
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
