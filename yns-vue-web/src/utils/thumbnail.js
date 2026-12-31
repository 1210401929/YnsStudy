// 仅处理本站上传的原图，不改动外链、带签名的地址或预览数据。
export function thumbnail(src, width) {
  if (typeof src !== 'string' || !/\.(?:jpe?g|png|webp)$/i.test(src) || /[?#]/.test(src)) return src
  const path = src.startsWith(window.location.origin + '/') ? src.slice(window.location.origin.length) : src
  if (!/^\/(?:api\/)?uploadFile\//.test(path)) return src
  // 原图回退也带一年 immutable 缓存。只更新头像变体，不影响文章配图。
  const version = path.includes('/uploadFile/userAvatar/') ? '&v=2' : ''
  return `${src}?thumb=${width}${version}`
}
