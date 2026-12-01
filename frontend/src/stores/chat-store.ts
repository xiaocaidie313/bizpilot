import { create } from 'zustand'
import type { ChatSession } from '@/features/chat/types'

export const EMPTY_CHAT: ChatSession = { draft: '', messages: [] }
interface ChatState {
  sessions: Record<string, ChatSession>
  update: (scope: string, change: (session: ChatSession) => ChatSession) => void
  reset: (scope: string) => void
}

// Conversations and drafts stay in memory; only connection settings are persisted.
export const useChatStore = create<ChatState>((set) => ({
  sessions: {},
  update: (scope, change) =>
    set((state) => ({
      sessions: { ...state.sessions, [scope]: change(state.sessions[scope] ?? EMPTY_CHAT) },
    })),
  reset: (scope) =>
    set((state) => ({ sessions: { ...state.sessions, [scope]: { draft: '', messages: [] } } })),
}))
