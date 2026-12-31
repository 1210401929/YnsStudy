<template>
  <Announcement v-for="al in topAlert" :key="al.GUID" :TEXT="al.TEXT" :URL="al.URL" :URLNAME="al.URLNAME"/>

  <el-container class="blog-container" :style="currentBgStyle">
    <BackgroundAndMusic
        ref="bgMusicComponentRef"
        :is-self="false"
        :user-name="userStore.userBean.name"
        :init-bg-image="serverBgImage"
        :init-bg-audio="serverBgAudio"
        @update-bg-style="handleBgStyleUpdate"
    />

    <div class="layout-wrapper">

      <div class="sidebar-wrapper" v-if="blogContentStore.blogContents.length > 0">
        <BlogSidebar
            :user-code="userStore.userBean.code"
            :is-router="true"
            v-model:selectedIndex="selectedIndex"
        />
        <MySeriesPanel ref="mySeriesPanelRef"/>
      </div>

      <el-main class="content" v-if="blogContentStore.blogContents.length > 0">
        <RouterView/>
      </el-main>

    </div>
  </el-container>

  <div v-if="isInitialized && blogContentStore.blogContents.length === 0" class="guide-tip">
    <div class="guide-box">
      <span>{{ userStore.viewOnly ? '该用户暂无文章' : '暂无文章，点击右下角按钮发布你的第一篇文章！' }}</span>
      <div v-if="!userStore.viewOnly" class="arrow-down"></div>
    </div>
  </div>

  <div v-if="!userStore.viewOnly" class="fab-actions">
    <el-button v-if="canAutoPublish" :icon="MagicStick" class="fab-button ai-fab-button" @click="aiTaskVisible = true">
      AI 自动发文章
    </el-button>
    <el-button
        type="primary"
        :icon="Edit"
        @click="subButtonClick"
        class="fab-button"
        :class="{ blinking: blogContentStore.blogContents.length === 0 }"
    >
      发布文章
    </el-button>
  </div>

  <el-dialog v-if="canAutoPublish" v-model="aiTaskVisible" title="AI 自动发文章"
             width="min(540px, calc(100vw - 24px))" destroy-on-close :close-on-click-modal="false">
    <AIArticleTask :key="userStore.userBean.code" />
  </el-dialog>

  <el-dialog v-model="editorVisible" title="文章编辑" width="900px" top="2vh" :close-on-click-modal="false">
    <ArticleEditor ref="articleEditorRef" @submit="handleEditorSubmit" :is-public="true" :save-type="'add'" :draft-key="'add'" @cancel="editorVisible = false"/>
  </el-dialog>
</template>

<script setup>
import {ref, computed, onMounted, watch, defineAsyncComponent} from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useBlogContentStore } from '@/stores/detail/blog.js'
import { useUserStore } from "@/stores/main/user.js"
import { Edit, MagicStick } from '@element-plus/icons-vue'
import { getCurrentUserAdminObject, sendAxiosRequest } from '@/utils/common.js'
import { ElMessage } from 'element-plus'
import Announcement from "@/components/detail/Announcement.vue"
import { getAnnouncementByRouterName } from "@/utils/blogUtil.js"
import BackgroundAndMusic from "@/components/detail/personInformation/BackgroundAndMusic.vue"

// 分类归档目录组件
import BlogSidebar from "@/components/detail/myblog/BlogSidebar.vue";
import MySeriesPanel from "@/components/detail/myblog/MySeriesPanel.vue";

// 编辑器体积较大，点击“发布文章”打开弹窗时才下载
const ArticleEditor = defineAsyncComponent(() => import('@/components/detail/ArticleEditor.vue'))
const AIArticleTask = defineAsyncComponent(() => import('@/components/detail/myblog/AIArticleTask.vue'))
const articleEditorRef = ref(null)
const mySeriesPanelRef = ref(null)

const router = useRouter()
const userStore = useUserStore()
const blogContentStore = useBlogContentStore()

