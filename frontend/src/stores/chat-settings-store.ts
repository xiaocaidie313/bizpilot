import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import { DEFAULT_CHAT_ENDPOINT, validateChatTimeout } from '@/features/chat/config'

interface ChatSettings {
  endpoint: string
  connectTimeoutSeconds: number
  idleTimeoutSeconds: number
  save: (
    values: Pick<ChatSettings, 'endpoint' | 'connectTimeoutSeconds' | 'idleTimeoutSeconds'>,
  ) => void
}
const defaults = {
  endpoint: import.meta.env.VITE_CHAT_STREAM_PATH || DEFAULT_CHAT_ENDPOINT,
  connectTimeoutSeconds: 20,
  idleTimeoutSeconds: 60,
}
export const useChatSettingsStore = create<ChatSettings>()(
  persist(
    (set) => ({
      ...defaults,
      save: (values) =>
        set({
          endpoint: values.endpoint.trim() === 'shops/{shop_id}/chat/stream' ? DEFAULT_CHAT_ENDPOINT : values.endpoint.trim(),
          connectTimeoutSeconds: validateChatTimeout(values.connectTimeoutSeconds),
          idleTimeoutSeconds: validateChatTimeout(values.idleTimeoutSeconds),
        }),
    }),
    {
      name: 'bizpilot-chat-settings-v1',
      partialize: ({ endpoint, connectTimeoutSeconds, idleTimeoutSeconds }) => ({
        endpoint,
        connectTimeoutSeconds,
        idleTimeoutSeconds,
      }),
      merge: (saved, current) => {
        const value = saved as Partial<ChatSettings> | undefined
        return {
          ...current,
          endpoint:
            typeof value?.endpoint === 'string' && value.endpoint.trim()
              ? value.endpoint.trim() === 'shops/{shop_id}/chat/stream' ? DEFAULT_CHAT_ENDPOINT : value.endpoint.trim()
              : defaults.endpoint,
          connectTimeoutSeconds:
            Number.isInteger(value?.connectTimeoutSeconds) &&
            Number(value?.connectTimeoutSeconds) >= 5 &&
            Number(value?.connectTimeoutSeconds) <= 600
              ? Number(value?.connectTimeoutSeconds)
              : defaults.connectTimeoutSeconds,
          idleTimeoutSeconds:
            Number.isInteger(value?.idleTimeoutSeconds) &&
            Number(value?.idleTimeoutSeconds) >= 5 &&
            Number(value?.idleTimeoutSeconds) <= 600
              ? Number(value?.idleTimeoutSeconds)
              : defaults.idleTimeoutSeconds,
        }
      },
    },
  ),
)
