import { StatusBadge } from '@/components/business/status-badge'
import { useCallback, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { ArrowUpRight, Sparkles, X } from 'lucide-react'
import { api } from '@/api/business'
import { actionKindLabels } from '@/api/decisions'
import type { Opportunity, OpportunityDetail, OpportunityEvidence } from '@/api/types'
import { ErrorNotice, ResourceView, SubmitButton } from '@/components/business/common'
import { MerchandiseImage } from '@/components/business/merchandise-image'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { usePageContext } from '@/hooks/use-page-context'
import { Input } from '@/components/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { formStrings } from '@/lib/business-helpers'
import { dateTime, money } from '@/lib/format'
import { opportunityLabels, sourceModes } from '@/lib/radar'
import { useConnectionStore } from '@/stores/connection-store'
import { SimulationReview } from './simulation-review'
import { OpportunityCharts } from './opportunity-charts'
import { isSimulatedOpportunity, opportunityConclusion, opportunityMetrics, opportunityNextStep, opportunityTitle } from './opportunity-presentation'

export function OpportunityDetailDialog({id,onClose,onInvestigate}:{id:number;onClose:()=>void;onInvestigate:(o:Opportunity)=>void}) {
  const shop = useConnectionStore(s => s.shopId)
  const resource = useApiResource(useCallback(signal => api.opportunity(shop,id,signal),[shop,id]))
  const mutation = useApiMutation()
  const analysis = useApiMutation(false)
  const key = useIdempotencyKey()
  const [tab,setTab] = useState('overview')
  const [simulating,setSimulating] = useState(false)
  const [simulationActions,setSimulationActions] = useState<HTMLDivElement|null>(null)
  const scroller = useRef<HTMLDivElement>(null)
  const selectTab = (value:string) => { setTab(value); scroller.current?.scrollTo({top:0}) }
  const o = resource.data
  usePageContext({page:simulating?'opportunity_simulation':'opportunity_detail',entity:{type:'opportunity',id,name:o?.title},selected_opportunity_id:id,pending:simulating},20)
  const activeTask = o?.tasks.some(t => t.status !== 'completed' && t.status !== 'canceled')
  const changeStatus = async(status:string) => {
    if(!o)return
    const result = await mutation.run(() => api.patchOpportunity(shop,o,status,key.get({id:o.id,version:o.version,status})))
    if(result.ok)key.reset()
  }
  const simulate = () => { setSimulating(true); scroller.current?.scrollTo({top:0}) }
  return <Dialog open onOpenChange={open=>{if(!open)onClose()}}><DialogContent className="opportunity-dialog" showCloseButton={false}>
      <header className="opportunity-dialog-header">
        <div><div className="opportunity-detail-badges">{o&&<Badge variant="secondary">{o.kind.startsWith('internal_')?'内部发现':'外部发现'}</Badge>}{o&&<StatusBadge domain={o.status==='archived'||!o.signal_active?"opportunity":"recommendation"} status={o.status==='archived'?'archived':!o.signal_active?'inactive':o.recommendation}/>}{o&&(isSimulatedOpportunity(o)||o.external_sources?.some(s=>/模拟|fixture/i.test(s.provider)))&&<Badge variant="outline">模拟数据</Badge>}</div>
          <DialogTitle>{simulating?'验证方案':o?opportunityTitle(o):'机会详情'}</DialogTitle>
          <DialogDescription className="sr-only">先看经营结论，通过标签查看商品和证据；底部操作始终可用。</DialogDescription>
          {o&&<p className="opportunity-updated">最近更新：{dateTime(o.last_scanned_at)}</p>}
        </div>
        <Button variant="ghost" size="icon" aria-label="关闭机会详情" onClick={onClose}><X/></Button>
      </header>
      <div className="opportunity-dialog-scroll" ref={scroller}>
        <ResourceView resource={resource}>{value => simulating
          ? <SimulationReview id={value.id} actionsHost={simulationActions}/>
          : <>
            <section className="opportunity-conclusion"><h3>{!value.signal_active?'先更新信号，再作判断':value.recommendation==='follow_up'?'值得进一步调查':value.recommendation==='do_not_follow'?'暂缓新增投入':'先观察，再决定是否投入'}</h3><p>{opportunityConclusion(value)}</p>
              <dl className="opportunity-key-metrics">{opportunityMetrics(value).map(metric=><div key={metric.label}><dt>{metric.label}</dt><dd>{metric.value}</dd><small>{metric.note}</small></div>)}</dl>
            </section>
            <Tabs value={tab} onValueChange={next=>selectTab(String(next))} className="opportunity-detail-tabs">
              <TabsList variant="line" aria-label="机会详情分类"><TabsTrigger value="overview">机会概览</TabsTrigger><TabsTrigger value="products">关联商品</TabsTrigger><TabsTrigger value="evidence">证据与风险</TabsTrigger></TabsList>
              <TabsContent value="overview"><OpportunityOverview opportunity={value} onProducts={()=>selectTab('products')}/></TabsContent>
              <TabsContent value="products"><RelatedProducts opportunity={value}/></TabsContent>
              <TabsContent value="evidence"><EvidencePanel opportunity={value} pending={mutation.pending} onStatus={changeStatus}/></TabsContent>
            </Tabs>
            {!!value.action_plans?.length&&<section className="opportunity-existing-actions"><h4>已有行动方案</h4>{value.action_plans.map(plan=><Link key={plan.id} to={`/decisions?decision_id=${plan.id}&opportunity_id=${value.id}`}><span>{plan.problem}</span><small>{actionKindLabels[plan.action_kind||'restock']} · <StatusBadge domain="decision" status={plan.status}/></small><ArrowUpRight aria-hidden="true"/></Link>)}</section>}
            {!!value.tasks.length&&<details className="opportunity-technical"><summary>已有验证任务 · {value.tasks.length}</summary>{value.tasks.map(task=><p key={task.id}><Link className="text-link" to={`/tasks?task_id=${task.id}&opportunity_id=${value.id}`}>{task.title} →</Link> <StatusBadge domain="task" status={task.status} size="compact"/></p>)}</details>}
          </>}
        </ResourceView>
      </div>
      <footer className="opportunity-dialog-footer">
        <ErrorNotice error={mutation.error||analysis.error}/>
        <div className="opportunity-footer-row">{simulating?<><Button variant="outline" onClick={()=>setSimulating(false)}>返回机会详情</Button><div ref={setSimulationActions} className="simulation-footer-host"/></>:<>
          <span className="opportunity-footer-hint"><>{o?.status==='watching'&&<StatusBadge domain="opportunity" status="watching" label="已关注" size="compact"/>}{o?.status==='watching'?' 定时复盘需另启动观察方案':'关注仅作标记；观察验证可在情景模拟中启动'}</></span>
          <div><Button variant="outline" disabled={!o||mutation.pending||o.status==='watching'||o.status==='archived'} title="标记关注此机会，不会创建定时验证任务" onClick={()=>changeStatus('watching')}>{o?.status==='watching'?'观察中':'持续观察'}</Button><Button variant="outline" disabled={!o||o.status==='archived'||activeTask} onClick={simulate}>情景模拟</Button><Button disabled={!o||analysis.pending} onClick={()=>o&&analysis.run(async()=>onInvestigate(o))}><Sparkles data-icon="inline-start"/>AI 深入分析</Button></div>
        </>}</div>
      </footer>
  </DialogContent></Dialog>
}

function OpportunityOverview({opportunity:o,onProducts}:{opportunity:OpportunityDetail;onProducts:()=>void}) {
  const products=o.dossier?.products??[]
  const marketChart=o.external_sources?.some(source=>(source.snapshots?.filter(p=>p.metric===source.metric&&p.heat!=null).length??0)>1)
  return <div className="opportunity-overview-layout">
    <section className="opportunity-trend-summary"><h4>{o.kind.startsWith('internal_')||(!marketChart&&products.length)?'店内成交趋势':'市场趋势'}</h4><OpportunityCharts opportunity={o} compact focus="primary"/></section>
    <div className="opportunity-overview-aside"><section><h4>与本店的关系</h4>{products.length?<><div className="opportunity-product-peek">{products.slice(0,2).map(p=><div key={p.product_id}><strong>{p.title}</strong><p>成交 {p.previous_units} → {p.current_units} 件 · 现货 {p.stock} 件</p></div>)}</div><button className="text-link" onClick={onProducts}>查看关联商品 →</button></>:<p>{o.match_reasons[0]||'尚未确定关联商品，先核对店铺匹配依据。'}</p>}</section><section className="opportunity-next-step"><h4>下一步建议</h4><p>{opportunityNextStep(o)}</p>{o.dossier?.counter_evidence_count!=null&&o.dossier.counter_evidence_count>0&&<p>已有 {o.dossier.counter_evidence_count} 条反证，请先查看“证据与风险”。</p>}</section></div>
  </div>
}

function RelatedProducts({opportunity:o}:{opportunity:OpportunityDetail}) {
  const products=o.dossier?.products??[]
  return <section className="opportunity-related-products"><p className="opportunity-panel-note">共关联 {o.dossier?.related_product_count??'待核对'} 款，当前展示 {products.length} 款。商品图片为展示配图。</p>{products.length?products.map(p=><article className="opportunity-product" key={p.product_id}><div className="opportunity-product-heading"><MerchandiseImage title={p.title}/><div><h4>{p.title}</h4><Link className="text-link" to={`/products?product_id=${p.product_id}`}>查看商品 →</Link></div></div><dl><div><dt>两期成交</dt><dd>{p.previous_units} → {p.current_units} 件</dd></div><div><dt>当前库存</dt><dd>{p.stock} 件</dd></div><div><dt>销售毛利</dt><dd>{p.profit.status==='no_sales'?<StatusBadge domain="profit" status="no_sales" size="compact"/>:p.profit.gross_profit==null?'未知':money(p.profit.gross_profit)}</dd></div><div><dt>库存成本</dt><dd>{p.inventory.inventory_cost==null?'未知':money(p.inventory.inventory_cost)}</dd></div><div><dt>销售成本覆盖</dt><dd>{p.profit.cost_coverage==null?'未知':`${(p.profit.cost_coverage*100).toFixed(0)}%`}</dd></div><div><dt>已建档缺货规格</dt><dd>{p.zero_stock_skus} 个</dd></div></dl><details><summary>查看订单与成本范围</summary><p>本期 {p.profit.order_count} 笔订单、{p.profit.customer_count} 位顾客；未知成本库存 {p.inventory.unknown_quantity} 件。</p><p>经营数据时间：{dateTime(o.dossier?.as_of)}。成交件数未扣退款，毛利按可追溯成本和收入归属计算。</p></details></article>):<p>暂无已确认的关联商品，可交给助手进一步核对。</p>}</section>
}

function groupEvidence(rows:OpportunityEvidence[]) {
  const groups=new Map<string,{row:OpportunityEvidence;records:OpportunityEvidence[]}>()
  for(const row of rows){const text=(row.kind==='counter'||row.source_mode==='manual_unverified'?row.text:row.text.replace(/\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)/g,'[观测时间]')).replace(/\s+/g,' ').trim();const key=JSON.stringify([row.kind,row.source_mode,row.source_name,text]);const group=groups.get(key);if(group){group.records.push(row)}else{groups.set(key,{row,records:[row]})}}
  return [...groups.values()]
}
function EvidencePanel({opportunity:o,pending,onStatus}:{opportunity:OpportunityDetail;pending:boolean;onStatus:(status:string)=>void}) {
  const groups=groupEvidence(o.evidence)
  const risks=[...new Set([...(o.risks??[]),...(o.dossier?.checks??[])])]
  return <div className="opportunity-evidence-panel"><section className={risks.length ? "risk-notice" : undefined}><h4>需要核对的风险</h4>{risks.length?<ul>{risks.map(r=><li key={r}>{r}</li>)}</ul>:<p>暂无已登记风险，仍需结合实际经营核对。</p>}<p className="opportunity-panel-note">店主声明的试错上限：{o.store_profile.effective_trial_cap==null?'待补齐':money(o.store_profile.effective_trial_cap)}。这是规划约束。</p></section>
    <section><h4>支持依据与反证</h4><p className="opportunity-panel-note">当前返回 {o.evidence.length} 条，按相同内容合并为 {groups.length} 组；历史共 {o.evidence_total} 条。</p>{groups.map(({row,records})=><article className="opportunity-evidence-group" key={row.id}><div><StatusBadge domain="evidence" status={row.kind==='counter'?'counter':'support'}/><small>{sourceModes[row.source_mode]??row.source_mode}</small></div><p>{row.text.replace(/。窗口截至.*$/,'。')}</p><details><summary>{row.source_name||'来源记录'} · {records.length} 条原始记录</summary>{records.map(record=><div className="opportunity-source-record" key={record.id}><time>{dateTime(record.observed_at)}</time><p>{record.text}</p><SourceLink url={record.source_url}/></div>)}</details></article>)}</section>
    <EvidenceForm id={o.id}/>
    <details className="opportunity-technical"><summary>原始数据与计算口径</summary><p>扫描时间：{dateTime(o.last_scanned_at)}；规则版本：{o.rule_version}；<StatusBadge domain="signalTier" status={o.signal_tier} size="compact"/>。</p><p>{o.signal_summary}</p>{o.match_reasons.map((reason,i)=><p key={`match:${i}`}>店铺匹配：{reason}</p>)}{o.assessment_reasons?.map((reason,i)=><p key={i}>{reason}</p>)}<p>初评毛利：{o.gross_profit==null?'未知':money(o.gross_profit)}；成本覆盖：{o.cost_coverage==null?'未知':`${(o.cost_coverage*100).toFixed(0)}%`}。</p><p>{o.dossier?.validation_hint}</p>{o.external_sources?.map(source=><section key={source.id}><strong>{source.provider} / {source.platform}</strong><p>{source.trend_reason}</p><p>最近观察：{dateTime(source.last_seen_at)}；同来源变化：{source.growth==null?'未知':`${(source.growth*100).toFixed(1)}%`}。</p>{source.snapshots?.map(snapshot=><p key={snapshot.id}>{dateTime(snapshot.fetched_at)} · 热度 {snapshot.heat??'未知'} · {snapshot.metric}</p>)}</section>)}{o.kind==='external_trend'&&<Link className="text-link" to={`/radar?view=topics&topic_id=${o.source_id}`}>查看手工趋势观测 →</Link>}</details>
    <details className="opportunity-technical"><summary>管理机会状态</summary><p><StatusBadge domain="opportunity" status={o.status}/></p><div className="form-actions">{['watching','investigating','archived'].filter(status=>status!==o.status).map(status=><Button key={status} variant="outline" disabled={pending} onClick={()=>onStatus(status)}>{opportunityLabels[status]}</Button>)}</div><p className="opportunity-panel-note">归档保留依据，关联行动或任务仍按自身状态处理。</p><Link className="text-link" to={`/decisions?create_from_opportunity=${o.id}&product_id=${o.product_id??o.dossier?.products[0]?.product_id??''}`}>自行制定行动方案 →</Link></details>
  </div>
}
function EvidenceForm({id}:{id:number}) {
  const shop=useConnectionStore(s=>s.shopId);const mutation=useApiMutation();const key=useIdempotencyKey()
  const submit=async(event:FormEvent<HTMLFormElement>)=>{event.preventDefault();const v=formStrings(event);const body={kind:v.kind,text:v.text.trim(),source_name:v.source_name.trim(),source_url:v.source_url.trim(),observed_at:new Date(`${v.date}T00:00:00+08:00`).toISOString()};const r=await mutation.run(()=>api.addOpportunityEvidence(shop,id,body,key.get(body)));if(r.ok)key.reset()}
  return <details className="opportunity-technical"><summary>补充支持或反证</summary><form className="business-form" onSubmit={submit}><div className="form-grid"><label>证据类型<select name="kind" aria-label="证据类型"><option value="counter">反证 / 风险</option><option value="support">支持依据</option></select></label><label>观测日期<Input name="date" aria-label="证据观测日期" type="date" required/></label></div><label>依据说明<Textarea name="text" aria-label="依据说明" maxLength={2000} required/></label><div className="form-grid"><label>来源名称<Input name="source_name" aria-label="证据来源名称" maxLength={100}/></label><label>来源链接<Input name="source_url" aria-label="证据来源链接" type="url"/></label></div><ErrorNotice error={mutation.error}/><SubmitButton pending={mutation.pending}>保存依据</SubmitButton></form></details>
}
function SourceLink({url}:{url:string}) {return /^https?:\/\//i.test(url)?<a className="text-link" href={url} target="_blank" rel="noreferrer">打开来源记录 →</a>:null}