blogContentStore.blogContents = []
const selectedIndex = ref('')
const editorVisible = ref(false)
const aiTaskVisible = ref(false)
const canAutoPublish = computed(() => getCurrentUserAdminObject().isAdmin)
const isInitialized = ref(false)

// ================= 基础交互 =================
function subButtonClick() {
  let userBean = userStore.userBean;
  if (!userBean || !userBean.code) {
    return ElMessage.error("请先登录!");
  }
  editorVisible.value = true
}

router.push({name: 'BlogContent', query: {g: "YouDontNeedToPayAttention"}});

// 已经在“发表”页时再点导航的“发表”，地址会回到不带文章的 /ynsStudy/MyBlog，
// 页面组件不会重新加载，这里重新显示当前选中的文章，避免内容区空白
const route = useRoute()
watch(() => route.name, (name) => {
  if (name === 'MyBlog' && selectedIndex.value) {
    router.replace({name: 'BlogContent', query: {g: selectedIndex.value}});
  }
});

async function handleEditorSubmit({blog_type, title, content, tags, seriesId}) {
  let userBean = userStore.userBean;
  let blogContent = {
    GUID: null,//不传递guid,后台构造
    BLOG_TITLE: title,
    MAINTEXT: content,
    BLOG_TYPE: blog_type,
    TAGS: tags || [],
    SERIES_ID: seriesId || '',
    USERCODE: userBean.code,
    USERNAME: userBean.name,
    CATEGORY_ID: null // 默认新文章暂不分类
  };

  let result = await sendAxiosRequest("/blog-api/blog/addBlog", {blogContent});
  if (!result || result.isError || !result.result?.[0]) {
    // 保存失败时编辑器内容和草稿都保留，可以直接重试
    ElMessage.error(result?.errMsg || "发布失败");
    return;
  }
  articleEditorRef.value?.onSaved();
  // 新文章可能加入了系列，刷新“我的系列”里的文章数
  if (seriesId) mySeriesPanelRef.value?.refresh(true);
  blogContent = result.result[0];
  blogContentStore.blogContents.unshift(blogContent);

  // 更新选中项并跳转
  selectedIndex.value = blogContent.GUID;
  router.push({name: 'BlogContent', query: {g: blogContent.GUID}});
  editorVisible.value = false;
}

// ================= 背景与公告 =================
const bgMusicComponentRef = ref(null);
const serverBgImage = ref('');
const serverBgAudio = ref('');
const currentBgStyle = ref({});

const handleBgStyleUpdate = (style) => currentBgStyle.value = style;

function getUserInfo2Data() {

  const setPersonInfo = async () => {
    let result = await sendAxiosRequest("/blog-api/userInformation/getPersonInfo", {userCode: userStore.userBean.code});
    if (result && !result.isError) {
      serverBgImage.value = (result.result[0] || {}).BGIMAGEURL || "";
    }
  }
  setPersonInfo();
}

const topAlert = ref([]);
const setTopAlert = async () => {
  topAlert.value = await getAnnouncementByRouterName("MyBlog");
}

onMounted( () => {
  blogContentStore.initBlogContent();

  if (blogContentStore.blogContents.length > 0) {
    // 默认选中第一篇并跳转
    // selectedIndex.value = blogContentStore.blogContents[0].GUID;
    // router.push({name: 'BlogContent', query: {g: selectedIndex.value}});
  }

  setTopAlert();
  isInitialized.value = true;
})

watch(()=>userStore.userBean.code,()=>{
  getUserInfo2Data();
},{ immediate: true } )
</script>

<style scoped>
/* 最外层容器，只负责背景（用户可在个人主页设置背景图） */
.blog-container {
  min-height: 100vh;
  box-sizing: border-box;
  position: relative;
  background-size: cover;
  background-position: center;
  background-attachment: fixed;
  transition: background-image .3s ease;
}

.layout-wrapper {
  width: 100%;
  /* 与单篇文章页 OneBlog 的主体宽度一致，左侧目录同为 280px，正文栏宽度相同 */
  max-width: 1600px;
  margin: 0 auto;
  padding: 32px 24px;
  display: flex;
  align-items: flex-start;
  gap: 28px;
  box-sizing: border-box;
}

