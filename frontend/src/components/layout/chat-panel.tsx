import { useEffect, useRef } from 'react'
import type { KeyboardEvent, PointerEvent } from 'react'
import {
  CornerDownLeft,
  GripVertical,
  MessageSquareText,
  Plus,
  Send,
  Sparkles,
  X,
} from 'lucide-react'
import { Button } from '@/components/ui/button'
import { getModule } from '@/config/navigation'
import { CHAT_DEFAULT_WIDTH, CHAT_MIN_WIDTH, useWorkspaceStore } from '@/stores/workspace-store'

interface ChatPanelProps {
  open: boolean
  width: number
  maxWidth: number
  compact: boolean
  onResizeStart: () => void
  onResizeEnd: () => void
}

export function ChatPanel({
  open,
  width,
  maxWidth,
  compact,
  onResizeStart,
  onResizeEnd,
}: ChatPanelProps) {
  const activeModule = useWorkspaceStore((s) => s.activeModule)
  const draft = useWorkspaceStore((s) => s.chatDraft)
  const setDraft = useWorkspaceStore((s) => s.setChatDraft)
  const setWidth = useWorkspaceStore((s) => s.setChatWidth)
  const setOpen = useWorkspaceStore((s) => s.setChatOpen)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const dragging = useRef(false)
  const initial = useRef({ x: 0, width: 0 })
  const module = getModule(activeModule)

  useEffect(() => {
    if (!open) return
    const trigger = document.activeElement as HTMLElement | null
    inputRef.current?.focus({ preventScroll: true })
    return () => {
      dragging.current = false
      document.body.classList.remove('is-resizing')
      onResizeEnd()
      if (trigger?.isConnected) trigger.focus({ preventScroll: true })
    }
  }, [open, onResizeEnd])

  const clampWidth = (value: number) => Math.max(CHAT_MIN_WIDTH, Math.min(maxWidth, value))
  const finishDrag = () => {
    if (!dragging.current) return
    dragging.current = false
    document.body.classList.remove('is-resizing')
    onResizeEnd()
  }
  const startDrag = (event: PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return
    event.preventDefault()
    initial.current = { x: event.clientX, width }
    dragging.current = true
    event.currentTarget.setPointerCapture(event.pointerId)
    document.body.classList.add('is-resizing')
    onResizeStart()
  }
  const moveDrag = (event: PointerEvent<HTMLDivElement>) => {
    if (dragging.current)
      setWidth(clampWidth(initial.current.width + initial.current.x - event.clientX))
  }
  const resizeByKeyboard = (event: KeyboardEvent<HTMLDivElement>) => {
    const increment = event.shiftKey ? 50 : 16
    const next =
      event.key === 'ArrowLeft'
        ? width + increment
        : event.key === 'ArrowRight'
          ? width - increment
          : event.key === 'Home'
            ? CHAT_MIN_WIDTH
            : event.key === 'End'
              ? maxWidth
              : undefined
    if (next !== undefined) {
      event.preventDefault()
      setWidth(clampWidth(next))
    }
  }
  const seedDraft = (text: string) => {
    setDraft(text)
    inputRef.current?.focus()
  }

  return (
    <aside
      id="chat-panel"
      className="chat-panel"
      style={{ width: compact ? '100%' : width }}
      aria-label="经营助手对话区"
    >
      {!compact && (
        <div
          role="separator"
          aria-orientation="vertical"
          aria-label="调整对话区宽度"
          tabIndex={0}
          aria-valuenow={width}
          aria-valuemin={CHAT_MIN_WIDTH}
          aria-valuemax={maxWidth}
          aria-controls="main-content chat-panel"
          className="panel-resize-handle"
          onPointerDown={startDrag}
          onPointerMove={moveDrag}
          onPointerUp={finishDrag}
          onPointerCancel={finishDrag}
          onLostPointerCapture={finishDrag}
          onKeyDown={resizeByKeyboard}
          onDoubleClick={() => setWidth(clampWidth(CHAT_DEFAULT_WIDTH))}
          title="拖动调整宽度，双击恢复默认；也可使用左右方向键"
        >
          <span>
            <GripVertical size={13} />
          </span>
        </div>
      )}
      <header className="chat-header">
        <div>
          <span className="chat-header-icon">
            <Sparkles size={17} />
          </span>
          <strong>经营助手</strong>
          <span className="connection-badge">未连接</span>
        </div>
        <div>
          <Button
            variant="ghost"
            size="icon"
            title="清空草稿"
            aria-label="清空草稿"
            disabled={!draft}
            onClick={() => setDraft('')}
          >
            <Plus />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            onClick={() => setOpen(false)}
            aria-label="收起经营助手"
            title="收起经营助手（Esc）"
          >
            <X />
          </Button>
        </div>
      </header>
      <div className="chat-context">
        <span className="context-dot" />
        当前上下文<span>{module.label}</span>
      </div>
      <div className="chat-body">
        <div className="chat-welcome">
          <div className="chat-welcome-mark">
            <MessageSquareText size={27} strokeWidth={1.5} />
            <span>
              <Sparkles size={12} />
            </span>
          </div>
          <span className="eyebrow">YOUR THINKING PARTNER</span>
          <h2>一起，看见更多可能。</h2>
          <p>
            从一个问题开始，
            <br />
            探索数据背后的经营思路。
          </p>
        </div>
        <div className="prompt-list">
          <span>你可以从这里开始</span>
          {[
            '帮我梳理当前业务的核心指标',
            '我应该关注哪些经营变化？',
            '如何找到下一步的增长机会？',
          ].map((text) => (
            <button type="button" key={text} onClick={() => seedDraft(text)}>
              <MessageSquareText size={15} />
              <span>{text}</span>
              <CornerDownLeft size={13} />
            </button>
          ))}
        </div>
      </div>
      <div className="chat-composer-wrap">
        <div className="chat-composer">
          <label className="sr-only" htmlFor="chat-draft">
            对话草稿
          </label>
          <textarea
            id="chat-draft"
            ref={inputRef}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder="写下你的经营问题…"
            rows={3}
          />
          <div className="composer-toolbar">
            <span>对话界面预留</span>
            <Button
              size="icon"
              disabled
              aria-label="发送消息（尚未连接模型）"
              title="接入模型后即可发送"
            >
              <Send size={16} />
            </Button>
          </div>
        </div>
        <p className="chat-footnote">尚未接入模型，草稿不会发送。</p>
      </div>
    </aside>
  )
}
