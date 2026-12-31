<template>
  <div class="desk">
    <div v-if="alertsPending" class="alert-space" aria-hidden="true"></div>
    <Announcement v-for="al in topAlert" :key="al.GUID" :TEXT="al.TEXT" :URL="al.URL" :URLNAME="al.URLNAME"/>

    <div class="desk-inner">
      <!-- 封面标签 -->
      <header class="cover">
        <div class="cover-label">
          <span class="tape tape-left"></span>
          <span class="tape tape-right"></span>
          <h1 class="cover-title">YnsStudy</h1>
          <p class="cover-desc">探索技术无限可能</p>
          <p v-if="statsPending || siteStats" class="cover-stats" :class="{ 'layout-placeholder': statsPending }">
            <span>文章 <b>{{ formatCount(siteStats?.ARTICLENUM) }}</b></span>
            <span>阅读 <b>{{ formatCount(siteStats?.VIEW_PAGE) }}</b></span>
            <span>用户 <b>{{ formatCount(siteStats?.USERNUM) }}</b></span>
          </p>
        </div>
        <div class="date-stamp" aria-hidden="true">
          <span class="stamp-month">{{ today.month }}月</span>
          <span class="stamp-day">{{ today.day }}</span>
          <span class="stamp-week">周{{ today.weekday }}</span>
        </div>
      </header>

      <div class="layout">
        <main class="notebook">
          <!-- 本子顶部的索引标签 -->
          <nav class="index-tabs" aria-label="快捷入口">
            <a href="#" class="index-tab tab-blue" @click.prevent="goToAdmin">站长主页</a>
            <a href="#" class="index-tab tab-yellow" @click.prevent="goToPublishBlog">发布内容</a>
            <a href="#" class="index-tab tab-green" @click.prevent="goToUpload">上传资源</a>
            <a href="#" class="index-tab tab-pink" @click.prevent="goMe">我的主页</a>
          </nav>

          <div class="page">
            <div class="page-head">
              <label class="search">
                <svg class="search-icon" viewBox="0 0 24 24" aria-hidden="true">
                  <circle cx="11" cy="11" r="6.5"/>
                  <path d="M16 16l4.5 4.5"/>
                </svg>
                <input
                    v-model="searchKeyword"
                    type="search"
                    placeholder="搜索感兴趣的文章标题或内容..."
                    aria-label="搜索文章"
                    @input="debouncedSearch"
                    @keydown.enter="searchNow"
                />
                <button v-if="searchKeyword" type="button" class="search-clear" aria-label="清除搜索" @click="clearSearch">×</button>
              </label>

              <!-- 按标签筛选：和搜索可以同时使用，筛选条件写在地址里（?tag=Go），刷新、分享都保留 -->
              <div v-if="sidebarPending && !blogTags.length" class="tag-filter layout-placeholder" aria-hidden="true">
                <span class="j-tag">全部</span><span class="j-tag">标签</span>
              </div>
              <div v-else-if="tagOptions.length" class="tag-filter" role="toolbar" aria-label="按标签筛选文章">
                <button type="button" class="j-tag" :class="{ 'is-active': !activeTag }" @click="selectTag('')">全部</button>
                <button
                    v-for="tag in tagOptions"
                    :key="tag.NAME"
                    type="button"
                    class="j-tag"
                    :class="{ 'is-active': sameTag(tag.NAME, activeTag) }"
                    :aria-pressed="sameTag(tag.NAME, activeTag)"
                    @click="selectTag(tag.NAME)"
                >#{{ tag.NAME }}<span v-if="tag.TOTAL" class="tag-count">{{ tag.TOTAL }}</span></button>
              </div>
              <p v-if="activeTag" class="filter-banner">
                正在看 <strong>#{{ activeTag }}</strong> 的文章<template v-if="!loading">（{{ total }} 篇）</template>
                · <router-link :to="blogTagHref(activeTag)">打开标签页</router-link>
                · <a href="#" @click.prevent="selectTag('')">看全部文章</a>
              </p>
            </div>

            <ol class="entries">
              <li
                  v-for="(article, index) in articles"
                  :key="article.GUID"
                  class="entry"
                  @click="openBlog(article)"
              >
                <time class="entry-date hand" :datetime="article.DATE.iso">
                  <span class="entry-md">{{ article.DATE.month }}月{{ article.DATE.day }}日</span>
                  <span class="entry-week">{{ article.DATE.year }} · 周{{ article.DATE.weekday }}</span>
                </time>

                <div class="entry-body">
                  <h3 class="entry-title">
                    <a :href="blogHref(article.GUID)" target="_blank" rel="noopener" @click.stop><HighlightText :text="article.BLOG_TITLE" :keyword="activeKeyword"/></a>
                  </h3>
                  <p v-if="article.EXCERPT" class="entry-excerpt"><HighlightText :text="article.EXCERPT" :keyword="activeKeyword"/></p>
                  <div class="entry-meta">
                    <el-avatar :src="thumbnail(article.AVATAR, 64)" :size="20" class="meta-avatar">
                      {{ article.USERNAME?.charAt(0) }}
                    </el-avatar>
                    <a
                        v-if="article.USERNUM"
                        class="meta-author"
                        :href="`/user/${encodeURIComponent(article.USERNUM)}`"
                        target="_blank"
                        rel="noopener"
                        @click.stop
                    >{{ article.USERNAME }}</a>
                    <span v-else>{{ article.USERNAME }}</span>
                    <router-link
                        v-if="article.SERIES"
                        :to="seriesHref(article.SERIES.ID)"
                        class="entry-series"
                        :title="`系列《${article.SERIES.TITLE}》共 ${article.SERIES.TOTAL} 篇`"
                        @click.stop
                    >《{{ article.SERIES.TITLE }}》<template v-if="article.SERIES.INDEX">第 {{ article.SERIES.INDEX }} 篇</template></router-link>
                    <span v-if="article.TAGS?.length" class="entry-tags">
                      <button
                          v-for="tag in article.TAGS.slice(0, 3)"
                          :key="tag"
                          type="button"
                          class="j-tag entry-tag"
                          :class="{ 'is-active': sameTag(tag, activeTag) }"
                          :title="`只看 #${tag} 的文章`"
                          @click.stop="selectTag(tag)"
                      >#{{ tag }}</button>
                    </span>
                  </div>
                </div>

                <figure v-if="article.ILLUSTRATION" class="polaroid" :class="index % 2 ? 'tilt-left' : 'tilt-right'">
                  <span class="tape tape-photo"></span>
                  <img
                      :src="thumbnail(article.ILLUSTRATION, 480)"
                      :alt="`${article.BLOG_TITLE} 的文章配图`"
                      :loading="index === 0 ? 'eager' : 'lazy'"
                      decoding="async"
                      @error="article.ILLUSTRATION = ''"
                  />
                </figure>
              </li>
            </ol>

            <div v-if="loading && !articles.length" class="entries-loading" aria-hidden="true">
              <div v-for="n in pageSize" :key="n" class="ghost-entry">
                <span class="ghost ghost-date"></span>
                <div class="ghost-lines">
                  <span class="ghost ghost-title"></span>
                  <span class="ghost"></span>
                  <span class="ghost ghost-short"></span>
                </div>
              </div>
            </div>

            <div v-if="!loading && !articles.length" class="page-empty hand">
              <p>暂时没有发现内容哦</p>
            </div>

            <div ref="sentinelRef" class="page-foot">
              <span v-if="loading && articles.length" class="hand foot-text">正在努力加载...</span>
              <button
                  v-else-if="!noMore && articles.length"
                  type="button"
                  class="paper-button"
                  @click="fetchArticles"
              >浏览更多内容</button>
              <span v-else-if="noMore && articles.length" class="hand foot-text">我是有底线的</span>
            </div>
          </div>
        </main>

        <aside class="sidebar">
          <section v-if="hotBlogs.length" class="sticky-note">
            <span class="tape tape-note"></span>
            <h2 class="hand note-title">热门榜单</h2>
            <ol class="hot-list">
              <li v-for="(blog, index) in hotBlogs" :key="blog.GUID" class="hot-item" @click="openBlog(blog)">
                <span class="hot-no hand">{{ index + 1 }}.</span>
                <div class="hot-body">
                  <a class="hot-title" :href="blogHref(blog.GUID)" :title="blog.BLOG_TITLE" target="_blank" rel="noopener" @click.stop>
                    {{ blog.BLOG_TITLE }}
                  </a>
                  <span class="hot-meta">
                    <span class="hot-author">{{ blog.USERNAME }}</span>
                    <span><el-icon><View/></el-icon>{{ formatCount(blog.VIEW_PAGE) }}</span>
                    <span><el-icon><ChatDotSquare/></el-icon>{{ formatCount(blog.COMMENT_COUNT) }}</span>
                    <span><el-icon><Star/></el-icon>{{ formatCount(blog.COLLECT_COUNT) }}</span>
                  </span>
                </div>
              </li>
            </ol>
          </section>

          <!-- 标签云：文章越多字越大，点开是标签页 -->
          <section v-if="tagCloud.length" class="card tag-cloud-card">
            <h2 class="hand card-title">标签云</h2>
            <div class="tag-cloud">
              <router-link
                  v-for="tag in tagCloud"
                  :key="tag.NAME"
                  :to="blogTagHref(tag.NAME)"
                  class="cloud-tag"
                  :style="{ fontSize: tag.size + 'px' }"
                  :title="`${tag.NAME}：${tag.TOTAL} 篇文章`"
                  rel="tag"
              >#{{ tag.NAME }}</router-link>
            </div>
          </section>

          <!-- 系列专栏：文章最多的几个系列 -->
          <section v-if="seriesList.length" class="card series-card">
            <h2 class="hand card-title">系列专栏</h2>
            <ul class="series-side-list">
              <li v-for="item in seriesList" :key="item.ID">
                <router-link :to="seriesHref(item.ID)" class="series-side-link">
                  <span class="series-side-title">{{ item.TITLE }}</span>
                  <span class="series-side-meta">{{ item.USERNAME }} · {{ item.ARTICLE_COUNT }} 篇</span>
                </router-link>
              </li>
            </ul>
            <router-link :to="SERIES_LIST_PATH" class="series-side-more">查看全部系列 →</router-link>
          </section>

          <section v-if="authors.length" class="card">
            <h2 class="hand card-title">优质作者</h2>
            <ul class="author-list">
              <li v-for="author in authors" :key="author.USERCODE" class="author" @click="openUser(author.USERCODE)">
                <el-avatar :src="thumbnail(author.AVATAR, 160)" :size="38" class="author-avatar">
                  {{ author.USERNAME?.charAt(0) }}
                </el-avatar>
                <div class="author-body">
                  <span class="author-name">{{ author.USERNAME }}</span>
                  <span class="author-remark">{{ author.REMARK || '无签名' }}</span>
                </div>
                <span class="author-count">
                  <span>粉丝 {{ formatCount(author.FOLLOWER_COUNT) }}</span>
                  <span>文章 {{ formatCount(author.ARTICLE_COUNT) }}</span>
                </span>
              </li>
            </ul>
          </section>


          <section v-if="hotFiles.length" class="card envelope">
            <h2 class="hand card-title">热门资源</h2>
            <ul class="file-list">
              <li v-for="file in hotFiles" :key="file.GUID" class="file" @click="openFile(file)">
                <span class="file-ext">{{ fileExt(file.ORIGINALFILENAME) }}</span>
                <span class="file-name" :title="file.ORIGINALFILENAME">{{ file.ORIGINALFILENAME }}</span>
                <span class="file-count">↓ {{ formatCount(file.DOWNNUM) }}</span>
              </li>
            </ul>
          </section>

          <div v-if="!sidebarPending" class="side-footer hand">
            <span>记录生活 · 分享点滴</span>
            <small>© 2026 YnsStudy</small>
          </div>
        </aside>
      </div>
    </div>
  </div>
