import { StatusBadge } from '@/components/business/status-badge'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { dateTime, money, number } from '@/lib/format'
import type { ToolExecution } from './types'

function record(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : {}
}
function numeric(value: unknown) {
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined
}

export function PurchaseEvidence({ execution }: { execution: ToolExecution }) {
  const result = record(execution.result)
  const data = record(result.data)
  const meta = record(result.meta)
  const pagination = record(result.pagination)
  const listed = execution.name === 'query_purchase_orders'
  const orders = Array.isArray(result.data) ? result.data.map(record) : []
  const items = Array.isArray(data.items) ? data.items.map(record) : []
  const receipt = record(data.receipt)
  return <>
    {listed ? <>
      {orders.length ? <div className="chat-evidence-table"><table>
        <thead><tr><th>采购单 / 供应商</th><th>状态</th><th>整单金额</th></tr></thead>
        <tbody>{orders.map(order => <tr key={String(order.id)}>
          <td>#{String(order.id)}<small>{String(order.supplier ?? '')}</small></td>
          <td><StatusBadge domain="purchase" status={String(order.status ?? 'unknown')} size="compact"/><small>{number(numeric(order.total_quantity))} 件</small></td>
          <td>{money(numeric(order.total_cost))}</td>
        </tr>)}</tbody>
      </table></div> : <p>当前条件下没有采购记录。</p>}
      {pagination.total !== undefined && <p>第 {String(pagination.page)} 页 · 共 {String(pagination.total)} 单，当前展示 {orders.length} 单。</p>}
      <p>筛选命中的整张采购单；整单金额与件数不等于所选 SKU 的金额与件数。规格进价和到货依据请看采购详情。</p>
    </> : <>
      <dl className="chat-evidence-metrics">
        <div><dt>采购单</dt><dd>#{String(data.id ?? '')}</dd></div>
        <div><dt>供应商</dt><dd>{String(data.supplier ?? '未填写')}</dd></div>
        <div><dt>当前登记状态</dt><dd><StatusBadge domain="purchase" status={String(data.status ?? 'unknown')} size="compact"/></dd></div>
        <div><dt>整单采购件数</dt><dd>{number(numeric(data.total_quantity))}</dd></div>
        <div><dt>整单采购金额</dt><dd>{money(numeric(data.total_cost))}</dd></div>
        <div><dt>预计到货计划</dt><dd>{typeof data.expected_at === 'string' ? dateTime(data.expected_at) : '未填写'}</dd></div>
      </dl>
      {items.length ? <div className="chat-evidence-table"><table>
        <thead><tr><th>款式 / 采购规格</th><th>件数</th><th>采购进价</th><th>行金额</th></tr></thead>
        <tbody>{items.map(item => <tr key={String(item.id)}>
          <td><MerchandiseLabel title={String(item.product_title ?? '')}/><small>{item.sku_id ? `${String(item.color)} / ${String(item.size)} · SKU #${String(item.sku_id)}` : '未分规格'}</small></td>
          <td>{number(numeric(item.quantity))}</td>
          <td>{money(numeric(item.unit_cost))}</td>
          <td>{money(numeric(item.line_cost))}</td>
        </tr>)}</tbody>
      </table></div> : <p>没有可展示的采购明细。</p>}
      {receipt.id ? <p>已登记整单入库 #{String(receipt.id)} · {number(numeric(receipt.total_quantity))} 件 · {typeof receipt.received_at === 'string' ? dateTime(receipt.received_at) : '时间未知'}。</p> : <p>尚无到货入库记录。草稿与待到货采购不增加当前现货。</p>}
      {typeof data.note === 'string' && data.note && <p>采购备注：{data.note}</p>}
    </>}
    <p>金额仅为本采购单的进价记录，不代表付款；全量库存成本与销售毛利需另查成本依据，旧现货不回填。预计到货是计划，不能作为交付承诺。</p>
    {typeof meta.generated_at === 'string' && <p>查询时间：{dateTime(meta.generated_at)}</p>}
  </>
}
