import { streamChat } from '@/api/chat-stream'
import { EMPTY_CHAT, useChatStore } from '@/stores/chat-store'
import { ChatStreamError } from './types'
import type { ChatContext, ChatRequest, ChatSession, ChatMessageStatus } from './types'

interface RunningRequest {
  controller: AbortController
  flush: () => void
  messageId: string
}
const running = new Map<string, RunningRequest>()
const session = (scope: string) => useChatStore.getState().sessions[scope] ?? EMPTY_CHAT
const update = (scope: string, change: (value: ChatSession) => ChatSession) =>
  useChatStore.getState().update(scope, change)

function start(scope: string, request: ChatRequest, messageId: string) {
  const controller = new AbortController()
  let content = ''
  let frame: number | undefined
  const current = () => running.get(scope)?.controller === controller
  const flush = () => {
    if (frame !== undefined) cancelAnimationFrame(frame)
    frame = undefined
    if (!current()) return
    update(scope, (value) => ({
      ...value,
      messages: value.messages.map((message) =>
        message.id === messageId ? { ...message, content } : message,
      ),
    }))
  }
  const scheduleFlush = () => {
    if (frame === undefined) frame = requestAnimationFrame(flush)
  }
  const finish = (
    status: ChatMessageStatus,
    error?: { message: string; code?: string; requestId?: string },
  ) => {
    flush()
    if (!current()) return
    update(scope, (value) => ({
      ...value,
      activeMessageId: undefined,
      retryRequest: status === 'complete' ? undefined : request,
      messages: value.messages.map((message) =>
        message.id === messageId
          ? { ...message, status, error, progress: undefined,
              tools: message.tools?.map((tool) => tool.status === 'running' ? { ...tool, status: 'stopped' as const } : tool) }
          : message,
      ),
    }))
    running.delete(scope)
  }
  running.set(scope, { controller, flush, messageId })
  void streamChat(
    request,
    controller.signal,
    (event) => {
      if (!current()) return
      switch (event.type) {
        case 'tool':
          update(scope, (value) => ({
            ...value,
            messages: value.messages.map((message) => {
              if (message.id !== messageId) return message
              const tools = message.tools ?? []
              return { ...message, tools: tools.some((tool) => tool.id === event.execution.id)
                ? tools.map((tool) => tool.id === event.execution.id ? event.execution : tool)
                : [...tools, event.execution] }
            }),
          }))
          break
        case 'delta':
          content += event.text
          scheduleFlush()
          break
        case 'replace':
          content = event.text
          scheduleFlush()
          break
        case 'conversation':
          update(scope, (value) => ({ ...value, conversationId: event.id }))
          break
        case 'status':
          update(scope, (value) => ({
            ...value,
            messages: value.messages.map((message) =>
              message.id === messageId ? { ...message, progress: event.text } : message,
            ),
          }))
          break
        case 'done':
          break
      }
    },
    () => {
      if (current())
        update(scope, (value) => ({
          ...value,
          messages: value.messages.map((message) =>
            message.id === messageId ? { ...message, status: 'streaming' } : message,
          ),
        }))
    },
  )
    .then(() => {
      if (!current()) return
      if (!content.trim())
        throw new ChatStreamError('服务已结束回复，但没有返回文本。', 'EMPTY_RESPONSE')
      finish('complete')
    })
    .catch((error: unknown) => {
      if (!current()) return
      if (controller.signal.aborted) {
        finish('stopped')
        return
      }
      finish(
        'error',
        error instanceof ChatStreamError
          ? { message: error.message, code: error.code, requestId: error.requestId }
          : { message: '发送失败，请重试。' },
      )
    })
}

export function stopChat(scope: string) {
  const active = running.get(scope)
  if (!active) return
  active.flush()
  active.controller.abort()
  running.delete(scope)
  update(scope, (value) => ({
    ...value,
    activeMessageId: undefined,
    messages: value.messages.map((message) =>
      message.id === active.messageId
        ? { ...message, status: 'stopped', progress: undefined,
            tools: message.tools?.map((tool) => tool.status === 'running' ? { ...tool, status: 'stopped' as const } : tool) }
        : message,
    ),
  }))
}

export function clearChat(scope: string) {
  stopChat(scope)
  useChatStore.getState().reset(scope)
}

export function sendChat(
  scope: string,
  config: Omit<ChatRequest, 'key' | 'payload'>,
  context: ChatContext,
  contextLabel: string,
) {
  const value = session(scope)
  const content = value.draft.trim()
  if (!content || value.activeMessageId || running.has(scope)) return false
  const messageId = crypto.randomUUID()
  const investigation = value.draftInvestigation
  const messageContextLabel = investigation ? `库存调查 · ${investigation.productTitle}` : contextLabel
  const request: ChatRequest = {
    ...config,
    key: crypto.randomUUID(),
    payload: {
      stream: true,
      messages: [
        ...value.messages
          .filter((message) => message.role === 'user' || message.status === 'complete')
          .map(({ role, content: text }) => ({ role, content: text })),
        { role: 'user', content },
      ],
      context: investigation ? { ...context, inventory_signal: investigation.context } : context,
      ...(value.conversationId !== undefined ? { conversation_id: value.conversationId } : {}),
    },
  }
  update(scope, (previous) => ({
    ...previous,
    draft: '',
    draftInvestigation: undefined,
    activeMessageId: messageId,
    retryRequest: request,
    messages: [
      ...previous.messages,
      { id: crypto.randomUUID(), role: 'user', content, status: 'complete', contextLabel: messageContextLabel },
      { id: messageId, role: 'assistant', content: '', status: 'connecting', contextLabel: messageContextLabel },
    ],
  }))
  start(scope, request, messageId)
  return true
}

export function retryChat(scope: string) {
  const value = session(scope)
  const last = value.messages.at(-1)
  if (
    value.activeMessageId ||
    running.has(scope) ||
    !value.retryRequest ||
    last?.role !== 'assistant' ||
    !['error', 'stopped'].includes(last.status)
  )
    return
  const request = value.retryRequest
  update(scope, (previous) => ({
    ...previous,
    activeMessageId: last.id,
    messages: previous.messages.map((message) =>
      message.id === last.id
        ? { ...message, content: '', status: 'connecting', error: undefined, progress: undefined, tools: [] }
        : message,
    ),
  }))
  start(scope, request, last.id)
}
