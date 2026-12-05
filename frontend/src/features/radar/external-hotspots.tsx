import { StatusBadge } from '@/components/business/status-badge'
import { useCallback, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import type { Opportunity } from '@/api/types'
import type { FormEvent } from 'react'
import { dataRequest, shopPath } from '@/api/client'
import { BusinessCard, DataTable, ErrorNotice, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { dateTime } from '@/lib/format'
import { useConnectionStore } from '@/stores/connection-store'
import { HotspotPool } from './hotspot-pool'
import './hotspot-pool.css'

export interface HotspotSnapshot { id: number; heat: number | null; rank: number | null; fetched_at: string; metric: string }
export interface Hotspot { image_url?: string; eligible:boolean; candidate_stage:string; category: string; tags: string[]; cluster_key: string; id: number; title: string; normalized_title: string; provider: string; platform: string; mode: string; keyword: string; url: string; heat: number | null; rank: number | null; last_seen_at: string; trend_status: string; trend_reason: string; growth: number | null; match_reasons: string[]; snapshots: HotspotSnapshot[] }
interface Endpoint { id: string; provider: string; platform: string; mode: string; label: string; price: string; currency: string }
interface Providers { endpoints: Endpoint[]; configured: Record<string, boolean> }
interface Source { id: number; endpoint: string; keyword: string; interval_hours: number; daily_limit: number; enabled: boolean; version: number; next_run_at: string; blocked_reason: string }
interface Collection { id: number; source_id: number; status: string; request_id: string; cost: string; currency: string; item_count: number; message: string; created_at: string; has_more: boolean }
export function ExternalHotspots() {
  const shop = useConnectionStore(s => s.shopId)
  const navigate=useNavigate()
  const [params] = useSearchParams()
  const providers = useApiResource(useCallback(signal => dataRequest<Providers>(shopPath(shop, 'radar/providers'), { signal }), [shop]))
  const sources = useApiResource(useCallback(signal => dataRequest<Source[]>(shopPath(shop, 'radar/sources'), { signal }), [shop]))
  const hotspots = useApiResource(useCallback(signal => dataRequest<Hotspot[]>(shopPath(shop, 'radar/hotspots'), { signal }), [shop]))
  const collections = useApiResource(useCallback(signal => dataRequest<Collection[]>(shopPath(shop, 'radar/collections'), { signal }), [shop]))
  const mutation = useApiMutation(); const keys = useIdempotencyKey(); const [notice, setNotice] = useState('')
  const [endpoint, setEndpoint] = useState('datax_douyin_hot')
  const spec = providers.data?.endpoints.find(e => e.id === endpoint)
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); const form = new FormData(event.currentTarget)
    const body = { endpoint, keyword: String(form.get('keyword') ?? '').trim(), interval_hours: Number(form.get('interval_hours')), daily_limit: Number(form.get('daily_limit')), enabled: form.get('enabled') === 'on' }
    const r = await mutation.run(() => dataRequest<Source>(shopPath(shop, 'radar/sources'), { method: 'POST', body, idempotencyKey: keys.get(body) }))
    if (r.ok) { keys.reset(); setNotice('采集源已保存。可立即采集；定时采集从下个计划时间开始。') }
  }
  const collect = async (source: Source) => {
    const result = await mutation.run(() => dataRequest<Collection>(shopPath(shop, `radar/sources/${source.id}/collections`), { method: 'POST', body: {}, idempotencyKey: keys.get({ collect: source.id }) }))
    if (result.ok) { keys.reset(); const r = result.value; setNotice(r.status === 'completed' ? `采集完成，保存 ${r.item_count} 条；本次费用 ${r.cost || '待供应商账单核对'} ${r.currency}。` : r.message || '采集正在处理，请刷新查看记录。') }
  }
  const promote = async (h:Hotspot) => {
    const r=await mutation.run(()=>dataRequest<Opportunity>(shopPath(shop,`radar/hotspots/${h.id}/opportunities`),{method:'POST',body:{},idempotencyKey:keys.get({promote:h.id})}))
    if(r.ok){keys.reset();const next=new URLSearchParams(params);next.set('view','external');next.set('opportunity_id',String(r.value.id));navigate(`/radar?${next}`)}
  }
  const toggle = async (source: Source) => {
    const body = { version: source.version, enabled: !source.enabled }
    const r = await mutation.run(() => dataRequest<Source>(shopPath(shop, `radar/sources/${source.id}`), { method: 'PATCH', body, idempotencyKey: keys.get({ id: source.id, ...body }) }))
    if (r.ok) keys.reset()
  }
  return <>
    <BusinessCard><h3>外部热点采集</h3>
      <p>被动发现抓取热榜和飙升话题；主动监测追踪指定关键词。采集后先进入候选池。相关且达到趋势门槛才自动入选；历史不足的相关候选可主动纳入观察。</p>
      <details open={sources.data?.length === 0 ? true : undefined}><summary>添加外部采集源</summary>
      <ResourceView resource={providers}>{p => <form className="business-form" onSubmit={submit}>
        <div className="form-grid"><label>数据接口<select aria-label="数据接口" value={endpoint} onChange={e => setEndpoint(e.target.value)}>{p.endpoints.map(e => <option key={e.id} value={e.id}>{e.provider === 'dataxapi' ? 'DataXAPI' : 'Feeda'} · {e.label}</option>)}</select></label>
          {spec?.mode === 'monitor' && <label>监测关键词<Input name="keyword" aria-label="监测关键词" required minLength={2} maxLength={60} placeholder="例如：复古工装裤" /></label>}
          <label>采集间隔（小时）<Input name="interval_hours" aria-label="采集间隔" type="number" min="1" max="168" defaultValue="6" required /></label>
          <label>每天最多调用次数<Input name="daily_limit" aria-label="每日调用上限" type="number" min="1" max="12" defaultValue="4" required /></label>
        </div>
        <p className="form-hint">{spec && <><StatusBadge domain="source" status={p.configured[spec.provider] ? 'configured' : 'unconfigured'} size="compact" /> · {spec.mode === 'monitor' ? '主动监测' : '被动发现'} · 文档单次价格 {spec.price} {spec.currency}。每次仅获取一页，按供应商实际账单记录费用。</>}</p>
        <label style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}><input name="enabled" type="checkbox" style={{ width: 'auto', minHeight: 'auto' }} />启用定时采集（按上述间隔及每日上限调用收费接口）</label>
        <SubmitButton pending={mutation.pending}>保存采集源</SubmitButton>
      </form>}</ResourceView></details>
      {notice && <p role="status">{notice}</p>}<ErrorNotice error={mutation.error} />
      <ResourceView resource={sources}>{rows => <>{!rows.length && <p className="form-hint">尚未配置采集源。保存后点击“采集一页”，开始积累真实快照。</p>}<DataTable rows={rows} rowKey={s => s.id} columns={[
        { key: 'source', label: '采集源', render: s => <>{providers.data?.endpoints.find(e => e.id === s.endpoint)?.label ?? s.endpoint}<small>{s.keyword || '热榜发现'}</small></> },
        { key: 'schedule', label: '采集计划', render: s => <><StatusBadge domain="source" status={s.blocked_reason ? 'blocked' : s.enabled ? 'enabled' : 'disabled'} size="compact" /><small>{s.enabled ? `每 ${s.interval_hours} 小时` : '手动采集'}</small><small>每日最多 {s.daily_limit} 次；{s.enabled ? `下次 ${dateTime(s.next_run_at)}` : '按需手动采集'}</small></> },
        { key: 'actions', label: '操作', render: s => <div className="form-actions"><Button variant="outline" disabled={mutation.pending || !!s.blocked_reason} onClick={() => collect(s)}>采集一页（收费）</Button><Button variant="outline" disabled={mutation.pending} onClick={() => toggle(s)}>{s.blocked_reason ? '已核对账单，重新启用' : s.enabled ? '关闭定时' : '启用定时'}</Button>{s.blocked_reason && <small>已暂停：{s.blocked_reason}。先核对供应商账单和密钥状态。</small>}</div> },
      ]} /></>}</ResourceView>
    </BusinessCard>
    <BusinessCard><ResourceView resource={hotspots}>{rows => <HotspotPool key={shop} rows={rows} pending={mutation.pending} onPromote={promote} />}</ResourceView></BusinessCard>
    <BusinessCard><h3>采集记录</h3><ResourceView resource={collections}>{rows => <DataTable rows={rows} rowKey={r => r.id} columns={[
      { key: 'time', label: '调用时间', render: r => dateTime(r.created_at) },
      { key: 'status', label: '结果', render: r => <><StatusBadge domain="collection" status={r.status} /><small>{r.item_count} 条 · {r.message}{r.has_more ? '（仅已取第一页）' : ''}</small></> },
      { key: 'cost', label: '实际费用', render: r => r.cost ? `${r.cost} ${r.currency}` : '未取得账单金额' },
      { key: 'request', label: '供应商请求号', render: r => r.request_id || '无' },
    ]} />}</ResourceView></BusinessCard>
  </>
}
