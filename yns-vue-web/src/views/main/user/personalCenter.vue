<template>
  <div class="personal-page j-desk">
  <div class="personal-center">
    <div class="header">
      <div class="left-header">
        <h2>个人中心</h2>
        <div class="city">📍 {{ userStore.userBean.loginaddress }}</div>
      </div>
      <el-button type="success" size="small" class="career-btn" @click="personalCareer">
        🙂 个人生涯
      </el-button>
    </div>

    <el-card shadow="never" class="card">
      <span class="j-tape j-tape--top"></span>
      <div class="avatar-section">
        <div class="avatar-container">
          <img :src="userStore.userBean.avatar" class="avatar"/>
          <el-button
              v-if="!userStore.viewOnly"
              class="avatar-edit-button"
              size="small"
              title="编辑头像"
              @click="triggerFileSelect"
              :icon="Edit"
              circle
          />
        </div>
      </div>

      <el-form label-width="90px" autocomplete="off" class="info-form">
        <el-form-item label="用户名">
          <el-input v-model="userStore.userBean.name" name="nouser" />
        </el-form-item>

        <el-form-item label="账号">
          <el-input :value="userStore.userBean.code" disabled name="noaccount" />
        </el-form-item>

        <el-form-item label="手机号">
          <el-input v-model="userStore.userBean.phone" name="nophone" />
        </el-form-item>

        <el-form-item label="邮箱">
          <el-input
              v-model="userStore.userBean.email"
              name="noemail"
              :readonly="readonly.email"
              @focus="readonly.email = false"
          />
          <!-- 个人主页任何人都能看、也会被搜索引擎收录，邮箱默认不公开 -->
          <div class="email-public">
            <el-switch v-model="emailPublic" size="small"/>
            <span>在个人主页公开邮箱</span>
            <span class="email-public-hint">{{ emailPublic ? '所有访客都能看到' : '只用于接收回复通知，不会公开' }}</span>
          </div>
        </el-form-item>

        <el-form-item label="个性签名">
          <el-input type="textarea" v-model="userStore.userBean.remark" name="remark" />
        </el-form-item>

        <el-form-item v-if="!userStore.viewOnly" label="账号安全">
          <el-button @click="passwordVisible = true">修改密码</el-button>
        </el-form-item>

        <el-form-item v-if="!userStore.viewOnly">
          <el-button type="primary" @click="submit">保存</el-button>
          <el-button @click="resetForm">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>
    <el-dialog v-model="passwordVisible" title="修改密码" width="min(420px, 92vw)" append-to-body
               @closed="oldPassword = newPassword = confirmation = ''">
      <el-form label-position="top" @submit.prevent="changePassword">
        <el-form-item label="当前密码">
          <el-input v-model="oldPassword" type="password" autocomplete="current-password" show-password/>
        </el-form-item>
        <el-form-item label="新密码">
          <el-input v-model="newPassword" type="password" autocomplete="new-password" show-password placeholder="至少 12 个字符"/>
        </el-form-item>
        <el-form-item label="确认新密码">
          <el-input v-model="confirmation" type="password" autocomplete="new-password" show-password/>
        </el-form-item>
        <el-button type="primary" native-type="submit" :loading="changing">修改并重新登录</el-button>
      </el-form>
    </el-dialog>

    <input
        ref="fileInputRef"
        type="file"
        accept="image/*"
        style="display: none"
        @change="handleFileChange"
    />
  </div>
  </div>
</template>


<script setup>
import {compressImage, IMAGE_PRESETS} from '@/utils/imageCompress.js'
import {ref, watch} from 'vue'
import {ElMessage} from 'element-plus'
import {useUserStore} from "@/stores/main/user.js";
import {Edit} from "@element-plus/icons-vue";
import {ele_confirm, sendAxiosRequest, sendAxiosRequestChecked, encrypt} from "@/utils/common.js";
import {useRouter} from "vue-router";
import {pubOpenUser} from "@/utils/blogUtil.js";

const router = useRouter();

const userStore = useUserStore()
userStore.initFromLocal();



