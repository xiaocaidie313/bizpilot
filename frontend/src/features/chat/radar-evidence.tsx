import { MerchandiseLabel } from '@/components/business/merchandise-image'
import type { Opportunity, OpportunityDetail } from '@/api/types'
import type { ToolExecution } from './types'
import { opportunityKinds, opportunityLabels, sourceModes } from '@/lib/radar'
import { dateTime } from '@/lib/format'

export function RadarEvidence({ execution }: { execution: ToolExecution }) {
  if (execution.name === 'query_opportunities') {
    const result = execution.result as { data?: Opportunity[]; pagination?: { total: number } }
    return <>{result.data?.map(o => <p key={o.id}>机会 #{o.id} · {o.title} · {opportunityKinds[o.kind]} · {opportunityLabels[o.status]} · {o.signal_active ? '本次命中' : '本次未继续命中'}</p>)}<p>匹配 {result.pagination?.total ?? 0} 项；当前页为摘要。</p></>
  }
  const o = (execution.result as { data: OpportunityDetail }).data
  return <><MerchandiseLabel title={o.title}/><strong>{o.title}</strong><p>{o.signal_summary}</p><p>最近扫描：{dateTime(o.last_scanned_at)} · {o.signal_active ? '命中' : '未继续命中'}</p>{o.match_reasons.map((r, i) => <p key={i}>{r}</p>)}<p>证据共 {o.evidence_total} 条，当前返回 {o.evidence.length} 条。</p>{o.evidence.map(e => <div key={e.id}><strong>{e.kind === 'counter' ? '反证' : '支持'} · {sourceModes[e.source_mode] ?? e.source_mode}</strong><p>{e.text}</p><small>{e.source_name} · {dateTime(e.observed_at)}</small></div>)}<p>关联 {o.tasks.length} 个验证任务。外部热度不等于购买需求，未估计成功概率。</p></>
}
