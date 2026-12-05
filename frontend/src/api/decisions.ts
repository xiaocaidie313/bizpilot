import { dataRequest, request, shopPath } from './client'
import type { BusinessScenario, Page } from './types'
export interface DecisionProposal {action_kind?:string;hypothesis?:string;steps?:string[];stop_conditions?:string[];planned_spend?:number|null; product_id:number;sku_id?:number|null;opportunity_id?:number|null;problem:string;recommendation:string;risks:string[];expected_units:number;evaluation_days:number;quantity:number;unit_cost:number|null;sale_price:number|null;budget_max:number|null }
export interface DecisionRecord extends DecisionProposal {id:number;status:string;version:number;proposal_version:number;params_hash:string;source:string;source_run_id:number|null;created_at:string;accepted_at:string|null;executed_at:string|null;evaluation_due_at:string|null;note:string}
export interface DecisionFeedback {id:number;source?:string;interim:boolean;created_at:string;owner_notes:string;actual_outcome:{sales_units:number;sales_amount:number;stock:number;sales_gross_profit?:number|null;profit_status?:string;start_at:string;end_at:string};evaluation:{outcome:string;expected_units:number;observed_units:number;observed_days:number;baseline_units:number;baseline_days:number;daily_units_change:number|null;causality:string;uncertainty:string[]}}
export interface DecisionDetail extends DecisionRecord {baseline:Record<string,unknown>;evidence:Record<string,unknown>;actual_action:Record<string,unknown>|null;missing_fields:string[];budget_gate:{status:string;reason:string;planned_cost:number;effective_cap:number|null};scenarios:BusinessScenario[];feedback:DecisionFeedback[];revisions:{id:number;proposal_version:number;created_at:string}[]}
export interface DecisionPatch {version:number;status?:string;params_hash?:string;proposal?:DecisionProposal;note?:string;actual_action?:{spend?:number;description:string;quantity:number;unit_cost:number;purchase_id?:number;executed_at?:string}}
export const decisionApi={
 list:(shop:number,status:string,page:number,signal?:AbortSignal)=>request<Page<DecisionRecord>>(shopPath(shop,'decisions'),{query:{status,page,page_size:20},signal}),
 get:(shop:number,id:number,signal?:AbortSignal)=>dataRequest<DecisionDetail>(shopPath(shop,`decisions/${id}`),{signal}),
 create:(shop:number,body:DecisionProposal,key:string)=>dataRequest<DecisionRecord>(shopPath(shop,'decisions'),{method:'POST',body,idempotencyKey:key}),
 patch:(shop:number,id:number,body:DecisionPatch,key:string)=>dataRequest<DecisionRecord>(shopPath(shop,`decisions/${id}`),{method:'PATCH',body,idempotencyKey:key}),
 evaluate:(shop:number,d:DecisionRecord,notes:string,key:string)=>dataRequest<DecisionFeedback>(shopPath(shop,`decisions/${d.id}/evaluate`),{method:'POST',body:{version:d.version,owner_notes:notes},idempotencyKey:key}),
 revision:(shop:number,id:number,revision:number)=>dataRequest<{snapshot:unknown}>(shopPath(shop,`decisions/${id}/revisions/${revision}`)),
}
export const decisionLabels:Record<string,string>={pending:'待审核',accepted:'已接受 · 待登记行动',rejected:'已拒绝',executed:'已登记行动 · 观察中',canceled:'已取消',evaluated:'已完成评估'}

export const actionKindLabels:Record<string,string>={restock:"采购验证",promote_existing:"推广现货",observe:"继续观察"}
