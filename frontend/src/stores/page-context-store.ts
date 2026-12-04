import { create } from 'zustand'
import type { ChatContext } from '@/features/chat/types'
interface PageContextState { contexts: Record<string, Partial<ChatContext>>; set: (scope: string, value?: Partial<ChatContext>) => void }
export const usePageContextStore = create<PageContextState>(set => ({ contexts: {}, set: (scope, value) => set(s => { const contexts = { ...s.contexts }; if (value) contexts[scope] = value; else delete contexts[scope]; return { contexts } }) }))
