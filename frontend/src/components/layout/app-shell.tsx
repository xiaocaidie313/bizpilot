import { useCallback, useEffect, useState } from 'react'
import { ChevronRight, CircleHelp, PanelRightClose, PanelRightOpen } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Sidebar } from './sidebar'
import { ChatPanel } from './chat-panel'
import { Dashboard } from '@/features/overview/dashboard'
import { ModulePage } from '@/features/workspace/module-page'
import { getModule } from '@/config/navigation'
import { useElementWidth } from '@/hooks/use-element-width'
import { CHAT_MIN_WIDTH, CONTENT_MIN_WIDTH, useWorkspaceStore } from '@/stores/workspace-store'
import { cn } from '@/lib/utils'

export function AppShell() {
  const activeModule = useWorkspaceStore((s) => s.activeModule)
  const chatOpen = useWorkspaceStore((s) => s.chatOpen)
  const chatWidth = useWorkspaceStore((s) => s.chatWidth)
  const setChatOpen = useWorkspaceStore((s) => s.setChatOpen)
  const [resizing, setResizing] = useState(false)
  const [showHelp, setShowHelp] = useState(false)
  const startResizing = useCallback(() => setResizing(true), [])
  const stopResizing = useCallback(() => setResizing(false), [])
  const { ref, width } = useElementWidth<HTMLDivElement>()
  const compact = width > 0 && width < CONTENT_MIN_WIDTH + CHAT_MIN_WIDTH
  const maxChatWidth = Math.max(CHAT_MIN_WIDTH, width - CONTENT_MIN_WIDTH)
  const actualChatWidth = Math.min(chatWidth, maxChatWidth)
  const module = getModule(activeModule)

  useEffect(() => {
    const handler = (event: globalThis.KeyboardEvent) => {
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
        <header className="workspace-header">
          <div className="breadcrumbs">
            <span>工作空间</span>
            <ChevronRight size={14} />
            <module.icon size={16} />
            <strong>{module.label}</strong>
          </div>
          <div className="header-actions">
            <span className="demo-badge">界面预览</span>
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
        <div ref={ref} className={cn('content-split', compact && chatOpen && 'compact-chat-open')}>
          <main
            id="main-content"
            className="main-content"
            tabIndex={-1}
            hidden={compact && chatOpen}
            aria-label={module.label}
          >
            {activeModule === 'overview' || activeModule === 'sales' ? (
              <Dashboard key={activeModule} salesOnly={activeModule === 'sales'} />
            ) : (
              <ModulePage key={activeModule} moduleId={activeModule} />
            )}
          </main>
          <div
            className={cn('chat-slot', chatOpen && 'is-open')}
            style={{ width: chatOpen ? (compact ? '100%' : actualChatWidth) : 0 }}
            inert={!chatOpen}
            aria-hidden={!chatOpen}
          >
            <ChatPanel
              open={chatOpen}
              width={actualChatWidth}
              maxWidth={maxChatWidth}
              compact={compact}
              onResizeStart={startResizing}
              onResizeEnd={stopResizing}
            />
          </div>
        </div>
      </div>
    </div>
  )
}
