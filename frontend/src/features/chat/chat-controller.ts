import { streamChat } from '@/api/chat-stream'
import { conversationApi, restoreChatMessages } from '@/api/conversations'
import { EMPTY_CHAT, rememberConversation, useChatStore } from '@/stores/chat-store'
import { ChatStreamError } from './types'
import type { ChatContext, ChatRequest, ChatSession, ChatMessageStatus, ConversationScope } from './types'

interface RunningRequest { controller: AbortController; messageId: string; url: string }
const running = new Map<string, RunningRequest>()
const loading = new Map<string, number>()
const session = (scope: string) => useChatStore.getState().sessions[scope] ?? EMPTY_CHAT
const update = (scope: string, change: (v: ChatSession) => ChatSession) => useChatStore.getState().update(scope, change)
export async function loadConversation(scope: string, shop: number, id: number, older = false) {
  const token = (loading.get(scope) ?? 0) + 1; loading.set(scope, token)
  update(scope, v => ({ ...v, conversationId: id, historyLoading: !older, historyError: undefined }))
  try {
    const current = session(scope)
    const result = await conversationApi.history(shop, id, older ? current.oldestSeq : undefined)
    if (loading.get(scope) !== token || running.has(scope) || session(scope).conversationId !== id) return
    const restored = restoreChatMessages(result.data, result.meta.runs)
    update(scope, v => ({ ...v, conversationId: id, historyLoading: false, historyError: undefined, activeMessageId: undefined, activeRunId: result.meta.conversation.active_run_id ?? undefined, conversationMeta: {scope_type:result.meta.conversation.scope_type??'legacy',scope_id:result.meta.conversation.scope_id??null}, scopeResolved:true, messages: older ? [...new Map([...restored, ...v.messages].map(m => [m.id, m])).values()].sort((a,b)=>(a.seq??0)-(b.seq??0)) : restored, hasMore: result.meta.has_more, oldestSeq: result.meta.oldest_seq }))
    rememberConversation(scope, id)
  } catch (error) {
    if (loading.get(scope) !== token) return
    update(scope, v => ({ ...v, historyLoading: false, historyError: error instanceof Error ? error.message : '会话读取失败' }))
  }
}
const resolving = new Map<string,Promise<void>>()
export function loadScopedConversation(scope:string,shop:number,businessScope:ConversationScope,force=false):Promise<void> {
 if(running.has(scope) || (!force && session(scope).scopeResolved)) return Promise.resolve()
 if(!force && resolving.has(scope)) return resolving.get(scope)!
 const token=(loading.get(scope)??0)+1;loading.set(scope,token)
 update(scope,v=>({...v,businessScope,historyLoading:true,historyError:undefined}))
 const job=(async()=>{
  try{
   const c=await conversationApi.find(shop,businessScope)
   if(loading.get(scope)!==token || running.has(scope))return
   if(c){await loadConversation(scope,shop,c.id)}
   else {rememberConversation(scope);update(scope,v=>({...v,businessScope,scopeResolved:true,historyLoading:false,conversationId:undefined,conversationMeta:undefined,messages:[],hasMore:false,oldestSeq:undefined}))}
  }catch(error){if(loading.get(scope)===token)update(scope,v=>({...v,scopeResolved:false,historyLoading:false,historyError:error instanceof Error?error.message:'会话读取失败'}))}
 })()
 resolving.set(scope,job)
 void job.finally(()=>{if(resolving.get(scope)===job)resolving.delete(scope)})
 return job
}
export function stopAllChats(){for(const [scope,value] of Object.entries(useChatStore.getState().sessions)){if(running.has(scope)||value.activeMessageId||value.activeRunId)stopChat(scope)}}
function start(scope: string, request: ChatRequest, messageId: string) {
  const controller = new AbortController(); let content = ''
  const current = () => running.get(scope)?.controller === controller
  running.set(scope, { controller, messageId, url: request.url })
  const finish = (status: ChatMessageStatus, error?: { message: string; code?: string; requestId?: string }) => {
    if (!current()) return
    update(scope, v => ({ ...v, activeMessageId: undefined, activeRunId: undefined, retryRequest: status === 'complete' ? undefined : request, messages: v.messages.map(m => m.id === messageId ? { ...m, content, status, error, progress: undefined, tools: m.tools?.map(t => t.status === 'running' ? { ...t, status: 'stopped' as const } : t) } : m) }))
    running.delete(scope); useChatStore.getState().refreshHistory()
    const id = Number(session(scope).conversationId)
    if (id > 0) void loadConversation(scope, request.payload.context.shop_id, id)
  }
  void streamChat(request, controller.signal, event => {
    if (!current()) return
    if (event.type === 'conversation') { update(scope, v => ({ ...v, conversationId: event.id })); rememberConversation(scope, Number(event.id)); return }
    if (event.type === 'run') { update(scope, v => ({ ...v, activeRunId: event.status === 'completed' ? undefined : event.id, messages: v.messages.map(m => m.id === messageId ? { ...m, runId: event.id } : m) })); return }
    if (event.type === 'delta' || event.type === 'replace') {
      content = event.type === 'delta' ? content + event.text : event.text
      update(scope, v => ({ ...v, messages: v.messages.map(m => m.id === messageId ? { ...m, content } : m) })); return
    }
    if (event.type === 'status') { update(scope, v => ({ ...v, messages: v.messages.map(m => m.id === messageId ? { ...m, progress: event.text } : m) })); return }
    if (event.type === 'tool') update(scope, v => ({ ...v, messages: v.messages.map(m => m.id !== messageId ? m : { ...m, tools: [...(m.tools ?? []).filter(t => t.id !== event.execution.id), event.execution] }) }))
  }, () => update(scope, v => ({ ...v, messages: v.messages.map(m => m.id === messageId ? { ...m, status: 'streaming' as const } : m) })))
    .then(() => { if (!content.trim()) throw new ChatStreamError('服务结束但没有回答，请查看运行记录。', 'EMPTY_RESPONSE'); finish('complete') })
    .catch((error: unknown) => { if (controller.signal.aborted || (error instanceof ChatStreamError && error.code === 'RUN_CANCELED')) finish('stopped'); else finish('error', error instanceof Error ? { message: error.message, code: error instanceof ChatStreamError ? error.code : undefined } : { message: '发送失败，请重试' }) })
}
export function stopChat(scope: string) {
  const active = running.get(scope); const value = session(scope)
  if (value.activeRunId) {
    const url = active?.url.replace(/\/conversations\/[^/]+\/chat(?:\?.*)?$/, `/runs/${value.activeRunId}/cancel`)
    if (url) void fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }).catch(() => {})
    else { const [base,shop] = JSON.parse(scope) as [string,number]; const url = new URL(`${base.replace(/\/+$/, '')}/shops/${shop}/runs/${value.activeRunId}/cancel`, window.location.origin); void fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:'{}'}).catch(()=>{}) }
  }
  if (active) { active.controller.abort(); running.delete(scope) }
  update(scope, v => ({ ...v, activeMessageId: undefined, activeRunId: undefined, messages: v.messages.map(m => m.status === 'streaming' || m.status === 'connecting' ? { ...m, status: 'stopped' as const, tools: m.tools?.map(t => t.status === 'running' ? { ...t, status: 'stopped' as const } : t) } : m) }))
}
function valueShop(scope: string) { try { return Number(JSON.parse(scope)[1]) } catch { return 0 } }
export async function clearChat(scope:string,businessScope:ConversationScope) {
 stopChat(scope); loading.set(scope,(loading.get(scope)??0)+1)
 update(scope,()=>({draft:'',messages:[],businessScope,scopeResolved:false}))
 await loadScopedConversation(scope,valueShop(scope),businessScope,true)
}
export function sendChat(scope: string, config: Omit<ChatRequest, 'key' | 'payload'>, context: ChatContext, contextLabel: string, businessScope:ConversationScope) {
  const value = session(scope); const content = value.draft.trim()
  if (!value.scopeResolved || !content || value.activeMessageId || value.activeRunId || value.historyLoading || running.has(scope)) return false
  const messageId = crypto.randomUUID(); const key = crypto.randomUUID(); const investigation = value.draftInvestigation
  loading.set(scope, (loading.get(scope) ?? 0) + 1)
  update(scope, v => ({ ...v, draft: '', draftInvestigation: undefined, draftOpportunity: undefined, activeMessageId: messageId, historyError: undefined, messages: [...v.messages, { id: crypto.randomUUID(), role: 'user', content, status: 'complete', contextLabel }, { id: messageId, role: 'assistant', content: '', status: 'connecting', contextLabel }] }))
  void (async () => {
    try {
      let id = Number(value.conversationId)
      if (!id) { const c = await conversationApi.ensure(context.shop_id,businessScope); if (session(scope).activeMessageId !== messageId) return; id = c.id; rememberConversation(scope, id); update(scope, v => ({ ...v, conversationId: id, businessScope, scopeResolved:true,conversationMeta:{scope_type:c.scope_type,scope_id:c.scope_id} })) }
      if (session(scope).activeMessageId !== messageId) return
      const request: ChatRequest = { ...config, url: config.url.replace('/conversations/0/chat', `/conversations/${id}/chat`), key, payload: { message: content, client_request_id: key, context: investigation ? { ...context, inventory_signal: investigation.context } : value.draftOpportunity ? { ...context, selected_opportunity_id: value.draftOpportunity.id } : context } }
      update(scope, v => ({ ...v, retryRequest: request })); start(scope, request, messageId)
    } catch (error) { update(scope, v => ({ ...v, activeMessageId: undefined, historyError: error instanceof Error ? error.message : '创建会话失败', draft: content, messages: v.messages.filter(m => m.id !== messageId) })) }
  })()
  return true
}
export function retryChat(scope: string, config: Omit<ChatRequest, 'key' | 'payload'>, context: ChatContext) {
  const value = session(scope); const last = value.messages.at(-1)
  if (value.activeMessageId || value.activeRunId || running.has(scope) || !last || last.role !== 'assistant' || !['error', 'stopped'].includes(last.status)) return
  const runID = last.runId
  if (!runID && value.retryRequest) { start(scope, value.retryRequest, last.id); return }
  if (!runID) return
  const key = crypto.randomUUID()
  const request: ChatRequest = { ...config, key, payload: { retry_of_run_id: runID, client_request_id: key, context } }
  update(scope, v => ({ ...v, activeMessageId: last.id, retryRequest: request, messages: v.messages.map(m => m.id === last.id ? { ...m, content: '', status: 'connecting', error: undefined, tools: [] } : m) }))
  start(scope, request, last.id)
}