</template>

<script setup>
import { thumbnail } from '@/utils/thumbnail.js'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ChatDotSquare, Star, View } from "@element-plus/icons-vue";
import { ElMessage } from "element-plus";
import debounce from "lodash/debounce.js";
import { useHomeStore } from "@/stores/detail/home.js";
import { useUserStore } from "@/stores/main/user.js";
import { listCover, listExcerpt, sendAxiosRequest } from "@/utils/common.js";
import { adminUserCode } from "@/config/vue-config.js";
import { getAnnouncementByRouterName, pubOpenOneBlog, pubOpenUser } from "@/utils/blogUtil.js";
import Announcement from "@/components/detail/Announcement.vue";
import HighlightText from "@/components/detail/HighlightText.vue";
import { blogTagHref } from "@/utils/blogTags.js";
import { SERIES_LIST_PATH, seriesHref } from "@/utils/blogSeries.js";

const router = useRouter();
const route = useRoute();
const userStore = useUserStore();
const homeStore = useHomeStore();
const sidebarPending = ref(true);
homeStore.initHomeData()
    .catch(error => console.error('获取首页侧栏失败', error))
    .finally(() => { sidebarPending.value = false; });

const hotBlogs = computed(() => homeStore.homeData.hotBlogData || []);
const authors = computed(() => homeStore.homeData.higAuthor || []);
const hotFiles = computed(() => homeStore.homeData.hotFileData || []);
const seriesList = computed(() => homeStore.homeData.blogSeries || []);

