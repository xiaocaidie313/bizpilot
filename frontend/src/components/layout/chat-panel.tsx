import { StatusBadge } from '@/components/business/status-badge'
import { useEffect, useRef } from 'react'
import type { KeyboardEvent, PointerEvent } from 'react'
import { Link } from 'react-router'
import { ArrowUp, ChevronDown, CornerDownLeft, GripVertical, History, Maximize2, MessageSquareText, Minimize2, Settings2, Sparkles, Square, SquarePen, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { useBusinessModule } from '@/hooks/use-business-module'
import { useChat } from '@/features/chat/use-chat'
import { ChatMessages } from '@/features/chat/chat-messages'
import { ConversationHistory } from '@/features/chat/conversation-history'
import { CHAT_DEFAULT_WIDTH, CHAT_MIN_WIDTH, useWorkspaceStore } from '@/stores/workspace-store'

interface ChatPanelProps {
  open: boolean
  width: number
  maxWidth: number
  compact: boolean
  expanded: boolean
  onToggleExpanded: () => void
  onResizeStart: () => void
  onResizeEnd: () => void
}

export function ChatPanel({
  open,
  width,
  maxWidth,
  compact,
  expanded,
  onToggleExpanded,
  onResizeStart,
  onResizeEnd,
}: ChatPanelProps) {
  const module = useBusinessModule()
  const chat = useChat()
  const { draft, setDraft } = chat
  const setWidth = useWorkspaceStore((s) => s.setChatWidth)
  const setOpen = useWorkspaceStore((s) => s.setChatOpen)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const dragging = useRef(false)
  const composing = useRef(false)
  const initial = useRef({ x: 0, width: 0 })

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
  const send = () => {
    if (chat.send()) inputRef.current?.focus({ preventScroll: true })
  }
  const onComposerKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (
      event.key !== 'Enter' ||
      event.shiftKey ||
      composing.current ||
      event.nativeEvent.isComposing ||
      event.nativeEvent.keyCode === 229
    )
      return
    event.preventDefault()
    send()
  }
  useEffect(() => {
    const input = inputRef.current
    if (!input || !open) return
    input.style.height = 'auto'
    input.style.height = `${Math.min(164, Math.max(52, input.scrollHeight))}px`
  }, [draft, open])
  const conversationTitle = chat.messages.find(message => message.role === 'user')?.content.split('\n')[0] || '经营助手'
  const lastMessage = chat.messages.at(-1)
  const statusLabel = chat.busy
    ? lastMessage?.status === 'connecting'
      ? '连接中'
      : '生成中'
    : lastMessage?.status === 'error'
      ? '连接异常'
      : chat.messages.length
        ? '就绪'
        : '待发送'

  return (
    <aside id="chat-panel" className="chat-panel" style={{ width: compact || expanded ? '100%' : width }} aria-label="经营助手对话区">
      {!compact && !expanded && <div role="separator" aria-orientation="vertical" aria-label="调整对话区宽度" tabIndex={0} aria-valuenow={width} aria-valuemin={CHAT_MIN_WIDTH} aria-valuemax={maxWidth} aria-controls="main-content chat-panel" className="panel-resize-handle" onPointerDown={startDrag} onPointerMove={moveDrag} onPointerUp={finishDrag} onPointerCancel={finishDrag} onLostPointerCapture={finishDrag} onKeyDown={resizeByKeyboard} onDoubleClick={() => setWidth(clampWidth(CHAT_DEFAULT_WIDTH))} title="拖动调整宽度，双击恢复默认；也可使用左右方向键"><span><GripVertical size={13} /></span></div>}
      <header className="chat-header">
        <div className="chat-title"><strong title={conversationTitle}>{conversationTitle}</strong>{chat.busy && <StatusBadge domain="chat" status={lastMessage?.status==='connecting'?'connecting':'streaming'} size="compact" />}</div>
        <div className="chat-header-actions">
          <Button variant="ghost" size="icon" title="返回当前经营对话" aria-label="返回当前经营对话" disabled={chat.historyLoading} onClick={() => { void chat.clear(); inputRef.current?.focus() }}><SquarePen /></Button>
          {!compact && <Button variant="ghost" size="icon" title={expanded ? '还原对话区' : '展开对话区'} aria-label={expanded ? '还原对话区' : '展开对话区'} aria-pressed={expanded} onClick={onToggleExpanded}>{expanded ? <Minimize2 /> : <Maximize2 />}</Button>}
          <Button variant="ghost" size="icon" onClick={() => setOpen(false)} aria-label="收起经营助手" title="收起经营助手（Esc）"><X /></Button>
        </div>
      </header>
      <div className="chat-page-context" data-testid="page-context"><div><strong title={chat.contextLabel}>{chat.isDetached?'已解除页面关联':chat.contextLabel}</strong><small>{chat.businessScope.scope_type==='opportunity'?`机会 #${chat.businessScope.scope_id} 的独立对话`:'店铺经营对话'}{chat.context.simulation?` · ${chat.context.simulation.status==='editing'?'正在修改的假设':'当前模拟方案'}`:''}{chat.context.date_range?` · ${chat.context.date_range.start.slice(0,10)} 至 ${chat.context.date_range.end.slice(0,10)}（不含）`:''}</small></div>{chat.isDetached?<Button size="sm" variant="ghost" onClick={chat.attachContext}>关联页面</Button>:chat.context.entity&&<Button size="sm" variant="ghost" aria-label="解除页面关联" onClick={chat.detachContext}>解除</Button>}</div>
      <details className="chat-history-panel"><summary><History size={14} aria-hidden="true" />历史会话<ChevronDown size={12} aria-hidden="true" /></summary>
        {chat.businessScope.scope_type==='opportunity'?<p className="chat-footnote">本机会的对话自动保存，关联方案和验证任务沿用此对话。</p>:<ConversationHistory key={`${chat.scope}:${chat.conversationId ?? 'new'}`} scope={chat.scope} businessScope={chat.businessScope} selected={Number(chat.conversationId) || undefined} onSelect={chat.selectConversation} />}
        <Link className="chat-history-settings" to="/settings"><Settings2 size={14} />对话设置</Link>
      </details>
      {chat.historyLoading && <p className="chat-footnote" role="status"><StatusBadge status="loading" label="正在读取历史对话…" size="compact" /></p>}
      {chat.historyError && <div className="chat-investigation-context" role="alert"><span>{chat.historyError}</span><Button variant="ghost" size="sm" onClick={chat.reloadHistory}>重新读取</Button></div>}
      {chat.hasMore && <Button variant="ghost" size="sm" onClick={chat.loadOlder}>加载更早的消息</Button>}
      {chat.draftInvestigation && <div className="chat-investigation-context" role="status"><div><strong>待调查 · {chat.draftInvestigation.productTitle}</strong><span>商品 #{chat.draftInvestigation.context.product_id} · {chat.draftInvestigation.context.kind === 'out_of_stock' ? '缺货' : '低库存'} · 阈值 {chat.draftInvestigation.context.threshold}；发送后重新查数。</span></div><Button variant="ghost" size="icon" aria-label="移除库存调查上下文" onClick={chat.clearInvestigation}><X size={14} /></Button></div>}
      {chat.draftOpportunity && <div className="chat-investigation-context" role="status"><span>待调查 · {chat.draftOpportunity.title}；发送后查证并形成待审核建议。</span><Button variant="ghost" size="icon" aria-label="移除机会调查上下文" onClick={chat.clearInvestigation}><X size={14} /></Button></div>}
      {chat.messages.length ? <ChatMessages messages={chat.messages} open={open} busy={chat.busy} onRetry={chat.retry} /> : <div className="chat-body chat-empty-body">
        <div className="chat-welcome"><Sparkles size={24} strokeWidth={1.5} aria-hidden="true" /><h2>{chat.context.entity?"围绕当前对象，继续分析":"今天，想了解店里的什么？"}</h2><p>聊聊销售、库存，或者一起看看新的经营机会。</p></div>
        <div className="prompt-list">{chat.suggestions.map(text => <button type="button" key={text} onClick={() => seedDraft(text)}><MessageSquareText size={14} /><span>{text}</span><CornerDownLeft size={12} /></button>)}</div>
      </div>}
      <div className="chat-composer-wrap">
        {!!chat.messages.length&&<div className="chat-context-prompts">{chat.suggestions.map(text=><button type="button" key={text} onClick={()=>seedDraft(text)}>{text}</button>)}</div>}
        {chat.contextPending&&<p className="chat-footnote" role="status">正在核对页面关联，请稍候…</p>}
        {chat.configurationError && <p className="chat-config-error" role="alert">{chat.configurationError}<Link to="/settings">修改设置</Link></p>}
        <div className="chat-composer">
          <label className="sr-only" htmlFor="chat-draft">对话草稿</label>
          <textarea id="chat-draft" ref={inputRef} value={draft} onChange={event => setDraft(event.target.value)} onKeyDown={onComposerKeyDown} onCompositionStart={() => { composing.current = true }} onCompositionEnd={() => { composing.current = false }} placeholder="与经营助手一起分析…" rows={2} />
          <div className="composer-toolbar"><span className="composer-identity" title={`当前页面：${module?.label ?? '工作空间'}`}><Sparkles size={18} aria-hidden="true" /><span>{module?.label ?? '工作空间'}</span></span><span className="composer-keyboard-hint">{chat.busy ? '可编辑下一条问题' : 'Enter 发送'}</span><Button className="chat-send" size="icon" disabled={!chat.busy && (!draft.trim() || !!chat.configurationError || !!chat.historyLoading || chat.contextPending || !chat.scopeResolved)} aria-label={chat.busy ? '停止生成' : '发送消息'} title={chat.busy ? '停止生成并保留已有内容' : '发送消息（Shift + Enter 换行）'} onClick={chat.busy ? chat.stop : send}>{chat.busy ? <Square size={12} fill="currentColor" /> : <ArrowUp size={17} />}</Button></div>
        </div>
        <span className="sr-only" role="status">{chat.busy ? statusLabel : lastMessage?.status === 'complete' ? '助手回复已完成' : lastMessage?.status === 'stopped' ? '已停止生成' : ''}</span>
      </div>
    </aside>
  )
}
