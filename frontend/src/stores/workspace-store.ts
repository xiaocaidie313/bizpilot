import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { ModuleId } from '@/config/navigation'

export const CHAT_MIN_WIDTH = 320
export const CHAT_DEFAULT_WIDTH = 380
export const CONTENT_MIN_WIDTH = 420

interface WorkspaceState {
  activeModule: ModuleId
  sidebarCollapsed: boolean
  chatOpen: boolean
  chatWidth: number
  chatDraft: string
  setActiveModule: (module: ModuleId) => void
  toggleSidebar: () => void
  setChatOpen: (open: boolean) => void
  setChatWidth: (width: number) => void
  setChatDraft: (draft: string) => void
  resetLayout: () => void
}

export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set) => ({
      activeModule: 'overview',
      sidebarCollapsed: false,
      // Every fresh visit starts with chat closed; only layout preferences persist.
      chatOpen: false,
      chatWidth: CHAT_DEFAULT_WIDTH,
      chatDraft: '',
      setActiveModule: (activeModule) => set({ activeModule }),
      toggleSidebar: () => set((state) => ({ sidebarCollapsed: !state.sidebarCollapsed })),
      setChatOpen: (chatOpen) => set({ chatOpen }),
      setChatWidth: (width) => set({ chatWidth: Math.max(CHAT_MIN_WIDTH, Math.round(width)) }),
      setChatDraft: (chatDraft) => set({ chatDraft }),
      resetLayout: () =>
        set({ sidebarCollapsed: false, chatWidth: CHAT_DEFAULT_WIDTH, chatOpen: false }),
    }),
    {
      name: 'bizpilot-layout-v1',
      partialize: ({ sidebarCollapsed, chatWidth }) => ({ sidebarCollapsed, chatWidth }),
      merge: (persisted, current) => {
        const saved = persisted as Partial<WorkspaceState> | undefined
        return {
          ...current,
          sidebarCollapsed:
            typeof saved?.sidebarCollapsed === 'boolean' ? saved.sidebarCollapsed : false,
          chatWidth:
            typeof saved?.chatWidth === 'number' && Number.isFinite(saved.chatWidth)
              ? Math.min(900, Math.max(CHAT_MIN_WIDTH, saved.chatWidth))
              : CHAT_DEFAULT_WIDTH,
        }
      },
    },
  ),
)
