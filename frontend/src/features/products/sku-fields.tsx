import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { SKUInput } from '@/api/types'

export function SKUFields({ rows, onChange, maxRows = 100 }: { rows: SKUInput[]; onChange: (rows: SKUInput[]) => void; maxRows?: number }) {
  return <div className="sku-editor">
    <p className="form-hint">每行代表一个实际销售的颜色和尺码组合。未建档的尺码不会被认定为缺货；每款最多 100 个规格，统一使用款式售价。</p>
    {rows.map((row, index) => <div className="sku-editor-row" key={index}>
      <label>颜色 {index + 1}<Input aria-label={`颜色 ${index + 1}`} required maxLength={64} value={row.color} onChange={e => onChange(rows.map((v,i)=>i===index?{...v,color:e.target.value}:v))} placeholder="例如 黑色" /></label>
      <label>尺码 {index + 1}<Input aria-label={`尺码 ${index + 1}`} required maxLength={64} value={row.size} onChange={e => onChange(rows.map((v,i)=>i===index?{...v,size:e.target.value}:v))} placeholder="例如 M" /></label>
      <label>初始库存 {index + 1}<Input aria-label={`初始库存 ${index + 1}`} type="number" min="0" max="1000000000" step="1" required value={row.stock} onChange={e => onChange(rows.map((v,i)=>i===index?{...v,stock:Number(e.target.value)}:v))} /></label>
      <Button variant="ghost" disabled={rows.length===1} onClick={()=>onChange(rows.filter((_,i)=>i!==index))} aria-label={`移除规格 ${index+1}`}>移除</Button>
    </div>)}
    {maxRows > 1 && <Button variant="outline" disabled={rows.length>=maxRows} onClick={()=>onChange([...rows,{color:'',size:'',stock:0}])}>添加颜色尺码</Button>}
  </div>
}
