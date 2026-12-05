import { StatusBadge } from '@/components/business/status-badge'
import { useCallback } from 'react'
import { costApi } from '@/api/cost'
import type { ProfitSummary } from '@/api/cost'
import type { Query } from '@/api/types'
import { ResourceView } from '@/components/business/common'
import { useApiResource } from '@/hooks/use-api-resource'
import { money, number, percent } from '@/lib/format'
import { useConnectionStore } from '@/stores/connection-store'
import { costMoney } from '@/lib/costs'

export function ProfitFacts({data}: {data: ProfitSummary}) {
  return <>
    <StatusBadge domain="profit" status={data.status} />
    <dl className="detail-grid">
      <dt>净销售额</dt><dd>{costMoney(data.net_sales_amount)}</dd>
      <dt>销售成本</dt><dd>{costMoney(data.sales_cost)}</dd>
      <dt>销售毛利</dt><dd>{costMoney(data.gross_profit)}</dd>
      <dt>销售毛利率</dt><dd>{data.gross_margin == null ? '暂无可计算比例' : percent(data.gross_margin)}</dd>
      <dt>成本覆盖件数</dt><dd>{number(data.known_cost_units)} / {number(data.retained_units)}（已扣整单退货回补）</dd>
      <dt>已知部分销售成本</dt><dd>{money(data.known_sales_cost)}</dd>
      <dt>未知成本件数</dt><dd>{number(data.unknown_cost_units)}</dd>
    </dl>
    {data.status === 'no_sales' && <p className="form-hint">这个范围尚无成交，零金额不代表已经验证盈利能力。</p>}
    {data.missing_fields.map(text => <p className="warning-text" key={text}>{text}。已知部分不代表全量。</p>)}
    <p className="form-hint">按成交时间选择订单，退款按这些订单截至查询时的登记计算。只有整单全额退款且回补库存才冲回成本；退款不回补仍保留成本。毛利未扣经营费用和税费，不等于净利润。</p>
  </>
}
export function ProfitPanel({query}: {query: Query}) {
  const shop = useConnectionStore(s => s.shopId)
  const resource = useApiResource(useCallback(signal => costApi.profit(shop, query, signal), [shop, query]))
  return <section aria-label="销售成本与毛利"><h2 className="section-title">销售成本与毛利</h2><ResourceView resource={resource}>{data => <ProfitFacts data={data}/>}</ResourceView></section>
}
