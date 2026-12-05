import type { DecisionRecord } from '@/api/decisions'
import { actionKindLabels } from '@/api/decisions'

// The problem field also holds investigation reports in existing drafts.
// Preserve that report as evidence instead of treating it as a heading.
export function decisionDisplayTitle(d:DecisionRecord,productTitle?:string) {
 const problem=d.problem.trim()
 if(problem.length<=64&&!/[\r\n]/.test(problem))return problem||`行动方案 #${d.id}`
 const quoted=problem.match(/[「“]([^」”]{1,64})[」”]/)?.[1]
 const name=productTitle||quoted?.split(' · ')[0]||`商品 #${d.product_id}`
 return `${name} · ${actionKindLabels[d.action_kind||'restock']||'经营'}方案`
}
export function decisionLead(text:string) {
 const first=text.trim().split(/三路径比较[：:]|\n/)[0]
 const end=first.search(/[。！？]/)
 const lead=end>=0?first.slice(0,end+1):first
 return lead.length>140?lead.slice(0,140)+'…':lead
}
