import type { InventorySignalKind } from '@/api/types'

export type ConversationId = string | number
export type ChatMessageStatus = 'complete' | 'connecting' | 'streaming' | 'stopped' | 'error'
export interface ConversationScope { scope_type: 'global' | 'opportunity'; scope_id: number }
export interface PageEntity { type: 'product' | 'opportunity' | 'decision' | 'task' | 'topic'; id: number; name?: string }
export interface PageSimulation {
 status: 'prepared' | 'editing'; strategy: 'purchase_simulation' | 'observe_existing'; product_id: number; sku_id?: number | null
 quantity: number | null; unit_cost: number | null; sale_price: number | null; budget_max: number | null
 target_units: number | null; observation_days: number | null; assumed_sell_bps: number | null; proposal_hash?: string
}
export interface ChatContext {
 page?: string; entity?: PageEntity; selected_decision_id?: number; selected_topic_id?: number; selected_sku_id?: number; related_opportunity_id?: number; simulation?: PageSimulation

  shop_id: number
  module: string
  path: string
  inventory_signal?: InventoryInvestigationContext
  selected_product_id?: number
  selected_opportunity_id?: number
  selected_task_id?: number
  date_range?: { start: string; end: string }
  filters?: Record<string, string>
}
export interface InventoryInvestigationContext {
  product_id: number
  kind: InventorySignalKind
  threshold: number
}
export interface ChatPayload {
  stream?: true
  messages?: { role: 'user' | 'assistant'; content: string }[]
  message?: string
  client_request_id?: string
  retry_of_run_id?: number
  context: ChatContext
  conversation_id?: ConversationId
}
export interface ChatRequest {
  url: string
  payload: ChatPayload
  key: string
  connectTimeoutMs: number
  idleTimeoutMs: number
}
export interface ChatMessage {
  id: string
  role: 'user' | 'assistant'
  content: string
  status: ChatMessageStatus
  contextLabel: string
  error?: { message: string; code?: string; requestId?: string }
  progress?: string
  tools?: ToolExecution[]
  runId?: number
  seq?: number
  audit?: { model: string; modelRequests: number; toolExecutions: number; promptTokens: number | null; completionTokens: number | null }
}
export interface ToolExecution {
  id: string
  name: string
  label: string
  arguments: unknown
  status: 'running' | 'success' | 'error' | 'stopped'
  result?: unknown
  error?: string
}
export interface ChatSession {
 businessScope?: ConversationScope
 scopeResolved?: boolean
 conversationMeta?: { scope_type: string; scope_id: number | null }
  draft: string
  messages: ChatMessage[]
  conversationId?: ConversationId
  activeMessageId?: string
  activeRunId?: number
  historyLoading?: boolean
  historyError?: string
  hasMore?: boolean
  oldestSeq?: number
  retryRequest?: ChatRequest
  draftInvestigation?: { context: InventoryInvestigationContext; productTitle: string }
  draftOpportunity?: {id:number;title:string}
}
export type ChatStreamEvent =
  | { type: 'run'; id: number; status: string }
  | { type: 'delta'; text: string }
  | { type: 'replace'; text: string }
  | { type: 'conversation'; id: ConversationId }
  | { type: 'status'; text: string }
  | { type: 'tool'; execution: ToolExecution }
  | { type: 'done' }

export class ChatStreamError extends Error {
  code: string
  status?: number
  requestId?: string
  constructor(message: string, code = 'STREAM_ERROR', status?: number, requestId?: string) {
    super(message)
    this.name = 'ChatStreamError'
    this.code = code
    this.status = status
    this.requestId = requestId
  }
}
