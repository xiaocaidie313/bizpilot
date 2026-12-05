import { StatusBadge } from '@/components/business/status-badge'
import { useCallback, useEffect, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { costApi } from '@/api/cost'
import type { Product } from '@/api/types'
import { DataTable, ErrorNotice, Pager, ResourceView } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useApiResource } from '@/hooks/use-api-resource'
import { formStrings } from '@/lib/business-helpers'
import { dateTime, money, presetRange, rangeQuery } from '@/lib/format'
import { useConnectionStore } from '@/stores/connection-store'
import { usePageContextStore } from '@/stores/page-context-store'
import { ProfitPanel } from './profit-panel'
import { costMoney } from '@/lib/costs'

const sources: Record<string, string> = {initial: '初始未知成本现货', opening_unknown: '切换前未知成本现货', purchase_receipt: '采购入库', manual: '无进价手工调整', cancellation: '取消原价回补', refund: '退货原价回补'}

export function InventoryCostSection({product}: {product: Product}) {
  const shop = useConnectionStore(s => s.shopId)
  const [sku, setSKU] = useState('')
  const [page, setPage] = useState(1)
  const [range, setRange] = useState(() => presetRange(7))
  const [error, setError] = useState<unknown>()
  const id = sku ? Number(sku) : undefined
  const inventory = useApiResource(useCallback(signal => costApi.inventory(shop, product.id, id, signal), [shop, product.id, id]))
  const batches = useApiResource(useCallback(signal => costApi.batches(shop, product.id, {sku_id: id, page, page_size: 10, remaining_only: true}, signal), [shop, product.id, id, page]))
  const query = useMemo(() => ({...rangeQuery(range.start, range.end), product_id: product.id, sku_id: id}), [range, product.id, id])
  useEffect(() => {
    usePageContextStore.getState().set(`${shop}:/products`, {selected_product_id: product.id, date_range: {start: String(query.start_at), end: String(query.end_at)}, filters: {product_id: String(product.id), sku_id: sku, start_at: String(query.start_at), end_at: String(query.end_at)}})
  }, [shop, product.id, query, sku])
  const filter = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault(); setError(undefined)
    try {const v = formStrings(e); rangeQuery(v.start, v.end); setRange({start: v.start, end: v.end})} catch (e) {setError(e)}
  }
  return <section className="business-form" aria-label="商品库存成本与毛利">
    <h3 className="section-title">库存成本与毛利</h3>
    {product.has_variants && <label>分析颜色尺码<select aria-label="成本分析规格" value={sku} onChange={e => {setSKU(e.target.value); setPage(1)}}><option value="">全部已建档规格</option>{product.skus?.map(s => <option key={s.id} value={s.id}>{s.color} / {s.size} · SKU #{s.id}</option>)}</select></label>}
    <ResourceView resource={inventory}>{v => <>
      <StatusBadge domain="profit" status={v.status} />
      <dl className="detail-grid"><dt>当前现货</dt><dd>{v.stock} 件</dd><dt>已知成本现货</dt><dd>{v.known_quantity} 件 · {money(v.known_inventory_cost)}</dd><dt>未知成本现货</dt><dd>{v.unknown_quantity} 件</dd><dt>全量库存成本</dt><dd>{costMoney(v.inventory_cost)}</dd></dl>
      <DataTable rows={v.units} rowKey={u => u.sku_id ?? 'simple'} columns={[
        {key: 'spec', label: '规格', render: u => u.sku_id ? `${u.color} / ${u.size}` : '未分规格'},
        {key: 'known', label: '已知 / 未知件数', render: u => `${u.known_quantity} / ${u.unknown_quantity}`},
        {key: 'cost', label: '全量库存成本', render: u => costMoney(u.inventory_cost)},
        {key: 'latest', label: '跟踪后最近到货进价', render: u => costMoney(u.latest_received_unit_cost)},
      ]}/>
    </>}</ResourceView>
    <p className="form-hint">按规格先进先出。旧现货和无进价调整保持未知，最近到货进价不能代表全部库存或未来报价。采购金额不代表付款。</p>
    <details><summary className="text-link">查看剩余成本批次与来源</summary><ResourceView resource={batches}>{r => <>
      <DataTable rows={r.data} rowKey={b => b.id} columns={[
        {key: 'id', label: '批次', render: b => `#${b.id}`},
        {key: 'sku', label: 'SKU', render: b => b.sku_id ? `#${b.sku_id}` : '未分规格'},
        {key: 'quantity', label: '剩余 / 原始件数', render: b => `${b.remaining_quantity} / ${b.quantity}`},
        {key: 'cost', label: '进价', render: b => costMoney(b.unit_cost)},
        {key: 'source', label: '来源', render: b => b.purchase_order_id ? <Link to={`/purchases?purchase_id=${b.purchase_order_id}`}>采购单 #{b.purchase_order_id}</Link> : `${sources[b.source] ?? b.source}${b.origin_batch_id ? ` · 原批次 #${b.origin_batch_id}` : ''}`},
        {key: 'time', label: '入账时间', render: b => dateTime(b.created_at)},
      ]}/><Pager pagination={r.pagination} onPage={setPage}/>
    </>}</ResourceView><p className="form-hint">尚未发生库存变动的旧现货可能没有批次行，未知总量以上方汇总为准。</p></details>
    <form className="filter-form" onSubmit={filter} key={`${range.start}-${range.end}`}><label>毛利开始日期<Input aria-label="毛利开始日期" type="date" name="start" defaultValue={range.start} required/></label><label>毛利结束日期<Input aria-label="毛利结束日期" type="date" name="end" defaultValue={range.end} required/></label><Button type="submit">应用毛利日期</Button></form>
    <ErrorNotice error={error}/><ProfitPanel query={query}/>
  </section>
}
