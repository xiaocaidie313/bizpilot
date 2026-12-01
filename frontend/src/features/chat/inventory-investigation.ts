import type { InventorySignal } from '@/api/types'
import { useChatSettingsStore } from '@/stores/chat-settings-store'
import { EMPTY_CHAT, useChatStore } from '@/stores/chat-store'
import { useConnectionStore } from '@/stores/connection-store'
import { useWorkspaceStore } from '@/stores/workspace-store'
import { resolveChatUrl } from './config'

// Preparing an investigation never starts a request. The user presses Send.
export function prepareInventoryInvestigation(signal: InventorySignal) {
  const { apiBase, shopId } = useConnectionStore.getState()
  const { endpoint } = useChatSettingsStore.getState()
  const url = resolveChatUrl(endpoint, apiBase, shopId, window.location.origin)
  const scope = JSON.stringify([apiBase, shopId, url])
  const current = useChatStore.getState().sessions[scope] ?? EMPTY_CHAT
  if (current.draft.trim()) {
    throw new Error('助手中已有未发送草稿，请先处理草稿，再选择库存调查。')
  }
  useChatStore.getState().update(scope, (previous) => ({
    ...previous,
    draft: `请查看商品“${signal.product_title}”（#${signal.product_id}）的最新库存，结合近期销量判断这个${signal.kind === 'out_of_stock' ? '缺货' : '低库存'}信号是否仍需关注，并给出依据和建议。`,
    draftInvestigation: {
      context: { product_id: signal.product_id, kind: signal.kind, threshold: signal.threshold },
      productTitle: signal.product_title,
    },
  }))
  useWorkspaceStore.getState().setChatOpen(true)
}
