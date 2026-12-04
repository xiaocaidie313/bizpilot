import { Link } from 'react-router'
import type { DecisionDetail, DecisionRecord } from '@/api/decisions'
import { decisionLabels } from '@/api/decisions'
import type { ToolExecution } from './types'
export function DecisionEvidence({execution}:{execution:ToolExecution}) {
 const result=execution.result as {data:DecisionDetail|DecisionRecord|{id:number;problem:string;recommendation:string;status:string;latest_feedback:unknown}[]}
 if(Array.isArray(result.data))return <>{result.data.map(d=><div key={d.id}><Link to={`/decisions?decision_id=${d.id}`}>决策 #{d.id} · {d.problem}</Link><p>{decisionLabels[d.status]} · {d.recommendation}</p>{d.latest_feedback!=null&&<details><summary>历史反馈快照</summary><pre className="chat-evidence-json">{JSON.stringify(d.latest_feedback,null,2)}</pre></details>}</div>)}</>
 const d=result.data
 return <><strong>{d.problem}</strong><p>{d.recommendation}</p><p>{decisionLabels[d.status]} · 目标{d.evaluation_days}天内成交{d.expected_units}件</p>{d.risks.map((r,i)=><p key={i}>风险：{r}</p>)}<p>成本和预算需要店主填写确认；接受建议不会自动采购或修改库存。</p><Link className="text-link" to={`/decisions?decision_id=${d.id}`}>打开决策 #{d.id} 审核与追踪</Link></>
}