// ================= 标签 =================
// 标签名不区分大小写（Go 和 go 是同一个标签）
const sameTag = (a, b) => !!a && !!b && String(a).toLowerCase() === String(b).toLowerCase();
const queryTag = () => (typeof route.query.tag === 'string' ? route.query.tag.trim() : '');
const activeTag = ref(queryTag());
const blogTags = computed(() => homeStore.homeData.blogTags || []);

// 筛选栏只放最常用的 12 个；从地址或文章里点进来的冷门标签也补在最前面，保证能看到当前选中的是哪个
const tagOptions = computed(() => {
  const options = blogTags.value.slice(0, 12);
  if (activeTag.value && !options.some(tag => sameTag(tag.NAME, activeTag.value))) {
    const found = blogTags.value.find(tag => sameTag(tag.NAME, activeTag.value));
    return [found || {NAME: activeTag.value, TOTAL: 0}, ...options];
  }
  return options;
});

// 标签云：按文章数在 13～20px 之间换算字号
const tagCloud = computed(() => {
  const list = blogTags.value.slice(0, 24);
  if (!list.length) return [];
  const counts = list.map(tag => Number(tag.TOTAL) || 0);
  const max = Math.max(...counts);
  const min = Math.min(...counts);
  return list.map((tag, index) => ({
    ...tag,
    size: max === min ? 15 : Math.round(13 + (counts[index] - min) / (max - min) * 7)
  }));
});

