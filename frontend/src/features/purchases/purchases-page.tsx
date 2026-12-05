import { StatusBadge } from '@/components/business/status-badge'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { useCallback, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import { api } from '@/api/business'
import type { Product, ProductSKU, PurchaseInput, PurchaseOrder, PurchaseStatus } from '@/api/types'
import { BusinessCard, DataTable, ErrorNotice, Modal, PageHeader, Pager, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { formStrings, useListParams } from '@/lib/business-helpers'
import { dateTime, money, positiveId, toCents } from '@/lib/format'
import { purchaseStatusLabels } from '@/lib/purchases'
import { useConnectionStore } from '@/stores/connection-store'

export function PurchasesPage() {
  const shop = useConnectionStore(s => s.shopId)
  const { params, page, pageSize, update } = useListParams()
  const [creating, setCreating] = useState(false)
  const [validation, setValidation] = useState<unknown>()
  const selected = Number(params.get('purchase_id'))
  const query = useMemo(() => ({
    page, page_size: pageSize, status: params.get('status'),
    product_id: params.get('product_id'), sku_id: params.get('sku_id'),
  }), [params, page, pageSize])
  const orders = useApiResource(useCallback(signal => api.purchaseOrders(shop, query, signal), [shop, query]))
  const filter = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      update({
        status: values.status,
        product_id: values.product_id ? positiveId(values.product_id) : undefined,
        sku_id: values.sku_id ? positiveId(values.sku_id) : undefined,
      })
    } catch (error) { setValidation(error) }
  }
  return <div className="page-content business-page">
    <PageHeader title="采购入库" description="记录服装采购与整单到货，按实际颜色尺码入库。">
      <Button variant="outline" onClick={() => useConnectionStore.getState().invalidate()}><RefreshCw />刷新</Button>
      <Button onClick={() => setCreating(true)}><Plus />新建采购单</Button>
    </PageHeader>
    <BusinessCard>
      <p className="form-hint">这里保存采购和到货记录。新入库按本次进价形成先进先出批次；旧库存成本不回填。库存成本与销售毛利可在商品页查看，采购金额不代表实际付款。</p>
      <form className="filter-form" key={params.toString()} onSubmit={filter}>
        <label>采购状态<select name="status" aria-label="采购状态" defaultValue={params.get('status') ?? ''}>
          <option value="">全部状态</option>
          {Object.entries(purchaseStatusLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select></label>
        <label>商品编号<Input name="product_id" aria-label="商品编号" type="number" min="1" step="1" defaultValue={params.get('product_id') ?? ''} /></label>
        <label>SKU 编号<Input name="sku_id" aria-label="SKU 编号" type="number" min="1" step="1" defaultValue={params.get('sku_id') ?? ''} /></label>
        <Button type="submit">查询采购单</Button>
        <Button variant="ghost" onClick={() => update({ status: undefined, product_id: undefined, sku_id: undefined })}>重置</Button>
      </form>
      <ErrorNotice error={validation} />
    </BusinessCard>
    <BusinessCard><ResourceView resource={orders}>{result => <>
      <DataTable rows={result.data} rowKey={order => order.id} columns={[
        { key: 'id', label: '采购单', render: order => <button className="text-link" onClick={() => update({ purchase_id: order.id, page })}>#{order.id}</button> },
        { key: 'supplier', label: '供应商', render: order => order.supplier },
        { key: 'status', label: '状态', render: order => <StatusBadge domain="purchase" status={order.status} /> },
        { key: 'quantity', label: '采购件数', render: order => order.total_quantity },
        { key: 'cost', label: '采购金额', render: order => money(order.total_cost) },
        { key: 'expected', label: '预计到货', render: order => dateTime(order.expected_at) },
        { key: 'created', label: '录入时间', render: order => dateTime(order.created_at) },
      ]} />
      <Pager pagination={result.pagination} onPage={page => update({ page })} />
    </>}</ResourceView></BusinessCard>
    {creating && <Modal open wide title="新建采购单" onClose={() => setCreating(false)}>
      <PurchaseForm onDone={id => { setCreating(false); update({ purchase_id: id, page }) }} />
    </Modal>}
    {selected > 0 && Number.isSafeInteger(selected) && <Modal open wide title={`采购单详情 · #${selected}`} onClose={() => update({ purchase_id: undefined, page })}>
      <PurchaseDetail id={selected} />
    </Modal>}
  </div>
}

interface DraftLine { product: Product; sku?: ProductSKU; quantity: number; unitCost: number }
const lineKey = (line: DraftLine) => `${line.product.id}:${line.sku?.id ?? 0}`

function PurchaseForm({ onDone }: { onDone: (id: number) => void }) {
  const shop = useConnectionStore(s => s.shopId)
  const [keyword, setKeyword] = useState('')
  const [productID, setProductID] = useState('')
  const [skuID, setSkuID] = useState('')
  const [cost, setCost] = useState('')
  const [lines, setLines] = useState<DraftLine[]>([])
  const [validation, setValidation] = useState<unknown>()
  const products = useApiResource(useCallback(signal => api.products(shop, { keyword, page: 1, page_size: 20 }, signal), [shop, keyword]))
  const selected = useApiResource(useCallback(signal => productID ? api.product(shop, Number(productID), signal) : Promise.resolve(null), [shop, productID]))
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const add = () => {
    setValidation(undefined)
    try {
      const product = selected.data
      if (!product) throw new Error('请先选择商品。')
      const sku = product.has_variants ? product.skus?.find(row => row.id === Number(skuID)) : undefined
      if (product.has_variants && !sku) throw new Error('请选择采购的颜色尺码。')
      const unitCost = toCents(cost)
      if (unitCost > 1_000_000_000_000) throw new Error('进价超出有效范围。')
      const row: DraftLine = { product, sku, quantity: 1, unitCost }
      const existing = lines.find(line => lineKey(line) === lineKey(row))
      if (existing && existing.unitCost !== unitCost) throw new Error('同一规格请使用相同采购进价。')
      if (!existing && lines.length >= 100) throw new Error('一张采购单最多 100 项。')
      setLines(previous => existing ? previous.map(line => lineKey(line) === lineKey(row) ? { ...line, quantity: line.quantity + 1 } : line) : [...previous, row])
      setProductID(''); setSkuID(''); setCost('')
    } catch (error) { setValidation(error) }
  }
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      if (!lines.length) throw new Error('请至少添加一个采购规格。')
      if (lines.some(line => !Number.isSafeInteger(line.quantity) || line.quantity < 1)) throw new Error('采购数量必须为正整数。')
      const total = lines.reduce((sum, line) => sum + line.unitCost * line.quantity, 0)
      if (!Number.isSafeInteger(total) || total > 1_000_000_000_000) throw new Error('采购单总金额不能超过 100 亿元。')
      const body: PurchaseInput = {
        supplier: values.supplier.trim(), note: values.note.trim(),
        expected_at: values.expected_date ? `${values.expected_date}T00:00:00+08:00` : null,
        items: lines.map(line => ({ product_id: line.product.id, sku_id: line.sku?.id, quantity: line.quantity, unit_cost: line.unitCost })),
      }
      const result = await mutation.run(() => api.createPurchase(shop, body, key.get(body)))
      if (result.ok) { key.reset(); onDone(result.value.id) }
    } catch (error) { setValidation(error) }
  }
  return <form className="business-form" onSubmit={submit}>
    <div className="form-grid">
      <label>供应商<Input name="supplier" aria-label="供应商" required maxLength={200} placeholder="供应商名称" /></label>
      <label>预计到货日期<Input name="expected_date" aria-label="预计到货日期" type="date" /></label>
    </div>
    <div className="form-grid">
      <label>搜索款式<Input aria-label="搜索款式" value={keyword} onChange={event => { setKeyword(event.target.value); setProductID(''); setSkuID('') }} /></label>
      <label>选择款式<select aria-label="选择款式" value={productID} onChange={event => { setProductID(event.target.value); setSkuID('') }}>
        <option value="">请选择款式</option>
        {products.data?.data.map(product => <option key={product.id} value={product.id}>{product.title} · #{product.id}</option>)}
      </select></label>
      {selected.data && <MerchandiseLabel title={selected.data.title}/>}
      {selected.data?.has_variants && <label>采购颜色尺码<select aria-label="采购颜色尺码" value={skuID} onChange={event => setSkuID(event.target.value)}>
        <option value="">请选择颜色尺码</option>
        {selected.data.skus?.map(sku => <option key={sku.id} value={sku.id}>{sku.color} / {sku.size} · 当前 {sku.stock} 件</option>)}
      </select></label>}
      <label>采购进价（元 / 件）<Input aria-label="采购进价（元 / 件）" value={cost} inputMode="decimal" onChange={event => setCost(event.target.value)} placeholder="按这次采购填写" /></label>
    </div>
    <ErrorNotice error={products.error || selected.error} />
    <p className="form-hint">选择器显示搜索前 20 款。进价对应这笔采购，不能替代旧库存成本。</p>
    <Button variant="outline" disabled={!selected.data || selected.loading} onClick={add}>添加采购规格</Button>
    <div className="order-lines">{lines.map(line => <div key={lineKey(line)}>
      <span><strong>{line.product.title}{line.sku ? ` · ${line.sku.color} / ${line.sku.size}` : ''}</strong><small>{money(line.unitCost)} / 件</small></span>
      <Input aria-label={`采购数量 ${lineKey(line)}`} type="number" min="1" max="100000000" step="1" required value={line.quantity} onChange={event => setLines(previous => previous.map(row => lineKey(row) === lineKey(line) ? { ...row, quantity: Number(event.target.value) } : row))} />
      <Button variant="ghost" aria-label={`移除采购规格 ${lineKey(line)}`} onClick={() => setLines(previous => previous.filter(row => lineKey(row) !== lineKey(line)))}>移除</Button>
    </div>)}</div>
    <p className="form-hint">参考采购金额：{money(lines.reduce((total, line) => total + line.unitCost * line.quantity, 0))}，以保存结果为准。保存草稿不增加库存。</p>
    <label>采购备注<Textarea name="note" aria-label="采购备注" maxLength={1000} /></label>
    <ErrorNotice error={validation || mutation.error} />
    <div className="form-actions"><SubmitButton pending={mutation.pending}>保存采购草稿</SubmitButton></div>
  </form>
}

function PurchaseDetail({ id }: { id: number }) {
  const shop = useConnectionStore(s => s.shopId)
  const order = useApiResource(useCallback(signal => api.purchaseOrder(shop, id, signal), [shop, id]))
  return <ResourceView resource={order}>{value => <PurchaseContents order={value} />}</ResourceView>
}

function PurchaseContents({ order }: { order: PurchaseOrder }) {
  const shop = useConnectionStore(s => s.shopId)
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const [confirming, setConfirming] = useState(false)
  const change = async (status: PurchaseStatus) => {
    await mutation.run(() => api.updatePurchase(shop, order.id, status, key.get({ id: order.id, status })))
  }
  const receive = async () => {
    const result = await mutation.run(() => api.receivePurchase(shop, order.id, key.get({ id: order.id, action: 'receive' })))
    if (result.ok) { key.reset(); setConfirming(false) }
  }
  return <div className="business-form">
    <dl className="detail-grid">
      <dt>供应商</dt><dd>{order.supplier}</dd>
      <dt>状态</dt><dd><StatusBadge domain="purchase" status={order.status} /></dd>
      <dt>采购金额</dt><dd>{money(order.total_cost)}</dd>
      <dt>采购件数</dt><dd>{order.total_quantity}</dd>
      <dt>预计到货</dt><dd>{dateTime(order.expected_at)}</dd>
      <dt>下单登记时间</dt><dd>{dateTime(order.ordered_at)}</dd>
      <dt>入库登记时间</dt><dd>{dateTime(order.received_at)}</dd>
      <dt>备注</dt><dd>{order.note || '—'}</dd>
    </dl>
    <DataTable rows={order.items ?? []} rowKey={item => item.id} columns={[
      { key: 'title', label: '款式', image: item => item.product_title, render: item => item.product_title },
      { key: 'sku', label: '采购规格', render: item => item.sku_id ? `${item.color} / ${item.size} · #${item.sku_id}` : '未分规格' },
      { key: 'quantity', label: '数量', render: item => item.quantity },
      { key: 'unit', label: '采购进价', render: item => money(item.unit_cost) },
      { key: 'total', label: '采购金额', render: item => money(item.line_cost) },
    ]} />
    <p className="form-hint">采购和下单状态由你登记。整单到货入库同时记录本次进价批次，采购金额不等于付款；旧现货成本仍保持未知。</p>
    {order.receipt && <p className="success-notice">入库记录 #{order.receipt.id} · {order.receipt.total_quantity} 件 · {dateTime(order.receipt.received_at)}</p>}
    <ErrorNotice error={mutation.error} />
    <div className="form-actions">
      {order.status === 'draft' && <Button disabled={mutation.pending} onClick={() => change('ordered')}>记录已向供应商下单</Button>}
      {order.status === 'ordered' && !confirming && <Button onClick={() => setConfirming(true)}>整单到货入库</Button>}
      {(order.status === 'draft' || order.status === 'ordered') && <Button variant="outline" disabled={mutation.pending} onClick={() => change('canceled')}>记录取消采购</Button>}
    </div>
    {confirming && <div className="purchase-receive-confirm">
      <p>确认本单全部 {order.total_quantity} 件已到货？确认后按明细增加对应颜色尺码库存，并保留本单采购成本。</p>
      <div className="form-actions"><Button disabled={mutation.pending} onClick={receive}>确认全部到货并入库</Button><Button variant="outline" disabled={mutation.pending} onClick={() => setConfirming(false)}>返回核对</Button></div>
    </div>}
  </div>
}
