import { StatusBadge } from '@/components/business/status-badge'
import { useCallback, useState } from 'react'
import type { FormEvent } from 'react'
import { memoryApi } from '@/api/memories'
import type { StoreMemory } from '@/api/memories'
import { BusinessCard, DataTable, ErrorNotice, Pager, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { formStrings } from '@/lib/business-helpers'
import { dateTime } from '@/lib/format'

const labels: Record<string,string> = { goal: '经营目标', preference: '经营偏好', audience: '目标客群', supplier_constraint: '供应商约束', risk_preference: '风险偏好' }
const statuses: Record<string,string> = { candidate: '待确认', confirmed: '已确认', rejected: '已拒绝', superseded: '已被替代' }
export function StoreMemories() {
  const shop = useConnectionStore(s => s.shopId); const [status,setStatus] = useState(''); const [page,setPage] = useState(1); const [editing,setEditing] = useState<StoreMemory>()
  const resource = useApiResource(useCallback(signal => memoryApi.list(shop,status,page,signal),[shop,status,page]))
  const m = useApiMutation(); const key = useIdempotencyKey()
  const confirm = async (row: StoreMemory, status: string) => { const result = await m.run(() => memoryApi.patch(shop,row,{status,expires_at:row.expires_at},key.get({id:row.id,version:row.version,status}))); if(result.ok) key.reset() }
  return <BusinessCard><h2 className="section-title">店铺长期记忆</h2><p className="form-hint">已确认且未到期的偏好可跨会话使用。模型提出的候选需你确认；库存、销量和当前资金仍以业务查询为准。删除记忆后清空其内容并停止注入，历史对话记录仍保留。</p>
    <label>记忆状态<select aria-label="记忆状态" value={status} onChange={e=>{setStatus(e.target.value);setPage(1)}}><option value="">全部状态</option>{Object.entries(statuses).map(([s,l])=><option value={s} key={s}>{l}</option>)}</select></label>
    <ResourceView resource={resource}>{result=><><DataTable rows={result.data} rowKey={r=>r.id} columns={[
      {key:'memory',label:'偏好',render:r=><>{labels[r.type]} · {r.key}<p>{r.value}</p></>},
      {key:'status',label:'状态与到期',render:r=><><StatusBadge domain="memory" status={r.status}/><small>{r.expires_at?dateTime(r.expires_at):'未设到期'}</small></>},
      {key:'source',label:'来源',render:r=>r.source_message_id?`会话 #${r.source_conversation_id} / 消息 #${r.source_message_id}`:'店主手工填写'},
      {key:'actions',label:'操作',render:r=><div className="form-actions">{r.status==='candidate'&&<><Button size="sm" disabled={m.pending} onClick={()=>confirm(r,'confirmed')}>确认记忆</Button><Button size="sm" variant="ghost" disabled={m.pending} onClick={()=>confirm(r,'rejected')}>拒绝</Button></>}<Button size="sm" variant="outline" onClick={()=>setEditing(r)}>修正</Button><Button size="sm" variant="ghost" disabled={m.pending} onClick={()=>m.run(()=>memoryApi.remove(shop,r.id))}>删除</Button></div>},
    ]}/><Pager pagination={result.pagination} onPage={setPage}/></>}</ResourceView><ErrorNotice error={m.error}/>
    <details open={!!editing} key={editing?.id??'new'}><summary>{editing?'修正并确认记忆':'添加已确认偏好'}</summary><MemoryForm row={editing} onDone={()=>setEditing(undefined)}/>{editing&&<Button variant="ghost" onClick={()=>setEditing(undefined)}>取消修正</Button>}</details>
  </BusinessCard>
}
function MemoryForm({row,onDone}:{row?:StoreMemory;onDone:()=>void}) {
  const shop=useConnectionStore(s=>s.shopId);const m=useApiMutation();const key=useIdempotencyKey();const [error,setError]=useState<unknown>()
  const submit=async(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();setError(undefined);try{const v=formStrings(e);const expires=v.expires_at?new Date(`${v.expires_at}T23:59:59+08:00`).toISOString():null;const body={type:row?.type??v.type,key:row?.key??v.key.trim(),value:v.value.trim(),status:'confirmed',expires_at:expires};const result=await m.run(()=>row?memoryApi.patch(shop,row,{value:body.value,status:'confirmed',expires_at:expires},key.get({...body,version:row.version})):memoryApi.create(shop,body,key.get(body)));if(result.ok){key.reset();onDone()}}catch(e){setError(e)}}
  return <form className="business-form" onSubmit={submit}><div className="form-grid"><label>记忆类型<select name="type" aria-label="记忆类型" disabled={!!row} defaultValue={row?.type??'preference'}>{Object.entries(labels).map(([v,l])=><option key={v} value={v}>{l}</option>)}</select></label><label>记忆键<Input name="key" aria-label="记忆键" maxLength={100} required readOnly={!!row} defaultValue={row?.key} placeholder="例如：选品风格"/></label></div><label>偏好内容<Textarea name="value" aria-label="偏好内容" required maxLength={1000} defaultValue={row?.value}/></label><label>记忆到期日期（可选）<Input type="date" name="expires_at" aria-label="记忆到期日期" defaultValue={row?.expires_at?.slice(0,10)}/></label><ErrorNotice error={error||m.error}/><SubmitButton pending={m.pending}>{row?'保存修正并确认':'保存已确认偏好'}</SubmitButton></form>
}
