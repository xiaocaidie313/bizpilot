import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { useCallback } from 'react'
import { costApi } from '@/api/cost'
import { DataTable, ResourceView } from '@/components/business/common'
import { useApiResource } from '@/hooks/use-api-resource'
import { dateTime, money } from '@/lib/format'
import { useConnectionStore } from '@/stores/connection-store'
import { costMoney } from '@/lib/costs'

export function OrderCostSection({id}: {id: number}) {
  const shop = useConnectionStore(s => s.shopId)
  const resource = useApiResource(useCallback(signal => costApi.order(shop, id, signal), [shop, id]))
  return <ResourceView resource={resource}>{v => <section className="business-form" aria-label="订单成本与毛利">
    <dl className="detail-grid"><dt>下单时原始成本</dt><dd>{costMoney(v.original_sales_cost)}</dd><dt>当前确认销售成本</dt><dd>{v.status === 'not_completed' ? '尚未成交，不确认' : costMoney(v.recognized_sales_cost)}</dd><dt>净销售额</dt><dd>{costMoney(v.net_sales_amount)}</dd><dt>销售毛利</dt><dd>{costMoney(v.gross_profit)}</dd><dt>原始已知 / 未知件数</dt><dd>{v.known_quantity} / {v.unknown_quantity}</dd></dl>
    {v.restocked && <p className="form-hint">已登记整单退款回补，原始成本快照保留，确认成本已冲回。</p>}
    <p className="form-hint">成本固定于下单扣库存时，后续进价变化不会重算。退款不回补时保留成本；毛利未扣经营费用和税费。</p>
    {v.items.map(item => <details key={item.order_item_id}><summary><MerchandiseLabel title={item.product_title}>{item.product_title} · {item.color} {item.size} · {item.quantity}件</MerchandiseLabel></summary><p>快照时间：{item.snapshot ? dateTime(item.snapshot.captured_at) : '旧订单尚无成本快照'}；已知部分成本 {item.snapshot ? money(item.snapshot.known_cost_amount) : '未知'}，全量成本 {costMoney(item.snapshot?.sales_cost)}。</p><DataTable rows={item.allocations} rowKey={a => a.id} columns={[
      {key: 'batch', label: '原成本批次', render: a => `#${a.batch_id}`}, {key: 'quantity', label: '扣减件数', render: a => a.quantity},
      {key: 'cost', label: '原始进价', render: a => costMoney(a.unit_cost)}, {key: 'amount', label: '分摊成本', render: a => costMoney(a.cost_amount)},
    ]}/></details>)}
  </section>}</ResourceView>
}
