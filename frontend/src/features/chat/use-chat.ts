import { useEffect, useMemo } from 'react'
import { useLocation } from 'react-router'
import { useBusinessModule } from '@/hooks/use-business-module'
import { useConnectionStore } from '@/stores/connection-store'
import { useChatSettingsStore } from '@/stores/chat-settings-store'
import { EMPTY_CHAT, rememberedConversation, useChatStore } from '@/stores/chat-store'
import { usePageContextStore } from '@/stores/page-context-store'
import { resolveChatUrl } from './config'
import { clearChat, loadConversation, retryChat, sendChat, stopChat } from './chat-controller'
import type { ChatContext } from './types'

export function useChat() {
  const apiBase = useConnectionStore(s => s.apiBase); const shopId = useConnectionStore(s => s.shopId)
  const endpoint = useChatSettingsStore(s => s.endpoint); const connect = useChatSettingsStore(s => s.connectTimeoutSeconds); const idle = useChatSettingsStore(s => s.idleTimeoutSeconds)
  const module = useBusinessModule(); const { pathname, search } = useLocation()
  const scope = JSON.stringify([apiBase, shopId, endpoint]); const value = useChatStore(s => s.sessions[scope] ?? EMPTY_CHAT)
  const pageExtra = usePageContextStore(s => s.contexts[`${shopId}:${pathname}`])
  const config = useMemo(() => { try { return { url: resolveChatUrl(endpoint, apiBase, shopId, window.location.origin, Number(value.conversationId) || undefined), error: undefined } } catch (e) { return { url: '', error: e instanceof Error ? e.message : '聊天接口地址无效' } } }, [apiBase, endpoint, shopId, value.conversationId])
  useEffect(() => {
    const stored = rememberedConversation(scope)
    if (stored && !useChatStore.getState().sessions[scope]?.conversationId) void loadConversation(scope, shopId, stored)
    const stop = () => stopChat(scope); window.addEventListener('pagehide', stop)
    return () => { window.removeEventListener('pagehide', stop); if (useChatStore.getState().sessions[scope]?.activeMessageId) stop() }
  }, [scope, shopId])
  useEffect(() => {
    if (!value.activeRunId || value.activeMessageId || !value.conversationId) return
    const timer = window.setInterval(() => void loadConversation(scope, shopId, Number(value.conversationId)), 2000)
    return () => window.clearInterval(timer)
  }, [scope, shopId, value.activeRunId, value.activeMessageId, value.conversationId])
  const params = new URLSearchParams(search); const id = (key: string) => { const n = Number(params.get(key)); return Number.isSafeInteger(n) && n > 0 ? n : undefined }
  const context: ChatContext = { ...pageExtra, shop_id: shopId, module: module?.id ?? 'workspace', path: pathname, selected_product_id: id('product_id') ?? pageExtra?.selected_product_id, selected_opportunity_id: id('opportunity_id'), selected_task_id: id('task_id'), filters: { ...pageExtra?.filters, ...Object.fromEntries(params.entries()) } }
  const request = { url: config.url, connectTimeoutMs: connect * 1000, idleTimeoutMs: idle * 1000 }
  return { ...value, scope, busy: !!value.activeMessageId || !!value.activeRunId, configurationError: config.error,
    setDraft: (draft: string) => useChatStore.getState().update(scope, v => ({ ...v, draft })),
    clearInvestigation: () => useChatStore.getState().update(scope, v => ({ ...v, draftInvestigation: undefined, draftOpportunity: undefined })),
    send: () => !config.error && sendChat(scope, request, context, module?.label ?? '工作空间'),
    stop: () => stopChat(scope), retry: () => retryChat(scope, request, context), clear: () => clearChat(scope),
    selectConversation: (id: number) => { stopChat(scope); useChatStore.getState().reset(scope); void loadConversation(scope, shopId, id) },
    loadOlder: () => value.conversationId && loadConversation(scope, shopId, Number(value.conversationId), true),
    reloadHistory: () => value.conversationId && loadConversation(scope, shopId, Number(value.conversationId)),
  }
}
