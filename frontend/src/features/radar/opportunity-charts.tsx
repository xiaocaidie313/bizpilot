import type { OpportunityDetail } from '@/api/types'
import { Chart } from '@/components/charts/chart'
import { dateTime } from '@/lib/format'
import { opportunityTrendSource } from './opportunity-presentation'

export function OpportunityCharts({opportunity:o,compact=false,focus='all'}:{opportunity:OpportunityDetail;compact?:boolean;focus?:'all'|'primary'}) {
 const products=o.dossier?.products??[]
 const source=opportunityTrendSource(o)
 const snapshots=[...(source?.snapshots??[])].filter(p=>p.metric===source?.metric).sort((a,b)=>Date.parse(a.fetched_at)-Date.parse(b.fetched_at))
 const external=o.kind.startsWith('external_')&&source&&snapshots.length>1
 const showSales=products.length>0&&(focus==='all'||!external)
 const showMarket=source&&snapshots.length>1&&(focus==='all'||external)
 return <div className="opportunity-evidence-charts" data-compact={compact}>
  {showSales&&<figure>{!compact&&<figcaption>关联商品：两个等长7天窗口成交</figcaption>}<Chart label="关联商品上期与本期成交件数对比" option={{tooltip:{trigger:'axis',renderMode:'richText'},legend:{bottom:0},grid:{left:40,right:12,top:16,bottom:60},xAxis:{type:'category',data:products.map(p=>p.title),axisLabel:{width:90,overflow:'truncate',interval:0,rotate:products.length>2?20:0}},yAxis:{type:'value',minInterval:1,name:'件'},series:[{type:'bar',name:'上期',data:products.map(p=>p.previous_units)},{type:'bar',name:'本期',data:products.map(p=>p.current_units)}]}}/><p>{external?'关联商品成交对比。':'两个等长7天窗口成交对比，件数未扣退款。'}</p></figure>}
  {showMarket&&<figure>{!compact&&<figcaption>外部趋势：{source.provider} / {source.platform}</figcaption>}<Chart label={`${source.provider} ${source.platform}同来源热度快照`} option={{tooltip:{trigger:'axis',renderMode:'richText'},grid:{left:48,right:16,top:20,bottom:48},xAxis:{type:'category',data:snapshots.map(p=>dateTime(p.fetched_at)),axisLabel:{rotate:15,hideOverlap:true}},yAxis:{type:'value',scale:true,name:'原始热度'},series:[{name:'同来源热度',type:'line',connectNulls:false,data:snapshots.map(p=>p.heat??null)}]}}/><p>{source.provider} / {source.platform} · 最近 {snapshots.length} 次同口径快照</p></figure>}
  {!showSales&&!showMarket&&<p>趋势依据仍在积累，可在“证据与风险”核对已保存记录。</p>}
 </div>
}
