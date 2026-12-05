import type { Opportunity, OpportunityDetail } from '@/api/types'

export function isSimulatedOpportunity(o: Opportunity) {
  return /(?:【模拟】|\[模拟\])|本机模拟|fixture/i.test(o.title)
}
export function opportunityTitle(o: Opportunity) {
  return o.title.replace(/^(?:【模拟】|\[模拟\])\s*/, '')
}
export function opportunityNextStep(o: Opportunity) {
  if (!o.signal_active) return '先更新经营发现，核对当前信号是否仍然成立。'
  if (o.recommendation === 'follow_up') return '先核对库存、成本与预算，再决定如何小范围验证。'
  if (o.recommendation === 'do_not_follow') return '暂缓新增投入，先核对风险或等待经营信号改善。'
  return '观察真实成交与退货变化，暂不扩大投入。'
}
export function opportunityCardSummary(o: Opportunity) {
  if (o.kind.startsWith('internal_')) {
    return o.signal_summary.split('；')[0].replace(/^等长7天销量/, '近7天成交').replace(/^最近7天成交/, '近7天成交') || opportunityNextStep(o)
  }
  if (!o.signal_active) return '该外部信号已结束，重新核对后再决定是否跟进。'
  if (o.recommendation === 'follow_up') return '外部信号与本店有关，值得进一步核对商品和投入条件。'
  if (o.recommendation === 'do_not_follow') return '当前依据不支持新增投入，先处理风险或等待变化。'
  const product=o.match_reasons.map(reason=>reason.match(/关联本店商品「([^」]+)」/)?.[1]).find(Boolean)
  return product ? `关联「${product}」，先观察实际成交再决定投入。` : o.match_reasons.length ? '与本店商品或定位有关，先观察实际成交再决定投入。' : '店铺关联尚待核实，先补充依据。'
}
export function opportunityConclusion(o: OpportunityDetail) {
  if (!o.signal_active) return '最近一次扫描未继续发现该信号。建议更新经营数据，再判断是否继续跟进。'
  if (!o.kind.startsWith('internal_') && !o.match_reasons.length && !o.dossier?.products.length) return '外部信号与本店的关联仍待核实。先补充匹配依据，再判断是否值得投入。'
  if (o.recommendation === 'follow_up') return '当前信号值得进一步调查。结合关联商品的实际成交与库存，核对成本和预算后再制定方案。'
  if (o.recommendation === 'do_not_follow') return '当前条件不支持扩大投入。先核对下方风险，待依据或经营条件改善后再评估。'
  const market=opportunityMarketChange(o)
  if(!o.kind.startsWith('internal_')&&market.drop!=null){
    const products=o.dossier?.products??[]
    const improved=products.length>0&&products.reduce((n,p)=>n+p.current_units,0)>products.reduce((n,p)=>n+p.previous_units,0)
    return `外部热度已从近期快照峰值回落${improved?'，关联商品的两期成交仍有增长':'，实际购买需求仍需观察'}。先保持现有销售，暂不扩大投入。`
  }
  const budgetMissing = o.store_profile.effective_trial_cap == null
  return o.kind.startsWith('internal_')
    ? `店内已出现销量变化，但${budgetMissing ? '预算等投入条件仍待补齐' : '仍需核对持续性、成本与退款'}。先观察实际成交，暂不扩大投入。`
    : `外部信号与本店的经营方向有关，但${budgetMissing ? '预算等投入条件仍待补齐' : '持续需求仍需验证'}。先观察关联商品的真实成交表现。`
}
export function opportunityTrendSource(o:OpportunityDetail) {
  const sources=o.external_sources??[]
  const usable=sources.filter(source=>(source.snapshots?.filter(p=>p.metric===source.metric&&p.heat!=null&&Number.isFinite(p.heat)).length??0)>1)
  return usable.find(source=>source.id===o.source_id)??usable[0]??sources.find(source=>source.id===o.source_id)??sources[0]
}
export function opportunityMetrics(o: OpportunityDetail) {
  const products = o.dossier?.products ?? []
  const prior = products.reduce((n, p) => n + p.previous_units, 0)
  const current = products.reduce((n, p) => n + p.current_units, 0)
  const {growth,points,drop}=opportunityMarketChange(o)
  const format = (n: number) => `${n > 0 ? '+' : ''}${(n * 100).toFixed(1)}%`
  return [
    o.kind.startsWith('internal_')
      ? { label: '现货库存', value: products.length ? `${products.reduce((n,p) => n+p.stock,0)} 件` : '待核对', note: `已展示 ${products.length} 款商品` }
      : { label: drop != null ? '外部热度 · 较近期峰值' : '外部热度 · 同源变化', value: drop != null ? format(drop) : growth == null ? '待确认' : format(growth), note: drop != null ? `基于已展示的 ${points.length} 次快照` : '各来源分别比较' },
    { label: '店内成交 · 两期对比', value: !products.length ? '待核对' : prior > 0 ? format((current-prior)/prior) : `${current} 件`, note: products.length ? `${prior} → ${current} 件 · 所展示商品` : '暂无关联商品成交依据' },
    { label: '关联商品', value: o.dossier ? `${o.dossier.related_product_count} 款` : '待核对', note: o.dossier && o.dossier.related_product_count > products.length ? `当前展示 ${products.length} 款` : products.length ? '与本店在售商品匹配' : '暂无已确认匹配商品' },
  ]
}
function opportunityMarketChange(o:OpportunityDetail) {
  const source = opportunityTrendSource(o)
  const growth = source ? source.growth : o.hotspot?.growth
  const points = [...(source?.snapshots ?? [])].filter(p => p.metric === source?.metric && p.heat != null && Number.isFinite(p.heat)).sort((a,b) => Date.parse(a.fetched_at) - Date.parse(b.fetched_at))
  const peak = Math.max(0, ...points.map(p => p.heat!))
  const latest = points.at(-1)?.heat
  const drop = growth != null && peak > 0 && latest != null && latest < peak ? (latest - peak) / peak : null
  return {source,growth,points,drop}
}
