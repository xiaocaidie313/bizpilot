import { StatusBadge } from '@/components/business/status-badge'
import type { Opportunity, OpportunityDetail } from '@/api/types'
import type { ToolExecution } from './types'
import { opportunityKinds, sourceModes } from '@/lib/radar'
import { dateTime } from '@/lib/format'

export function RadarEvidence({ execution }: { execution: ToolExecution }) {
  if (execution.name === 'query_opportunities') {
    const result = execution.result as { data?: Opportunity[]; pagination?: { total: number } }
    return <>{result.data?.map(o => <p key={o.id}>机会 #{o.id} · {o.title} · {opportunityKinds[o.kind]} · <StatusBadge domain="opportunity" status={o.status} size="compact"/> · <StatusBadge domain="signal" status={o.signal_active ? 'active' : 'inactive'} size="compact"/></p>)}<p>匹配 {result.pagination?.total ?? 0} 项；当前页为摘要。</p></>
  }
  const o = (execution.result as { data: OpportunityDetail }).data
  return <><strong>{o.title}</strong><p>{o.signal_summary}</p><p>最近扫描：{dateTime(o.last_scanned_at)} · <StatusBadge domain="signal" status={o.signal_active ? 'active' : 'inactive'} size="compact"/></p>{o.match_reasons.map((r, i) => <p key={i}>{r}</p>)}<p>证据共 {o.evidence_total} 条，当前返回 {o.evidence.length} 条。</p>{o.evidence.map(e => <div key={e.id}><StatusBadge domain="evidence" status={e.kind === 'counter' ? 'counter' : 'support'} size="compact"/> · {sourceModes[e.source_mode] ?? e.source_mode}<p>{e.text}</p><small>{e.source_name} · {dateTime(e.observed_at)}</small></div>)}<p>关联 {o.tasks.length} 个验证任务。外部热度不等于购买需求，未估计成功概率。</p></>
}