// 选中标签写进地址，由下面的 watch 统一重新加载列表；再点一次已选中的标签等于取消
function selectTag(name) {
  const next = sameTag(name, activeTag.value) ? '' : String(name || '').trim();
  const query = {...route.query};
  if (next) query.tag = next;
  else delete query.tag;
  router.replace({query});
}

const WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六'];
const today = (() => {
  const now = new Date();
  return { month: now.getMonth() + 1, day: now.getDate(), weekday: WEEKDAYS[now.getDay()] };
})();

const formatCount = (value) => {
  const number = Number(value) || 0;
  if (number >= 10000) {
    return `${(number / 10000).toFixed(number >= 100000 ? 0 : 1).replace(/\.0$/, '')}万`;
  }
  return String(number);
};

// 后端返回 “YYYY-MM-DD HH:mm:ss”，直接取日期部分，避免不同浏览器按时区解析出错。
const parseArticleDate = (value) => {
  const match = String(value || '').match(/(\d{4})-(\d{2})-(\d{2})/);
  if (!match) {
    return { year: '', month: '', day: '', weekday: '', iso: '' };
  }
  const [, year, month, day] = match;
  const weekday = WEEKDAYS[new Date(Number(year), Number(month) - 1, Number(day)).getDay()];
  return { year, month: Number(month), day: Number(day), weekday, iso: `${year}-${month}-${day}` };
};

const fileExt = (name) => {
  const ext = String(name || '').split('.').pop();
  return ext && ext !== name && ext.length <= 4 ? ext.toUpperCase() : 'FILE';
};

// ================= 文章列表 =================
const pageSize = 8;
const articles = ref([]);
const page = ref(1);
const total = ref(0);
const loading = ref(false);
const noMore = ref(false);
const searchKeyword = ref('');
const activeKeyword = ref('');
// 每次重新搜索都会递增，丢弃之前尚未返回的请求，避免旧结果混进新列表。
let requestId = 0;

const fetchArticles = async () => {
  if (loading.value || noMore.value) return;
  const currentRequest = requestId;
  loading.value = true;
  try {
    const res = await sendAxiosRequest('/blog-api/blog/getAllBlog', {
      cardsOnly: true,
      page: page.value,
      pageSize,
      keyword: activeKeyword.value,
      tag: activeTag.value
    });
    if (currentRequest !== requestId) return;
    if (!res || res.isError) {
      throw new Error(res?.errMsg || '获取文章失败');
    }
    const rows = res.result?.data || [];
    total.value = Number(res.result?.total) || 0;
    articles.value.push(...rows.map(article => ({
      ...article,
      DATE: parseArticleDate(article.CREATE_TIME),
      EXCERPT: listExcerpt(article).slice(0, 160),
      ILLUSTRATION: listCover(article),
      MAINTEXT: undefined
    })));
    page.value++;
    noMore.value = rows.length < pageSize || articles.value.length >= total.value;
  } catch (e) {
    if (currentRequest === requestId) {
      console.error('获取文章失败', e);
    }
  } finally {
    if (currentRequest === requestId) {
      loading.value = false;
      nextTick(observeSentinel);
    }
  }
};

const resetAndLoad = () => {
  requestId++;
  activeKeyword.value = searchKeyword.value.trim();
  page.value = 1;
  total.value = 0;
  noMore.value = false;
  loading.value = false;
  articles.value = [];
  fetchArticles();
};

const debouncedSearch = debounce(() => {
  if (searchKeyword.value.trim() !== activeKeyword.value) {
    resetAndLoad();
  }
}, 400);

const searchNow = () => {
  debouncedSearch.cancel();
  resetAndLoad();
};

const clearSearch = () => {
  searchKeyword.value = '';
  searchNow();
};

// 地址里的标签变化（点标签、浏览器后退）时重新加载
watch(() => route.query.tag, () => {
  const next = queryTag();
  if (next === activeTag.value) return;
  activeTag.value = next;
  debouncedSearch.cancel();
  resetAndLoad();
});

// 滚动到列表底部时自动加载下一页；“浏览更多内容”按钮作为兜底。
const sentinelRef = ref(null);
let observer = null;

function observeSentinel() {
  if (!observer || !sentinelRef.value) return;
  // 重新观察会立即触发一次回调，内容不足一屏时可以继续加载。
  observer.unobserve(sentinelRef.value);
  observer.observe(sentinelRef.value);
}

fetchArticles();
onMounted(() => {
  if ('IntersectionObserver' in window) {
    observer = new IntersectionObserver((entries) => {
      if (entries.some(entry => entry.isIntersecting) && articles.value.length) {
        fetchArticles();
      }
    }, { rootMargin: '0px 0px 240px 0px' });
    observeSentinel();
  }
});

onBeforeUnmount(() => {
  debouncedSearch.cancel();
  observer?.disconnect();
});

// ================= 站点数据 =================
const siteStats = ref(null);
const statsPending = ref(true);
const loadSiteStats = async () => {
  try {
    const res = await sendAxiosRequest('/blog-api/home/getWebsiteStatistics');
    if (res && !res.isError) {
      siteStats.value = res.result;
    }
  } catch (e) {
    console.error('获取站点统计失败', e);
  } finally {
    statsPending.value = false;
  }
};
loadSiteStats();

