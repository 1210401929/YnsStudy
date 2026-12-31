<template>
  <el-button link @click="open = true">站长忘记密码？</el-button>
  <el-dialog v-model="open" append-to-body title="找回站长密码" width="min(420px, 92vw)"
             :close-on-click-modal="false" @closed="clearFields">
    <p>验证码仅发送至服务器预先绑定的站长邮箱，10 分钟内有效。无法收信时可使用服务器本地命令。</p>
    <el-form label-position="top" @submit.prevent="recover">
      <el-form-item label="邮箱验证码">
        <el-input v-model.trim="code" autocomplete="one-time-code" maxlength="16" placeholder="16 位，区分大小写">
          <template #append>
            <el-button :disabled="sending || busy || remaining > 0" @click="sendCode">
              {{ remaining ? remaining + ' 秒' : sending ? '发送中' : '获取验证码' }}
            </el-button>
          </template>
        </el-input>
      </el-form-item>
      <el-form-item label="新密码">
        <el-input v-model="password" type="password" show-password autocomplete="new-password" placeholder="至少 12 个字符"/>
      </el-form-item>
      <el-form-item label="确认新密码">
        <el-input v-model="confirm" type="password" show-password autocomplete="new-password"/>
      </el-form-item>
      <el-button type="primary" native-type="submit" :loading="busy" :disabled="sending">重置密码并退出所有设备</el-button>
    </el-form>
  </el-dialog>
</template>

<script setup>
import {ref, onUnmounted} from 'vue'
import {ElMessage} from 'element-plus'
import {sendAxiosRequestChecked} from '@/utils/common.js'
import {useUserStore} from '@/stores/main/user.js'

const user = useUserStore()
const open = ref(false)
const code = ref('')
const password = ref('')
const confirm = ref('')
const sending = ref(false)
const busy = ref(false)
const remaining = ref(0)
let timer
onUnmounted(() => clearInterval(timer))

function clearFields() {
  code.value = password.value = confirm.value = ''
}

async function sendCode() {
  if (sending.value || remaining.value) return
  sending.value = true
  const res = await sendAxiosRequestChecked('/pub-api/login/requestOwnerRecovery', {}, '验证码发送失败')
  sending.value = false
  if (!res) return
  ElMessage.success(res.result)
  remaining.value = 60
  timer = setInterval(() => {
    if (--remaining.value <= 0) clearInterval(timer)
  }, 1000)
}

async function recover() {
  if (busy.value || sending.value) return
  if (code.value.length !== 16) return ElMessage.warning('请输入 16 位验证码')
  if (!password.value || password.value !== confirm.value) return ElMessage.warning('请填写并确认新密码')
  busy.value = true
  const res = await sendAxiosRequestChecked('/pub-api/login/recoverOwner', {
    code: code.value, newPassword: password.value
  }, '重置失败')
  busy.value = false
  if (!res) return
  user.resetLocalUser()
  clearFields()
  open.value = false
  ElMessage.success(res.result)
}
</script>
