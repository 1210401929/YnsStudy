import './css/main-css/main.css'
import App from './App.vue'
import router from './router'
import 'element-plus/es/components/base/style/css'
import 'element-plus/es/components/message/style/css'
import 'element-plus/es/components/message-box/style/css'
import 'element-plus/es/components/loading/style/css'
// 手账风格公共样式，放在 Element Plus 之后以覆盖其主题变量
import './css/journal.css'
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createHead } from '@vueuse/head'
import { provideGlobalConfig } from 'element-plus'
import { removeStaticSeoTags } from './utils/seo.js'
import { preloadArticle } from './utils/articleRequest.js'

// 字体声明独立缓存，不阻塞应用挂载。保留原字体的 unicode-range 和 swap。
import('lxgw-wenkai-screen-webfont/lxgwwenkaigbscreen.css').catch(console.warn)

const app = createApp(App);

app.use(router);
app.use(createPinia());
app.use(createHead());
const initialRoute = router.resolve(window.location.pathname);
if (initialRoute.name === 'oneBlog' && initialRoute.params.g) {
    preloadArticle(initialRoute.params.g);
}
// Element Plus 组件由 vite 按需引入，这里只保留原来的全局尺寸和层级配置
provideGlobalConfig({ size: 'small', zIndex: 3000 }, app, true);

// 等首个路由的懒加载组件就绪后再挂载，避免服务端输出的正文被清空后出现一段白屏
router.isReady().then(() => {
    removeStaticSeoTags();
    app.mount('#app');
});
