import { useMemo, useState } from 'react'
import type { EChartsOption } from 'echarts'
import {
  CalendarDays,
  ChartNoAxesCombined,
  Download,
  Ellipsis,
  HandCoins,
  ShoppingBag,
  TrendingUp,
  UsersRound,
} from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Chart } from '@/components/charts/chart'
import { channels, currency, dailyData, products } from './demo-data'
import { useWorkspaceStore } from '@/stores/workspace-store'

export function Dashboard({ salesOnly = false }: { salesOnly?: boolean }) {
  const [period, setPeriod] = useState('week')
  const [metric, setMetric] = useState<'revenue' | 'orders'>('revenue')
  const [showNotice, setShowNotice] = useState(false)
  const navigate = useWorkspaceStore((s) => s.setActiveModule)
  const data = useMemo(() => (period === 'week' ? dailyData.slice(-7) : dailyData), [period])
  const totals = data.reduce(
    (a, b) => ({
      revenue: a.revenue + b.revenue,
      orders: a.orders + b.orders,
      profit: a.profit + b.profit,
      customers: a.customers + b.customers,
    }),
    { revenue: 0, orders: 0, profit: 0, customers: 0 },
  )
  const previousRevenue = data.reduce((sum, row) => sum + row.previous, 0)
  const growth = ((totals.revenue / previousRevenue - 1) * 100).toFixed(1)
  const metrics = [
    {
      label: '营业收入',
      value: currency(totals.revenue),
      comparison: `+${growth}%`,
      icon: HandCoins,
      type: 'primary',
      hint: '较上一周期',
    },
    {
      label: '订单总量',
      value: totals.orders.toLocaleString(),
      comparison: '+16.8%',
      icon: ShoppingBag,
      type: 'blue',
      hint: '示例环比',
    },
    {
      label: '预估利润',
      value: currency(totals.profit),
      comparison: '+21.4%',
      icon: ChartNoAxesCombined,
      type: 'orange',
      hint: '示例环比',
    },
    {
      label: '成交客户',
      value: totals.customers.toLocaleString(),
      comparison: '+8.6%',
      icon: UsersRound,
      type: 'purple',
      hint: '示例环比',
    },
  ]

  const trendOption = useMemo<EChartsOption>(
    () => ({
      animationDuration: 450,
      textStyle: { fontFamily: 'Geist Variable, Microsoft YaHei, sans-serif' },
      color: ['#4975ed', '#b9c7df'],
      grid: {
        top: 20,
        left: 8,
        right: 12,
        bottom: 4,
        outerBoundsMode: 'same',
        outerBoundsContain: 'axisLabel',
      },
      tooltip: {
        trigger: 'axis',
        backgroundColor: '#fff',
        borderColor: '#e5e9f0',
        textStyle: { color: '#344054', fontSize: 13 },
        padding: [10, 14],
        axisPointer: { type: 'line', lineStyle: { color: '#c9d4ea', type: 'dashed' } },
        valueFormatter: (value) => (metric === 'revenue' ? currency(Number(value)) : `${value} 单`),
      },
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: data.map((d) => d.date),
        axisTick: { show: false },
        axisLine: { show: false },
        axisLabel: { color: '#929aa9', margin: 18, fontSize: 12 },
      },
      yAxis: {
        type: 'value',
        splitNumber: 4,
        axisLabel: {
          color: '#929aa9',
          fontSize: 12,
          formatter: (value: number) => (metric === 'revenue' ? `${value / 1000}k` : `${value}`),
        },
        splitLine: { lineStyle: { color: '#edf0f5', type: 'dashed' } },
      },
      series: [
        {
          name: '上一周期',
          type: 'line',
          smooth: 0.35,
          data: data.map((d) => (metric === 'revenue' ? d.previous : Math.round(d.orders * 0.856))),
          symbol: 'none',
          lineStyle: { width: 2, type: 'dashed', color: '#c4cfdf' },
        },
        {
          name: '当前周期',
          type: 'line',
          smooth: 0.35,
          data: data.map((d) => d[metric]),
          symbol: 'circle',
          symbolSize: 6,
          showSymbol: false,
          lineStyle: { width: 3, color: '#4975ed' },
          itemStyle: { color: '#4975ed', borderColor: '#fff', borderWidth: 2 },
          areaStyle: {
            color: {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(73,117,237,.15)' },
                { offset: 1, color: 'rgba(73,117,237,.005)' },
              ],
            },
          },
        },
      ],
    }),
    [data, metric],
  )

  const channelOption = useMemo<EChartsOption>(
    () => ({
      animationDuration: 450,
      tooltip: { trigger: 'item', valueFormatter: (value) => `${value}%` },
      series: [
        {
          type: 'pie',
          radius: ['65%', '86%'],
          center: ['50%', '50%'],
          padAngle: 3,
          label: { show: false },
          emphasis: { scaleSize: 4 },
          itemStyle: { borderRadius: 5 },
          data: channels.map((channel) => ({
            name: channel.name,
            value: channel.share,
            itemStyle: { color: channel.color },
          })),
        },
      ],
    }),
    [],
  )

  const exportData = () => {
    const csv =
      '\uFEFF日期,营业收入,订单数,预估利润,成交客户\r\n' +
      data
        .map((d) => `2026/${d.date},${d.revenue},${d.orders},${d.profit},${d.customers}`)
        .join('\r\n')
    const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
    const link = document.createElement('a')
    link.href = url
    link.download = `BizPilot-演示经营数据-${period}.csv`
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  return (
    <div className="page-content dashboard-page">
      <div className="page-heading">
        <div>
          <div className="page-kicker">YOUR BUSINESS, AT A GLANCE</div>
          <h1>
            {salesOnly ? '销售分析' : '经营概览'}
            <span className="heading-dot" />
          </h1>
          <p>
            {salesOnly ? '从销售趋势出发，发现每一次增长。' : '每一个好决策，都从看清当下开始。'}
          </p>
        </div>
        <div className="page-heading-actions">
          <Badge variant="outline" className="sample-badge">
            演示数据
          </Badge>
          <Button variant="outline" onClick={exportData}>
            <Download size={15} />
            导出数据
          </Button>
        </div>
      </div>
      <div className="overview-toolbar">
        <Tabs value={period} onValueChange={(value) => setPeriod(String(value))}>
          <TabsList>
            <TabsTrigger value="week">近 7 天</TabsTrigger>
            <TabsTrigger value="month">近 30 天</TabsTrigger>
          </TabsList>
        </Tabs>
        <div className="date-label">
          <CalendarDays size={15} />
          <span>2026/{data[0].date} — 2026/11/27</span>
        </div>
      </div>
      <div className="metrics-grid">
        {metrics.map((item) => (
          <Card key={item.label} className="metric-card">
            <CardContent>
              <div className="metric-top">
                <span>{item.label}</span>
                <span className={`metric-icon ${item.type}`}>
                  <item.icon size={18} strokeWidth={1.7} />
                </span>
              </div>
              <div className="metric-value">{item.value}</div>
              <div className="metric-comparison">
                <span>
                  <TrendingUp size={13} />
                  {item.comparison}
                </span>
                <small>{item.hint}</small>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
      <div className="charts-grid">
        <Card className="trend-card">
          <CardHeader>
            <div>
              <CardTitle>经营趋势</CardTitle>
              <p className="card-subtitle">把每一天的变化，连成看得见的增长。</p>
            </div>
            <div className="chart-controls">
              <button
                type="button"
                aria-pressed={metric === 'revenue'}
                onClick={() => setMetric('revenue')}
              >
                营业收入
              </button>
              <button
                type="button"
                aria-pressed={metric === 'orders'}
                onClick={() => setMetric('orders')}
              >
                订单数
              </button>
            </div>
          </CardHeader>
          <CardContent>
            <div className="chart-summary">
              <strong>
                {metric === 'revenue' ? currency(totals.revenue) : totals.orders.toLocaleString()}
                <span>{metric === 'revenue' ? '累计收入' : '累计订单'}</span>
              </strong>
              <div className="chart-legend">
                <span>
                  <i />
                  当前周期
                </span>
                <span>
                  <i />
                  上一周期
                </span>
              </div>
            </div>
            <Chart
              option={trendOption}
              label={`${period === 'week' ? '近7天' : '近30天'}${metric === 'revenue' ? '营业收入' : '订单数'}趋势，演示数据`}
              className="trend-chart"
            />
          </CardContent>
        </Card>
        <Card className="channel-card">
          <CardHeader>
            <div>
              <CardTitle>收入来源</CardTitle>
              <p className="card-subtitle">不同渠道，共同构成你的业务。</p>
            </div>
            <Button
              variant="ghost"
              size="icon"
              onClick={() => setShowNotice(!showNotice)}
              aria-label="查看渠道数据说明"
            >
              <Ellipsis />
            </Button>
          </CardHeader>
          <CardContent>
            {showNotice && (
              <div className="channel-notice" role="status">
                渠道占比为固定演示数据，尚未连接业务系统。
              </div>
            )}
            <div className="donut-wrap">
              <Chart
                option={channelOption}
                label="演示收入渠道占比：线上商城42%，线下门店28%，社交电商20%，其他渠道10%"
                className="donut-chart"
              />
              <div className="donut-center">
                <span>销售渠道</span>
                <strong>
                  4<span>个</span>
                </strong>
              </div>
            </div>
            <div className="channel-legend">
              {channels.map((channel) => (
                <div key={channel.name}>
                  <i style={{ background: channel.color }} />
                  <span>{channel.name}</span>
                  <strong>
                    {channel.share}
                    <small>%</small>
                  </strong>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>
      <Card className="products-card">
        <CardHeader>
          <div>
            <CardTitle>热销商品</CardTitle>
            <p className="card-subtitle">那些被客户偏爱的好商品。</p>
          </div>
          <Button variant="ghost" onClick={() => navigate('products')}>
            查看商品
          </Button>
        </CardHeader>
        <CardContent>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>商品名称</th>
                  <th>商品分类</th>
                  <th className="align-right">销量</th>
                  <th className="align-right">销售额</th>
                  <th className="align-right">示例环比</th>
                </tr>
              </thead>
              <tbody>
                {products.map((product, index) => (
                  <tr key={product.name}>
                    <td>
                      <div className="product-cell">
                        <span className="product-rank">{index + 1}</span>
                        <span className="product-monogram" style={{ background: product.color }}>
                          {product.initials}
                        </span>
                        <strong>{product.name}</strong>
                      </div>
                    </td>
                    <td>{product.category}</td>
                    <td className="align-right tabular-nums">{product.sold}</td>
                    <td className="align-right tabular-nums revenue-cell">
                      {currency(product.revenue)}
                    </td>
                    <td className="align-right">
                      <span className="growth-text">{product.change}</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
      <footer className="page-footer">
        <span>以上为界面演示数据，未连接真实业务。</span>
        <span>让经营，更有方向。</span>
      </footer>
    </div>
  )
}
