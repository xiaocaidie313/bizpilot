import { useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { ArrowUpRight, ChevronLeft, ChevronRight, Radio, TrendingUp } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { dateTime } from '@/lib/format'
import type { Hotspot } from './external-hotspots'

const PAGE_SIZE = 20
const platforms: Record<string, string> = { douyin: '抖音', weibo: '微博', xiaohongshu: '小红书' }
const trends: Record<string, string> = { rising: '上升趋势', observing: '持续观察', insufficient: '历史不足', stale: '已过期' }
const stages: Record<string, string> = { ready: '达到自动入选门槛', collecting: '继续积累证据', unmatched: '缺少店铺关联', stale: '信号已过期' }

function httpURL(value?: string) {
  try {
    const url = new URL(value ?? '')
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password ? url.href : undefined
  } catch { return undefined }
}

function HotspotCover({ hotspot }: { hotspot: Hotspot }) {
  const [failedURL, setFailedURL] = useState('')
  const image = httpURL(hotspot.image_url)
  return <div className="hotspot-cover">{image && failedURL !== image ? <img src={image} alt="" loading="lazy" onError={() => setFailedURL(image)} /> : <span><Radio size={28} aria-hidden="true" /></span>}</div>
}

export function HotspotPool({ rows, pending, onPromote }: { rows: Hotspot[]; pending: boolean; onPromote: (hotspot: Hotspot) => void }) {
  const [params, setParams] = useSearchParams()
  const heading = useRef<HTMLHeadingElement>(null)
  const totalPages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE))
  const requested = Number(params.get('hotspot_page') || 1)
  const page = Math.min(totalPages, Math.max(1, Number.isSafeInteger(requested) ? requested : 1))
  const start = (page - 1) * PAGE_SIZE
  const onPage = (next: number) => {
    setParams(previous => { const result = new URLSearchParams(previous); result.set('hotspot_page', String(next)); return result })
    heading.current?.focus({ preventScroll: true })
    heading.current?.scrollIntoView({ block: 'start', behavior: 'instant' })
  }
  return <section className="hotspot-pool" aria-labelledby="hotspot-pool-title">
    <div className="hotspot-pool-heading">
      <div><h3 id="hotspot-pool-title" ref={heading} tabIndex={-1}>热点候选池 <span>{rows.length}</span></h3><p>先核对趋势与店铺关联，再选择值得跟进的热点。</p></div>
      <span className="hotspot-page-size">每页 20 条</span>
    </div>
    <details className="hotspot-pool-note"><summary>候选数据说明</summary><p>展示最近最多 200 项，按来源与内容去重。同名主题可跨来源对照，不同平台、接口和关键词的热度不混算。图片仅使用原始来源提供的图片；未提供时显示来源图标。</p></details>
    {!rows.length ? <div className="hotspot-empty"><Radio size={28} aria-hidden="true" /><h4>等待发现第一个热点</h4><p>在上方配置采集源并采集一页，候选与历史快照会显示在这里。</p></div> : <>
      <div className="hotspot-list">
        {rows.slice(start, start + PAGE_SIZE).map(h => <article className="hotspot-item" key={h.id} aria-labelledby={`hotspot-title-${h.id}`}>
          <HotspotCover hotspot={h} />
          <div className="hotspot-content">
            <div className="hotspot-source"><span>{platforms[h.platform] ?? h.platform}</span><span>{h.provider === 'dataxapi' ? 'DataXAPI' : h.provider === 'feeda' ? 'Feeda' : h.provider}</span><span>{h.keyword ? `监测 · ${h.keyword}` : '热榜发现'}</span></div>
            <h4 id={`hotspot-title-${h.id}`}>{h.title}</h4>
            <div className="hotspot-tags"><span>{h.category || '待分类'}</span>{h.tags?.map(tag => <span key={tag}>{tag}</span>)}{h.rank != null && <span className="hotspot-rank">榜单第 {h.rank} 名</span>}</div>
            <div className="hotspot-meta"><time dateTime={h.last_seen_at}>{dateTime(h.last_seen_at)}</time>{httpURL(h.url) && <a href={httpURL(h.url)} target="_blank" rel="noreferrer">查看原始来源<ArrowUpRight size={13} aria-hidden="true" /></a>}</div>
          </div>
          <div className="hotspot-action"><span>{stages[h.candidate_stage] ?? '待检查'}</span><Button variant={h.eligible ? 'default' : 'outline'} disabled={pending || h.candidate_stage === 'unmatched' || h.candidate_stage === 'stale'} onClick={() => onPromote(h)}>{h.eligible ? '打开机会' : '纳入观察'}<ArrowUpRight size={14} aria-hidden="true" /></Button></div>
          <div className="hotspot-analysis">
            <div><span className={`hotspot-trend hotspot-trend-${h.trend_status}`}><TrendingUp size={14} aria-hidden="true" />{trends[h.trend_status] ?? h.trend_status}</span>{h.growth != null && <strong className="hotspot-growth">{h.growth > 0 ? '+' : ''}{(h.growth * 100).toFixed(1)}%<small>同来源变化</small></strong>}<p>{h.trend_reason}</p></div>
            <div><span className="hotspot-analysis-label">店铺关联</span><p>{h.match_reasons.length ? h.match_reasons.join('；') : '尚无明确匹配依据'}</p></div>
          </div>
          <details className="hotspot-history"><summary>历史快照 · {h.snapshots.length} 条</summary><div>{h.snapshots.map(s => <p key={s.id}><time dateTime={s.fetched_at}>{dateTime(s.fetched_at)}</time><span>热度 {s.heat ?? '未知'}</span><span>排名 {s.rank ?? '未知'}</span></p>)}</div></details>
        </article>)}
      </div>
      <nav className="hotspot-pagination" aria-label="热点候选池分页"><p aria-live="polite">共 {rows.length} 条 · 当前 {start + 1}–{Math.min(start + PAGE_SIZE, rows.length)} 条</p><div><Button variant="outline" aria-label="热点候选池上一页" disabled={page <= 1} onClick={() => onPage(page - 1)}><ChevronLeft size={16} />上一页</Button><span>{page} / {totalPages}</span><Button variant="outline" aria-label="热点候选池下一页" disabled={page >= totalPages} onClick={() => onPage(page + 1)}>下一页<ChevronRight size={16} /></Button></div></nav>
    </>}
  </section>
}
