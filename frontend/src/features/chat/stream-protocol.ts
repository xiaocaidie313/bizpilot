import type { SseEvent } from '@/lib/sse'
import { ChatStreamError } from './types'
import type { ChatStreamEvent, ConversationId } from './types'

function object(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {}
}
function text(...values: unknown[]) {
  return values.find((value) => typeof value === 'string') as string | undefined
}
function conversation(value: unknown): ConversationId | undefined {
  return (typeof value === 'string' && value.length > 0) ||
    (typeof value === 'number' && Number.isFinite(value))
    ? (value as ConversationId)
    : undefined
}

/** Application protocol adapter; extend here when the Agent protocol is agreed. */
export function decodeChatEvent(frame: SseEvent): ChatStreamEvent[] {
  if (frame.data.trim() === '[DONE]') return [{ type: 'done' }]
  let parsed: unknown
  try {
    parsed = JSON.parse(frame.data)
  } catch {
    if (/^\s*(?:\{|\[)/.test(frame.data))
      throw new ChatStreamError('流事件 JSON 格式无效。', 'INVALID_EVENT')
    parsed = frame.data
  }
  const root = object(parsed)
  const payload =
    root.data !== undefined && typeof root.data === 'object' ? object(root.data) : root
  const kind = String(
    frame.event !== 'message' ? frame.event : (root.type ?? root.event ?? frame.event),
  ).toLowerCase()
  const result: ChatStreamEvent[] = []
  const id = conversation(
    root.conversation_id ??
      root.conversationId ??
      payload.conversation_id ??
      payload.conversationId,
  )
  if (id !== undefined) result.push({ type: 'conversation', id })
  if (kind === 'run_started') {
    const runID = Number(payload.run_id)
    if (!Number.isSafeInteger(runID) || runID < 1) throw new ChatStreamError('运行编号无效。', 'INVALID_EVENT')
    result.push({ type: 'run', id: runID, status: String(payload.status ?? 'running') })
    return result
  }
  if (kind === 'run_finished') {
    result.push({ type: 'run', id: Number(payload.run_id), status: 'completed' })
    return result
  }

  if (['tool_start', 'tool_result', 'tool_error'].includes(kind)) {
    const callId = text(payload.call_id)
    const name = text(payload.tool)
    if (!callId || !name)
      throw new ChatStreamError('工具事件缺少查询标识。', 'INVALID_EVENT')
    result.push({
      type: 'tool',
      execution: {
        id: callId,
        name,
        label: text(payload.label) || name,
        arguments: payload.arguments ?? {},
        status: kind === 'tool_start' ? 'running' : kind === 'tool_error' ? 'error' : 'success',
        ...(kind === 'tool_result' ? { result: payload.result } : {}),
        ...(kind === 'tool_error'
          ? { error: text(object(payload.error).message) || '查询失败，请调整条件。' }
          : {}),
      },
    })
    return result
  }

  if (kind === 'error' || root.error !== undefined || payload.error !== undefined) {
    const detail = object(root.error ?? payload.error ?? payload)
    throw new ChatStreamError(
      text(
        detail.message,
        detail.detail,
        typeof root.error === 'string' ? root.error : undefined,
        typeof parsed === 'string' ? parsed : undefined,
      ) || '聊天服务返回错误，请重试。',
      text(detail.code) || 'SERVER_ERROR',
      undefined,
      text(detail.request_id, root.request_id),
    )
  }
  if (['ping', 'heartbeat', 'keepalive'].includes(kind)) return result
  if (['status', 'progress'].includes(kind)) {
    const status = text(payload.message, payload.text, payload.status)
    if (status) result.push({ type: 'status', text: status })
    return result
  }
  if (
    ['done', 'end', 'complete', 'completed', 'message_done', 'response.completed'].includes(kind)
  ) {
    const finalText = text(payload.content, payload.text, payload.answer)
    if (finalText !== undefined) result.push({ type: 'replace', text: finalText })
    result.push({ type: 'done' })
    return result
  }
  if (['snapshot', 'replace'].includes(kind) || payload.replace === true) {
    const value = text(payload.content, payload.text, payload.answer)
    if (value === undefined) throw new ChatStreamError('完整消息事件缺少文本。', 'INVALID_EVENT')
    result.push({ type: 'replace', text: value })
    return result
  }
  const choices = Array.isArray(payload.choices) ? payload.choices : []
  const choice = object(choices[0])
  if (choices.length) {
    const delta = object(choice.delta)
    const value = text(delta.content)
    if (value !== undefined) result.push({ type: 'delta', text: value })
    const full = text(object(choice.message).content)
    if (full !== undefined) result.push({ type: 'replace', text: full })
    if (['stop', 'length', 'content_filter'].includes(String(choice.finish_reason)))
      result.push({ type: 'done' })
    return result
  }
  // Empty choice arrays are usage packets, not empty assistant messages.
  if (Array.isArray(payload.choices)) return result
  if (
    ![
      'message',
      'delta',
      'token',
      'chunk',
      'text_delta',
      'text-delta',
      'response.output_text.delta',
    ].includes(kind)
  )
    return result
  const value =
    typeof parsed === 'string'
      ? parsed
      : text(
          payload.delta,
          object(payload.delta).content,
          payload.text,
          payload.content,
          payload.text_delta,
          payload.textDelta,
        )
  if (value !== undefined) {
    if (value) result.push({ type: 'delta', text: value })
    return result
  }
  if (
    ['delta', 'token', 'chunk', 'text_delta', 'text-delta', 'response.output_text.delta'].includes(
      kind,
    )
  ) {
    throw new ChatStreamError('增量事件缺少可显示的文本。', 'INVALID_EVENT')
  }
  // Metadata and future tool events are intentionally not rendered as answer text.
  return result
}