// 防止自动填充 readonly 开关
const readonly = ref({email: true})
const passwordVisible = ref(false)
const changing = ref(false)
const oldPassword = ref('')
const newPassword = ref('')
const confirmation = ref('')

async function changePassword() {
  if (changing.value) return
  if (!oldPassword.value || !newPassword.value || newPassword.value !== confirmation.value) {
    return ElMessage.warning('请填写当前密码，并确认两次新密码一致')
  }
  changing.value = true
  const result = await sendAxiosRequestChecked('/pub-api/login/changePassWord', {
    oldPassWord: oldPassword.value, newPassWord: newPassword.value, confirmPassword: confirmation.value
  }, '修改密码失败')
  changing.value = false
  if (!result) return
  userStore.resetLocalUser()
  passwordVisible.value = false
  ElMessage.success('密码已修改，请重新登录')
  router.replace('/')
}

// 保存表单数据
const submit = () => {
  if (!userStore.userBean.code) {
    ElMessage.error("用户过期,请返回主页面重新登录!");
    return false;
  }
  if (!userStore.userBean.name || !userStore.userBean.name.trim()) {
    ElMessage.error("用户名不允许为空!");
    return false;
  }
  ele_confirm('是否保存当前信息？', async () => {
    let userInfo = {};
    Object.keys(userStore.userBean).forEach(key => {
      userInfo[key.toUpperCase()] = userStore.userBean[key];
    });
    userInfo.EMAILPUBLIC = emailPublic.value ? '1' : '0';
    // 以后台结果为准：昵称不合规、登录过期等会在这里提示，不会出现“显示成功其实没保存”
    const result = await sendAxiosRequestChecked("/pub-api/login/changeUserInfo", {userInfo}, '保存失败');
    if (!result) return;
    userStore.userBean.emailpublic = userInfo.EMAILPUBLIC;
    localStorage.setItem('userBean', JSON.stringify(userStore.userBean));
    ElMessage.success('保存成功');
  })
}

// 是否在个人主页公开邮箱（后台字段 EMAILPUBLIC：1 公开，0 不公开，默认不公开）
const emailPublic = ref(userStore.userBean?.emailpublic === '1')
watch(() => userStore.userBean?.emailpublic, (value) => (emailPublic.value = value === '1'))

const resetForm = () => {
  readonly.value.email = true
  userStore.initFromLocal()
}

// 上传逻辑
const customUploadRequest = async (options) => {
  const {file} = options;
  // 头像显示尺寸很小，上传前缩小并转为 WebP
  const compressed = await compressImage(file, IMAGE_PRESETS.avatar);
  const formData = new FormData();
  formData.append('file', compressed);
  formData.append('spliceUrl', "userAvatar");
  try {
    const res = await sendAxiosRequest('/pub-api/upload/uploadFile', formData);
    if (!res || res.isError) {
      ElMessage.error(res?.errMsg || "上传失败");
      return;
    }
    // 删除旧头像
    if (userStore.userBean.avatar) {
      sendAxiosRequest("/pub-api/login/deleteUserAvatarFile", {userCode: userStore.userBean.code});
    }
    userStore.userBean.avatar = res.result.fileViewUrl;
    submit();
  } catch (error) {
    ElMessage.error("上传失败: " + error);
  }
};

// 上传前校验
const beforeUploadCheck = (file) => {
  const maxSizeMB = 50;
  const isLtMaxSize = file.size / 1024 / 1024 < maxSizeMB;
  if (!isLtMaxSize) {
    ElMessage.error(`图片太大!`);
    return false;
  }

  const isImage = file.type.startsWith('image/');
  if (!isImage) {
    ElMessage.error('只允许上传图片!');
    return false;
  }
  return true;
}

// ========== 头像上传新逻辑 ==========
const fileInputRef = ref(null);

// 点击按钮触发文件选择
const triggerFileSelect = () => {
  fileInputRef.value?.click();
}

// 用户选择文件
const handleFileChange = async (e) => {
  const file = e.target.files[0];
  if (!file) return false;
  if (!beforeUploadCheck(file)) return false;
  await customUploadRequest({file});

  e.target.value = ''; // 清空选择，避免下次同图无效
};

