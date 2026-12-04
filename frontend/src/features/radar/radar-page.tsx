import { useCallback, useState } from 'react'
import { flushSync } from 'react-dom'
import type { FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { api } from '@/api/business'
import type { Opportunity, OpportunityDetail, RadarTopicDetail, RadarScanResult } from '@/api/types'
import { BusinessCard, DataTable, ErrorNotice, Modal, PageHeader, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { formStrings, useListParams } from '@/lib/business-helpers'
import { dateTime, money } from '@/lib/format'
import { opportunityKinds, opportunityLabels, sourceModes, recommendationLabels, signalTierLabels } from '@/lib/radar'
import { useConnectionStore } from '@/stores/connection-store'
import { prepareOpportunityInvestigation } from '@/features/chat/opportunity-investigation'
import { ExternalHotspots } from './external-hotspots'
import { OpportunityFeed } from './opportunity-feed'
import { BusinessTaskForm } from '@/features/tasks/tasks-page'

export function RadarPage() {
  const shop = useConnectionStore(s => s.shopId)
  const { params, page, update } = useListParams()
  const view = params.get('view') ?? 'all'
  const selected = Number(params.get('opportunity_id'))
  const topic = Number(params.get('topic_id'))
  const [creating, setCreating] = useState(false)
  const [notice, setNotice] = useState('')
  const [scanReport, setScanReport] = useState<{shop: number; result: RadarScanResult}>()
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const topics = useApiResource(useCallback(signal => api.radarTopics(shop, signal), [shop]))
  const scan = async () => {
    const result = await mutation.run(() => api.scanRadar(shop, key.get({ shop, operation: 'scan' })))
    if (result.ok) { key.reset(); const r = result.value; setScanReport(r.internal_evaluations && r.window ? {shop,result:r} : undefined); update({status:'',tier:'',page:1}); setNotice(`经营发现已更新：检查 ${r.internal_evaluations?.length ?? 0} 个商品，发现 ${r.internal_candidates} 条内部线索、${r.external_candidates} 条外部机会。`) }
  }
  const investigate = (o: Opportunity) => prepareOpportunityInvestigation(o, () => flushSync(() => update({ opportunity_id: '', page })))
  const secondary = view === 'sources' || view === 'topics'
  return <div className="page-content business-page radar-product-page">
    {secondary && <Link className="radar-back text-link" to="/radar">← 返回经营发现</Link>}
    <PageHeader title={view === 'sources' ? '数据源管理' : view === 'topics' ? '手工观察主题' : '机会雷达'} description={view === 'sources' ? '管理采集计划，核对候选与来源记录。' : view === 'topics' ? '为尚未接入的数据记录统一口径的观察。' : '发现与你的店铺有关的变化，找到值得采取的下一步。'}>
      {secondary ? <Button variant="outline" onClick={() => { update({ view: 'topics', page: 1 }); setCreating(true) }}>添加观察主题</Button> : <><Button variant="outline" onClick={() => update({ view: 'sources', page: 1 })}>数据源管理</Button><Button disabled={mutation.pending} onClick={scan}>{mutation.pending ? '正在更新…' : '更新经营发现'}</Button></>}
    </PageHeader>
    {notice && scanReport?.shop === shop && <p className="radar-update-notice" role="status">{notice}</p>}<ErrorNotice error={mutation.error} />
    {!secondary && <OpportunityFeed onOpen={o => update({ opportunity_id: o.id, page })} onInvestigate={investigate} />}
    {!secondary && scanReport?.shop === shop && <details className="radar-update-details"><summary>查看本次更新明细</summary><ScanReport result={scanReport.result} /></details>}
    {view === 'sources' && <><div className="radar-source-nav"><Link className="text-link" to="/radar?view=topics">管理手工观察主题 →</Link><p>外部数据先核对相关性与趋势，符合条件后进入经营发现。</p></div><ExternalHotspots /></>}
    {view === 'topics' && <BusinessCard><ResourceView resource={topics}>{rows => <DataTable rows={rows} rowKey={t => t.id} columns={[
      { key: 'name', label: '主题', render: t => <button className="text-link" onClick={() => update({ topic_id: t.id, page })}>{t.name}</button> },
      { key: 'metric', label: '固定观测口径', render: t => `${t.metric_name}（${t.unit}）` },
      { key: 'source', label: '来源', render: t => <>{t.source_name}<small>手工记录 · 未核验</small></> },
      { key: 'match', label: '匹配关键词', render: t => t.keywords.join('、') },
    ]} />}</ResourceView></BusinessCard>}
    {creating && <Modal open wide title="添加观察主题" onClose={() => setCreating(false)}><TopicForm onDone={id => { setCreating(false); update({ view: 'topics', topic_id: id, page: 1 }) }} /></Modal>}
    {topic > 0 && <Modal open wide title="趋势观测与来源" onClose={() => update({ topic_id: '', page })}><TopicDetail id={topic} /></Modal>}
    {selected > 0 && <Modal open wide title="机会详情" description="查看发现、店铺关联、证据与下一步行动。" onClose={() => update({ opportunity_id: '', page })}><OpportunityDetailView id={selected} onInvestigate={investigate} /></Modal>}
  </div>
}

function TopicForm({ onDone }: { onDone: (id: number) => void }) {
  const shop = useConnectionStore(s => s.shopId); const m = useApiMutation(); const key = useIdempotencyKey()
  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault(); const v = formStrings(e)
    const body = { name: v.name.trim(), keywords: v.keywords.split(/[,，、]/).map(s => s.trim()).filter(Boolean), source_name: v.source_name.trim(), source_url: v.source_url.trim(), metric_name: v.metric_name.trim(), unit: v.unit.trim() }
    const r = await m.run(() => api.createRadarTopic(shop, body, key.get(body))); if (r.ok) { key.reset(); onDone(r.value.id) }
  }
  return <form className="business-form" onSubmit={submit}>
    <label>主题名称<Input name="name" aria-label="主题名称" required maxLength={100} placeholder="例如：复古工装讨论" /></label>
    <label>匹配关键词<Input name="keywords" aria-label="匹配关键词" required placeholder="工装、复古（2至30字，逗号分隔）" /></label>
    <div className="form-grid"><label>来源名称<Input name="source_name" aria-label="来源名称" required maxLength={100} /></label><label>来源链接<Input name="source_url" aria-label="来源链接" type="url" placeholder="https://…" /></label><label>观测指标<Input name="metric_name" aria-label="观测指标" required maxLength={100} placeholder="例如：当日相关讨论条数" /></label><label>观测单位<Input name="unit" aria-label="观测单位" required maxLength={100} placeholder="条" /></label></div>
    <p className="form-hint">每个主题保持同一来源、统计口径和单位。链接只用于记录依据，不会自动抓取；首版每店最多50个主题。</p>
    <ErrorNotice error={m.error} /><SubmitButton pending={m.pending}>保存观察主题</SubmitButton>
  </form>
}

function TopicDetail({ id }: { id: number }) {
  const shop = useConnectionStore(s => s.shopId)
  const r = useApiResource(useCallback(signal => api.radarTopic(shop, id, signal), [shop, id]))
  return <ResourceView resource={r}>{t => <TopicContents topic={t} />}</ResourceView>
}
function TopicContents({ topic: t }: { topic: RadarTopicDetail }) {
  const shop = useConnectionStore(s => s.shopId); const m = useApiMutation(); const key = useIdempotencyKey(); const [error, setError] = useState<unknown>()
  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault(); setError(undefined)
    try { const v = formStrings(e); const body = { observed_at: new Date(`${v.date}T00:00:00+08:00`).toISOString(), value: Number(v.value), source_url: v.source_url.trim(), note: v.note.trim() }; if (!Number.isFinite(body.value)) throw new Error('请输入有效观测值')
      const r = await m.run(() => api.addRadarObservation(shop, t.id, body, key.get(body))); if (r.ok) key.reset()
    } catch (e) { setError(e) }
  }
  const a = t.analysis
  return <div className="business-form"><h3>{t.name}</h3><p>{t.source_name} · {t.metric_name}（{t.unit}） · 手工记录未核验</p><SourceLink url={t.source_url ?? ''} />
    <div className="radar-analysis"><strong>{a.eligible ? '趋势门槛已达到' : '继续观察'}</strong><p>{a.reason}</p><p>上期 {a.previous_samples} 天 / 均值 {a.previous_mean?.toFixed(2) ?? '未知'} → 本期 {a.current_samples} 天 / 均值 {a.current_mean?.toFixed(2) ?? '未知'}；增长率 {a.growth == null ? '未知' : `${(a.growth * 100).toFixed(1)}%`}；Z 分数 {a.z_score?.toFixed(2) ?? '未知'}</p><small>仅比较已完成日期：{dateTime(a.previous_start_at)} 至 {dateTime(a.end_at)}，两个等长7天窗口。每期至少3天、上期均值至少5、均值增长至少30%。</small></div>
    <TrendChart topic={t} />
    <details><summary>查看最近60天观测记录（{t.observations.length} 条）</summary><DataTable rows={t.observations} rowKey={o => o.id} columns={[
      { key: 'date', label: '日期', render: o => dateTime(o.observed_at) }, { key: 'value', label: t.metric_name, render: o => `${o.value} ${t.unit}` }, { key: 'source', label: '来源与说明', render: o => <><SourceLink url={o.source_url} /><small>{o.note || '无补充说明'}</small></> },
    ]} /></details>
    <h4>记录一天的观测</h4><form className="business-form" onSubmit={submit}>
      <div className="form-grid"><label>观测日期<Input name="date" aria-label="观测日期" type="date" required /></label><label>观测值（{t.unit}）<Input name="value" aria-label="观测值" type="number" min="0" max="1000000000000" step="any" required /></label></div>
      <label>本次来源链接<Input name="source_url" aria-label="本次来源链接" type="url" defaultValue={t.source_url ?? ''} /></label><label>口径或样本说明<Textarea name="note" aria-label="口径或样本说明" maxLength={1000} /></label>
      <p className="form-hint">最近60天内，每个上海日期只保存一个值，重复日期会拒绝。当天尚未结束的值不参与趋势检测。</p><ErrorNotice error={error || m.error} /><SubmitButton pending={m.pending}>保存当日观测</SubmitButton>
    </form>
  </div>
}
function TrendChart({ topic }: { topic: RadarTopicDetail }) {
  if (!topic.observations.length) return <p className="form-hint">还没有观测，先记录来源数据。</p>
  const rows = topic.observations; const max = Math.max(1, ...rows.map(o => o.value)); const start = new Date(rows[0].observed_at).getTime(); const span = Math.max(86400000, new Date(rows[rows.length - 1].observed_at).getTime() - start)
  const points = rows.map(o => `${20 + (new Date(o.observed_at).getTime() - start) / span * 560},${130 - o.value / max * 110}`).join(' ')
  return <figure className="radar-chart"><svg viewBox="0 0 600 155" role="img" aria-label={`${topic.name}每日${topic.metric_name}观测折线，详细数值见观测记录表`}><path d="M20 15V130H580" fill="none" stroke="currentColor" opacity=".2" /><polyline points={points} fill="none" stroke="var(--chart-1)" strokeWidth="3" />{rows.map(o => <circle key={o.id} cx={20 + (new Date(o.observed_at).getTime() - start) / span * 560} cy={130 - o.value / max * 110} r="4" fill="currentColor"><title>{dateTime(o.observed_at)}：{o.value}{topic.unit}</title></circle>)}</svg><figcaption>{topic.metric_name} · {topic.unit}，按实际观测日期间隔绘制；缺失日期未补值。</figcaption></figure>
}

