import { StatusBadge } from '@/components/business/status-badge'
import { Link } from 'react-router'
import type { DecisionDetail, DecisionRecord } from '@/api/decisions'
import { actionKindLabels } from '@/api/decisions'
import type { ToolExecution } from './types'
export function DecisionEvidence({execution}:{execution:ToolExecution}) {
 const result=execution.result as {data:DecisionDetail|DecisionRecord|{id:number;problem:string;recommendation:string;status:string;latest_feedback:unknown}[]}
 if(Array.isArray(result.data))return <>{result.data.map(d=><div key={d.id}><Link to={`/decisions?decision_id=${d.id}${"opportunity_id" in d&&d.opportunity_id?`&opportunity_id=${d.opportunity_id}`:""}`}>决策 #{d.id} · {d.problem}</Link><p><StatusBadge domain="decision" status={d.status} size="compact"/> · {d.recommendation}</p>{d.latest_feedback!=null&&<details><summary>历史反馈快照</summary><pre className="chat-evidence-json">{JSON.stringify(d.latest_feedback,null,2)}</pre></details>}</div>)}</>
 const d=result.data
 return <><strong>{d.problem}</strong><p>{d.recommendation}</p><p><StatusBadge domain="decision" status={d.status} size="compact"/> · 目标{d.evaluation_days}天内成交{d.expected_units}件</p>{d.risks.map((r,i)=><p key={i}>风险：{r}</p>)}<p>{actionKindLabels[d.action_kind||'restock']}</p>{d.hypothesis&&<p>待验证假设：{d.hypothesis}</p>}{!!d.steps?.length&&<ol>{d.steps.map((step,i)=><li key={i}>{step}</li>)}</ol>}{!!d.stop_conditions?.length&&<p>停止条件：{d.stop_conditions.join('；')}</p>}<p>新增支出和预算需要店主填写确认；采纳方案后由店主执行并登记。</p><Link className="text-link" to={`/decisions?decision_id=${d.id}${"opportunity_id" in d&&d.opportunity_id?`&opportunity_id=${d.opportunity_id}`:""}`}>打开决策 #{d.id} 审核与追踪</Link></>
}
