import { useState } from 'react'
import { Button } from '@/components/ui/button'

function paragraphs(text:string) {
 return text.split(/\n+|(?=[①②③④⑤⑥⑦⑧⑨⑩])|(?<=。)(?=(?:现货|在途|成本|资金约束|数据缺口|观察基线须记录|验证目标)[：:（(])/u).map(p=>p.trim()).filter(Boolean)
}
export function DecisionReport({text,label,preview}:{text:string;label:string;preview?:number}) {
 const [expanded,setExpanded]=useState(false)
 const compact=!!preview&&text.length>preview
 const shown=compact&&!expanded?text.slice(0,preview)+'…':text
 return <div className="decision-report"><div className="decision-report-text">{paragraphs(shown).map((p,i)=><p key={i}>{p}</p>)}</div>{compact&&<Button variant="link" size="sm" className="decision-report-toggle" aria-expanded={expanded} onClick={()=>setExpanded(!expanded)}>{expanded?'收起':'展开完整'}{label}</Button>}</div>
}
