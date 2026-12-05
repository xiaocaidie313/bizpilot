import { hasToolProtocol, toolProtocolNotice } from '@/features/chat/tool-protocol'
import { dataRequest, request, shopPath } from './client'
import type { ToolExecution, ChatMessage, ChatContext, ConversationScope } from '@/features/chat/types'

export interface Conversation { scope_type: string; scope_id: number | null; id: number; title: string; active_run_id: number | null; updated_at: string }
export interface StoredTool { id: number; provider_call_id: string; name: string; label: string; arguments: unknown; result?: unknown; status: string; error_message: string; duration_ms: number }
export interface StoredRun { id: number; status: string; partial_content: string; error_code: string; error_message: string; user_message_id: number; tool_calls: StoredTool[]; page_context: ChatContext; model: string; model_requests: number; tool_executions: number; prompt_tokens: number | null; completion_tokens: number | null }
export interface StoredMessage { id: number; seq: number; run_id: number; role: string; content_json: { role: string; content: string; tool_calls?: unknown[]; tool_call_id?: string } }
export interface MessageHistory { data: StoredMessage[]; meta: { conversation: Conversation; runs: StoredRun[]; has_more: boolean; oldest_seq: number } }
export const conversationApi = {
  find: (shop:number,scope:ConversationScope,signal?:AbortSignal)=>dataRequest<Conversation|null>(shopPath(shop,'conversations/resolve'),{query:{scope_type:scope.scope_type,scope_id:scope.scope_id},signal}),
  ensure: (shop:number,scope:ConversationScope)=>dataRequest<Conversation>(shopPath(shop,'conversations'),{method:'POST',body:scope,idempotencyKey:crypto.randomUUID()}),

  list: (shop: number, page = 1, signal?: AbortSignal, globalOnly=false) => request<{ data: Conversation[]; pagination: { page: number; page_size: number; total: number } }>(shopPath(shop, 'conversations'), { query: { page, page_size: 50, scope_type: globalOnly ? 'global' : undefined }, signal }),
  create: (shop: number, title = '') => dataRequest<Conversation>(shopPath(shop, 'conversations'), { method: 'POST', body: { title }, idempotencyKey: crypto.randomUUID() }),
  remove: (shop: number, id: number) => dataRequest(shopPath(shop, `conversations/${id}`), { method: 'DELETE' }),
  history: (shop: number, id: number, before?: number, signal?: AbortSignal) => request<MessageHistory>(shopPath(shop, `conversations/${id}/messages`), { query: { before_seq: before, limit: 100 }, signal }),
  run: (shop: number, id: number) => dataRequest<StoredRun>(shopPath(shop, `runs/${id}`)),
  summary: (shop:number,id:number) => dataRequest<{version:number;covered_until_seq:number;summary:unknown;original_messages_preserved:boolean}|null>(shopPath(shop,`conversations/${id}/summary`)),
  cancel: (shop: number, id: number) => dataRequest<StoredRun>(shopPath(shop, `runs/${id}/cancel`), { method: 'POST', body: {} }),
}

export function restoreChatMessages(messages: StoredMessage[], runs: StoredRun[]): ChatMessage[] {
  const result: ChatMessage[] = []
  for (const message of messages) {
    if (message.role === 'user') result.push({ id: `message-${message.id}`, role: 'user', content: message.content_json.content, status: 'complete', contextLabel: '历史问题', seq: message.seq })
  }
  for (const run of runs) {
    const own = messages.filter(m => m.run_id === run.id)
    const answer = own.findLast(m => m.role === 'assistant' && !m.content_json.tool_calls?.length)
    const anchor = messages.find(m => m.id === run.user_message_id)?.seq ?? own[0]?.seq ?? 0
    const tools: ToolExecution[] = run.tool_calls.map(t => ({ id: t.provider_call_id, name: t.name, label: t.label, arguments: t.arguments, ...(t.status === 'success' && t.result != null ? { result: t.result } : {}), status: t.status === 'success' ? 'success' : t.status === 'error' ? 'error' : (t.status === 'running' || t.status === 'queued') ? 'running' : 'stopped', error: t.error_message || undefined }))
    const malformed = hasToolProtocol(answer?.content_json.content || run.partial_content)
    result.push({ id: `run-${run.id}`, runId: run.id, role: 'assistant', content: malformed ? '' : answer?.content_json.content || run.partial_content, status: malformed ? 'error' : run.status === 'completed' ? 'complete' : run.status === 'running' ? 'streaming' : run.status === 'canceled' ? 'stopped' : 'error', error: malformed ? {message:toolProtocolNotice,code:'AGENT_TOOL_PROTOCOL_ERROR'} : run.error_message ? { message: run.error_message, code: run.error_code } : undefined, tools, contextLabel: run.page_context.entity?.name ? `${run.page_context.entity.name} · #${run.page_context.entity.id}` : run.page_context.module || '历史分析', seq: answer?.seq ?? Math.max(anchor, ...own.map(m => m.seq)) + 0.5, audit: { model: run.model, modelRequests: run.model_requests, toolExecutions: run.tool_executions, promptTokens: run.prompt_tokens, completionTokens: run.completion_tokens } })
  }
  return result.sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0))
}
