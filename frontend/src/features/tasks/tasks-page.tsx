import { RelatedPageNavigation } from '@/components/business/related-page-navigation'
import { StatusBadge } from '@/components/business/status-badge'
import { usePageContext } from '@/hooks/use-page-context'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '@/api/business'
import type { BusinessTaskDetail, BusinessTaskInput } from '@/api/types'
import { BusinessCard, DataTable, ErrorNotice, Modal, PageHeader, Pager, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { formStrings, useListParams } from '@/lib/business-helpers'
import { dateTime, money, positiveId, toCents } from '@/lib/format'
import { businessTaskLabels } from '@/lib/business-tasks'
import { useConnectionStore } from '@/stores/connection-store'

export function TasksPage() {
  const shop = useConnectionStore(s => s.shopId)
  const { params, page, pageSize, update } = useListParams()
  const [creating, setCreating] = useState(false)
  const status = params.get('status') ?? ''
  const selected = Number(params.get('task_id'))
  const tasks = useApiResource(useCallback(signal => api.businessTasks(shop, { status, page, page_size: pageSize }, signal), [shop, status, page, pageSize]))
  return <div className="page-content business-page">
    <PageHeader title="经营任务" description="记录目标、审批模拟方案，并持续观察同期真实成交。">
      <Button variant="outline" onClick={() => useConnectionStore.getState().invalidate()}>刷新任务</Button>
      <Button onClick={() => setCreating(true)}>新建验证任务</Button>
    </PageHeader>
      <RelatedPageNavigation section="actions" />
    <BusinessCard><p className="form-hint">行动首版只运行采购情景模拟，不改变库存、现金或向供应商下单。后台规则定期记录业务观测，不调用付费模型；同期成交不代表模拟的因果效果。</p>
      <label>任务状态<select aria-label="任务状态" value={status} onChange={e => update({ status: e.target.value })}><option value="">全部状态</option>{Object.entries(businessTaskLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>
    </BusinessCard>
    <BusinessCard><ResourceView resource={tasks}>{result => <>
      <DataTable rows={result.data} rowKey={t => t.id} columns={[
        { key: 'title', label: '任务', render: t => <button className="text-link" onClick={() => update({ task_id: t.id, opportunity_id:t.source_kind==='opportunity'?t.source_id:undefined, page })}>{t.title} · #{t.id}</button> },
        { key: 'status', label: '状态', render: t => <StatusBadge domain="task" status={t.status} /> },
        { key: 'target', label: '成交件数目标', render: t => t.target_units },
        { key: 'budget', label: '任务预算上限', render: t => money(t.budget_max) },
        { key: 'plan', label: '计划版本', render: t => `V${t.plan_version}` },
        { key: 'next', label: '下次检查', render: t => dateTime(t.next_run_at) },
      ]} /><Pager pagination={result.pagination} onPage={page => update({ page })} />
    </>}</ResourceView></BusinessCard>
    {creating && <Modal open wide title="新建验证任务" onClose={() => setCreating(false)}><BusinessTaskForm onDone={id => { setCreating(false); update({ task_id: id, page }) }} /></Modal>}
    {selected > 0 && Number.isSafeInteger(selected) && <Modal open wide contextual title={`经营任务详情 · #${selected}`} onClose={() => { update({ task_id: undefined, opportunity_id: undefined, page }); useConnectionStore.getState().invalidate() }}><TaskDetail id={selected} /></Modal>}
  </div>
}

export function BusinessTaskForm({ initial, seed, onDone, submitOverride }: { initial?: BusinessTaskDetail; seed?: { title: string; productId: number | null; objective: string }; onDone: (id: number) => void; submitOverride?: (body: BusinessTaskInput, key: string) => Promise<{ id: number }> }) {
  const shop = useConnectionStore(s => s.shopId)
  const old = initial?.actions.find(a => a.id === initial.active_action_id)
  const [productID, setProductID] = useState(initial ? String(initial.product_id) : seed?.productId ? String(seed.productId) : '')
  const [skuID, setSkuID] = useState(initial?.sku_id ? String(initial.sku_id) : '')
  const [salePrice, setSalePrice] = useState(old ? String(old.sale_price / 100) : '')
  const [keyword, setKeyword] = useState('')
  const [validation, setValidation] = useState<unknown>()
  const products = useApiResource(useCallback(signal => api.products(shop, { keyword, page: 1, page_size: 100 }, signal), [shop, keyword]))
  const selected = useApiResource(useCallback(signal => productID ? api.product(shop, Number(productID), signal) : Promise.resolve(null), [shop, productID]))
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setValidation(undefined)
    try {
      const values = formStrings(event)
      const body: BusinessTaskInput = {
        title: values.title.trim(), objective: values.objective.trim(), product_id: positiveId(productID),
        sku_id: selected.data?.has_variants ? positiveId(skuID) : undefined,
        target_units: positiveId(values.target_units), budget_max: toCents(values.budget_max), observation_days: positiveId(values.observation_days),
        check_every_minutes: positiveId(values.check_every_minutes), quantity: positiveId(values.quantity), unit_cost: toCents(values.unit_cost), sale_price: toCents(salePrice),
        assumed_sell_bps: Math.round(Number(values.sell_percent) * 100),
      }
      if (!Number.isFinite(body.assumed_sell_bps)) throw new Error('请填写有效的假设售罄率。')
      const fingerprint = { ...body, version: initial?.version }
      const result = await mutation.run(() => submitOverride ? submitOverride(body, key.get(fingerprint)) : initial
        ? api.replanBusinessTask(shop, initial.id, { ...body, version: initial.version }, key.get(fingerprint))
        : api.createBusinessTask(shop, body, key.get(fingerprint)))
      if (result.ok) { key.reset(); onDone(result.value.id) }
    } catch (error) { setValidation(error) }
  }
  return <form className="business-form" onSubmit={submit}>
    <label>任务名称<Input name="title" aria-label="任务名称" maxLength={200} required defaultValue={initial?.title ?? seed?.title ?? ''} /></label>
    <label>目标说明<Textarea name="objective" aria-label="目标说明" maxLength={2000} defaultValue={initial?.objective ?? seed?.objective ?? ''} /></label>
    <div className="form-grid">
      <label>搜索任务商品<Input aria-label="搜索任务商品" value={keyword} onChange={e => setKeyword(e.target.value)} /></label>
      <label>任务商品<select aria-label="任务商品" value={productID} onChange={e => { setProductID(e.target.value); setSkuID(''); const p = products.data?.data.find(p => p.id === Number(e.target.value)); setSalePrice(p ? String(p.price / 100) : '') }} required><option value="">请选择商品</option>{products.data?.data.map(p => <option key={p.id} value={p.id}>{p.title} · #{p.id}</option>)}</select></label>
      {selected.data && <MerchandiseLabel title={selected.data.title}/>}
      {selected.data?.has_variants && <label>任务规格<select aria-label="任务规格" value={skuID} onChange={e => setSkuID(e.target.value)} required><option value="">请选择规格</option>{selected.data.skus?.map(s => <option key={s.id} value={s.id}>{s.color} / {s.size} · #{s.id}</option>)}</select></label>}
      <label>目标成交件数<Input name="target_units" aria-label="目标成交件数" type="number" min="1" max="100000000" step="1" required defaultValue={initial?.target_units ?? 5} /></label>
      <label>任务预算上限（元）<Input name="budget_max" aria-label="任务预算上限（元）" inputMode="decimal" required defaultValue={initial ? String(initial.budget_max / 100) : ''} /></label>
      <label>观察期（天）<Input name="observation_days" aria-label="观察期（天）" type="number" min="1" max="90" step="1" required defaultValue={initial?.observation_days ?? 7} /></label>
      <label>检查间隔（分钟）<Input name="check_every_minutes" aria-label="检查间隔（分钟）" type="number" min="1" max="1440" step="1" required defaultValue={initial?.check_every_minutes ?? 60} /></label>
      <label>假设采购件数<Input name="quantity" aria-label="假设采购件数" type="number" min="1" max="100000000" step="1" required defaultValue={old?.quantity ?? 10} /></label>
      <label>假设进价（元）<Input name="unit_cost" aria-label="假设进价（元）" inputMode="decimal" required defaultValue={old ? String(old.unit_cost / 100) : ''} /></label>
      <label>假设售价（元）<Input aria-label="假设售价（元）" inputMode="decimal" required value={salePrice} onChange={e => setSalePrice(e.target.value)} /></label>
      <label>假设售罄率（%）<Input name="sell_percent" aria-label="假设售罄率（%）" type="number" min="0" max="100" step="0.01" required defaultValue={old ? old.assumed_sell_bps / 100 : 60} /></label>
    </div>
    <p className="form-hint">以上为店主填写的情景假设，不是销量预测。方案保存后仍需人工审批，并在运行前重新校验当前店铺现金保留额及试错预算。新计划替代旧方案，必须重新审批。</p>
    <ErrorNotice error={validation || mutation.error || products.error || selected.error} />
    <div className="form-actions"><SubmitButton pending={mutation.pending}>{initial ? '保存新计划并重新审批' : '保存验证任务与方案草稿'}</SubmitButton></div>
  </form>
}

function TaskDetail({ id }: { id: number }) {
  const shop = useConnectionStore(s => s.shopId)
  const resource = useApiResource(useCallback(signal => api.businessTask(shop, id, signal), [shop, id]))
  usePageContext({page:'task_detail',entity:{type:'task',id},pending:true},20)
  return <ResourceView resource={resource}>{task => <TaskContents task={task} refresh={resource.reload} />}</ResourceView>
}
function TaskContents({ task, refresh }: { task: BusinessTaskDetail; refresh: () => void }) {
  const shop = useConnectionStore(s => s.shopId)
  usePageContext({page:'task_detail',entity:{type:'task',id:task.id,name:task.title},related_opportunity_id:task.source_kind==='opportunity'?task.source_id:undefined,pending:false},30)
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const [editing, setEditing] = useState(false)
  useEffect(() => {
    if (editing || task.status !== 'observing') return
    const timer = window.setInterval(refresh, 5000)
    return () => window.clearInterval(timer)
  }, [editing, task.status, refresh])
  const action = task.actions.find(a => a.id === task.active_action_id)
  const run = async (operation: 'approve' | 'execute' | 'observe' | 'paused' | 'observing' | 'canceled') => {
    const requestKey = key.get({ task: task.id, version: task.version, action: action?.id, operation })
    const result = await mutation.run(() => operation === 'observe' ? api.observeBusinessTask(shop, task.id, requestKey)
      : operation === 'approve' && action ? api.approveBusinessAction(shop, task, action, requestKey)
      : operation === 'execute' && action ? api.executeBusinessAction(shop, task, action, requestKey)
      : api.patchBusinessTask(shop, task, operation, requestKey))
    if (result.ok) key.reset()
  }
  if (editing) return <div className="business-form"><Button variant="outline" onClick={() => setEditing(false)}>返回任务详情</Button><BusinessTaskForm initial={task} onDone={() => setEditing(false)} /></div>
  return <div className="business-form">
    <dl className="detail-grid"><dt>任务</dt><dd>{task.title}</dd><dt>目标</dt><dd>{task.objective || `观察期成交至少${task.target_units}件`}</dd><dt>状态</dt><dd><StatusBadge domain="task" status={task.status} /></dd><dt>当前计划</dt><dd>V{task.plan_version}</dd><dt>下次检查</dt><dd>{dateTime(task.next_run_at)}</dd><dt>观察截止</dt><dd>{dateTime(task.deadline)}</dd></dl>
    <p className="form-hint">预算检查：<StatusBadge domain="budget" status={task.budget_gate.status} /> {task.budget_gate.reason}。假设投入 {money(task.budget_gate.planned_cost)}，当前有效上限 {task.budget_gate.effective_cap == null ? '未知' : money(task.budget_gate.effective_cap)}。</p>
    {action && <p>当前假设：商品 #{action.product_id}{action.sku_id ? ` / SKU #${action.sku_id}` : ''}，采购 {action.quantity} 件，进价 {money(action.unit_cost)}、售价 {money(action.sale_price)}，假设售罄率 {(action.assumed_sell_bps / 100).toFixed(2)}%。</p>}
    <div className="form-actions">
      <Button variant="outline" disabled={mutation.pending} onClick={refresh}>刷新任务详情</Button>
      {task.status === 'waiting_approval' && <Button disabled={mutation.pending || task.budget_gate.status !== 'ready'} onClick={() => run('approve')}>批准当前模拟方案</Button>}
      {task.status === 'ready_to_simulate' && <Button disabled={mutation.pending} onClick={() => run('execute')}>运行已审批的模拟</Button>}
      {task.status === 'observing' && <><Button disabled={mutation.pending} onClick={() => run('observe')}>立即记录一次观测</Button><Button variant="outline" disabled={mutation.pending} onClick={() => run('paused')}>暂停观察</Button></>}
      {task.status === 'paused' && <Button disabled={mutation.pending} onClick={() => run('observing')}>继续观察</Button>}
      {!['completed', 'canceled'].includes(task.status) && <><Button variant="outline" onClick={() => setEditing(true)}>重新规划</Button><Button variant="ghost" disabled={mutation.pending} onClick={() => run('canceled')}>取消任务</Button></>}
    </div>
    <ErrorNotice error={mutation.error} />
    {task.last_error && <p className="form-hint">{task.last_error}</p>}
    {task.executions.map(execution => <div key={execution.id}>
      <h3 className="section-title">模拟 #{execution.id} · {dateTime(execution.created_at)}</h3>
      <DataTable rows={execution.scenarios} rowKey={s => s.id} columns={[
        { key: 'name', label: '假设情景', render: s => s.name }, { key: 'sold', label: '售出件数', render: s => s.sold_quantity },
        { key: 'cost', label: '采购投入', render: s => money(s.purchase_cost) }, { key: 'revenue', label: '收入', render: s => money(s.revenue) },
        { key: 'gross', label: '假设已售毛利', render: s => money(s.assumed_sold_gross_profit) }, { key: 'cash', label: '现金净回收', render: s => money(s.net_cash_recovery) },
        { key: 'remaining', label: '剩余库存成本', render: s => money(s.remaining_cost) }, { key: 'break', label: '回本所需件数', render: s => s.break_even_units ?? '未知' },
      ]} />
    </div>)}
    <p className="form-hint">模拟不改变实际库存或现金，不含税费、退货和营销费用。以下观测记录同期实际成交，未扣退款，不能据此证明模拟方案产生实际效果。</p>
    <DataTable rows={task.observations} rowKey={o => o.id} columns={[
      { key: 'time', label: '观测时间', render: o => dateTime(o.observed_at) }, { key: 'source', label: '来源', render: o => o.source === 'scheduled' ? '定时检查' : '手动检查' },
      { key: 'version', label: '计划', render: o => `V${o.plan_version}` }, { key: 'sales', label: '同期成交件数', render: o => o.sales_units },
      { key: 'stock', label: '观测现货', render: o => o.stock }, { key: 'goal', label: '目标', render: o => <StatusBadge domain="goal" status={o.target_reached ? 'reached' : 'pending'} /> },
    ]} />
    <p className="form-hint">最近展示 {task.observations.length} 条观测，共 {task.observation_total} 条；记录持久保存。观察期间详情每5秒更新，重新规划时暂停自动更新。</p>
    <details><summary className="text-link">计划与审批记录</summary>{task.plans.map(p => <p key={p.id}>V{p.version}：{p.steps}</p>)}{task.approvals.map(a => <p key={a.id}>审批 #{a.id} · 方案 #{a.action_id} · 有效至 {dateTime(a.expires_at)}</p>)}</details>
  </div>
}
