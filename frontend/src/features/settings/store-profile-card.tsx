import { StatusBadge } from '@/components/business/status-badge'
import { useCallback, useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '@/api/business'
import type { StoreProfile, StoreProfileInput } from '@/api/types'
import { BusinessCard, ErrorNotice, ResourceView, SubmitButton } from '@/components/business/common'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { formStrings } from '@/lib/business-helpers'
import { dateTime, money, toCents } from '@/lib/format'
import { profileMoneyLabels, profileRiskLabels, profileTextLabels } from '@/lib/store-profile'
import { useConnectionStore } from '@/stores/connection-store'

const placeholders = {
  target_customer: '例如：附近上班族女性，25—35 岁，偏好日常通勤穿搭',
  main_categories: '例如：女装针织衫、衬衫、半裙',
  style_positioning: '例如：简约通勤，兼顾舒适与搭配',
  operating_goal: '例如：未来 30 天优先消化秋装库存，控制新品试错投入',
}

export function StoreProfileCard() {
  const shopId = useConnectionStore((s) => s.shopId)
  const apiBase = useConnectionStore((s) => s.apiBase)
  return <ProfileResource key={`${apiBase}:${shopId}`} shopId={shopId} />
}

function ProfileResource({ shopId }: { shopId: number }) {
  const resource = useApiResource(useCallback((signal) => api.storeProfile(shopId, signal), [shopId]))
  const [saved, setSaved] = useState(false)
  return <BusinessCard>
    <div className="section-heading">
      <h2 className="section-title">服装店画像与经营约束</h2>
      <Button variant="outline" onClick={() => { setSaved(false); resource.reload() }}>重新载入画像</Button>
    </div>
    <p className="form-hint">填写这家服装店的客群、品类、风格与目标，供助手在经营分析时查询。留空表示未知，金额填写 0 表示明确没有可用额度。</p>
    {saved && <p className="success-notice" role="status"><StatusBadge status="saved" label="已保存" size="compact" /> 画像与约束已保存，助手下次查询时读取最新资料。</p>}
    <ResourceView resource={resource}>{(profile) => <ProfileForm key={profile.version} shopId={shopId} profile={profile} onDirty={() => setSaved(false)} onSaved={() => { setSaved(true); resource.reload() }} />}</ResourceView>
  </BusinessCard>
}

function ProfileForm({ shopId, profile, onSaved, onDirty }: { shopId: number; profile: StoreProfile; onSaved: () => void; onDirty: () => void }) {
  const mutation = useApiMutation(false)
  const idempotency = useIdempotencyKey()
  const [validation, setValidation] = useState<unknown>()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      const amount = (key: keyof typeof profileMoneyLabels) => {
        if (!values[key].trim()) return null
        const value = toCents(values[key])
        if (value > 1_000_000_000_000) throw new Error('金额最多为 100 亿元。')
        return value
      }
      const body: StoreProfileInput = {
        version: profile.version,
        target_customer: values.target_customer.trim(), main_categories: values.main_categories.trim(),
        style_positioning: values.style_positioning.trim(), operating_goal: values.operating_goal.trim(),
        available_cash: amount('available_cash'), minimum_cash_reserve: amount('minimum_cash_reserve'), max_trial_budget: amount('max_trial_budget'),
        risk_preference: (values.risk_preference || null) as StoreProfileInput['risk_preference'],
      }
      const result = await mutation.run(() => api.saveStoreProfile(shopId, body, idempotency.get(body)))
      if (result.ok) onSaved()
    } catch (error) { setValidation(error) }
  }
  return <form className="business-form" onSubmit={submit} onChange={onDirty}>
    <fieldset className="profile-fields" disabled={mutation.pending}>
      <div className="form-grid">
        {Object.entries(profileTextLabels).map(([field, label]) => {
          const key = field as keyof typeof profileTextLabels
          return <label key={key}>{label}<Textarea name={key} aria-label={label} maxLength={1000} defaultValue={profile[key]} placeholder={placeholders[key]} /></label>
        })}
        {Object.entries(profileMoneyLabels).map(([field, label]) => {
          const key = field as keyof typeof profileMoneyLabels
          return <label key={key}>{label}（元）<Input name={key} inputMode="decimal" defaultValue={profile[key] == null ? '' : (profile[key] / 100).toFixed(2)} placeholder="未填写" /></label>
        })}
        <label>风险偏好<select name="risk_preference" aria-label="风险偏好" defaultValue={profile.risk_preference ?? ''}>
          <option value="">未填写</option>
          {Object.entries(profileRiskLabels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
        </select></label>
      </div>
    </fieldset>
    <div className="profile-budget-summary">
      <span>已保存的规划可用额 <strong>{profile.planning_cash == null ? '未知' : money(profile.planning_cash)}</strong></span>
      <span>已保存的单次试错上限 <strong>{profile.effective_trial_cap == null ? '未知' : money(profile.effective_trial_cap)}</strong></span>
    </div>
    <p className="form-hint">规划可用额 = max(0，可用现金 − 最低现金保留额)；单次试错上限取规划可用额与试错预算的较小值。缺少必要金额时不计算。资金由你填写，不随订单自动增减。</p>
    <p className="form-hint">{profile.updated_at ? `最近保存：${dateTime(profile.updated_at)}` : '尚未填写画像。示例文字不会自动保存。'} · 查询画像时会将已保存资料提供给当前配置的模型。</p>
    <ErrorNotice error={validation || mutation.error} />
    <div className="form-actions"><SubmitButton pending={mutation.pending}>保存画像与约束</SubmitButton></div>
  </form>
}
