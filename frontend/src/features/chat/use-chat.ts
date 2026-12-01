import { useEffect, useMemo } from 'react'
import { useLocation } from 'react-router'
import { useBusinessModule } from '@/hooks/use-business-module'
import { useConnectionStore } from '@/stores/connection-store'
import { useChatSettingsStore } from '@/stores/chat-settings-store'
import { EMPTY_CHAT, useChatStore } from '@/stores/chat-store'
import { resolveChatUrl } from './config'
import { clearChat, retryChat, sendChat, stopChat } from './chat-controller'

export function useChat() {
  const apiBase = useConnectionStore((s) => s.apiBase)
  const shopId = useConnectionStore((s) => s.shopId)
  const endpoint = useChatSettingsStore((s) => s.endpoint)
  const connect = useChatSettingsStore((s) => s.connectTimeoutSeconds)
  const idle = useChatSettingsStore((s) => s.idleTimeoutSeconds)
  const module = useBusinessModule()
  const { pathname } = useLocation()
  const config = useMemo(() => {
    try {
      return {
        url: resolveChatUrl(endpoint, apiBase, shopId, window.location.origin),
        error: undefined,
      }
    } catch (error) {
      return { url: '', error: error instanceof Error ? error.message : '聊天接口地址无效。' }
    }
  }, [apiBase, endpoint, shopId])
  const scope = JSON.stringify([apiBase, shopId, config.url || endpoint])
  const value = useChatStore((s) => s.sessions[scope] ?? EMPTY_CHAT)
  useEffect(() => {
    const stop = () => stopChat(scope)
    window.addEventListener('pagehide', stop)
    return () => {
      window.removeEventListener('pagehide', stop)
      stop()
    }
  }, [scope])
  return {
    ...value,
    scope,
    busy: !!value.activeMessageId,
    configurationError: config.error,
    setDraft: (draft: string) =>
      useChatStore.getState().update(scope, (previous) => ({ ...previous, draft })),
    clearInvestigation: () =>
      useChatStore.getState().update(scope, (previous) => ({ ...previous, draftInvestigation: undefined })),
    send: () =>
      !config.error &&
      sendChat(
        scope,
        { url: config.url, connectTimeoutMs: connect * 1000, idleTimeoutMs: idle * 1000 },
        { shop_id: shopId, module: module?.id ?? 'workspace', path: pathname },
        module?.label ?? '工作空间',
      ),
    stop: () => stopChat(scope),
    retry: () => retryChat(scope),
    clear: () => clearChat(scope),
  }
}