function OpportunityDetailView({ id, onInvestigate }: { id: number; onInvestigate: (o:Opportunity)=>void }) {
  const shop = useConnectionStore(s => s.shopId)
  const r = useApiResource(useCallback(signal => api.opportunity(shop, id, signal), [shop, id]))
  return <ResourceView resource={r}>{o => <OpportunityContents opportunity={o} onInvestigate={onInvestigate} />}</ResourceView>
}
function OpportunityContents({ opportunity: o, onInvestigate }: { opportunity: OpportunityDetail; onInvestigate: (o:Opportunity)=>void }) {
  const shop = useConnectionStore(s => s.shopId); const m = useApiMutation(); const key = useIdempotencyKey(); const [creating, setCreating] = useState(false); const navigate = useNavigate()
  const changeStatus = async (status: string) => { const r = await m.run(() => api.patchOpportunity(shop, o, status, key.get({ id: o.id, version: o.version, status }))); if (r.ok) key.reset() }
  if (creating) return <div className="business-form"><Button variant="outline" onClick={() => setCreating(false)}>返回机会依据</Button><BusinessTaskForm seed={{ title: `${o.title} · 小额验证`, productId: o.product_id, objective: o.dossier?.validation_hint ?? '先核对来源与反证，观察本店实际成交验证需求。' }} submitOverride={(body, k) => api.opportunityToTask(shop, o.id, body, k)} onDone={id => navigate(`/tasks?task_id=${id}`)} /></div>
  const active = o.tasks.some(t => t.status !== 'completed' && t.status !== 'canceled')
  return <div className="business-form radar-opportunity-detail"><header className="radar-detail-heading"><p>{recommendationLabels[o.recommendation] ?? '待评估'}</p><h3>{o.title}</h3></header><section className="radar-detail-section"><h4>发生了什么</h4><p className="form-hint">{opportunityKinds[o.kind]} · {opportunityLabels[o.status]}</p><p>{o.signal_summary}</p><p>{signalTierLabels[o.signal_tier] ?? '待重新扫描'} · {o.entry_mode === 'manual' ? '人工纳入观察' : '规则发现'}</p>
    <p className="form-hint">{o.signal_active ? '最近扫描继续命中信号。' : '最近扫描未继续命中，请复查最新数据。'}扫描时间：{dateTime(o.last_scanned_at)}</p>
    </section><section className="radar-detail-section"><h4>与本店有什么关系</h4><div className="radar-analysis">{o.match_reasons.map((r, i) => <p key={i}>{r}</p>)}<p>店主声明的有效试错上限：{o.store_profile.effective_trial_cap == null ? '未知，需补齐店铺画像后才能审批行动' : money(o.store_profile.effective_trial_cap)}</p><small>金额为店主声明，非银行余额；任务创建后审批和运行时重新检查。</small></div>
    {o.dossier && <div className="radar-analysis"><strong>关联商品的实际经营情况</strong><p>当前数据时间：{dateTime(o.dossier.as_of)}；已登记反证 {o.dossier.counter_evidence_count} 条。</p>
      <DataTable rows={o.dossier.products} rowKey={p=>p.product_id} columns={[
       {key:'title',label:'关联商品',image:p=>p.title,render:p=>p.title},
       {key:'sales',label:'两期成交',render:p=><>{p.previous_units} → {p.current_units} 件<small>窗口 {p.profit.order_count} 笔订单 / {p.profit.customer_count} 位顾客</small></>},
       {key:'stock',label:'当前库存',render:p=><>{p.stock} 件<small>已建档缺货规格 {p.zero_stock_skus} 个</small></>},
       {key:'cost',label:'成本与毛利',render:p=><>库存成本 {p.inventory.inventory_cost==null?'未知':money(p.inventory.inventory_cost)}<small>窗口毛利 {p.profit.status==='no_sales'?'本期无成交':p.profit.gross_profit==null?'未知':money(p.profit.gross_profit)}；成本覆盖 {p.profit.cost_coverage==null?'未知':`${(p.profit.cost_coverage*100).toFixed(0)}%`}</small></>},
      ]}/><small>共关联 {o.dossier.related_product_count} 个商品，展示最多5个。当前经营数据与上次扫描的信号时间分开记录。</small>
      {o.dossier.checks.map((check,i)=><p key={i}>{check}</p>)}<strong>下一步验证</strong><p>{o.dossier.validation_hint}</p>
    </div>}
    </section><section className="radar-detail-section"><h4>证据与风险</h4>
   <div className="radar-analysis"><strong>{recommendationLabels[o.recommendation] ?? '待评估'} · 规则初评</strong>{o.assessment_reasons?.map((r,i)=><p key={i}>{r}</p>)}<p>本窗口毛利：{o.gross_profit == null ? '未知' : money(o.gross_profit)}；成本覆盖：{o.cost_coverage == null ? '未知' : `${(o.cost_coverage*100).toFixed(0)}%`}</p>{o.risks?.map((r,i)=><small className="block" key={i}>{r}</small>)}<small>初评用于筛选调查对象。点击“AI 深入分析”，结合库存、成本、历史成交、预算和反证形成待审核建议。</small></div>
   {o.hotspot && <div className="radar-analysis"><strong>外部趋势依据</strong><p>{o.hotspot.provider} · {o.hotspot.platform} · {o.hotspot.trend_reason}</p><p>采集时间：{dateTime(o.hotspot.last_seen_at)}；同源快照 {o.hotspot.snapshot_count ?? o.hotspot.snapshots.length} 条；变化 {o.hotspot.growth == null ? '未知' : `${(o.hotspot.growth*100).toFixed(1)}%`}</p></div>}

    {!!o.external_sources?.length && <details><summary>分来源核对（{o.external_sources.length} 条）</summary>{o.external_sources.map(source=><p key={source.id}>{source.provider} / {source.platform} · {dateTime(source.last_seen_at)} · {source.trend_reason} · 同源变化 {source.growth==null?'未知':`${(source.growth*100).toFixed(1)}%`}</p>)}</details>}
    <p className="form-hint">已保存 {o.evidence_total} 条来源证据，展示最近30条。支持依据与反证需一起判断。</p>
    {o.evidence.map(e => <article className={`radar-evidence ${e.kind === 'counter' ? 'counter' : ''}`} key={e.id}><strong>{e.kind === 'counter' ? '反证 / 风险' : '支持依据'} · {sourceModes[e.source_mode] ?? e.source_mode}</strong><p>{e.text}</p><small>{e.source_name} · {dateTime(e.observed_at)}</small><SourceLink url={e.source_url} /></article>)}
    <EvidenceForm id={o.id} />
    </section><section className="radar-detail-section"><h4>下一步行动</h4><p>{o.dossier?.validation_hint ?? '先核对真实需求、商品成本与预算，再创建小额验证方案。'}</p>
    <div className="form-actions"><Button variant="outline" disabled={m.pending} onClick={()=>m.run(async()=>onInvestigate(o))}>AI 深入分析</Button><Button disabled={o.status === 'archived' || active} onClick={() => setCreating(true)}>创建验证任务</Button></div><ErrorNotice error={m.error} />
    {active && <p className="form-hint">已有进行中的验证任务，可打开下方任务继续处理。</p>}
    <details><summary>管理机会状态</summary><div className="form-actions">{['watching', 'investigating', 'archived'].filter(s => s !== o.status).map(s => <Button key={s} variant="outline" disabled={m.pending} onClick={() => changeStatus(s)}>{opportunityLabels[s]}</Button>)}</div><p className="form-hint">归档保留依据，不会暂停关联任务。</p></details>
    <h4>关联验证任务</h4>{o.tasks.length ? o.tasks.map(t => <Link key={t.id} to={`/tasks?task_id=${t.id}`}>#{t.id} · {t.title} · 打开任务</Link>) : <p className="form-hint">还没有验证任务。输入明确的成本假设与预算后，可保存待审批方案。</p>}
    <p className="form-hint">归档机会会保留依据，关联任务继续按自身状态运行；暂停任务请打开任务详情。</p>
    {o.kind === 'external_trend' && <Link to={`/radar?view=topics&topic_id=${o.source_id}`}>查看原始主题时序与检测口径</Link>}
  </section></div>
}
function EvidenceForm({ id }: { id: number }) {
  const shop = useConnectionStore(s => s.shopId); const m = useApiMutation(); const key = useIdempotencyKey()
  const submit = async (e: FormEvent<HTMLFormElement>) => { e.preventDefault(); const v = formStrings(e); const body = { kind: v.kind, text: v.text.trim(), source_name: v.source_name.trim(), source_url: v.source_url.trim(), observed_at: new Date(`${v.date}T00:00:00+08:00`).toISOString() }; const r = await m.run(() => api.addOpportunityEvidence(shop, id, body, key.get(body))); if (r.ok) key.reset() }
  return <details><summary>补充支持或反证</summary><form className="business-form" onSubmit={submit}><div className="form-grid"><label>证据类型<select name="kind" aria-label="证据类型"><option value="counter">反证 / 风险</option><option value="support">支持依据</option></select></label><label>证据观测日期<Input name="date" aria-label="证据观测日期" type="date" required /></label></div><label>依据说明<Textarea name="text" aria-label="依据说明" required maxLength={2000} /></label><div className="form-grid"><label>证据来源名称<Input name="source_name" aria-label="证据来源名称" maxLength={100} /></label><label>证据来源链接<Input name="source_url" aria-label="证据来源链接" type="url" /></label></div><ErrorNotice error={m.error} /><SubmitButton pending={m.pending}>保存依据</SubmitButton></form></details>
}
function SourceLink({ url }: { url: string }) { return /^https?:\/\//i.test(url) ? <a className="text-link" href={url} target="_blank" rel="noreferrer">打开来源记录</a> : null }

function ScanReport({ result }: { result: RadarScanResult }) {
  const rows = [...result.internal_evaluations].sort((a,b) => b.current_units-a.current_units || b.previous_units-a.previous_units)
  return <BusinessCard><h3>本次内部扫描明细</h3>
    <p>已检查 {rows.length} 个商品，本期成交 {rows.reduce((sum,r)=>sum+r.current_units,0)} 件，上期 {rows.reduce((sum,r)=>sum+r.previous_units,0)} 件；发现 {result.internal_candidates} 条内部线索：达标 {result.internal_established ?? 0}，观察 {result.internal_watch ?? 0}。</p>
    <p className="form-hint">本期：{dateTime(result.window.start_at)} 至 {dateTime(result.window.end_at)}；上期从 {dateTime(result.window.previous_start_at)} 起，为等长7天窗口。成交件数未扣退款；低基数增幅只作观察。</p>
    {!result.internal_candidates && <p role="status">扫描成功，本期没有商品达到畅销或增长门槛。下表列出具体原因，低样本变化仍保留在明细中。</p>}
    <details open={!result.internal_candidates}><summary>查看 {rows.length} 个商品的判断依据</summary><DataTable rows={rows} rowKey={r=>r.product_id} columns={[
      {key:'title',label:'商品',image:r=>r.title,render:r=>r.title},
      {key:'units',label:'上期 → 本期',render:r=>`${r.previous_units} → ${r.current_units} 件`},
      {key:'growth',label:'件数变化 / 本期占比',render:r=><>{r.units_growth==null?'基线不足':`${(r.units_growth*100).toFixed(1)}%`}<small>占比 {(r.sales_share*100).toFixed(1)}%</small></>},
      {key:'result',label:'判断结果与原因',render:r=><>{r.matched_kind ? `${signalTierLabels[r.signal_tier] ?? ''} · ${opportunityKinds[r.matched_kind]}` : '暂无线索'}{r.reasons.map((reason,i)=><small key={i}>{reason}</small>)}</>},
    ]}/></details>
  </BusinessCard>
}
