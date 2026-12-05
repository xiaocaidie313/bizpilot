import { StatusBadge } from '@/components/business/status-badge'
import { useCallback, useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { createPortal } from 'react-dom'
import { Link, useNavigate } from 'react-router'
import { Check, ChevronDown } from 'lucide-react'
import { simulationApi } from '@/api/simulation'
import type { SimulationAdjustment, SimulationProposal } from '@/api/simulation'
import { ErrorNotice, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { money, toCents } from '@/lib/format'
import { useConnectionStore } from '@/stores/connection-store'
import './simulation-review.css'
import { usePageContext } from '@/hooks/use-page-context'
import type { PageSimulation } from '@/features/chat/types'

const missingLabels: Record<string, string> = {
  product_id: '尚未确定关联商品', sku_id: '暂无足够的规格成交依据，请选定验证规格',
  unit_cost: '缺少可参考的采购进价', sale_price: '缺少售价假设', quantity: '请确定正数采购量，或改为观察现货',
  store_budget: '请在店铺画像补齐现金、保留额和试错预算', budget_gate: '投入需要符合任务与店铺预算',
  active_validation: '已有验证正在进行，请打开已有任务或行动方案', archived: '机会已归档，请先恢复',
}

export function SimulationReview({ id, actionsHost }: { id: number; actionsHost: HTMLDivElement | null }) {
  const shop = useConnectionStore(s => s.shopId)
  const resource = useApiResource(useCallback(signal => simulationApi.prepare(shop, id, signal), [shop, id]))
  return <ResourceView resource={resource}>{proposal => <Review key={proposal.hash} id={id} initial={proposal} onReload={resource.reload} actionsHost={actionsHost}/>}</ResourceView>
}

function Review({ id, initial, onReload, actionsHost }: { id: number; initial: SimulationProposal; onReload: () => void; actionsHost: HTMLDivElement | null }) {
  const shop = useConnectionStore(s => s.shopId)
  const navigate = useNavigate()
  const [proposal, setProposal] = useState(initial)
  const [adjustments, setAdjustments] = useState<SimulationAdjustment>({})
  const [editing, setEditing] = useState(false)
  const [onlyMissing, setOnlyMissing] = useState(false)
  const reviewRef = useRef<HTMLDivElement>(null)
  useEffect(() => { reviewRef.current?.closest(".opportunity-dialog-scroll")?.scrollTo({ top: 0 }) }, [proposal.hash])
  const [dirty, setDirty] = useState(false)
  const preview = useApiMutation(false)
  const start = useApiMutation(false)
  const key = useIdempotencyKey()
  const p = proposal.params
  const [draftParams,setDraftParams]=useState<Partial<PageSimulation>>({})
  usePageContext({page:'opportunity_simulation',selected_opportunity_id:id,pending:false,simulation:{product_id:p.product_id,sku_id:p.sku_id,quantity:p.quantity,unit_cost:p.unit_cost,sale_price:p.sale_price,budget_max:p.budget_max,target_units:p.target_units,observation_days:p.observation_days,assumed_sell_bps:p.assumed_sell_bps,strategy:proposal.strategy,proposal_hash:proposal.hash,...(dirty?draftParams:{}),status:dirty?'editing':'prepared'}},30)
  const purchase = proposal.strategy === 'purchase_simulation'
  const started = async () => {
    const body = { adjustments, proposal_hash: proposal.hash }
    const result = await start.run(() => simulationApi.start(shop, id, body, key.get(body)))
    if (result.ok) {
      key.reset()
      useConnectionStore.getState().invalidate()
      navigate(result.value.kind === 'task' ? `/tasks?task_id=${result.value.id}&opportunity_id=${id}` : `/decisions?decision_id=${result.value.id}&opportunity_id=${id}`)
    }
  }
  const recalculate = async (next: SimulationAdjustment) => {
    const result = await preview.run(() => simulationApi.preview(shop, id, next))
    if (result.ok) { setProposal(result.value); setAdjustments(next); setEditing(false); setDirty(false); key.reset() }
  }
  return <div className="simulation-review" ref={reviewRef}>
    <section className="simulation-proposal-heading">
      <div><StatusBadge domain="simulation" status={dirty ? 'editing' : 'prepared'}/><span>根据本店经营数据预填</span></div>
      <h3>{proposal.product_title || '选择要验证的商品'}</h3>
      {p.sku_id && <p className="simulation-sku">{proposal.skus.find(s => s.id === p.sku_id)?.label} · 同规格近7天成交 {proposal.current_units} 件</p>}
      <p>{proposal.summary}</p>
    </section>
    <dl className="simulation-plan-metrics">
      <div><dt>{purchase ? '假设采购' : '新增采购'}</dt><dd>{p.quantity}<small> 件</small></dd><span>现货 {proposal.stock} · 待到货 {proposal.pending_units}</span></div>
      <div><dt>{purchase ? '模拟投入' : '新增投入'}</dt><dd>{purchase ? proposal.scenarios[0] ? money(proposal.scenarios[0].purchase_cost) : '待补齐' : money(0)}</dd><span>{purchase ? `任务上限 ${p.budget_max == null ? '待补齐' : money(p.budget_max)}` : '先验证现有经营表现'}</span></div>
      <div><dt>观察周期</dt><dd>{p.observation_days}<small> 天</small></dd><span>目标成交 {p.target_units} 件</span></div>
    </dl>
    {purchase ? <section className="simulation-scenarios"><h4>不同销售情景</h4>{proposal.scenarios.length ? <>
      <div className="simulation-table-wrap"><table><thead><tr><th>情景</th><th>售出</th><th>销售收入</th><th>资金净回流</th></tr></thead><tbody>{proposal.scenarios.map((s, i) => <tr key={s.name} className={i === 1 ? 'simulation-base' : ''}><th scope="row">{s.name}{i === 1 && <span>基准假设</span>}</th><td>{s.sold_quantity} 件</td><td>{money(s.revenue)}</td><td>{money(s.net_cash_recovery)}</td></tr>)}</tbody></table></div>
      <p className="simulation-note">资金净回流 = 销售收入 − 全部采购投入。回收采购资金需售出 {proposal.scenarios[1].break_even_units ?? '无法计算'} 件。</p>
      <details className="simulation-calculation"><summary>查看基准情景的毛利与剩余库存</summary><p>已售商品毛利 {money(proposal.scenarios[1].assumed_sold_gross_profit)} · 剩余库存成本 {money(proposal.scenarios[1].remaining_cost)}。未计运营费用、税费及退款。</p></details>
    </> : <p className="simulation-note">补齐进价和采购量后，即可比较三档情景。</p>}</section> : <div className="simulation-observe-note"><Check aria-hidden="true"/><p>先记录当前基线，观察期结束后自动对比真实成交与库存，再决定是否需要投入。</p></div>}
    <section className="simulation-rules"><h4>后续验证规则</h4><ol>{proposal.validation_rules.map(rule => <li key={rule}>{rule}</li>)}</ol></section>
    {!!proposal.missing_fields.length && <section className="simulation-missing" role="status"><h4>还有这些依据需要确认</h4><ul>{proposal.missing_fields.map(field => <li key={field}>{missingLabels[field] ?? field}</li>)}</ul>{proposal.missing_fields.some(f => f === 'store_budget' || f === 'budget_gate') && <p><Link className="text-link" to="/settings">打开店铺画像 →</Link></p>}{proposal.missing_fields.some(f => ['unit_cost', 'quantity', 'sku_id', 'product_id', 'sale_price'].includes(f)) && !editing && <Button variant="outline" onClick={() => { setOnlyMissing(true); setEditing(true) }}>补齐缺项</Button>}</section>}
    <div className="simulation-adjust-header"><Button variant="outline" onClick={() => { setOnlyMissing(false); setEditing(!editing) }} disabled={start.pending || preview.pending}><ChevronDown aria-hidden="true"/>{editing ? '收起调整' : '调整方案'}</Button><details><summary>数据从哪里来</summary><dl>{Object.entries(proposal.sources).filter(([field]) => purchase || !['unit_cost', 'sale_price', 'assumed_sell_bps'].includes(field)).map(([field, source]) => <div key={field}><dt>{sourceLabels[field] ?? field}</dt><dd>{source}</dd></div>)}</dl><p>近期成交：上期 {proposal.previous_units} → 本期 {proposal.current_units} 件，未扣退款；未记录规格成交 {proposal.unassigned_sku_units} 件。</p>{proposal.risks.map(r => <p className="warning-text" key={r}>{r}</p>)}</details></div>
    <div hidden={!editing}><AdjustForm key={proposal.hash} proposal={proposal} adjustments={adjustments} onlyMissing={onlyMissing} pending={preview.pending || start.pending} onDirty={values => {setDirty(true);setDraftParams(values)}} onSubmit={recalculate}/></div>
    <ErrorNotice error={preview.error || start.error}/>
    {!!start.error && <Button variant="outline" onClick={onReload}>重新载入方案</Button>}
    {actionsHost && createPortal(<div className="simulation-approval"><p>{start.error ? '启动未成功，请重新载入方案核对。' : dirty ? '参数已修改，请先更新情景再审批。' : '确认后启动模拟或数据观察，系统持续跟踪验证结果。'}</p><Button disabled={!proposal.can_start || dirty || preview.pending || start.pending} aria-busy={start.pending} onClick={started}>{start.pending ? "正在启动…" : "批准并启动验证"}</Button></div>, actionsHost)}
  </div>
}

const sourceLabels: Record<string, string> = { title: '任务名称', product_id: '验证商品', sku_id: '规格', target_units: '成交目标', budget_max: '任务预算', observation_days: '观察期', quantity: '采购量', unit_cost: '进价', sale_price: '售价', assumed_sell_bps: '售罄率' }

function AdjustForm({ proposal, adjustments, onlyMissing, pending, onDirty, onSubmit }: { proposal: SimulationProposal; onlyMissing: boolean; adjustments: SimulationAdjustment; pending: boolean; onDirty: (values:Partial<PageSimulation>) => void; onSubmit: (a: SimulationAdjustment) => Promise<void> }) {
  const p = proposal.params
  const cost = p.unit_cost ?? proposal.references.unit_cost
  const price = p.sale_price ?? proposal.references.sale_price
  const budget = proposal.strategy === "observe_existing" ? proposal.references.budget_max : p.budget_max
  const [strategy, setStrategy] = useState(proposal.strategy)
  const [error, setError] = useState<unknown>()
  const changed = useRef(new Set<string>())
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setError(undefined)
    try {
      const data = new FormData(event.currentTarget)
      const number = (name: string) => { const text = String(data.get(name) ?? '').trim(); if (!text) return undefined; const value = Number(text); if (!Number.isFinite(value)) throw new Error('请输入有效数字'); return value }
      const cents = (name: string) => { const text = String(data.get(name) ?? '').trim(); return text ? toCents(text) : undefined }
      const next: SimulationAdjustment = { ...adjustments, strategy }
      if (changed.current.has('strategy')) next.strategy = strategy
      if (changed.current.has('product_id')) next.product_id = number('product_id')
      if (changed.current.has('sku_id')) {
        next.sku_id = number('sku_id')
        delete next.unit_cost; delete next.quantity; delete next.target_units
      }
      for (const name of ['target_units', 'observation_days', 'quantity'] as const) {
        if (changed.current.has(name)) next[name] = number(name)
      }
      if (strategy === 'purchase_simulation') {
        for (const name of ['unit_cost', 'sale_price', 'budget_max'] as const) {
          if (changed.current.has(name)) next[name] = cents(name)
        }
        if (changed.current.has('sell_percent')) next.assumed_sell_bps = Math.round((number('sell_percent') ?? 60) * 100)
      }
      await onSubmit(next)
    } catch (e) { setError(e) }
  }
  return <form className="business-form simulation-adjust-form" onSubmit={submit} onChange={event => { const field = event.target; if (field instanceof HTMLInputElement || field instanceof HTMLSelectElement) changed.current.add(field.name); const data=new FormData(event.currentTarget);const values:Record<string,unknown>={strategy:data.get('strategy')};for(const n of ['product_id','sku_id','quantity','target_units','observation_days','unit_cost','sale_price','budget_max','sell_percent']){if(!data.has(n))continue;const text=String(data.get(n)??'').trim();const value=text?Number(text):null;values[n==='sell_percent'?'assumed_sell_bps':n]=value==null?null:['unit_cost','sale_price','budget_max','sell_percent'].includes(n)?Math.round(value*100):value}onDirty(values as Partial<PageSimulation>) }}>
    <label hidden={onlyMissing}>验证方式<select name="strategy" aria-label="验证方式" value={strategy} onChange={e => setStrategy(e.target.value as typeof strategy)}><option value="observe_existing">先观察现货 · 零新增投入</option><option value="purchase_simulation">比较小批量采购情景</option></select></label>
    {!p.product_id && <label>本店商品编号<Input name="product_id" type="number" min="1" step="1" required/></label>}
    {!!proposal.skus.length && <label hidden={onlyMissing && p.sku_id != null}>验证规格<select name="sku_id" aria-label="验证规格" defaultValue={p.sku_id ?? ''} required={strategy === 'purchase_simulation'}><option value="">未指定规格（按成交记录推荐）</option>{proposal.skus.map(s => <option key={s.id} value={s.id}>{s.label} · 近7天 {s.sales_units} 件 · 库存 {s.stock}</option>)}</select></label>}
    <div className="form-grid" hidden={onlyMissing}><label>目标成交件数<Input name="target_units" type="number" min="1" max="100000000" step="1" defaultValue={p.target_units} required/></label><label>观察期（天）<Input name="observation_days" type="number" min="1" max="90" step="1" defaultValue={p.observation_days} required/></label></div>
    {strategy === 'purchase_simulation' && <div className="form-grid"><label hidden={onlyMissing && p.quantity > 0}>假设采购件数<Input name="quantity" type="number" min="1" max="100000000" step="1" defaultValue={p.quantity || ''} required/></label><label hidden={onlyMissing && cost != null}>假设进价（元）<Input name="unit_cost" inputMode="decimal" defaultValue={cost == null ? '' : cost / 100} required/></label><label hidden={onlyMissing && price != null}>假设售价（元）<Input name="sale_price" inputMode="decimal" defaultValue={price == null ? '' : price / 100} required/></label><label hidden={onlyMissing && budget != null}>任务预算上限（元）<Input name="budget_max" inputMode="decimal" defaultValue={budget == null ? '' : budget / 100}/></label><label hidden={onlyMissing}>基准售罄率（%）<Input name="sell_percent" type="number" min="0" max="100" step="1" defaultValue={p.assumed_sell_bps / 100} required/></label></div>}
    <p className="simulation-note">已有数据已预填；修改后的数值将作为本次情景假设。更新情景后再确认。</p><ErrorNotice error={error}/><div><SubmitButton pending={pending}>更新情景</SubmitButton></div>
  </form>
}
