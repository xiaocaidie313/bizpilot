import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { businessSignalLabels } from '@/lib/business-signals'
import { money, percent } from '@/lib/format'
import type { ToolExecution } from './types'

export function MetricEvidence({ execution }: { execution: ToolExecution }) {
  const result = execution.result as { data?: { title: string; current_units: number; previous_units: number; units_growth: number | null; stock: number; current_revenue: number; signals: string[] }[]; meta?: { start_at?: string; end_at?: string } }
  return <>{result.data?.map(row => <div key={row.title}>
    <strong><MerchandiseLabel title={row.title}/></strong><dl className="chat-evidence-metrics">
      <div><dt>本期 / 上期成交件数</dt><dd>{row.current_units} / {row.previous_units}</dd></div>
      <div><dt>销量增长</dt><dd>{percent(row.units_growth)}</dd></div>
      <div><dt>本期成交额</dt><dd>{money(row.current_revenue)}</dd></div>
      <div><dt>当前现货</dt><dd>{row.stock}</dd></div>
    </dl><p>{row.signals?.map(s => businessSignalLabels[s] ?? s).join('；') || '暂无规则信号'}</p>
  </div>)}<p>等长历史窗口对比；增长不是预测。本次指标不附成本，库存成本与毛利请查看成本查询依据。</p></>
}
