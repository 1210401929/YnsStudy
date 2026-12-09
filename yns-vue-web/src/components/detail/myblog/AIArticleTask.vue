<template>
  <div v-loading="loading" class="ai-task">
    <template v-if="status">
      <div class="task-status">
        <el-tag :type="status.enabled ? 'success' : 'info'">{{ taskState }}</el-tag>
        <el-button text size="small" :disabled="saving" @click="load(false)">刷新状态</el-button>
      </div>
      <dl v-if="status.nextRunAt || status.lastRunAt || status.lastArticleId" class="task-details">
        <template v-if="status.nextRunAt">
          <dt>{{ status.running ? '本次计划时间' : '下次执行' }}</dt>
          <dd>{{ pubFormatDate(status.nextRunAt) }}</dd>
        </template>
        <template v-if="status.lastRunAt">
          <dt>上次执行</dt>
          <dd>{{ pubFormatDate(status.lastRunAt) }}</dd>
        </template>
        <template v-if="status.lastArticleId">
          <dt>最近发布</dt>
          <dd><a :href="`/oneBlog/${encodeURIComponent(status.lastArticleId)}`" target="_blank" rel="noopener">查看文章</a></dd>
        </template>
      </dl>
      <el-alert v-if="status.lastError" :title="`上次执行失败 · ${status.lastError}`" type="error" show-icon :closable="false" />
      <el-alert v-if="!status.modelReady" title="请站长先在后台管理的「AI 自动发文」中配置 DeepSeek API Key。"
                type="warning" show-icon :closable="false" />

      <el-form label-position="top" :disabled="saving" @submit.prevent="save">
        <el-form-item label="题材或写作要求" required>
          <el-input v-model="form.topic" type="textarea" :rows="3" maxlength="500" show-word-limit
                    placeholder="例如，面向初学者的 Go 实战技巧，每篇讲一个主题" />
        </el-form-item>
        <el-form-item label="口吻语气" required>
          <el-input v-model="form.tone" maxlength="120" placeholder="例如，清晰自然，像在给朋友讲解" />
        </el-form-item>
        <div class="task-fields">
          <el-form-item label="目标字数" required>
            <el-input-number v-model="form.targetWords" :min="200" :max="5000" :step="100"
                             :precision="0" controls-position="right" aria-label="目标字数" />
          </el-form-item>
          <el-form-item label="发布间隔" required>
            <div class="task-interval">
              <el-input-number v-model="form.interval" :min="1" :precision="0"
                               controls-position="right" aria-label="发布间隔" />
              <el-select v-model="form.unit" aria-label="间隔单位">
                <el-option label="分钟" :value="1" />
                <el-option label="小时" :value="60" />
                <el-option label="天" :value="1440" />
              </el-select>
            </div>
          </el-form-item>
        </div>
        <el-form-item label="启用任务">
          <el-switch v-model="form.enabled" aria-label="启用任务" />
          <span class="task-note">启用后等满一个间隔，以你的账号公开发布第一篇。</span>
        </el-form-item>
        <el-button type="primary" native-type="submit" :loading="saving" :disabled="loading || (form.enabled && !status.modelReady)">
          保存配置
        </el-button>
      </el-form>
    </template>
    <el-button v-else-if="!loading" @click="load(true)">重新加载</el-button>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { pubFormatDate, sendAxiosRequestChecked } from '@/utils/common.js'

const status = ref(null)
const loading = ref(true)
const saving = ref(false)
const form = reactive({ topic: '', tone: '', targetWords: 1000, interval: 1, unit: 1440, enabled: false })
const taskState = computed(() => {
  if (status.value?.running) return '正在生成'
  return status.value?.enabled ? '已启用' : '未启用'
})

async function load(updateForm) {
  loading.value = true
  try {
    const response = await sendAxiosRequestChecked('/blog-api/blog/aiArticleTask', {}, '读取自动发文任务失败')
    if (!response) return
    status.value = response.result
    if (updateForm) {
      const { topic, tone, targetWords, intervalMinutes, enabled } = response.result
      const unit = [1440, 60, 1].find(value => intervalMinutes % value === 0)
      Object.assign(form, { topic, tone, targetWords, interval: intervalMinutes / unit, unit, enabled })
    }
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value || loading.value || (form.enabled && !status.value?.modelReady)) return
  const topic = form.topic.trim()
  const tone = form.tone.trim()
  const intervalMinutes = form.interval * form.unit
  if (!topic || !tone) return ElMessage.warning('请填写题材和口吻语气')
  if (!Number.isInteger(form.targetWords) || form.targetWords < 200 || form.targetWords > 5000) {
    return ElMessage.warning('目标字数须在 200 至 5000 字之间')
  }
  if (!Number.isInteger(intervalMinutes) || intervalMinutes < 1 || intervalMinutes > 43200) {
    return ElMessage.warning('发布间隔须在 1 分钟至 30 天之间')
  }
  saving.value = true
  try {
    const response = await sendAxiosRequestChecked('/blog-api/blog/saveAiArticleTask', {
      topic, tone, targetWords: form.targetWords, intervalMinutes, enabled: form.enabled,
    }, '保存自动发文任务失败')
    if (!response) return
    status.value = response.result
    form.enabled = response.result.enabled
    ElMessage.success(response.result.enabled ? '已保存，自动发文已启用' : '已保存，自动发文已暂停')
  } finally {
    saving.value = false
  }
}

onMounted(() => load(true))
</script>

<style scoped>
.ai-task {
  min-height: 45px;
}
.task-status, .task-interval {
  display: flex;
  align-items: center;
  gap: 8px;
}
.task-status {
  justify-content: space-between;
}
.task-details {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 4px 12px;
  margin: 8px 0 12px;
}
.task-details dd {
  margin: 0;
}
.ai-task .el-alert, .ai-task .el-form {
  margin-top: 12px;
}
.task-fields {
  display: flex;
  flex-wrap: wrap;
  column-gap: 24px;
}
.task-interval .el-select {
  width: 90px;
}
.task-note {
  margin-left: 10px;
  line-height: 1.4;
  color: var(--el-text-color-secondary);
}
</style>
