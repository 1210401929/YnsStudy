<template>
  <div v-loading="loading" class="model-settings">
    <el-form v-if="loaded" label-position="top" :disabled="saving" @submit.prevent="save">
      <el-form-item label="DeepSeek 模型" required>
        <el-input v-model="model" maxlength="80" placeholder="deepseek-flash" />
      </el-form-item>
      <el-form-item label="DeepSeek API Key">
        <el-input v-model="apiKey" type="password" autocomplete="new-password" maxlength="512"
                  :placeholder="configured ? '已配置，留空保留现有 Key' : '输入 DeepSeek API Key'" />
      </el-form-item>
      <el-button native-type="submit" type="primary" :loading="saving">保存模型配置</el-button>
    </el-form>
    <el-button v-else-if="!loading" @click="load">重新加载</el-button>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { sendAxiosRequest } from '@/utils/common.js'

const model = ref('')
const apiKey = ref('')
const configured = ref(false)
const loaded = ref(false)
const loading = ref(true)
const saving = ref(false)

async function load() {
  loading.value = true
  try {
    const response = await sendAxiosRequest('/blog-api/admin/aiArticleModel')
    if (!response || response.isError) return ElMessage.error(response?.errMsg || '读取模型配置失败')
    model.value = response.result.model
    configured.value = response.result.keyConfigured
    loaded.value = true
  } catch {
    ElMessage.error('读取模型配置失败')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value) return
  if (!model.value.trim()) return ElMessage.warning('请填写 DeepSeek 模型名称')
  saving.value = true
  try {
    const response = await sendAxiosRequest('/blog-api/admin/saveAiArticleModel', {
      model: model.value.trim(), apiKey: apiKey.value.trim(),
    })
    if (!response || response.isError) return ElMessage.error(response?.errMsg || '保存模型配置失败')
    model.value = response.result.model
    configured.value = response.result.keyConfigured
    apiKey.value = ''
    ElMessage.success('模型配置已保存')
  } catch {
    ElMessage.error('保存模型配置失败')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.model-settings {
  max-width: 480px;
  min-height: 45px;
}
</style>
