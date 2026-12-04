export const DEFAULT_CHAT_ENDPOINT = 'shops/{shop_id}/conversations/{conversation_id}/chat'
export function resolveChatUrl(endpoint: string, apiBase: string, shopId: number, origin: string, conversationId?: number) {
  const path = endpoint.trim().replaceAll('{shop_id}', encodeURIComponent(String(shopId))).replaceAll('{conversation_id}', encodeURIComponent(String(conversationId ?? 0)))
  if (!path) throw new Error('请填写聊天接口地址。')
  if (/^[a-z][a-z\d+.-]*:/i.test(path) && !/^https?:\/\//i.test(path))
    throw new Error('聊天接口只支持 HTTP 或 HTTPS。')
  const address =
    /^https?:\/\//i.test(path) || path.startsWith('/')
      ? path
      : `${apiBase.replace(/\/+$/, '')}/${path}`
  let url: URL
  try {
    url = new URL(address, origin)
  } catch {
    throw new Error('聊天接口地址无效。')
  }
  if (!['http:', 'https:'].includes(url.protocol) || url.hash || url.username || url.password) {
    throw new Error('请使用 HTTP / HTTPS 地址或接口相对路径，不包含锚点或用户名密码。')
  }
  return url.toString()
}
export function validateChatTimeout(value: number) {
  if (!Number.isInteger(value) || value < 5 || value > 600)
    throw new Error('超时请填写 5～600 秒的整数。')
  return value
}
