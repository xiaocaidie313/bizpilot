import { createSseParser } from '@/lib/sse'
import { decodeChatEvent } from '@/features/chat/stream-protocol'
import { ChatStreamError } from '@/features/chat/types'
import type { ChatRequest, ChatStreamEvent } from '@/features/chat/types'

export async function streamChat(
  request: ChatRequest,
  signal: AbortSignal,
  onEvent: (event: ChatStreamEvent) => void,
  onOpen: () => void,
) {
  const controller = new AbortController()
  const abort = () => controller.abort()
  if (signal.aborted) controller.abort()
  signal.addEventListener('abort', abort, { once: true })
  let timeout: ReturnType<typeof setTimeout> | undefined
  let timeoutPhase: 'connect' | 'idle' | undefined
  let reader: ReadableStreamDefaultReader<Uint8Array> | undefined
  let completed = false
  const armTimeout = (phase: 'connect' | 'idle') => {
    clearTimeout(timeout)
    timeout = setTimeout(
      () => {
        timeoutPhase = phase
        controller.abort()
      },
      phase === 'connect' ? request.connectTimeoutMs : request.idleTimeoutMs,
    )
  }
  armTimeout('connect')
  try {
    const response = await fetch(request.url, {
      method: 'POST',
      headers: {
        Accept: 'text/event-stream',
        'Content-Type': 'application/json',
        'Idempotency-Key': request.key,
      },
      body: JSON.stringify(request.payload),
      signal: controller.signal,
      cache: 'no-store',
    })
    if (!response.ok) {
      let detail: { message?: string; code?: string; request_id?: string } = {}
      try {
        const payload = await response.json()
        detail = payload?.error ?? payload ?? {}
      } catch {
        /* use HTTP fallback */
      }
      throw new ChatStreamError(
        detail.message ||
          (response.status === 404
            ? '聊天接口尚未提供，请检查接口设置。'
            : `聊天请求失败（HTTP ${response.status}）。`),
        detail.code || 'HTTP_ERROR',
        response.status,
        detail.request_id || response.headers.get('X-Request-ID') || undefined,
      )
    }
    if (
      response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase() !==
        'text/event-stream' ||
      !response.body
    ) {
      throw new ChatStreamError(
        '服务未返回 SSE 事件流，请检查聊天接口设置。',
        'INVALID_CONTENT_TYPE',
        response.status,
      )
    }
    armTimeout('idle')
    onOpen()
    reader = response.body.getReader()
    const decoder = new TextDecoder('utf-8')
    const parser = createSseParser((frame) => {
      if (completed || signal.aborted) return
      for (const event of decodeChatEvent(frame)) {
        if (completed || signal.aborted) break
        onEvent(event)
        if (event.type === 'done') completed = true
      }
    })
    while (!completed) {
      const chunk = await reader.read()
      if (signal.aborted) throw new DOMException('Request aborted', 'AbortError')
      if (chunk.done) {
        parser.push(decoder.decode())
        parser.finish()
        if (!completed)
          throw new ChatStreamError('连接提前结束，回复可能未完成。', 'INCOMPLETE_STREAM')
        break
      }
      armTimeout('idle')
      parser.push(decoder.decode(chunk.value, { stream: true }))
    }
  } catch (error) {
    if (signal.aborted) throw new DOMException('Request aborted', 'AbortError')
    if (timeoutPhase)
      throw new ChatStreamError(
        timeoutPhase === 'connect'
          ? '连接聊天服务超时，请重试。'
          : '回复长时间没有更新，已停止等待。',
        timeoutPhase === 'connect' ? 'CONNECT_TIMEOUT' : 'IDLE_TIMEOUT',
      )
    if (error instanceof ChatStreamError) throw error
    throw new ChatStreamError('聊天连接中断，请检查网络后重试。', 'NETWORK_ERROR')
  } finally {
    clearTimeout(timeout)
    signal.removeEventListener('abort', abort)
    controller.abort()
    if (reader) {
      await reader.cancel().catch(() => {})
      reader.releaseLock()
    }
  }
}
