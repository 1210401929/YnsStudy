// 仅处理本站上传的原图，不改动外链、带签名的地址或预览数据。
export function thumbnail(src, width) {
  if (typeof src !== 'string' || !/\.(?:jpe?g|png|webp)$/i.test(src) || /[?#]/.test(src)) return src
  const path = src.startsWith(window.location.origin + '/') ? src.slice(window.location.origin.length) : src
  return /^\/(?:api\/)?uploadFile\//.test(path) ? `${src}?thumb=${width}` : src
}
