import { useCallback, useMemo } from 'react'
import type { ReactNode } from 'react'
import type { EChartsOption } from 'echarts'
import { api } from '@/api/business'
import type { CustomerProfileSummary, ProfileBucket } from '@/api/types'
import { BusinessCard, EmptyState, ResourceView } from '@/components/business/common'
import { Chart } from '@/components/charts/chart'
import { Button } from '@/components/ui/button'
import { useApiResource } from '@/hooks/use-api-resource'
import { useElementWidth } from '@/hooks/use-element-width'
import { useConnectionStore } from '@/stores/connection-store'
import { chartTheme } from '@/lib/chart-theme'

const share = (count: number, total: number) => total ? `${(count / total * 100).toFixed(1)}%` : '—'

export function CustomerProfile({ onCustomers }: { onCustomers: () => void }) {
  const shop = useConnectionStore(s => s.shopId)
  const resource = useApiResource(useCallback((signal: AbortSignal) => api.customerProfile(shop, signal), [shop]))
  return <ResourceView resource={resource}>{profile => <>
    <div className="customer-profile-overview">
      <div className="customer-profile-intro"><p>了解谁在光顾你的店</p><h2>从客群特征，到穿搭偏好</h2><span>覆盖本店全部在册客户，不受列表搜索与分页影响。</span></div>
      <dl className="customer-profile-totals"><div><dt>在册客户</dt><dd>{profile.total.toLocaleString()}<small>人</small></dd></div><div><dt>四项资料齐全</dt><dd>{share(profile.complete, profile.total)}<small>{profile.complete} 人</small></dd></div></dl>
    </div>
    {profile.total === 0 ? <BusinessCard><EmptyState text="还没有客户。新增客户并填写画像资料后，即可查看分布。" /><Button variant="outline" onClick={onCustomers}>管理客户资料</Button></BusinessCard> : <>
      <div className="customer-profile-grid">
        <ProfilePanel title="年龄分布" subtitle="看清主力年龄段" known={profile.age_known} total={profile.total}>
          <DistributionChart rows={profile.age} total={profile.total} label="年龄分布" />
        </ProfilePanel>
        <ProfilePanel title="性别分布" subtitle="了解客群构成" known={profile.gender_known} total={profile.total}>
          <GenderChart profile={profile} />
        </ProfilePanel>
        <ProfilePanel title="身份分布" subtitle="了解客户的生活与工作场景" known={profile.identity_known} total={profile.total}>
          <DistributionChart rows={groupIdentity(profile.identity)} total={profile.total} label="身份分布" horizontal />
        </ProfilePanel>
        <ProfilePanel title="偏好分布" subtitle="找到客户喜欢的穿搭风格" known={profile.preferences_known} total={profile.total}>
          {profile.preferences.length ? <DistributionChart rows={profile.preferences.slice(0, 8)} total={profile.total} label="偏好分布" horizontal /> : <EmptyState text="暂无偏好标签，可在客户资料中补充。" />}
          <p className="customer-profile-footnote">展示前 8 项偏好；按客户去重计数，一人可有多个偏好，占比之和可能超过 100%。未填写 {profile.total - profile.preferences_known} 人。</p>
        </ProfilePanel>
      </div>
      <div className="customer-profile-note"><p>年龄、性别、身份来自客户资料；偏好来自已记录的标签。占比均以本店 {profile.total} 位在册客户为分母，缺失资料单独列示。</p><Button variant="outline" onClick={onCustomers}>补充客户资料</Button></div>
    </>}
  </>}</ResourceView>
}

function ProfilePanel({ title, subtitle, known, total, children }: { title: string; subtitle: string; known: number; total: number; children: ReactNode }) {
  return <BusinessCard><section className="customer-profile-panel" aria-label={title}>
    <header><div><h2>{title}</h2><p>{subtitle}</p></div><span>已填写 <strong>{known}</strong> / {total} 人</span></header>
    {children}
  </section></BusinessCard>
}

function groupIdentity(rows: ProfileBucket[]) {
  const known = rows.filter(r => r.label !== '未填写')
  const visible = known.slice(0, 7)
  const remainder = known.slice(7).reduce((sum, r) => sum + r.count, 0)
  if (remainder) visible.push({ label: '其余身份', count: remainder })
  return [...visible, ...rows.filter(r => r.label === '未填写')]
}