/* 左栏：归档目录 + 我的系列，整栏固定在视口里（不超过一屏高）。
   “我的系列”按内容高度完整显示、不被挤压，最多 40% 屏高，超出时自己滚动；归档目录占剩下的高度并在内部滚动 */
.sidebar-wrapper {
  width: 280px;
  flex-shrink: 0;
  position: sticky;
  top: 24px;
  display: flex;
  flex-direction: column;
  height: calc(100vh - 48px);
}

.sidebar-wrapper > :deep(.sidebar) {
  position: static;
  flex: 1 1 0;
  height: auto;
  min-height: 240px;
  max-height: none;
}

.sidebar-wrapper > :deep(.my-series) {
  flex: 0 0 auto;
  max-height: 40vh;
  overflow-y: auto;
}

/* 右侧正文：纸张样式由 ContentAndComment 自己提供 */
.content {
  flex: 1;
  min-width: 0;
  box-sizing: border-box;
  overflow-x: hidden;
  padding: 10px 4px 24px;
  min-height: 82vh;
}

.fab-actions {
  position: fixed;
  bottom: 30px;
  right: 30px;
  z-index: 1000;
  display: flex;
  gap: 12px;
}

/* 发布按钮沿用便签样式 */
.fab-button {
  height: auto;
  padding: 12px 20px;
  border: none;
  border-radius: 2px;
  background-color: var(--j-note);
  color: var(--j-ink);
  font-family: var(--j-hand);
  font-size: 16px;
  box-shadow: 0 1px 2px rgba(60, 50, 30, 0.12), 0 12px 20px -10px rgba(60, 50, 30, 0.5);
  transform: rotate(-3deg);
  transition: transform 0.2s ease, background-color 0.2s ease;
}

.fab-button + .fab-button {
  margin-left: 0;
}

.ai-fab-button {
  background-color: var(--j-paper);
  transform: rotate(-1deg);
}

.fab-button:hover,
.fab-button:focus {
  background-color: #f8e88f;
  color: var(--j-ink);
  transform: rotate(0deg) translateY(-2px);
}

.blinking {
  animation: wiggle 1.6s ease-in-out infinite;
}

@keyframes wiggle {
  0%, 100% { transform: rotate(-3deg); }
  50% { transform: rotate(2deg) translateY(-3px); }
}

.guide-tip {
  position: fixed;
  bottom: 100px;
  right: 60px;
  z-index: 1001;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  pointer-events: none;
}

.guide-box {
  position: relative;
  max-width: 240px;
  padding: 12px 16px;
  background: var(--j-paper);
  border: 1px solid var(--j-rule);
  box-shadow: var(--j-shadow);
  font-family: var(--j-hand);
  font-size: 15px;
  color: var(--j-ink);
  pointer-events: auto;
}

.arrow-down {
  position: absolute;
  bottom: -10px;
  right: 20px;
  width: 0;
  height: 0;
  border-left: 8px solid transparent;
  border-right: 8px solid transparent;
  border-top: 10px solid var(--j-paper);
  transform: translateX(50%);
}

/* 屏幕较小时变成上下结构 */
@media screen and (max-width: 992px) {
  .layout-wrapper {
    flex-direction: column;
    padding: 16px 12px;
    gap: 20px;
    overflow-x: hidden;
  }

  .sidebar-wrapper {
    width: 100%;
    position: static;
    height: auto;
  }

  /* 窄屏上左栏不再固定，归档目录按内容高度显示、最高 500px，与 BlogSidebar 自己的窄屏样式一致 */
  .sidebar-wrapper > :deep(.sidebar) {
    flex: none;
    max-height: 500px;
  }

  .sidebar-wrapper > :deep(.my-series) {
    max-height: none;
  }

  .content {
    width: 100%;
    margin-top: 0;
    padding: 4px 0 16px;
  }
}

@media screen and (max-width: 480px) {
  .fab-actions {
    right: 16px;
    gap: 8px;
  }

  .fab-button {
    padding: 12px 14px;
  }
}
</style>
