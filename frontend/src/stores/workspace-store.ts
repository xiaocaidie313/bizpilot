import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export const CHAT_MIN_WIDTH = 320 //聊天窗口最小宽度
export const CHAT_DEFAULT_WIDTH = 480 //聊天窗口默认宽度
export const CONTENT_MIN_WIDTH = 420 //中间内容最小宽度

interface WorkspaceState {
  sidebarCollapsed: boolean //侧边栏是否折叠
  chatExpanded: boolean
  setChatExpanded: (expanded: boolean) => void
  chatOpen: boolean //聊天窗口是否打开
  chatWidth: number //聊天窗口宽度
  chatDraft: string //聊天窗口草稿
  toggleSidebar: () => void //切换侧边栏折叠状态
  setChatOpen: (open: boolean) => void //设置聊天窗口打开状态
  setChatWidth: (width: number) => void //设置聊天窗口宽度
  setChatDraft: (draft: string) => void
  resetLayout: () => void //重置布局
}

export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set) => ({
      sidebarCollapsed: false,
      // Every fresh visit starts with chat closed; only layout preferences persist.
      chatOpen: false,
      chatExpanded: false,
      setChatExpanded: (chatExpanded) => set({ chatExpanded }),
      chatWidth: CHAT_DEFAULT_WIDTH,
      chatDraft: '',
      toggleSidebar: () => set((state) => ({ sidebarCollapsed: !state.sidebarCollapsed })),
      setChatOpen: (chatOpen) => set(state => ({ chatOpen, chatExpanded: chatOpen && state.chatExpanded })),
      setChatWidth: (width) => set({ chatWidth: Math.max(CHAT_MIN_WIDTH, Math.round(width)) }),
      setChatDraft: (chatDraft) => set({ chatDraft }),
      resetLayout: () =>
        set({ sidebarCollapsed: false, chatWidth: CHAT_DEFAULT_WIDTH, chatOpen: false, chatExpanded: false }),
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
