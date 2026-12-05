import { StatusBadge } from '@/components/business/status-badge'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { useCallback, useState } from 'react'
import { Link } from 'react-router'
import { AlertCircle, MessageSquareText, RefreshCw } from 'lucide-react'
import { api } from '@/api/business'
import type { InventorySignal } from '@/api/types'
import { BusinessCard, EmptyState, ErrorNotice, Pager, ResourceView } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useApiResource } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { dateTime } from '@/lib/format'

export function InventorySignals({ compact = false, onInvestigate }: {
  compact?: boolean
  onInvestigate: (signal: InventorySignal) => void
}) {
  const shop = useConnectionStore((state) => state.shopId)
  const [filter, setFilter] = useState({ kind: '', threshold: 10 })
  const [page, setPage] = useState(1)
  const [error, setError] = useState<unknown>()
  const pageSize = compact ? 3 : 10
  const resource = useApiResource(useCallback((signal: AbortSignal) =>
    api.inventorySignals(shop, { kind: filter.kind || undefined, stock_lte: filter.threshold, page, page_size: pageSize }, signal),
  [shop, filter, page, pageSize]))
  return <BusinessCard>
    <div className="section-heading">
      <div>
        <h2 className="section-title">待关注库存</h2>
        <p className="form-hint">当前库存信号，独立于销售日期筛选。缺货与低库存分别统计。</p>
      </div>
      <Button variant="outline" onClick={resource.reload} aria-label="刷新库存信号"><RefreshCw />刷新</Button>
    </div>
    {!compact && <form className="filter-form" onSubmit={(event) => {
      event.preventDefault()
      const form = new FormData(event.currentTarget)
      const threshold = Number(form.get('stock_lte'))
      if (!Number.isSafeInteger(threshold) || threshold < 0 || threshold > 1000000000) {
        setError(new Error('库存阈值需为0～1000000000的整数。'))
        return
      }
      setError(undefined)
      setFilter({ kind: String(form.get('kind') || ''), threshold })
      setPage(1)
    }}>
      <label>信号类型<select name="kind" defaultValue={filter.kind}>
        <option value="">全部库存信号</option><option value="out_of_stock">缺货</option><option value="low_stock">低库存</option>
      </select></label>
      <label>低库存阈值<Input name="stock_lte" type="number" min="0" max="1000000000" step="1" required defaultValue={filter.threshold} /></label>
      <Button type="submit">筛选库存信号</Button>
    </form>}
    <ErrorNotice error={error} />
    <ResourceView resource={resource}>{(result) => <>
      <div className="inventory-signals">
        {result.data.length ? result.data.map((signal) => <article className={`inventory-signal inventory-signal-${signal.kind}`} key={signal.id} aria-label={`${signal.kind === 'out_of_stock' ? '缺货' : '低库存'}：${signal.product_title}`}>
          <div className="inventory-signal-heading"><AlertCircle size={17} /><strong><MerchandiseLabel title={signal.product_title}/></strong><StatusBadge domain="inventory" status={signal.kind} /></div>
          <p>当前库存 <strong>{signal.stock}</strong> 件 · {signal.kind === 'out_of_stock' ? '库存为0' : `0 < 库存 ≤ ${signal.threshold}`}</p>
          <p className="form-hint">观测时间：{dateTime(signal.observed_at)} · 商品 #{signal.product_id}</p>
          <div className="row-actions">
            <Link className="text-link" to={`/products?keyword=${encodeURIComponent(signal.product_title)}`}>查看商品</Link>
            <Button variant="outline" onClick={() => {
              try { onInvestigate(signal); setError(undefined) }
              catch (reason) { setError(reason) }
            }} aria-label={`交给助手调查：${signal.product_title}`}><MessageSquareText />交给助手调查</Button>
          </div>
        </article>) : <EmptyState text="当前条件下没有库存信号。" />}
      </div>
      {compact ? <Link className="text-link" to="/products?view=signals">查看全部库存信号（{result.pagination.total}）</Link>
        : <Pager pagination={result.pagination} onPage={setPage} />}
    </>}</ResourceView>
    <p className="form-hint">低库存只表示达到筛选阈值，不代表即将断货；调查时需重新查询最新数据。</p>
  </BusinessCard>
}
