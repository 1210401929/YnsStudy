import { sendAxiosRequest } from './common.js'

// 直达时与路由并行校验首屏正文，只复用一次，后续阅读仍正常计数。
let initialRequest

async function readInitialBody(blogId) {
  const node = document.querySelector('#app > #yns-article-body')
  if (!node) return
  try {
    const { id, parts } = JSON.parse(node.textContent)
    const root = document.querySelector('#app .seo-article-content')
    if (id !== String(blogId) || !root || !window.crypto?.subtle) return
    let text
    if (parts) {
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
      const nodes = []
      while (walker.nextNode()) nodes.push(walker.currentNode.data)
      text = parts.map(part => typeof part === 'number' ? nodes[part] : part).join('')
    } else {
      text = root.innerHTML
    }
    // DOM 被扩展改写、浏览器规范化标签或文章刚更新时，服务端自动返回完整原文。
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text))
    const version = Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join('')
    return { version, text }
  } catch {
    // 缺少预渲染数据时按原接口读取全文。
  } finally {
    node.remove()
  }
}

async function requestArticle(blogId, initial) {
  const body = { blogId }
  if (initial) body.bodyVersion = initial.version
  const response = await sendAxiosRequest('/blog-api/blog/getBlog', body).catch(() => null)
  const article = response?.result?.[0]
  if (initial && article?.BODY_UNCHANGED && String(article.GUID) === String(blogId)) {
    article.MAINTEXT = initial.text
    delete article.BODY_UNCHANGED
  }
  return response
}

export function preloadArticle(blogId) {
  initialRequest = { blogId, promise: readInitialBody(blogId).then(body => requestArticle(blogId, body)) }
}

export function loadArticle(blogId) {
  const pending = initialRequest
  initialRequest = undefined
  return pending?.blogId === blogId ? pending.promise : requestArticle(blogId)
}
