import { useCallback, useEffect, useState } from 'react'
import { conversationApi } from '@/api/conversations'
import { useApiResource } from '@/hooks/use-api-resource'
import { rememberConversation, useChatStore } from '@/stores/chat-store'
import { useConnectionStore } from '@/stores/connection-store'
import { Button } from '@/components/ui/button'
import { ErrorNotice } from '@/components/business/common'
import type { ConversationScope } from './types'
import { stopChat } from './chat-controller'

export function ConversationHistory({ scope, selected, onSelect }: { scope: string; businessScope:ConversationScope; selected?: number; onSelect: (id: number) => void }) {
  const shop = useConnectionStore(s => s.shopId); const revision = useChatStore(s => s.historyRevision)
  const [page, setPage] = useState(1); const [pending, setPending] = useState(false); const [error, setError] = useState<unknown>(); const [summary,setSummary] = useState<unknown>()
  const list = useApiResource(useCallback(signal => conversationApi.list(shop, page, signal, true), [shop, page]))
  const reload = list.reload
  useEffect(() => { reload() }, [revision, reload])
  const remove = async () => {
    if (!selected || pending) return; setPending(true); setError(undefined)
    try { stopChat(scope); await conversationApi.remove(shop, selected); rememberConversation(scope); useChatStore.getState().reset(scope); useChatStore.getState().refreshHistory() }
    catch (e) { setError(e) } finally { setPending(false) }
  }
  const rows = list.data?.data ?? []
  return <div className="chat-history-controls">
    <label className="sr-only" htmlFor="chat-conversation">历史会话</label>
    <select id="chat-conversation" aria-label="历史会话" value={selected ?? ''} disabled={pending || list.loading} onChange={e => { if (e.target.value) onSelect(Number(e.target.value)) }}>
      <option value="">选择历史会话</option>
      {selected && !rows.some(c => c.id === selected) && <option value={selected}>当前会话 #{selected}</option>}
      {rows.map(c => <option key={c.id} value={c.id}>{c.title} · #{c.id}{c.active_run_id ? ' · 执行中' : ''}</option>)}
    </select>
    <Button variant="ghost" size="sm" aria-label="刷新会话列表" onClick={list.reload}>刷新</Button>
    <Button variant="ghost" size="sm" aria-label="删除当前会话" disabled={!selected || pending} onClick={remove}>删除</Button>
    {list.data && list.data.pagination.total > 50 && <div><Button variant="ghost" size="sm" disabled={page === 1} onClick={() => setPage(p => p - 1)}>上页</Button><span>{page}</span><Button variant="ghost" size="sm" disabled={page * 50 >= list.data.pagination.total} onClick={() => setPage(p => p + 1)}>下页</Button></div>}
    <Button variant="ghost" size="sm" disabled={!selected} onClick={async()=>{try{setError(undefined);if(selected)setSummary(await conversationApi.summary(shop,selected))}catch(e){setError(e)}}}>查看历史摘要</Button>
    {summary!==undefined&&<details className="chat-summary" open><summary>历史摘要（原始消息保留）</summary><p>{summary==null?'当前对话尚未达到压缩预算。':'较早完整轮次已摘录，金额和实时经营状态需重新查询。'}</p>{summary!=null&&<pre className="chat-evidence-json">{JSON.stringify(summary,null,2)}</pre>}</details>}
    <ErrorNotice error={error || list.error} />
  </div>
}
