import { StatusBadge } from '@/components/business/status-badge'
import { Link } from 'react-router'
import type { InventoryCost, ProfitSummary } from '@/api/cost'
import { ProfitFacts } from '@/features/cost/profit-panel'
import { costMoney } from '@/lib/costs'
import { money } from '@/lib/format'
import type { ToolExecution } from './types'

export function CostEvidence({execution}: {execution: ToolExecution}) {
  const result = execution.result as {data?: InventoryCost | ProfitSummary}
  const data = result?.data
  if (!data) return <p>没有取得完整成本结果，请查看本次运行错误。</p>
  if (execution.name === 'get_profit_analysis') return <ProfitFacts data={data as ProfitSummary}/>
  const v = data as InventoryCost
  return <><StatusBadge domain="profit" status={v.status} size="compact"/><dl className="chat-evidence-metrics"><div><dt>当前现货</dt><dd>{v.stock}件</dd></div><div><dt>已知 / 未知成本件数</dt><dd>{v.known_quantity} / {v.unknown_quantity}</dd></div><div><dt>已知部分库存成本</dt><dd>{money(v.known_inventory_cost)}</dd></div><div><dt>全量库存成本</dt><dd>{costMoney(v.inventory_cost)}</dd></div></dl>
    <div className="chat-evidence-table"><table><thead><tr><th>规格</th><th>未知件数</th><th>最近到货进价</th></tr></thead><tbody>{v.units.map(u => <tr key={u.sku_id ?? 'simple'}><td>{u.sku_id ? `${u.color}/${u.size}` : '未分规格'}</td><td>{u.unknown_quantity}</td><td>{costMoney(u.latest_received_unit_cost)}</td></tr>)}</tbody></table></div>
    <p>FIFO查询快照。最近到货进价不代表全部现货或未来报价；未知成本不回填。</p><Link to={`/products?view=costs&product_id=${v.product_id}`}>查看此商品的成本来源</Link>
  </>
}
