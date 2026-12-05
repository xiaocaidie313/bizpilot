import { Link } from 'react-router'
import { dateTime, money } from '@/lib/format'
import type { ToolExecution } from './types'

interface InvestigationData {
 opportunity_id?:number;hypothesis?:string;questions?:string[];missing_metrics?:string[];checks?:string[]
 products?:{product:{id:number;title:string;stock:number};comparison:{previous_units:number;current_units:number;profit:{gross_profit:number|null}};pending_purchase_total:number}[]
 sources?:{id:number;provider:string;platform:string;trend_reason:string;last_seen_at:string}[]
}
export function InvestigationEvidence({execution}:{execution:ToolExecution}) {
 const result=execution.result as {data:InvestigationData|{id:number;title:string;provider:string;last_seen_at:string}[]}
 if(Array.isArray(result.data))return <>{result.data.length?result.data.map(h=><p key={h.id}>{h.title} · {h.provider} · {dateTime(h.last_seen_at)}</p>):<p>已采集范围内没有匹配线索，不能据此判定全网无相关需求。</p>}<p>检索范围：已采集的最近最多200项，没有发起付费搜索。</p></>
 const d=result.data
 return <>{d.hypothesis&&<><strong>待验证假设</strong><p>{d.hypothesis}</p></>}{d.questions&&<ol>{d.questions.map((q,i)=><li key={i}>{q}</li>)}</ol>}{d.products?.map(p=><div key={p.product.id}><strong>{p.product.title}</strong><p>两期成交 {p.comparison.previous_units} → {p.comparison.current_units} 件；现货 {p.product.stock} 件。</p><p>销售毛利 {p.comparison.profit.gross_profit==null?'未知':money(p.comparison.profit.gross_profit)}；关联待到货采购 {p.pending_purchase_total} 单。</p></div>)}{d.sources?.map(s=><p key={s.id}>{s.provider} / {s.platform} · {s.trend_reason} · {dateTime(s.last_seen_at)}</p>)}{d.missing_metrics?.map((m,i)=><p key={i}>数据缺口：{m}</p>)}{d.opportunity_id&&<Link to={`/radar?opportunity_id=${d.opportunity_id}`}>回看机会 #{d.opportunity_id}</Link>}</>
}