const topAlert = ref([]);
const alertsPending = ref(true);
const setTopAlert = async () => {
  try {
    topAlert.value = await getAnnouncementByRouterName("Home") || [];
  } catch (error) {
    console.error('获取公告失败', error);
  } finally {
    alertsPending.value = false;
  }
};
setTopAlert();

// ================= 跳转 =================
const blogHref = (guid) => router.resolve({ name: 'oneBlog', params: { g: guid } }).href;

function openBlog(blog) {
  // 用户在拖选文字时不触发跳转
  if (window.getSelection()?.toString()) return;
  pubOpenOneBlog(router, blog.GUID);
}

function openUser(userCode) {
  pubOpenUser(router, userCode);
}

function openFile(file) {
  router.push({ name: "Resources", query: { g: file.GUID } });
}

function goToAdmin() {
  openUser(adminUserCode);
}

function goToPublishBlog() {
  router.push({ name: "MyBlog" });
}

function goToUpload() {
  router.push({ name: "Resources" });
}

function goMe() {
  const userCode = userStore?.userBean?.code;
  if (!userCode) {
    ElMessage.info("登录后可以拥有自己的个人主页");
    return;
  }
  openUser(userCode);
}
</script>

<style scoped>
.desk {
  --ink: #2b2a27;
  --ink-soft: #4d4943;
  --muted: #7d776c;
  --paper: #fffdf8;
  --desk: #efe8da;
  --rule: #e6dfd1;
  --margin-red: #e8a59b;
  --pen: #2f5d8a;
  --tape-yellow: rgba(246, 214, 120, 0.78);
  --tape-green: rgba(160, 205, 180, 0.78);
  --tape-pink: rgba(240, 175, 175, 0.75);
  --hand: "LXGW WenKai Screen", "Kaiti SC", "STKaiti", "KaiTi", "楷体", serif;

  min-height: 100%;
  padding: 0 0 72px;
  color: var(--ink);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
  background-color: var(--desk);
  /* 点阵底纹 */
  background-image: radial-gradient(rgba(120, 104, 80, 0.18) 1px, transparent 1px);
  background-size: 22px 22px;
}

/* 保留公告的首行高度和外边距，避免异步插入时整个桌面下移。 */
.alert-space {
  margin-top: 12px;
  height: 40px;
}

.layout-placeholder {
  visibility: hidden;
}

/* 与真实标签共用字号、边框和间距。小屏标签始终横向滚动。 */
@media (min-width: 641px) {
  .tag-filter.layout-placeholder {
    flex-direction: column;
  }
}

.desk-inner {
  max-width: 1120px;
  margin: 0 auto;
  padding: 36px 24px 0;
}

.hand {
  font-family: var(--hand);
  font-weight: normal;
}

