import { useEffect, useRef } from 'react'
import { init, use as registerCharts } from 'echarts/core'
import type { EChartsType } from 'echarts/core'
import type { EChartsOption } from 'echarts'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { chartTheme } from '@/lib/chart-theme'

registerCharts([
  BarChart,
  LineChart,
  PieChart,
  GridComponent,
  LegendComponent,
  TooltipComponent,
  CanvasRenderer,
])

export function Chart({
  option,
  label,
  className = '',
}: {
  option: EChartsOption
  label: string
  className?: string
}) {
  const container = useRef<HTMLDivElement>(null)
  const instance = useRef<EChartsType | null>(null)

  useEffect(() => {
    if (!container.current) return
    const chart = init(container.current, undefined, {
      renderer: 'canvas',
      devicePixelRatio: Math.min(window.devicePixelRatio || 1, 2),
    })
    instance.current = chart
    let frame = 0
    const observer = new ResizeObserver(([entry]) => {
      if (entry.contentRect.width === 0 || entry.contentRect.height === 0) return
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => chart.resize())
    })
    observer.observe(container.current)
    return () => {
      observer.disconnect()
      cancelAnimationFrame(frame)
      chart.dispose()
      instance.current = null
    }
  }, [])

  useEffect(() => {
    const theme = chartTheme()
    instance.current?.setOption(
      {
        color: theme.palette,
        ...option,
        tooltip: {
          backgroundColor: theme.surface,
          borderColor: theme.border,
          textStyle: { color: theme.foreground },
          ...option.tooltip,
        },
        animation: !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
      },
      { notMerge: true },
    )
  }, [option])

  return <div ref={container} role="img" aria-label={label} className={`echart ${className}`} />
}
