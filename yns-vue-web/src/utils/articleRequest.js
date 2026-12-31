import { sendAxiosRequest } from './common.js'

// 直达详情页时正文与路由组件并行下载，只复用一次，后续阅读仍正常计数。
let initialRequest

function requestArticle(blogId) {
  return sendAxiosRequest('/blog-api/blog/getBlog', { blogId }).catch(() => null)
}

export function preloadArticle(blogId) {
  initialRequest = { blogId, promise: requestArticle(blogId) }
}

export function loadArticle(blogId) {
  const pending = initialRequest
  initialRequest = undefined
  return pending?.blogId === blogId ? pending.promise : requestArticle(blogId)
}
