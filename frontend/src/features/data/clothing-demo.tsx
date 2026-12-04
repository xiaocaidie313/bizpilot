import { useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '@/api/business'
import { BusinessCard, ErrorNotice, SubmitButton } from '@/components/business/common'
import { Input } from '@/components/ui/input'
import { useApiMutation, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'

export function ClothingDemoCreator() {
  const mutation = useApiMutation(false)
  const key = useIdempotencyKey()
  const [error, setError] = useState<unknown>()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setError(undefined)
    try {
      const seed = Number(new FormData(event.currentTarget).get('seed'))
      if (!Number.isSafeInteger(seed) || seed < 0 || seed > 1_000_000_000) throw new Error('场景编号应为0至1000000000的整数。')
      const result = await mutation.run(() => api.createDemoShop(seed, key.get({ seed })))
      if (result.ok) { key.reset(); const connection = useConnectionStore.getState(); connection.save(connection.apiBase, result.value.id) }
    } catch (cause) { setError(cause) }
  }
  return <BusinessCard>
    <h2 className="section-title">服装演示店</h2>
    <p className="form-hint">创建一间独立演示店，包含衬衫、工装裤、针织开衫的颜色尺码、近28天成交、增长与少销库存场景。每次新建店铺，不覆盖当前数据；商品与销量分布可按相同场景编号重现，日期随生成时点变化。</p>
    <form className="business-form" onSubmit={submit}>
      <label>场景编号<Input name="seed" aria-label="场景编号" type="number" min="0" max="1000000000" step="1" defaultValue="7" required /></label>
      <ErrorNotice error={error || mutation.error} />
      <div className="form-actions"><SubmitButton pending={mutation.pending}>创建并切换服装演示店</SubmitButton></div>
    </form>
  </BusinessCard>
}
