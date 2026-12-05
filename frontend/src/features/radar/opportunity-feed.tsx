import { StatusBadge } from '@/components/business/status-badge'
import { isSimulatedOpportunity, opportunityCardSummary, opportunityTitle } from './opportunity-presentation'
import { useCallback } from 'react'
import { Link } from 'react-router'
import { ArrowRight, CheckCheck, Compass, Eye, Store, TrendingUp } from 'lucide-react'
import { api } from '@/api/business'
import type { Opportunity } from '@/api/types'
import { EmptyState, ErrorNotice, Pager, ResourceView } from '@/components/business/common'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useApiMutation, useApiResource } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { useListParams } from '@/lib/business-helpers'
import { dateTime } from '@/lib/format'

const filters = [['all', '全部'], ['internal', '内部发现'], ['external', '外部发现'], ['watch', '持续观察'], ['processed', '已处理']] as const
const historical = (o: Opportunity) => o.status === 'archived' || !o.signal_active
const watching = (o: Opportunity) => o.signal_tier === 'watch' || o.recommendation === 'observe' || o.status === 'watching'

export function OpportunityFeed({ onOpen, onInvestigate }: { onOpen: (o: Opportunity) => void; onInvestigate: (o: Opportunity) => void }) {
  const shop = useConnectionStore(s => s.shopId)
  const analysis = useApiMutation(false)
  const { params, page, pageSize, update } = useListParams()
  const raw = params.get('view')
  const view = filters.some(([key]) => key === raw) ? raw! : raw === 'opportunities' ? 'internal' : 'all'
  const resource = useApiResource(useCallback(async (signal: AbortSignal) => {
    const first = await api.opportunities(shop, { page: 1, page_size: 100 }, signal)
    const rows = [...first.data]
    for (let next = 2; (next - 1) * 100 < first.pagination.total; next++) {
      const result = await api.opportunities(shop, { page: next, page_size: 100 }, signal)
      rows.push(...result.data)
    }
    return [...new Map(rows.map(o => [o.id, o])).values()]
  }, [shop]))
  return <ResourceView resource={resource}>{rows => {
    const active = rows.filter(o => !historical(o))
    const counts = { all: active.length, internal: active.filter(o => o.kind.startsWith('internal_')).length, external: active.filter(o => !o.kind.startsWith('internal_')).length, watch: active.filter(watching).length, processed: rows.filter(historical).length }
    const visible = rows.filter(o => view === 'processed' ? historical(o) : !historical(o) && (view === 'all' || (view === 'internal' ? o.kind.startsWith('internal_') : view === 'external' ? !o.kind.startsWith('internal_') : watching(o))))
    const currentPage = Math.min(page, Math.max(1, Math.ceil(visible.length / pageSize)))
    return <>
      <ErrorNotice error={analysis.error} />
      <section className="radar-overview" aria-label="当前机会概览">
        <div className="radar-overview-intro"><Compass aria-hidden="true" /><div><h2>把发现变成下一步行动</h2><p>先判断与本店的关系，再决定是否投入。</p></div></div>
        <dl className="radar-overview-counts"><div><dt>值得跟进</dt><dd>{active.filter(o => o.recommendation === 'follow_up').length}</dd></div><div><dt>持续观察</dt><dd>{counts.watch}</dd></div><div><dt>不建议跟进</dt><dd>{active.filter(o => o.recommendation === 'do_not_follow').length}</dd></div></dl>
      </section>
      <Tabs value={view} onValueChange={value => update({ view: String(value), page: 1, status: '', tier: '' })}>
        <div className="radar-feed-toolbar"><TabsList variant="line" aria-label="经营发现筛选">{filters.map(([key, label]) => <TabsTrigger key={key} value={key}>{label}<span className="radar-tab-count">{counts[key]}</span></TabsTrigger>)}</TabsList><span className="radar-feed-caption">{view === 'processed' ? '归档与已结束的信号' : '基于最近一次经营评估'}</span></div>
        {filters.map(([key]) => <TabsContent key={key} value={key}>
          {!visible.length ? <div className="radar-feed-empty"><EmptyState text={view === 'external' ? '暂时没有与本店相关的外部经营发现。' : view === 'watch' ? '暂无需要持续观察的机会。' : view === 'processed' ? '暂无已归档或已结束的信号。' : '当前还没有经营发现。'} /><p>{view === 'external' ? '可到数据源管理检查采集计划、相关性与趋势积累情况。' : '点击“更新经营发现”检查最新销售数据，或切换其他分类查看。'}</p>{view === 'external' && <Link className="text-link" to="/radar?view=sources">查看数据源管理 →</Link>}</div> : <div className="radar-opportunities">{visible.slice((currentPage - 1) * pageSize, currentPage * pageSize).map(o => {
            const internal = o.kind.startsWith('internal_')
            const Icon = historical(o) ? CheckCheck : watching(o) ? Eye : internal ? Store : TrendingUp
            return <Card key={o.id} className="radar-opportunity">
              <CardHeader><div className="radar-card-meta"><Badge variant="secondary"><Icon aria-hidden="true" data-icon="inline-start" />{internal ? '内部发现' : '外部发现'}</Badge><StatusBadge domain={historical(o) ? "opportunity" : "recommendation"} status={historical(o) ? o.status === 'archived' ? 'archived' : 'inactive' : o.recommendation} />{isSimulatedOpportunity(o)&&<Badge variant="outline">模拟数据</Badge>}</div><CardTitle><h3><button className="text-link" onClick={() => onOpen(o)}>{opportunityTitle(o)}</button></h3></CardTitle></CardHeader>
              <CardContent><p className="radar-card-signal">{opportunityCardSummary(o)}</p>{(o.gross_profit!=null||o.cost_coverage!=null)&&<dl className="radar-card-facts">{o.gross_profit!=null&&<div><dt>初评毛利</dt><dd>¥{(o.gross_profit/100).toFixed(2)}</dd></div>}{o.cost_coverage!=null&&<div><dt>成本覆盖</dt><dd>{(o.cost_coverage*100).toFixed(0)}%</dd></div>}</dl>}</CardContent>
              <CardFooter><time dateTime={o.last_scanned_at}>更新于 {dateTime(o.last_scanned_at)}</time><div><Button variant="outline" disabled={analysis.pending} onClick={() => analysis.run(async () => onInvestigate(o))}>AI 深入分析</Button><Button onClick={() => onOpen(o)}>查看机会<ArrowRight data-icon="inline-end" /></Button></div></CardFooter>
            </Card>
          })}</div>}
          {visible.length > pageSize && <Pager pagination={{ page: currentPage, page_size: pageSize, total: visible.length }} onPage={next => update({ page: next })} />}
        </TabsContent>)}
      </Tabs>
    </>
  }}</ResourceView>
}
