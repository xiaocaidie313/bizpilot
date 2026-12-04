import { create } from 'zustand'
import type { ChatSession } from '@/features/chat/types'
export const EMPTY_CHAT: ChatSession = { draft: '', messages: [] }
interface ChatState { sessions: Record<string, ChatSession>; historyRevision: number; refreshHistory: () => void; update: (scope: string, change: (v: ChatSession) => ChatSession) => void; reset: (scope: string) => void }
export const useChatStore = create<ChatState>(set => ({ sessions: {}, historyRevision: 0, refreshHistory: () => set(s => ({ historyRevision: s.historyRevision + 1 })), update: (scope, change) => set(s => ({ sessions: { ...s.sessions, [scope]: change(s.sessions[scope] ?? EMPTY_CHAT) } })), reset: scope => set(s => ({ sessions: { ...s.sessions, [scope]: { draft: '', messages: [] } } })) }))
const selectedKey = 'bizpilot-active-conversation-v1'
export function rememberedConversation(scope: string): number | undefined { try { const id = Number(JSON.parse(localStorage.getItem(selectedKey) ?? '{}')[scope]); return Number.isSafeInteger(id) && id > 0 ? id : undefined } catch { return undefined } }
// Persist only the selected server ID; messages and traces are restored from PostgreSQL.
export function rememberConversation(scope: string, id?: number) { try { const values = JSON.parse(localStorage.getItem(selectedKey) ?? '{}'); if (id) values[scope] = id; else delete values[scope]; localStorage.setItem(selectedKey, JSON.stringify(values)) } catch { /* server history remains available */ } }
