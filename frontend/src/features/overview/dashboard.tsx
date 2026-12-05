import { formStrings } from '@/lib/business-helpers'
import { useCallback, useMemo, useState, useEffect } from 'react'
import type { FormEvent } from 'react'
import type { EChartsOption } from 'echarts'
import {
  ArrowDownRight,
  ArrowUpRight,
  ChartNoAxesCombined,
  Download,
  RefreshCw,
  ShoppingBag,
  UsersRound,
  WalletCards,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { Link, useNavigate } from 'react-router'
import { api } from '@/api/business'
import type { MetricValues } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Chart } from '@/components/charts/chart'
import {
  BusinessCard,
  DataTable,
  ErrorNotice,
  PageHeader,
  ResourceView,
} from '@/components/business/common'
import { useApiResource } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { dateTime, money, number, percent, presetRange, rangeQuery } from '@/lib/format'
import { InventorySignals } from '@/features/inventory/inventory-signals'
import { prepareInventoryInvestigation } from '@/features/chat/inventory-investigation'
import { chartTheme } from '@/lib/chart-theme'
import { usePageContextStore } from '@/stores/page-context-store'
import { ProfitPanel } from '@/features/cost/profit-panel'

export function Dashboard({ salesOnly = false }: { salesOnly?: boolean }) {
  const shop = useConnectionStore((s) => s.shopId)
  const navigate = useNavigate()
  const [range, setRange] = useState(() => presetRange(7))
  const [validation, setValidation] = useState<unknown>()
  const [metric, setMetric] = useState<'sales_amount' | 'order_count'>('sales_amount')
  const [group, setGroup] = useState('day')
  const [rankSort, setRankSort] = useState('sales_amount')
  const query = useMemo(() => rangeQuery(range.start, range.end), [range])
  useEffect(() => { const scope = `${shop}:${salesOnly ? '/sales' : '/overview'}`; const q = rangeQuery(range.start, range.end); usePageContextStore.getState().set(scope, { date_range: { start: q.start_at as string, end: q.end_at as string }, filters: { group_by: group, metric } }); return () => usePageContextStore.getState().set(scope) }, [shop, salesOnly, range, group, metric])
  const overview = useApiResource(
    useCallback(
      (signal: AbortSignal) => api.overview(shop, { ...query, compare: 'previous_period' }, signal),
      [shop, query],
    ),
  )
  const trend = useApiResource(
    useCallback(
      (signal: AbortSignal) => api.trend(shop, { ...query, group_by: group }, signal),
      [shop, query, group],
    ),
  )
  const rankings = useApiResource(
    useCallback(
      (signal: AbortSignal) =>
        api.productRankings(shop, { ...query, sort: rankSort, order: 'desc', limit: 10 }, signal),
      [shop, query, rankSort],
    ),
  )
  const inventory = useApiResource(
    useCallback((signal: AbortSignal) => api.inventorySummary(shop, signal), [shop]),
  )
  const option = useMemo<EChartsOption>(
    () => {
      const theme = chartTheme()
      return {
        animationDuration: 300,
        textStyle: { fontFamily: 'Geist Variable, Microsoft YaHei, sans-serif' },
        grid: {
          top: 20,
          left: 8,
          right: 15,
          bottom: 8,
          outerBoundsMode: 'same',
          outerBoundsContain: 'axisLabel',
        },
        tooltip: {
          trigger: 'axis',
          valueFormatter: (value) =>
            metric === 'sales_amount' ? money(Number(value)) : `${value} 单`,
        },
        xAxis: {
          type: 'category',
          boundaryGap: false,
          data: (trend.data ?? []).map((row) => {
            const date = new Date(row.bucket_start)
            return Number.isNaN(date.valueOf())
              ? row.bucket_start
              : new Intl.DateTimeFormat('zh-CN', {
                  timeZone: 'Asia/Shanghai',
                  month: '2-digit',
                  day: '2-digit',
                }).format(date)
          }),
          axisTick: { show: false },
          axisLine: { show: false },
          axisLabel: { color: theme.muted, margin: 16 },
        },
        yAxis: {
          type: 'value',
          axisLabel: {
            color: theme.muted,
            formatter: (value: number) =>
              metric === 'sales_amount' ? String(value / 100) : String(value),
          },
          splitLine: { lineStyle: { color: theme.border, type: 'dashed' } },
        },
        series: [
          {
            name: metric === 'sales_amount' ? '成交额（元）' : '成交订单数',
            type: 'line',
            smooth: 0.3,
            showSymbol: false,
            data: (trend.data ?? []).map((row) => row[metric]),
            lineStyle: { width: 3, color: theme.current },
            itemStyle: { color: theme.current },
            areaStyle: { color: theme.area, opacity: 0.65 },
          },
        ],
        }
    },
    [trend.data, metric],
  )
  const metrics: { key: keyof MetricValues; label: string; currency?: boolean; icon: LucideIcon }[] = [
    { key: 'sales_amount', label: '成交额', currency: true, icon: ChartNoAxesCombined },
    { key: 'order_count', label: '成交订单数', icon: ShoppingBag },
    { key: 'customer_count', label: '成交客户数', icon: UsersRound },
    { key: 'average_order_value', label: '客单价', currency: true, icon: WalletCards },
  ]
  const applyRange = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      rangeQuery(values.start, values.end)
      setRange({ start: values.start, end: values.end })
    } catch (error) {
      setValidation(error)
    }
  }
  const reload = () => {
    useConnectionStore.getState().invalidate()
  }
  return (
    <div className="page-content business-page">
      <PageHeader
        title={salesOnly ? '销售分析' : '经营概览'}
        description="按本店已完成订单统计成交表现，所有金额来自业务接口。"
      >
        <Button variant="outline" onClick={reload}>
          <RefreshCw />
          刷新
        </Button>
        <Button
          variant="outline"
          className="navigation-action"
          onClick={() =>
            navigate(`/data?tab=exports&start_date=${range.start}&end_date=${range.end}`)
          }
        >
          <Download />
          导出成交订单
        </Button>
      </PageHeader>
      {!salesOnly && <InventorySignals compact onInvestigate={prepareInventoryInvestigation} />}
      <BusinessCard>
        <form className="filter-form" key={`${range.start}-${range.end}`} onSubmit={applyRange}>
          <div className="business-tabs">
            <button
              type="button"
              onClick={() => {
                setValidation(undefined)
                setRange(presetRange(7))
              }}
            >
              近 7 天
            </button>
            <button
              type="button"
              onClick={() => {
                setValidation(undefined)
                setRange(presetRange(30))
              }}
            >
              近 30 天
            </button>
          </div>
          <label>
            开始日期
            <Input name="start" type="date" required defaultValue={range.start} />
          </label>
          <label>
            结束日期
            <Input name="end" type="date" required defaultValue={range.end} />
          </label>
          <Button type="submit">应用日期</Button>
        </form>
        <ErrorNotice error={validation} />
      </BusinessCard>
      <BusinessCard>
        <ResourceView resource={overview}>
          {(data) => (
            <>
              <div className="inline-stats overview-stats">
                {metrics.map((item) => {
                  const rate = data.comparison?.[item.key]?.growth_rate
                  const previous = data.previous?.[item.key]
                  const MetricIcon = item.icon
                  return (
                    <div key={item.key}>
                      <div className="overview-stat-heading">
                        <span>{item.label}</span>
                        <i className="overview-stat-icon" aria-hidden="true">
                          <MetricIcon size={17} strokeWidth={1.9} />
                        </i>
                      </div>
                      <strong>
                        {item.currency
                          ? money(data.current[item.key])
                          : number(data.current[item.key])}
                      </strong>
                      <small data-trend={rate == null || rate === 0 ? undefined : rate > 0 ? 'up' : 'down'}>
                        {rate != null && rate > 0 && <ArrowUpRight size={14} aria-hidden="true" />}
                        {rate != null && rate < 0 && <ArrowDownRight size={14} aria-hidden="true" />}
                        {rate != null
                          ? `${rate > 0 ? '+' : ''}${percent(rate / 100)} 较上一周期`
                          : previous === 0
                            ? '上期为零，无可用增长率'
                            : '暂无可比数据'}
                      </small>
                    </div>
                  )
                })}
              </div>
              <p className="form-hint">
                {data.definition ||
                  data.sales_basis ||
                  '统计本店在所选周期内完成的订单；无成交订单时，客单价显示为空值。'}
              </p>
              {(data.refund_amount != null || data.net_sales_amount != null) && (
                <p className="form-hint">
                  周期退款金额：{money(data.refund_amount)} · 净成交额：
                  {money(data.net_sales_amount)}
                </p>
              )}
              {data.start_at && data.end_at && (
                <p className="form-hint">
                  实际统计范围：{dateTime(data.start_at)} 至 {dateTime(data.end_at)}（不含截止时刻）
                </p>
              )}
              {data.generated_at && (
                <p className="form-hint">生成时间：{dateTime(data.generated_at)}</p>
              )}
            </>
          )}
        </ResourceView>
      </BusinessCard>
      <div className="live-analytics-grid">
        <BusinessCard>
          <div className="section-heading">
            <h2 className="section-title">成交趋势</h2>
            <div className="inline-controls">
              <label className="sr-only" htmlFor="trend-metric">
                趋势指标
              </label>
              <select
                id="trend-metric"
                value={metric}
                onChange={(e) => setMetric(e.target.value as typeof metric)}
              >
                <option value="sales_amount">成交额</option>
                <option value="order_count">成交订单数</option>
              </select>
              <label className="sr-only" htmlFor="trend-group">
                聚合周期
              </label>
              <select id="trend-group" value={group} onChange={(e) => setGroup(e.target.value)}>
                <option value="day">按日</option>
                <option value="week">按周</option>
                <option value="month">按月</option>
              </select>
            </div>
          </div>
          <ResourceView resource={trend} empty={trend.data?.length === 0}>
            {() => (
              <Chart
                option={option}
                label={metric === 'sales_amount' ? '成交金额趋势' : '成交订单数趋势'}
                className="live-trend-chart"
              />
            )}
          </ResourceView>
        </BusinessCard>
        <BusinessCard>
          <h2 className="section-title">库存概况</h2>
          <ResourceView resource={inventory}>
            {(data) => (
              <>
                <dl className="detail-grid">
                  <dt>商品数</dt>
                  <dd>{number(data.product_count)}</dd>
                  <dt>库存总量</dt>
                  <dd>{number(data.stock_quantity)}</dd>
                  <dt>缺货商品</dt>
                  <dd>{number(data.out_of_stock_count)}</dd>
                  <dt>低库存商品</dt>
                  <dd>{number(data.low_stock_count)}</dd>
                </dl>
                {data.stock_lte != null && (
                  <p className="form-hint">低库存阈值：≤ {data.stock_lte}</p>
                )}
                <Link className="text-link" to="/products?stock_lte=10">
                  查询库存 ≤ 10 的商品
                </Link>
              </>
            )}
          </ResourceView>
        </BusinessCard>
      </div>
      <BusinessCard>
        <div className="section-heading">
          <h2 className="section-title">商品成交排名</h2>
          <label>
            排名依据
            <select value={rankSort} onChange={(e) => setRankSort(e.target.value)}>
              <option value="sales_amount">商品销售额</option>
              <option value="quantity">商品销量</option>
            </select>
          </label>
        </div>
        <ResourceView resource={rankings}>
          {(rows) => (
            <DataTable
              rows={rows}
              rowKey={(row) => row.product_id}
              columns={[
                { key: 'id', label: '商品编号', render: (row) => `#${row.product_id}` },
                { key: 'title', label: '商品名称', image: row => row.product_title, render: (row) => row.product_title },
                {
                  key: 'quantity',
                  label: '成交数量',
                  render: (row) => number(row.quantity),
                  right: true,
                },
                {
                  key: 'sales',
                  label: '商品销售额',
                  render: (row) => money(row.sales_amount),
                  right: true,
                },
              ]}
            />
          )}
        </ResourceView>
        <p className="form-hint">
          商品销售额按成交单价 × 数量统计，尚未分摊订单级优惠，可能与实付成交额不同。
        </p>
      </BusinessCard>
      <BusinessCard><ProfitPanel query={query}/></BusinessCard>
      <footer className="page-footer">
        <span>按 Asia/Shanghai 划分统计日期；结束日期包含当天。</span>
        <span>缺失数据以「—」显示。</span>
      </footer>
    </div>
  )
}