function DistributionChart({ rows, total, label, horizontal = false }: { rows: ProfileBucket[]; total: number; label: string; horizontal?: boolean }) {
  const { ref, width } = useElementWidth<HTMLDivElement>()
  const horizontalBars = horizontal || (width > 0 && width < 340)
  const option = useMemo<EChartsOption>(() => {
    const theme = chartTheme()
    const categories = rows.map(r => r.label)
    const values = rows.map(r => ({ value: r.count, itemStyle: { color: ['未知', '未填写'].includes(r.label) ? theme.border : theme.current } }))
    const categoryAxis = { type: 'category' as const, data: categories, axisTick: { show: false }, axisLine: { show: false }, axisLabel: { color: theme.muted, fontSize: 11, interval: 0, width: horizontalBars ? 100 : undefined, overflow: 'truncate' as const, formatter: horizontalBars ? undefined : (value: string) => value.replace(' 岁', '\n岁'), margin: 14 } }
    const valueAxis = { type: 'value' as const, minInterval: 1, splitNumber: 3, axisLabel: { color: theme.muted, fontSize: 11 }, splitLine: { lineStyle: { color: theme.border, type: 'dashed' as const } } }
    return {
      animationDuration: 200,
      textStyle: { fontFamily: 'Geist Variable, Microsoft YaHei, sans-serif' },
      grid: horizontalBars ? { top: 8, bottom: 24, left: 112, right: 68 } : { top: 28, bottom: 54, left: 40, right: 20 },
      tooltip: { trigger: 'axis', renderMode: 'richText', valueFormatter: value => `${value} 人 · ${share(Number(value), total)}` },
      xAxis: horizontalBars ? valueAxis : categoryAxis,
      yAxis: horizontalBars ? { ...categoryAxis, inverse: true } : valueAxis,
      series: [{ type: 'bar', data: values, barMaxWidth: horizontalBars ? 18 : 32, itemStyle: { borderRadius: horizontalBars ? [0, 4, 4, 0] : [4, 4, 0, 0] }, label: { show: true, position: horizontalBars ? 'right' : 'top', color: theme.foreground, fontSize: 11, formatter: p => `${p.value} 人` } }],
    }
  }, [rows, total, horizontalBars])
  return <div ref={ref} data-orientation={horizontalBars ? 'horizontal' : 'vertical'}><Chart option={option} label={`${label}，${rows.map(r => `${r.label} ${r.count} 人，占 ${share(r.count, total)}`).join('；')}`} className="customer-profile-chart" /></div>
}

function GenderChart({ profile }: { profile: CustomerProfileSummary }) {
  const theme = chartTheme()
  const colors = [theme.palette[0], theme.palette[1], theme.palette[3], theme.border]
  const option = useMemo<EChartsOption>(() => {
    const theme = chartTheme()
    const colors = [theme.palette[0], theme.palette[1], theme.palette[3], theme.border]
    return {
    animationDuration: 200,
    tooltip: { trigger: 'item', renderMode: 'richText', formatter: '{b}：{c} 人（{d}%）' },
    series: [{ type: 'pie', radius: ['62%', '82%'], center: ['50%', '50%'], label: { show: false }, emphasis: { scale: false }, itemStyle: { borderColor: theme.surface, borderWidth: 3 }, data: profile.gender.map((r, i) => ({ name: r.label, value: r.count, itemStyle: { color: colors[i] } })) }],
    }
  }, [profile])
  return <div className="customer-gender-layout"><div className="customer-gender-ring"><Chart option={option} label={`性别分布，${profile.gender.map(r => `${r.label} ${r.count} 人，占 ${share(r.count, profile.total)}`).join('；')}`} /><div className="customer-gender-center" aria-hidden="true"><strong>{profile.total}</strong><span>位客户</span></div></div><ul>{profile.gender.map((r, i) => <li key={r.label}><i style={{ background: colors[i] }} /><span>{r.label}</span><strong>{r.count} 人</strong><small>{share(r.count, profile.total)}</small></li>)}</ul></div>
}