/* 半透明的和纸胶带 */
.tape {
  position: absolute;
  width: 84px;
  height: 22px;
  background: var(--tape-yellow);
  box-shadow: 0 1px 1px rgba(0, 0, 0, 0.04);
  /* 胶带两端的锯齿撕口 */
  -webkit-mask: linear-gradient(90deg, transparent 0 2px, #000 2px calc(100% - 2px), transparent calc(100% - 2px)),
  repeating-linear-gradient(0deg, #000 0 3px, transparent 3px 5px);
  mask: linear-gradient(90deg, transparent 0 2px, #000 2px calc(100% - 2px), transparent calc(100% - 2px)),
  repeating-linear-gradient(0deg, #000 0 3px, transparent 3px 5px);
  pointer-events: none;
}

/* ============ 封面 ============ */
.cover {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 40px;
}

.cover-label {
  position: relative;
  max-width: 560px;
  padding: 28px 36px 24px;
  background: var(--paper);
  border: 1px solid var(--rule);
  box-shadow: 0 1px 2px rgba(60, 50, 30, 0.06), 0 8px 20px -12px rgba(60, 50, 30, 0.25);
  transform: rotate(-0.8deg);
}

.tape-left {
  top: -10px;
  left: -22px;
  transform: rotate(-32deg);
}

.tape-right {
  top: -9px;
  right: -20px;
  background: var(--tape-green);
  transform: rotate(28deg);
}

.cover-title {
  margin: 0;
  font-family: var(--hand);
  font-size: 34px;
  font-weight: normal;
  letter-spacing: 0.02em;
}

.cover-desc {
  margin: 8px 0 0;
  font-size: 14px;
  color: var(--ink-soft);
}

.cover-stats {
  display: flex;
  gap: 22px;
  margin: 14px 0 0;
  padding-top: 12px;
  border-top: 1px dashed var(--rule);
  font-family: var(--hand);
  font-size: 15px;
  color: var(--ink-soft);
}

.cover-stats b {
  font-family: Georgia, "Times New Roman", serif;
  font-weight: normal;
  font-size: 18px;
  color: var(--pen);
  padding: 0 2px;
}

/* 日期印章 */
.date-stamp {
  flex-shrink: 0;
  width: 108px;
  height: 108px;
  margin-right: 12px;
  border: 2px solid rgba(194, 72, 62, 0.75);
  border-radius: 50%;
  outline: 1px solid rgba(194, 72, 62, 0.45);
  outline-offset: 3px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  color: rgba(194, 72, 62, 0.85);
  font-family: var(--hand);
  transform: rotate(-10deg);
  opacity: 0.9;
}

.stamp-month,
.stamp-week {
  font-size: 13px;
  letter-spacing: 0.1em;
}

.stamp-day {
  font-family: Georgia, "Times New Roman", serif;
  font-size: 38px;
  line-height: 1.05;
}

/* ============ 布局 ============ */
.layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 300px;
  gap: 40px;
  align-items: start;
}

/* ============ 本子 ============ */
.notebook {
  position: relative;
  padding-top: 30px;
}

.index-tabs {
  position: absolute;
  top: 0;
  right: 24px;
  display: flex;
  gap: 6px;
}

.index-tab {
  display: block;
  padding: 6px 14px 12px;
  border-radius: 6px 6px 0 0;
  font-family: var(--hand);
  font-size: 14px;
  color: var(--ink);
  text-decoration: none;
  transform: translateY(4px);
  transition: transform 0.15s ease;
}

.index-tab:hover {
  transform: translateY(0);
}

.tab-yellow { background: #f6e3a1; }
.tab-green { background: #c7e2cf; }
.tab-pink { background: #f3cccc; }
.tab-blue { background: #c9dbeb; }

.page {
  position: relative;
  z-index: 1;
  padding: 28px 32px 32px 64px;
  background: var(--paper);
  border: 1px solid var(--rule);
  border-radius: 2px 6px 6px 2px;
  box-shadow: 0 1px 2px rgba(60, 50, 30, 0.06), 0 12px 28px -18px rgba(60, 50, 30, 0.35);
}

/* 左侧装订孔 */
.page::before {
  content: "";
  position: absolute;
  top: 18px;
  bottom: 18px;
  left: 16px;
  width: 14px;
  background-image: radial-gradient(circle at 7px 7px, var(--desk) 5px, rgba(120, 104, 80, 0.25) 5.5px, transparent 6.5px);
  background-size: 14px 44px;
}

/* 页边红线 */
.page::after {
  content: "";
  position: absolute;
  top: 0;
  bottom: 0;
  left: 46px;
  width: 1px;
  background: var(--margin-red);
  opacity: 0.6;
}

.page-head {
  padding-bottom: 6px;
}

.search {
  display: flex;
  align-items: center;
  gap: 10px;
  border-bottom: 1px solid var(--rule-strong, #d6ccb8);
  transition: border-color 0.15s;
}

.search:focus-within {
  border-bottom-color: var(--ink);
}

.search-icon {
  width: 17px;
  height: 17px;
  flex-shrink: 0;
  fill: none;
  stroke: var(--muted);
  stroke-width: 1.8;
  stroke-linecap: round;
}

.search input {
  flex: 1;
  min-width: 0;
  padding: 10px 0;
  border: none;
  outline: none;
  background: transparent;
  font-size: 15px;
  color: var(--pen);
}

.search input::placeholder {
  color: #a39c90;
}

.search input::-webkit-search-cancel-button {
  display: none;
}

.search-clear {
  border: none;
  background: none;
  padding: 0;
  font-size: 18px;
  line-height: 1;
  color: var(--muted);
  cursor: pointer;
}

/* ============ 一篇日记 ============ */
.entries {
  list-style: none;
  margin: 0;
  padding: 0;
}

.entry {
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr) auto;
  gap: 20px;
  align-items: start;
  padding: 26px 0;
  border-bottom: 1px dashed var(--rule);
  cursor: pointer;
}

.entry:last-child {
  border-bottom: none;
}

.entry-date {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-top: 2px;
  color: var(--ink-soft);
}

.entry-md {
  font-size: 17px;
  color: var(--ink);
}

.entry-week {
  font-size: 13px;
  color: var(--muted);
}

.entry-title {
  margin: 0;
  font-size: 19px;
  font-weight: 600;
  line-height: 1.5;
}

/* 荧光笔划过标题 */
.entry-title a {
  color: var(--ink);
  text-decoration: none;
  background-image: linear-gradient(transparent 58%, rgba(250, 216, 96, 0.7) 58%, rgba(250, 216, 96, 0.7) 92%, transparent 92%);
  background-size: 0 100%;
  background-repeat: no-repeat;
  transition: background-size 0.35s ease;
  -webkit-box-decoration-break: clone;
  box-decoration-break: clone;
}

.entry:hover .entry-title a {
  background-size: 100% 100%;
}

.entry-excerpt {
  margin: 8px 0 0;
  font-size: 14px;
  line-height: 1.8;
  color: var(--ink-soft);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}

.meta-author {
  color: inherit;
  text-decoration: none;
}

.meta-author:hover {
  color: var(--j-pen);
  text-decoration: underline;
}

.entry-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 12px;
  font-size: 12px;
  color: var(--muted);
}

.meta-avatar {
  flex-shrink: 0;
  font-size: 11px;
  background: #ece4d3;
  color: var(--ink-soft);
}

.meta-dot {
  color: #c9c1b3;
}

/* 拍立得配图 */
.polaroid {
  position: relative;
  margin: 2px 4px 0 0;
  padding: 6px 6px 18px;
  background: #fff;
  box-shadow: 0 1px 3px rgba(60, 50, 30, 0.18);
  transition: transform 0.2s ease;
}

.polaroid img {
  display: block;
  width: 132px;
  height: 92px;
  object-fit: cover;
  background: #efe9dd;
}

.tilt-right { transform: rotate(2deg); }
.tilt-left { transform: rotate(-2deg); }

.entry:hover .polaroid {
  transform: rotate(0deg);
}

.tape-photo {
  top: -9px;
  left: 50%;
  width: 56px;
  height: 18px;
  margin-left: -28px;
  background: var(--tape-pink);
  transform: rotate(-4deg);
}

.tilt-left .tape-photo {
  background: var(--tape-green);
  transform: rotate(5deg);
}

/* 加载占位 */
.ghost-entry {
  display: grid;
  grid-template-columns: 96px 1fr;
  gap: 20px;
  padding: 26px 0;
  border-bottom: 1px dashed var(--rule);
}

.ghost-lines {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.ghost {
  display: block;
  height: 12px;
  border-radius: 3px;
  background: #f1ebdf;
  animation: fade 1.4s ease-in-out infinite;
}

.ghost-date { width: 60px; height: 16px; }
.ghost-title { width: 55%; height: 18px; }
.ghost-short { width: 30%; }

@keyframes fade {
  50% { opacity: 0.45; }
}

.page-empty {
  padding: 56px 0 24px;
  text-align: center;
  font-size: 17px;
  color: var(--muted);
}

.page-empty p {
  margin: 0 0 14px;
}

.page-foot {
  padding-top: 24px;
  text-align: center;
  min-height: 24px;
}

.foot-text {
  font-size: 15px;
  color: var(--muted);
}

.paper-button {
  position: relative;
  padding: 8px 26px 8px 22px;
  border: 1px solid var(--rule);
  background: #fbf6ea;
  font-family: var(--hand);
  font-size: 15px;
  color: var(--ink);
  cursor: pointer;
  /* 右上角折页 */
  clip-path: polygon(0 0, calc(100% - 10px) 0, 100% 10px, 100% 100%, 0 100%);
  transition: background-color 0.15s;
}

.paper-button::after {
  content: "";
  position: absolute;
  top: 0;
  right: 0;
  width: 10px;
  height: 10px;
  background: linear-gradient(225deg, transparent 50%, #e9e0cc 50%);
}

.paper-button:hover {
  background: #f6edd8;
}

/* ============ 侧栏 ============ */
.sidebar {
  display: flex;
  flex-direction: column;
  gap: 36px;
  padding-top: 30px;
}

.sticky-note {
  position: relative;
  padding: 26px 22px 18px;
  background: #fbf0b4;
  box-shadow: 0 1px 2px rgba(60, 50, 30, 0.1), 0 10px 18px -12px rgba(60, 50, 30, 0.4);
  transform: rotate(1.2deg);
}

.tape-note {
  top: -11px;
  left: 50%;
  margin-left: -42px;
  background: rgba(255, 255, 255, 0.55);
  transform: rotate(-3deg);
}

.note-title,
.card-title {
  margin: 0 0 10px;
  font-size: 20px;
}

.hot-list,
.author-list,
.file-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.hot-item {
  display: flex;
  gap: 8px;
  padding: 9px 0;
  border-bottom: 1px solid rgba(160, 135, 60, 0.18);
  cursor: pointer;
}

.hot-item:last-child {
  border-bottom: none;
}

.hot-no {
  flex-shrink: 0;
  width: 22px;
  font-size: 17px;
  line-height: 1.35;
  color: #a2802a;
}

.hot-body {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.hot-title {
  font-size: 14px;
  line-height: 1.55;
  color: var(--ink);
  text-decoration: none;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}

.hot-item:hover .hot-title {
  text-decoration: underline;
  text-decoration-color: var(--pen);
  text-underline-offset: 3px;
}

.hot-meta {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  color: #8b7d55;
  white-space: nowrap;
  overflow: hidden;
}

.hot-meta > span {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}

.hot-author {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.card {
  position: relative;
  padding: 20px 22px 14px;
  background: var(--paper);
  border: 1px solid var(--rule);
  box-shadow: 0 1px 2px rgba(60, 50, 30, 0.06);
}

.author {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px dashed var(--rule);
  cursor: pointer;
}

.author:last-child {
  border-bottom: none;
}

.author-avatar {
  flex-shrink: 0;
  background: #ece4d3;
  color: var(--ink-soft);
  border: 2px solid #fff;
  box-shadow: 0 0 0 1px var(--rule);
}

.author-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-width: 0;
}

.author-name {
  font-size: 14px;
  font-weight: 600;
}

.author:hover .author-name {
  color: var(--pen);
}

.author-remark {
  font-size: 12px;
  color: var(--muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.author-count {
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  font-size: 12px;
  color: var(--muted);
}

.side-footer {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 4px 0 12px;
  font-size: 15px;
  color: var(--muted);
}

.side-footer small {
  font-family: var(--j-sans);
  font-size: 12px;
  color: #b5aea2;
}

/* 牛皮纸资料袋 */
.envelope {
  background: #e7d6b5;
  border-color: #d8c49d;
}

.envelope::before {
  content: "";
  position: absolute;
  top: 8px;
  left: 10px;
  right: 10px;
  border-top: 1px dashed rgba(110, 85, 40, 0.35);
}

.envelope .card-title {
  margin-top: 6px;
}

.file {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
  padding: 8px 10px;
  background: #fffaf0;
  font-size: 13px;
  box-shadow: 0 1px 1px rgba(110, 85, 40, 0.15);
  cursor: pointer;
  transition: transform 0.15s ease;
}

.file:hover {
  transform: translateX(3px);
}

.file-ext {
  flex-shrink: 0;
  min-width: 38px;
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.04em;
  color: #8a6a32;
}

.file-name {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.file-count {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--muted);
}

/* ============ 标签 ============ */
.tag-filter {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 14px;
}

.tag-count {
  margin-left: 4px;
  font-size: 11px;
  color: var(--muted);
}

.filter-banner {
  margin: 12px 0 0;
  font-size: 13px;
  color: var(--muted);
}

.filter-banner strong {
  color: var(--j-stamp);
  font-weight: normal;
}

.filter-banner a {
  color: var(--j-pen);
  text-decoration: none;
}

.filter-banner a:hover {
  text-decoration: underline;
}

.entry-meta {
  flex-wrap: wrap;
}

.entry-tags {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-left: 6px;
}

.entry-tag {
  padding: 0 6px;
  font-size: 12px;
  line-height: 1.6;
}

.tag-cloud {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 6px 12px;
}

.cloud-tag {
  font-family: var(--j-hand);
  color: var(--j-pen);
  line-height: 1.5;
  text-decoration: none;
}

.cloud-tag:hover {
  color: var(--j-stamp);
  text-decoration: underline;
}

/* ============ 系列 ============ */
.entry-series {
  margin-left: 6px;
  color: var(--j-stamp);
  text-decoration: none;
  white-space: nowrap;
}

.entry-series:hover {
  text-decoration: underline;
}

.series-side-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.series-side-link {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 0;
  border-top: 1px dashed var(--j-rule);
  color: inherit;
  text-decoration: none;
}

.series-side-list li:first-child .series-side-link {
  border-top: none;
}

.series-side-title {
  font-size: 14px;
  color: var(--j-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.series-side-link:hover .series-side-title {
  color: var(--j-pen);
  text-decoration: underline;
}

.series-side-meta {
  font-size: 12px;
  color: var(--muted);
}

.series-side-more {
  display: inline-block;
  margin-top: 8px;
  font-size: 13px;
  color: var(--j-pen);
  text-decoration: none;
}

/* ============ 响应式 ============ */
@media (max-width: 960px) {
  .layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .sidebar {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: 28px;
    padding-top: 8px;
  }
}

@media (max-width: 640px) {
  .desk-inner {
    padding: 24px 16px 0;
  }

  .cover {
    margin-bottom: 28px;
  }

  .cover-label {
    padding: 22px 20px 18px;
    transform: none;
  }

  .cover-title {
    font-size: 27px;
  }

  .date-stamp {
    display: none;
  }

  .index-tabs {
    right: 8px;
    gap: 4px;
  }

  .index-tab {
    padding: 5px 9px 11px;
    font-size: 13px;
  }

  .page {
    padding: 20px 16px 24px 40px;
  }

  .page::before {
    left: 8px;
  }

  .page::after {
    left: 30px;
  }

  .entry {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 6px 14px;
    padding: 20px 0;
  }

  .entry-date {
    grid-column: 1 / -1;
    flex-direction: row;
    align-items: baseline;
    gap: 8px;
  }

  .entry-title {
    font-size: 17px;
  }

  /* 手机上标签筛选横向滑动，不占好几行 */
  .tag-filter {
    flex-wrap: nowrap;
    overflow-x: auto;
    padding-bottom: 4px;
    scrollbar-width: none;
  }

  .tag-filter::-webkit-scrollbar {
    display: none;
  }

  .tag-filter .j-tag {
    flex-shrink: 0;
  }

  .polaroid {
    padding: 4px 4px 12px;
  }

  .polaroid img {
    width: 84px;
    height: 64px;
  }

  .ghost-entry {
    grid-template-columns: 1fr;
  }

  .sticky-note {
    transform: none;
  }
}
</style>