const personalCareer = ()=>{
  if (!userStore.userBean.code) {
    ElMessage.error("用户过期,请返回主页面重新登录!");
    return false;
  }
  pubOpenUser(router,userStore.userBean.code);
}
</script>

<style scoped>
/* 公开邮箱开关：放在邮箱输入框下面 */
.email-public {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
  font-size: 13px;
  color: var(--j-ink-soft);
}

.email-public-hint {
  font-size: 12px;
  color: var(--j-muted);
}

.personal-page {
  min-height: 100vh;
  padding: 40px 20px 64px;
  box-sizing: border-box;
}

.personal-center {
  max-width: 760px;
  margin: 0 auto;
  color: var(--j-ink);
}

.header {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  margin-bottom: 28px;
}

.left-header h2 {
  margin: 0;
  font-family: var(--j-hand);
  font-weight: normal;
  font-size: 32px;
  color: var(--j-ink);
}

.city {
  margin-top: 6px;
  font-size: 14px;
  color: var(--j-muted);
}

/* 个人生涯：一张绿色便签 */
.career-btn {
  height: auto;
  padding: 8px 16px;
  border: none;
  border-radius: 2px;
  background-color: #d4ead9;
  color: var(--j-ink);
  font-family: var(--j-hand);
  font-size: 15px;
  box-shadow: 0 1px 2px rgba(60, 50, 30, 0.1), 0 10px 16px -10px rgba(60, 50, 30, 0.45);
  transform: rotate(2deg);
}

.career-btn:hover,
.career-btn:focus {
  background-color: #c4e2cc;
  color: var(--j-ink);
  transform: rotate(0deg);
}

/* 信息页：一张纸 */
.card {
  position: relative;
  overflow: visible;
  border: 1px solid var(--j-rule);
  border-radius: 2px;
  background: var(--j-paper);
  box-shadow: var(--j-shadow) !important;
}

.card :deep(.el-card__body) {
  padding: 40px 48px 28px;
}

.avatar-section {
  position: relative;
  display: flex;
  justify-content: center;
  margin-bottom: 34px;
}

/* 头像：贴上去的照片 */
.avatar-container {
  position: relative;
  width: 116px;
  height: 116px;
  padding: 6px 6px 18px;
  background: #fff;
  box-shadow: 0 1px 3px rgba(60, 50, 30, 0.25);
  transform: rotate(-2deg);
}

.avatar {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  background: #ece4d3;
}

.avatar-edit-button {
  position: absolute;
  bottom: -10px;
  right: -14px;
  z-index: 10;
  display: flex;
  justify-content: center;
  align-items: center;
  width: 30px;
  height: 30px;
  border: 1px solid var(--j-rule-strong);
  background-color: var(--j-note);
  box-shadow: 0 1px 3px rgba(60, 50, 30, 0.2);
}

.info-form {
  margin-top: 10px;
}

.el-form-item {
  margin-bottom: 20px;
}

.info-form :deep(.el-form-item__label) {
  font-family: var(--j-hand);
  font-size: 16px;
  color: var(--j-ink-soft);
}

/* 输入框：一条下划线 */
.info-form :deep(.el-input__wrapper) {
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  border-bottom: 1px solid var(--j-rule-strong);
  padding-left: 2px;
}

.info-form :deep(.el-input__wrapper.is-focus) {
  border-bottom-color: var(--j-ink);
}

.info-form :deep(.el-input.is-disabled .el-input__wrapper) {
  background: transparent;
  box-shadow: none;
  border-bottom-style: dashed;
}

.info-form :deep(.el-textarea__inner) {
  border-radius: 0;
  box-shadow: none;
  border: 1px solid var(--j-rule);
  background: #fffefb;
}

.el-input {
  width: 100%;
}

@media (max-width: 640px) {
  .personal-page {
    padding: 24px 12px 48px;
  }

  .card :deep(.el-card__body) {
    padding: 32px 18px 20px;
  }

  .info-form :deep(.el-form-item) {
    display: block;
  }

  .info-form :deep(.el-form-item__label) {
    justify-content: flex-start;
  }

  .info-form :deep(.el-form-item__content) {
    margin-left: 0 !important;
  }
}
</style>
