import { StatusBadge } from '@/components/business/status-badge'
import { useLayoutEffect, useRef, useState } from 'react'
import { Check, Copy, RotateCcw } from 'lucide-react'
import { Button } from '@/components/ui/button'
import type { ChatMessage } from './types'
import { ToolEvidence } from './tool-evidence'
import { hasToolProtocol, toolProtocolNotice } from './tool-protocol'
import { MarkdownMessage } from './markdown-message'

export function ChatMessages({
  messages,
  open,
  busy,
  onRetry,
}: {
  messages: ChatMessage[]
  open: boolean
  busy: boolean
  onRetry: () => void
}) {
  const body = useRef<HTMLDivElement>(null)
  const pinned = useRef(true)
  const lastUser = useRef<string | undefined>(undefined)
  useLayoutEffect(() => {
    const element = body.current
    const userId = messages.findLast((message) => message.role === 'user')?.id
    if (userId !== lastUser.current) pinned.current = true
    lastUser.current = userId
    if (open && pinned.current && element) element.scrollTop = element.scrollHeight
  }, [messages, open])
  return (
    <div
      ref={body}
      className="chat-body chat-transcript"
      role="log"
      aria-label="对话消息"
      aria-live="off"
      onLoadCapture={() => {
        // Markdown images can gain height after the final text update.
        const element = body.current
        if (open && pinned.current && element) element.scrollTop = element.scrollHeight
      }}
      onScroll={() => {
        const element = body.current
        if (element)
          pinned.current = element.scrollHeight - element.scrollTop - element.clientHeight < 64
      }}
    >
      {messages.map((message, index) => {
        const displayContent = message.role === 'assistant' && hasToolProtocol(message.content) ? toolProtocolNotice : message.content
        const pending = message.status === 'connecting' || message.status === 'streaming'
        const retryable =
          !busy && index === messages.length - 1 && ['stopped', 'error'].includes(message.status)
        return (
          <article
            key={message.id}
            className={`chat-message chat-message-${message.role}`}
            aria-label={message.role === 'user' ? '我的消息' : '助手回复'}
          >
            <div className="chat-message-heading">
              <strong>{message.role === 'user' ? '你' : '经营助手'}</strong>
              <span>{message.contextLabel}</span>
            </div>
            {!!message.tools?.length && <ToolEvidence tools={message.tools} />}
            <div className={message.role === 'assistant' ? 'chat-answer-bubble' : 'chat-question-bubble'}>
            {message.content &&
              (message.role === 'assistant' ? (
                <MarkdownMessage content={displayContent} />
              ) : (
                <div className="chat-message-content">{message.content}</div>
              ))}
            {pending && (
              <div className="chat-message-progress">
                <StatusBadge domain="chat" status={message.status} size="compact" label={
                  message.progress ||
                    (message.status === 'connecting'
                      ? '正在连接…'
                      : message.content
                        ? '正在生成…'
                        : '正在思考…')} />
              </div>
            )}
            {message.status === 'stopped' && (
              <p className="chat-message-note">
                <StatusBadge domain="chat" status="stopped" size="compact" />{message.content ? ' 已保留收到的内容。' : '。'}
              </p>
            )}
            {message.error && (
              <div className="chat-message-error" role="alert">
                <StatusBadge domain="chat" status="error" label="生成失败" size="compact" /><p>{message.error.message}</p>
                {message.error.requestId && <span>请求编号：{message.error.requestId}</span>}
              </div>
            )}
            </div>
            {message.role === 'assistant' && !pending && message.content && <MessageCopy content={displayContent} />}
            {message.audit && <details className="chat-run-audit"><summary>查看运行记录 #{message.runId}</summary><p>模型 {message.audit.model} · 请求 {message.audit.modelRequests} 次 · 工具 {message.audit.toolExecutions} 次</p><p>供应商报告输入 / 输出 token：{message.audit.promptTokens ?? '未提供'} / {message.audit.completionTokens ?? '未提供'}</p></details>}
            {retryable && (
              <Button className="chat-retry" variant="ghost" size="sm" onClick={onRetry}>
                <RotateCcw size={13} />
                重新生成
              </Button>
            )}
          </article>
        )
      })}
    </div>
  )
}

function MessageCopy({ content }: { content: string }) {
  const [state, setState] = useState<'ready' | 'copied' | 'failed'>('ready')
  return <div className="chat-message-actions"><Button variant="ghost" size="icon" aria-label={state === 'copied' ? '已复制回复' : '复制回复'} title="复制回复" onClick={async () => {
    try { await navigator.clipboard.writeText(content); setState('copied') }
    catch { setState('failed') }
  }}>{state === 'copied' ? <Check size={14} /> : <Copy size={14} />}</Button><span role="status">{state === 'copied' ? <StatusBadge status="saved" label="已复制" size="compact" /> : state === 'failed' ? <StatusBadge status="failed" label="复制失败，可选中文字复制" size="compact" /> : null}</span></div>
}
