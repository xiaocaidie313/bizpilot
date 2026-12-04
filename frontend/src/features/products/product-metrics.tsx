import { useCallback, useState } from 'react'
import { api } from '@/api/business'
import { BusinessCard, DataTable, Pager, ResourceView } from '@/components/business/common'
import { useApiResource } from '@/hooks/use-api-resource'
import { dateTime, money, percent } from '@/lib/format'
import { businessSignalLabels } from '@/lib/business-signals'
import { useConnectionStore } from '@/stores/connection-store'

export function ProductMetricsWorkspace() {
  const shop = useConnectionStore(s => s.shopId)
  const [days, setDays] = useState(7)
  const [page, setPage] = useState(1)
  const metrics = useApiResource(useCallback(signal => api.productMetrics(shop, { window_days: days, page, page_size: 20 }, signal), [shop, days, page]))
  const definitions = useApiResource(useCallback(signal => api.metricDefinitions(shop, signal), [shop]))
  return <>
    <BusinessCard>
      <label>比较窗口<select aria-label="比较窗口" value={days} onChange={e => { setDays(Number(e.target.value)); setPage(1) }}>
        <option value={7}>最近7天与等长上期</option><option value={14}>最近14天与等长上期</option><option value={30}>最近30天与等长上期</option>
      </select></label>
      <p className="form-hint">成交额按完成订单的成交快照计算，未扣退款。库存为当前时点；低基数增长与历史成交速度不等于未来需求。</p>
      <ResourceView resource={metrics}>{result => <>
        <p className="form-hint">本期：{dateTime(result.meta?.start_at)} 至 {dateTime(result.meta?.end_at)}（不含截止时刻）。</p>
        <DataTable rows={result.data} rowKey={r => r.product_id} columns={[
          { key: 'title', label: '款式', render: r => r.title },
          { key: 'units', label: '本期 / 上期件数', render: r => `${r.current_units} / ${r.previous_units}` },
          { key: 'growth', label: '销量增长', render: r => `${percent(r.units_growth)}${r.growth_reason === 'low_baseline' ? ' · 低基数' : r.growth_reason === 'no_baseline' ? ' · 无基数' : ''}` },
          { key: 'sales', label: '本期成交额', render: r => money(r.current_revenue) },
          { key: 'stock', label: '现货', render: r => r.stock },
          { key: 'signals', label: '规则信号', render: r => r.signals.map(s => businessSignalLabels[s] ?? s).join('；') || '暂无信号' },
          { key: 'cover', label: '按近期销量折算天数', render: r => r.stock_cover_days == null ? '未知' : r.stock_cover_days.toFixed(1) },
        ]} />
        <Pager pagination={result.pagination} onPage={setPage} />
      </>}</ResourceView>
    </BusinessCard>
    <BusinessCard><details><summary className="text-link">查看指标公式与缺失值口径</summary>
      <ResourceView resource={definitions}>{rows => <DataTable rows={rows} rowKey={r => r.key} columns={[
        { key: 'name', label: '指标', render: r => r.label }, { key: 'formula', label: '计算', render: r => r.formula }, { key: 'missing', label: '不足与限制', render: r => r.missing_policy },
      ]} />}</ResourceView>
    </details></BusinessCard>
  </>
}
