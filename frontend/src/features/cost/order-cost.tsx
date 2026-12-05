import type { OrderStatus } from '@/api/types'
import { StatusBadge } from '@/components/business/status-badge'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { useCallback } from 'react'
import { costApi } from '@/api/cost'
import { DataTable, ResourceView } from '@/components/business/common'
import { useApiResource } from '@/hooks/use-api-resource'
import { dateTime, money } from '@/lib/format'
import { useConnectionStore } from '@/stores/connection-store'
import { costMoney } from '@/lib/costs'

export function OrderCostSection({id, orderStatus}: {id: number; orderStatus: OrderStatus}) {
  const unrecognized = orderStatus === 'processing' ? '已付款，待发货'
    : orderStatus === 'shipped' ? '已付款，待收货'
    : orderStatus === 'delivered' ? '已送到，待确认收货'
    : orderStatus === 'canceled' || orderStatus === 'failed' ? '订单已关闭'
    : '待付款'
  const shop = useConnectionStore(s => s.shopId)
  const resource = useApiResource(useCallback(signal => costApi.order(shop, id, signal), [shop, id]))
  return <ResourceView resource={resource}>{v => <section className="business-form" aria-label="订单成本与毛利">
    <StatusBadge domain="profit" status={v.status} label={v.status === 'not_completed' ? unrecognized : undefined} />
    <dl className="detail-grid"><dt>下单时原始成本</dt><dd>{costMoney(v.original_sales_cost)}</dd><dt>当前确认销售成本</dt><dd>{v.status === 'not_completed' ? <StatusBadge domain="profit" status="not_completed" label="尚未确认销售" size="compact" /> : costMoney(v.recognized_sales_cost)}</dd><dt>净销售额</dt><dd>{v.status === 'not_completed' ? '尚未确认' : costMoney(v.net_sales_amount)}</dd><dt>销售毛利</dt><dd>{v.status === 'not_completed' ? '尚未确认' : costMoney(v.gross_profit)}</dd><dt>原始已知 / 未知件数</dt><dd>{v.known_quantity} / {v.unknown_quantity}</dd></dl>
    {v.status === 'not_completed' && <p className="form-hint">付款、物流和销售确认是不同阶段。本系统在用户确认收货、订单完成后确认销售成本与毛利；尚未确认销售不代表未付款。</p>}
    {v.restocked && <p className="form-hint">已登记整单退款回补，原始成本快照保留，确认成本已冲回。</p>}
    <p className="form-hint">成本固定于下单扣库存时，后续进价变化不会重算。退款不回补时保留成本；毛利未扣经营费用和税费。</p>
    {v.items.map(item => <details key={item.order_item_id}><summary><MerchandiseLabel title={item.product_title}>{item.product_title} · {item.color} {item.size} · {item.quantity}件</MerchandiseLabel></summary><p>快照时间：{item.snapshot ? dateTime(item.snapshot.captured_at) : '旧订单尚无成本快照'}；已知部分成本 {item.snapshot ? money(item.snapshot.known_cost_amount) : '未知'}，全量成本 {costMoney(item.snapshot?.sales_cost)}。</p><DataTable rows={item.allocations} rowKey={a => a.id} columns={[
      {key: 'batch', label: '原成本批次', render: a => `#${a.batch_id}`}, {key: 'quantity', label: '扣减件数', render: a => a.quantity},
      {key: 'cost', label: '原始进价', render: a => costMoney(a.unit_cost)}, {key: 'amount', label: '分摊成本', render: a => costMoney(a.cost_amount)},
    ]}/></details>)}
  </section>}</ResourceView>
}
