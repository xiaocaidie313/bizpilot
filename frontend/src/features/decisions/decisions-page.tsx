import { RelatedPageNavigation } from '@/components/business/related-page-navigation'
import { StatusBadge } from '@/components/business/status-badge'
import { usePageContext } from '@/hooks/use-page-context'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { useCallback, useState } from 'react'
import type { ReactNode } from 'react'
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs'
import './decision-detail.css'
import { DecisionDialog } from './decision-dialog'
import { decisionDisplayTitle, decisionLead } from './decision-presentation'
import { DecisionReport } from './decision-report'
import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { api } from '@/api/business'
import { decisionApi, decisionLabels, actionKindLabels } from '@/api/decisions'
import type { DecisionDetail, DecisionProposal } from '@/api/decisions'
import { BusinessCard, DataTable, ErrorNotice, Modal, PageHeader, Pager, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { formStrings, useListParams } from '@/lib/business-helpers'
import { dateTime, money, positiveId, toCents } from '@/lib/format'
import { useConnectionStore } from '@/stores/connection-store'

export function DecisionsPage(){
 const shop=useConnectionStore(s=>s.shopId);const {params,page,pageSize,update}=useListParams();const status=params.get('status')??'';const fromOpportunity=Number(params.get('create_from_opportunity'));const seedProduct=Number(params.get('product_id'));const id=Number(params.get('decision_id'));const[creating,setCreating]=useState(false)
 const rows=useApiResource(useCallback(signal=>decisionApi.list(shop,status,page,signal),[shop,status,page]))
 return <div className="page-content business-page"><PageHeader title="行动中心" description="把经营假设变成可执行、可观察、可复盘的行动方案。"><Button variant="outline" onClick={()=>useConnectionStore.getState().invalidate()}>刷新方案</Button><Button onClick={()=>setCreating(true)}>新增行动方案</Button></PageHeader>
      <RelatedPageNavigation section="actions" />
  <BusinessCard><p className="form-hint">从机会调查生成方案，或自行记录经营计划。先核对假设、执行事项、预算与停止条件，再采纳并登记实际行动。观察结果会保留为后续经营案例。</p><label>决策状态<select aria-label="决策状态" value={status} onChange={e=>update({status:e.target.value,page:1})}><option value="">全部状态</option>{Object.entries(decisionLabels).map(([s,l])=><option key={s} value={s}>{l}</option>)}</select></label></BusinessCard>
  <BusinessCard><ResourceView resource={rows}>{r=><><DataTable rows={r.data} rowKey={d=>d.id} columns={[
   {key:'problem',label:'建议与问题',render:d=><button className="text-link" onClick={()=>update({decision_id:d.id,opportunity_id:d.opportunity_id??undefined,page,page_size:pageSize})}>{decisionDisplayTitle(d)} · #{d.id}</button>},
   {key:'source',label:'来源',render:d=>d.source==='agent_draft'?`助手草稿 · 运行 #${d.source_run_id}`:d.source==='prepared_observation'?'根据经营数据准备，店主确认观察':'店主填写'},
   {key:'kind',label:'行动类型',render:d=>actionKindLabels[d.action_kind||'restock']},{key:'status',label:'状态',render:d=><StatusBadge domain="decision" status={d.status}/>},
   {key:'target',label:'目标',render:d=>`${d.evaluation_days}天内成交${d.expected_units}件`},
   {key:'due',label:'评估时间',render:d=>dateTime(d.evaluation_due_at)},
  ]}/><Pager pagination={r.pagination} onPage={page=>update({page})}/></>}</ResourceView></BusinessCard>
  {(creating||fromOpportunity>0)&&<Modal open wide title="新增行动方案" onClose={()=>{setCreating(false);update({create_from_opportunity:'',product_id:'',page})}}><DecisionForm seed={{opportunityId:fromOpportunity,productId:seedProduct}} onDone={id=>{setCreating(false);update({decision_id:id,create_from_opportunity:'',product_id:'',page})}}/></Modal>}
  {id>0&&<DecisionDialog id={id} onClose={()=>update({decision_id:'',opportunity_id:'',page})}><DecisionView id={id}/></DecisionDialog>}
 </div>
}
function DecisionForm({initial,seed,onDone}:{initial?:DecisionDetail;seed?:{opportunityId:number;productId:number};onDone:(id:number)=>void}){
 const shop=useConnectionStore(s=>s.shopId);const[product,setProduct]=useState(initial?String(initial.product_id):seed?.productId?String(seed.productId):'');const[sku,setSKU]=useState(initial?.sku_id?String(initial.sku_id):'');const[kind,setKind]=useState(initial?.action_kind|| (seed?.opportunityId?'promote_existing':'restock'));const[error,setError]=useState<unknown>();const m=useApiMutation();const key=useIdempotencyKey()
 const products=useApiResource(useCallback(signal=>api.products(shop,{page:1,page_size:100},signal),[shop]));const selected=useApiResource(useCallback(signal=>product?api.product(shop,Number(product),signal):Promise.resolve(null),[shop,product]))
 const submit=async(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();setError(undefined);try{const v=formStrings(e);const optionalMoney=(s:string)=>s.trim()===''?null:toCents(s);const body:DecisionProposal={action_kind:kind,hypothesis:v.hypothesis.trim(),steps:v.steps.split('\n').map(s=>s.trim()).filter(Boolean),stop_conditions:v.stop_conditions.split('\n').map(s=>s.trim()).filter(Boolean),planned_spend:kind==='restock'?null:optionalMoney(v.planned_spend),product_id:positiveId(product),sku_id:selected.data?.has_variants&&sku?positiveId(sku):null,opportunity_id:initial?.opportunity_id??(v.opportunity_id?positiveId(v.opportunity_id):null),problem:v.problem.trim(),recommendation:v.recommendation.trim(),risks:v.risks.split('\n').map(v=>v.trim()).filter(Boolean),expected_units:positiveId(v.expected_units),evaluation_days:positiveId(v.evaluation_days),quantity:kind==='restock'?Number(v.quantity):0,unit_cost:kind==='restock'?optionalMoney(v.unit_cost):null,sale_price:kind==='restock'?optionalMoney(v.sale_price):null,budget_max:optionalMoney(v.budget_max)};const r=await m.run(()=>initial?decisionApi.patch(shop,initial.id,{version:initial.version,proposal:body},key.get({...body,version:initial.version})):decisionApi.create(shop,body,key.get(body)));if(r.ok){key.reset();onDone(r.value.id)}}catch(e){setError(e)}}
 return <form className="business-form" onSubmit={submit}><label>行动类型<select aria-label="行动类型" value={kind} onChange={e=>setKind(e.target.value)}>{Object.entries(actionKindLabels).map(([value,label])=><option key={value} value={value}>{label}</option>)}</select></label><div className="form-grid"><label>决策商品<select aria-label="决策商品" value={product} onChange={e=>{setProduct(e.target.value);setSKU('')}} required><option value="">请选择</option>{products.data?.data.map(p=><option key={p.id} value={p.id}>{p.title} · #{p.id}</option>)}</select></label>{selected.data && <MerchandiseLabel title={selected.data.title}/>} {selected.data?.has_variants&&<label>决策规格<select aria-label="决策规格" value={sku} onChange={e=>setSKU(e.target.value)} required={kind==='restock'}><option value="">请选择</option>{selected.data.skus?.map(s=><option key={s.id} value={s.id}>{s.color} / {s.size} · #{s.id}</option>)}</select></label>}<label>关联机会编号（可选）<Input name="opportunity_id" type="number" min="1" defaultValue={initial?.opportunity_id||seed?.opportunityId||''} readOnly={!!initial?.opportunity_id}/></label></div>
  <label>待验证的经营假设<Textarea name="hypothesis" aria-label="待验证的经营假设" maxLength={1000} required={kind!=='restock'} defaultValue={initial?.hypothesis} placeholder="例如：外部工装关注能否转化为本店现货需求，仍需小范围验证"/></label>
  <label>执行事项（每行一项）<Textarea name="steps" aria-label="执行事项" required={kind!=='restock'} defaultValue={initial?.steps?.join('\n')}/></label><label>停止或调整条件（每行一项）<Textarea name="stop_conditions" aria-label="停止或调整条件" required={kind!=='restock'} defaultValue={initial?.stop_conditions?.join('\n')}/></label>
  <label>要解决的问题<Textarea name="problem" aria-label="要解决的问题" maxLength={1000} required defaultValue={initial?.problem}/></label><label>建议内容<Textarea name="recommendation" aria-label="建议内容" maxLength={3000} required defaultValue={initial?.recommendation}/></label><label>风险与数据缺口（每行一条）<Textarea name="risks" aria-label="风险与数据缺口" defaultValue={initial?.risks.join('\n')}/></label>
  <div className="form-grid"><label>目标成交件数<Input type="number" name="expected_units" aria-label="决策目标成交件数" min="1" required defaultValue={initial?.expected_units??5}/></label><label>观察期（天）<Input type="number" name="evaluation_days" aria-label="决策观察期" min="1" max="90" required defaultValue={initial?.evaluation_days??7}/></label>{kind==='restock'?<><label>假设采购数量（0为未知）<Input type="number" name="quantity" aria-label="决策假设采购数量" min="0" required defaultValue={initial?.quantity??0}/></label><label>假设进价（元）<Input name="unit_cost" aria-label="决策假设进价" defaultValue={initial?.unit_cost==null?'':initial.unit_cost/100}/></label><label>假设售价（元）<Input name="sale_price" aria-label="决策假设售价" defaultValue={initial?.sale_price==null?'':initial.sale_price/100}/></label></>:<label>预计新增支出（元）<Input name="planned_spend" aria-label="预计新增支出" placeholder="零新增支出请明确填0" defaultValue={initial?.planned_spend==null?'':initial.planned_spend/100}/></label>}<label>本次预算上限（元）<Input name="budget_max" aria-label="决策预算上限" defaultValue={initial?.budget_max==null?'':initial.budget_max/100}/></label></div>
  <p className="form-hint">金额留空代表未知。推广现货或观察可明确填写0元新增支出及0元预算。目标是待验证假设，当前没有曝光和访问数据，无法跟踪转化率。采纳后参数固定。</p><ErrorNotice error={error||m.error||products.error||selected.error}/><SubmitButton pending={m.pending}>{initial?'保存修正草稿':'保存建议草稿'}</SubmitButton>
 </form>
}
function DecisionView({id}:{id:number}){usePageContext({page:"decision_detail",entity:{type:"decision",id},pending:true},20);const shop=useConnectionStore(s=>s.shopId);const r=useApiResource(useCallback(signal=>decisionApi.get(shop,id,signal),[shop,id]));return <ResourceView resource={r}>{d=><DecisionContents decision={d}/>}</ResourceView>}
function DecisionContents({decision:d}:{decision:DecisionDetail}){
 usePageContext({page:"decision_detail",entity:{type:"decision",id:d.id,name:decisionDisplayTitle(d)},related_opportunity_id:d.opportunity_id??undefined,pending:false},30)
 const shop=useConnectionStore(s=>s.shopId);const[editing,setEditing]=useState(false);const[note,setNote]=useState('');const[revision,setRevision]=useState<unknown>();const m=useApiMutation();const key=useIdempotencyKey()
 const product=useApiResource(useCallback(signal=>api.product(shop,d.product_id,signal),[shop,d.product_id]))
 const title=decisionDisplayTitle(d,product.data?.title)
 const change=async(status:string)=>{const r=await m.run(()=>decisionApi.patch(shop,d.id,{version:d.version,params_hash:d.params_hash,status,note},key.get({id:d.id,version:d.version,status,note})));if(r.ok)key.reset()}
 if(editing)return <div className="business-form"><Button variant="outline" onClick={()=>setEditing(false)}>返回决策详情</Button><DecisionForm initial={d} onDone={()=>setEditing(false)}/></div>
 return <div className="decision-detail">
  <header className="decision-summary"><div className="decision-badges"><StatusBadge domain="decision" status={d.status}/><Badge variant="outline">{actionKindLabels[d.action_kind||'restock']}</Badge><span>方案 V{d.proposal_version}</span></div><h3>{title}</h3><small>{d.source==='agent_draft'?`助手建议 · 运行 #${d.source_run_id}`:d.source==='prepared_observation'?'根据经营数据准备，店主确认观察':'店主填写'}</small></header>
  <dl className="decision-metrics"><div><dt>观察期</dt><dd>{d.evaluation_days} 天</dd></div><div><dt>验证目标</dt><dd>成交 {d.expected_units} 件</dd></div><div><dt>方案预算</dt><dd>{d.budget_max==null?'待补充':money(d.budget_max)}</dd></div></dl>
  {d.opportunity_id&&<Link className="text-link" to={`/radar?opportunity_id=${d.opportunity_id}`}>查看关联机会 #{d.opportunity_id} →</Link>}
  <section className="decision-lead" aria-label="当前建议"><span>当前建议</span><p>{decisionLead(d.recommendation)||'待补充经营建议'}</p></section>
  <Tabs defaultValue="plan" className="decision-tabs"><TabsList variant="line" aria-label="行动方案分类"><TabsTrigger value="plan">方案内容</TabsTrigger><TabsTrigger value="execution">执行与复盘{d.feedback.length?` · ${d.feedback.length}`:''}</TabsTrigger><TabsTrigger value="history">依据与版本</TabsTrigger></TabsList>
  <TabsContent value="plan"><div className="decision-section-stack">
    <DecisionSection title="待验证假设"><DecisionReport text={d.hypothesis||'尚未记录待验证假设，可补充或修正草稿。'} label="假设" preview={180}/></DecisionSection>
    <DecisionSection title="方案比较与判断"><DecisionReport text={d.recommendation||'尚未补充经营建议。'} label="建议" preview={220}/></DecisionSection>
    <DecisionSection title="执行事项">{d.steps?.length?<ol className="decision-step-list">{d.steps.map((step,i)=><li key={i}><span className="decision-step-index" aria-hidden="true">{String(i+1).padStart(2,'0')}</span><DecisionReport text={step} label={`执行事项${i+1}`}/></li>)}</ol>:<p className="text-muted-foreground">尚未记录执行事项。</p>}</DecisionSection>
    <DecisionSection title="停止与调整条件">{d.stop_conditions?.length?<ul>{d.stop_conditions.map((step,i)=><li key={i}><DecisionReport text={step} label={`停止条件${i+1}`}/></li>)}</ul>:<p className="text-muted-foreground">尚未记录停止条件。</p>}</DecisionSection>
    <DecisionSection title="风险与必要条件" description="成交目标用于后续验证，不代表销量预测。">{d.risks.length?<ul>{d.risks.map((risk,i)=><li key={i}><DecisionReport text={risk} label={`风险${i+1}`}/></li>)}</ul>:<p>暂无已登记风险，仍需核对经营依据。</p>}<p><StatusBadge domain="budget" status={d.budget_gate.status}/> {d.budget_gate.reason}</p><p>{d.missing_fields.length?'方案仍缺少本次行动的必要参数。':`假设投入 ${money(d.budget_gate.planned_cost)} · 当前有效上限 ${money(d.budget_gate.effective_cap)}`}</p></DecisionSection>
    {d.status==='pending'&&<DecisionSection title="审核这版方案"><div className="business-form"><label>审核备注<Textarea aria-label="决策审核备注" placeholder="审核说明（可选）" value={note} onChange={e=>setNote(e.target.value)}/></label><div className="form-actions"><Button variant="outline" onClick={()=>setEditing(true)}>补充或修正草稿</Button><Button disabled={m.pending||d.missing_fields.length>0||d.budget_gate.status!=='ready'} onClick={()=>change('accepted')}>采纳这版方案</Button><Button variant="ghost" disabled={m.pending} onClick={()=>change('rejected')}>拒绝建议</Button></div></div></DecisionSection>}
    {d.note&&<DecisionSection title="审核备注"><p>{d.note}</p></DecisionSection>}
  </div></TabsContent>
  <TabsContent value="execution"><div className="decision-section-stack">
    {d.status==='pending'&&<DecisionSection title="尚未执行"><p>请先在“方案内容”核对并审核，采纳后再登记实际行动。</p></DecisionSection>}
    {['rejected','canceled'].includes(d.status)&&<DecisionSection title="方案状态"><StatusBadge domain="decision" status={d.status}/><p>方案保留供回查，当前没有待执行的行动。</p></DecisionSection>}
    {d.status==='accepted'&&<DecisionSection title="登记实际行动" description={`接受时间：${dateTime(d.accepted_at)}。尚未登记实际行动。`}><ActualActionForm decision={d}/><Button variant="ghost" disabled={m.pending} onClick={()=>change('canceled')}>取消尚未执行的建议</Button></DecisionSection>}
  {d.scenarios.length>0&&<><h4>假设采购情景</h4><p className="form-hint">基准情景固定采用60%售罄假设，不是预测；未包含退货、税费和营销费用。</p><DataTable rows={d.scenarios} rowKey={(_,i)=>i} columns={[{key:'name',label:'情景',render:s=>s.name},{key:'sold',label:'假设售出',render:s=>s.sold_quantity},{key:'cost',label:'采购投入',render:s=>money(s.purchase_cost)},{key:'revenue',label:'收入',render:s=>money(s.revenue)},{key:'cash',label:'现金净回收',render:s=>money(s.net_cash_recovery)},{key:'remaining',label:'剩余成本',render:s=>money(s.remaining_cost)}]}/></>}

    {d.actual_action&&<DecisionSection title="已登记行动"><p>{String(d.actual_action.description??'未补充说明')}</p><p>新增支出 {money(typeof d.actual_action.cost==='number'?d.actual_action.cost:null)} · {dateTime(String(d.actual_action.executed_at??''))}</p><p>{d.source==='prepared_observation'?'已按店主确认启动数据观察。':'店主登记的行动事实，系统未代为采购、投放或发布内容。'}</p></DecisionSection>}
    {(d.status==='executed'||d.status==='evaluated')&&<DecisionSection title="记录经营观察" description={`观察截止：${dateTime(d.evaluation_due_at)}。到期后后台自动保存一次复盘。`}><div className="business-form"><label>评估备注<Textarea aria-label="决策评估备注" placeholder="说明同期促销、价格变动或其他影响因素" value={note} onChange={e=>setNote(e.target.value)}/></label><div className="form-actions"><Button disabled={m.pending} onClick={()=>m.run(()=>decisionApi.evaluate(shop,d,note,key.get({id:d.id,version:d.version,operation:'evaluate',note}))).then(r=>{if(r.ok)key.reset()})}>记录本次评估</Button></div></div></DecisionSection>}
  {d.feedback.map(f=><article className="radar-evidence" key={f.id}><strong>{f.interim?'阶段性观察':'观察期评估'}{f.source==='scheduled'?' · 到期自动复盘':''} · {dateTime(f.created_at)}</strong><p>同期成交 {f.actual_outcome.sales_units} 件，成交额 {money(f.actual_outcome.sales_amount)}；目标 {f.evaluation.expected_units} 件。基线 {f.evaluation.baseline_days} 天共 {f.evaluation.baseline_units} 件。</p><p><StatusBadge domain="evaluation" status={f.evaluation.outcome} />；日均变化 {f.evaluation.daily_units_change==null?'证据不足':`${(f.evaluation.daily_units_change*100).toFixed(1)}%`}。</p><p>同期销售毛利：{f.actual_outcome.sales_gross_profit==null?'成本或收入证据不足':money(f.actual_outcome.sales_gross_profit)}；期末现货 {f.actual_outcome.stock} 件。曝光与转化率暂无数据。</p><p>{f.evaluation.causality}</p>{f.evaluation.uncertainty.map((x,i)=><small key={i}>{x}；</small>)}{f.owner_notes&&<p>店主备注：{f.owner_notes}</p>}</article>)}

  </div></TabsContent>
  <TabsContent value="history"><div className="decision-section-stack">
  <DecisionSection title="调查依据与反证" description="保留生成方案时的原始报告；经营数据以本轮重新查询为准。"><details className="decision-source-report"><summary>查看完整调查报告</summary><DecisionReport text={d.problem} label="调查报告"/></details></DecisionSection>
  <details><summary>建议生成时的基线与证据快照</summary><pre className="chat-evidence-json">{JSON.stringify({baseline:d.baseline,evidence:d.evidence},null,2)}</pre></details>
  <details><summary>草稿版本记录</summary>{d.revisions.map(r=><p key={r.id}><button className="text-link" onClick={async()=>{const result=await m.run(()=>decisionApi.revision(shop,d.id,r.id));if(result.ok)setRevision(result.value.snapshot)}}>V{r.proposal_version} · {dateTime(r.created_at)}</button></p>)}{revision!==undefined&&<pre className="chat-evidence-json">{JSON.stringify(revision,null,2)}</pre>}</details>

  </div></TabsContent></Tabs><ErrorNotice error={m.error}/>
 </div>
}
function ActualActionForm({decision:d}:{decision:DecisionDetail}){
 const shop=useConnectionStore(s=>s.shopId);const m=useApiMutation();const key=useIdempotencyKey();const[error,setError]=useState<unknown>()
 const submit=async(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();setError(undefined);try{const v=formStrings(e);const body={version:d.version,params_hash:d.params_hash,status:'executed',actual_action:{description:v.description.trim(),quantity:d.action_kind&&d.action_kind!=='restock'?0:positiveId(v.quantity),unit_cost:d.action_kind&&d.action_kind!=='restock'?0:toCents(v.unit_cost),...(d.action_kind&&d.action_kind!=='restock'?{spend:toCents(v.spend)}:{}),...(v.purchase_id?{purchase_id:positiveId(v.purchase_id)}:{})}};const r=await m.run(()=>decisionApi.patch(shop,d.id,body,key.get(body)));if(r.ok)key.reset()}catch(e){setError(e)}}
 return <form className="business-form" onSubmit={submit}><h4>登记已经完成的行动</h4><p className="form-hint">此处只保存行动事实，不会下单、付款或修改库存。可引用本店已入库采购单；未引用时标记为店主自行登记。实际支出超过预算也会如实记录并标记风险。</p><label>已完成行动说明<Textarea name="description" aria-label="已完成行动说明" maxLength={2000} required/></label><div className="form-grid">{d.action_kind&&d.action_kind!=='restock'?<label>实际新增支出（元）<Input name="spend" aria-label="实际新增支出" placeholder="零新增支出请填0" required/></label>:<><label>实际采购件数<Input type="number" min="1" name="quantity" aria-label="实际采购件数" required defaultValue={d.quantity}/></label><label>实际进价（元）<Input name="unit_cost" aria-label="实际进价" required defaultValue={d.unit_cost==null?'':d.unit_cost/100}/></label><label>已入库采购单编号（可选）<Input type="number" min="1" name="purchase_id" aria-label="已入库采购单编号"/></label></>}</div><ErrorNotice error={error||m.error}/><SubmitButton pending={m.pending}>登记已执行的行动</SubmitButton></form>
}

function DecisionSection({title,description,children}:{title:string;description?:string;children:ReactNode}) {
 return <Card size="sm"><CardHeader><CardTitle>{title}</CardTitle>{description&&<CardDescription>{description}</CardDescription>}</CardHeader><CardContent>{children}</CardContent></Card>
}
