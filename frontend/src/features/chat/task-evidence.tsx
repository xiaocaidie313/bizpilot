import { StatusBadge } from '@/components/business/status-badge'
import { dateTime, money } from '@/lib/format'
import type { BusinessTask, BusinessTaskDetail } from '@/api/types'
import type { ToolExecution } from './types'

export function TaskEvidence({ execution }: { execution: ToolExecution }) {
  if (execution.name === 'query_business_tasks') {
    const result = execution.result as { data?: BusinessTask[]; pagination?: { total: number } }
    return <>{result.data?.map(t => <p key={t.id}>任务 #{t.id} · {t.title} · <StatusBadge domain="task" status={t.status} size="compact"/> · 计划 V{t.plan_version}</p>)}<p>匹配 {result.pagination?.total ?? 0} 项，列表为当前页摘要。</p></>
  }
  const result = execution.result as { data: BusinessTaskDetail }
  const task = result.data
  return <><strong>{task.title}</strong><dl className="chat-evidence-metrics">
    <div><dt>状态 / 当前计划</dt><dd><StatusBadge domain="task" status={task.status} size="compact"/> / V{task.plan_version}</dd></div>
    <div><dt>目标成交件数</dt><dd>{task.target_units}</dd></div>
    <div><dt>预算检查</dt><dd><StatusBadge domain="budget" status={task.budget_gate.status} size="compact"/> {task.budget_gate.reason}</dd></div>
    <div><dt>假设投入</dt><dd>{money(task.budget_gate.planned_cost)}</dd></div>
    <div><dt>下次检查</dt><dd>{dateTime(task.next_run_at)}</dd></div>
  </dl><p>已保存 {task.executions.length} 次模拟，{task.observation_total} 次业务观测。模拟不改库存/现金；同期成交不代表模拟的实际效果。</p></>
}
