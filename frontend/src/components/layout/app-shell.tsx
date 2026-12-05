import { useCallback, useEffect, useRef, useState } from 'react'
import { Outlet, useLocation } from 'react-router'
import { ChevronRight, CircleHelp, PanelRightClose, PanelRightOpen } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Sidebar } from './sidebar'
import { ChatPanel } from './chat-panel'
import { useBusinessModule } from '@/hooks/use-business-module'
import { useElementWidth } from '@/hooks/use-element-width'
import { CHAT_MIN_WIDTH, CONTENT_MIN_WIDTH, useWorkspaceStore } from '@/stores/workspace-store'
import { cn } from '@/lib/utils'
import { ConnectionStatus } from '@/components/business/workspace-data'
import { useConnectionStore } from '@/stores/connection-store'

export function AppShell() {
  const shopId = useConnectionStore((s) => s.shopId)
  const { pathname } = useLocation()
  const module = useBusinessModule()
  const PageIcon = module?.icon ?? CircleHelp
  const pageTitle = module?.label ?? '页面未找到'
  const mainRef = useRef<HTMLElement>(null)
  const chatOpen = useWorkspaceStore((s) => s.chatOpen)
  const expanded = useWorkspaceStore((s) => s.chatExpanded)
  const setExpanded = useWorkspaceStore((s) => s.setChatExpanded)
  const chatWidth = useWorkspaceStore((s) => s.chatWidth)
  const setChatOpen = useWorkspaceStore((s) => s.setChatOpen)
  const [resizing, setResizing] = useState(false)
  const [showHelp, setShowHelp] = useState(false)
  const startResizing = useCallback(() => setResizing(true), [])
  const stopResizing = useCallback(() => setResizing(false), [])
  const { ref, width } = useElementWidth<HTMLDivElement>()
  const compact = width > 0 && width < CONTENT_MIN_WIDTH + CHAT_MIN_WIDTH + 4
  const maxChatWidth = Math.max(CHAT_MIN_WIDTH, width - CONTENT_MIN_WIDTH - 4)
  const fullChat = compact || expanded
  const actualChatWidth = Math.min(chatWidth, maxChatWidth)

  useEffect(() => {
    document.title = `${pageTitle} · BizPilot`
    mainRef.current?.scrollTo({ top: 0 })
  }, [pathname, pageTitle])

  useEffect(() => {
    const handler = (event: globalThis.KeyboardEvent) => {
      if (
        event.defaultPrevented ||
        (event.target instanceof Element && event.target.closest('[role="dialog"]'))
      )
        return
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'j') {
        event.preventDefault()
        setChatOpen(!useWorkspaceStore.getState().chatOpen)
      }
      if (event.key === 'Escape') {
        setChatOpen(false)
        setShowHelp(false)
      }
    }
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [setChatOpen])

  return (
    <div className={cn('app-shell', resizing && 'layout-resizing')}>
      <a className="skip-link" href="#main-content">
        跳转到主内容
      </a>
      <Sidebar />
      <div className="workspace-column">
        <div ref={ref} className={cn('content-split', chatOpen && 'has-chat', fullChat && chatOpen && 'compact-chat-open')}>
          <section className="business-workspace" hidden={fullChat && chatOpen}>
        <header className="workspace-header">
          <div className="breadcrumbs">
            <span>工作空间</span>
            <ChevronRight size={14} />
            <PageIcon size={16} />
            <strong>{pageTitle}</strong>
          </div>
          <div className="header-actions">
            <ConnectionStatus />
            <Button
              variant="ghost"
              size="icon"
              aria-label="布局使用说明"
              title="布局使用说明"
              onClick={() => setShowHelp(!showHelp)}
            >
              <CircleHelp />
            </Button>
            <span className="header-divider" />
            <Button
              variant={chatOpen ? 'secondary' : 'outline'}
              onClick={() => setChatOpen(!chatOpen)}
              aria-expanded={chatOpen}
              aria-controls="chat-panel"
              className="chat-toggle"
            >
              {chatOpen ? <PanelRightClose /> : <PanelRightOpen />}
              <span>经营助手</span>
              <kbd>Ctrl J</kbd>
            </Button>
          </div>
        </header>
        {showHelp && (
          <div className="layout-help" role="status">
            点击「经营助手」或按 Ctrl / ⌘ + J 展开对话区；拖动分界线调整宽度，双击恢复。按 Esc
            收起。
            <button type="button" onClick={() => setShowHelp(false)}>
              知道了
            </button>
          </div>
        )}

          <main
            ref={mainRef}
            id="main-content"
            className="main-content"
            tabIndex={-1}
            hidden={fullChat && chatOpen}
            aria-label={pageTitle}
          >
            <Outlet key={shopId} />
          </main>
          </section>
          <div
            className={cn('chat-slot', chatOpen && 'is-open')}
            style={{ width: chatOpen ? (fullChat ? '100%' : actualChatWidth) : 0 }}
            inert={!chatOpen}
            aria-hidden={!chatOpen}
          >
            <ChatPanel
              open={chatOpen}
              width={actualChatWidth}
              maxWidth={maxChatWidth}
              compact={compact}
              expanded={expanded}
              onToggleExpanded={() => setExpanded(!expanded)}
              onResizeStart={startResizing}
              onResizeEnd={stopResizing}
            />
          </div>
        </div>
      </div>
    </div>
  )
}
