import { StatusBadge } from '@/components/business/status-badge'
import { formStrings } from '@/lib/business-helpers'
import { useCallback, useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '@/api/business'
import type { Shop } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import {
  BusinessCard,
  DataTable,
  ErrorNotice,
  Modal,
  PageHeader,
  Pager,
  ResourceView,
  SubmitButton,
} from '@/components/business/common'
import { useWorkspaceData } from '@/hooks/use-workspace-data'
import { useApiMutation, useApiResource } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { positiveId } from '@/lib/format'
import { ModulePage } from '@/features/workspace/module-page'
import { ChatSettings } from '@/features/chat/chat-settings'
import { StoreProfileCard } from './store-profile-card'
import { StoreMemories } from './store-memories'

export function SettingsPage() {
  const apiBase = useConnectionStore((s) => s.apiBase)
  const shopId = useConnectionStore((s) => s.shopId)
  const save = useConnectionStore((s) => s.save)
  const { shop, health } = useWorkspaceData()
  const [validation, setValidation] = useState<unknown>()
  const [saved, setSaved] = useState(false)
  const [choosing, setChoosing] = useState(false)
  const [creating, setCreating] = useState(false)
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    setSaved(false)
    try {
      const values = formStrings(event)
      save(values.api_base, positiveId(values.shop_id))
      setSaved(true)
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <div className="page-content business-page">
      <PageHeader title="服装店设置" description="维护服装店资料、经营约束及工作区连接。" />
      <BusinessCard>
        <h2 className="section-title">接口连接</h2>
        <form className="business-form" key={`${apiBase}:${shopId}`} onSubmit={submit}>
          <label>
            接口根地址
            <Input name="api_base" required defaultValue={apiBase} placeholder="/api/v1" />
          </label>
          <label>
            当前店铺 ID
            <Input name="shop_id" required type="number" min="1" step="1" defaultValue={shopId} />
          </label>
          <p className="form-hint">
            本地默认 /api/v1，通过 Vite 转发至 127.0.0.1:8080。也可填写完整的 HTTP / HTTPS 地址。
          </p>
          <ErrorNotice error={validation} />
          {saved && (
            <p className="success-notice" role="status"><StatusBadge status="saved" label="已保存" size="compact" />
              连接配置已保存。
            </p>
          )}
          <div className="form-actions">
            <Button variant="outline" onClick={() => setChoosing(true)}>
              选择店铺
            </Button>
            <Button type="submit">保存连接配置</Button>
          </div>
        </form>
        <ErrorNotice error={health.error} retry={health.reload} />
      </BusinessCard>
      <BusinessCard>
        <div className="section-heading">
          <h2 className="section-title">店铺资料</h2>
          <Button variant="outline" onClick={() => setCreating(true)}>
            创建店铺
          </Button>
        </div>
        <ResourceView resource={shop}>
          {(current) => (
            <ShopForm
              key={`${current.id}:${current.name}:${current.description}`}
              shop={current}
              onDone={shop.reload}
            />
          )}
        </ResourceView>
      </BusinessCard>
      <StoreProfileCard />
      <StoreMemories />
      <ChatSettings />
      <ModulePage moduleId="settings" embedded />
      {choosing && (
        <Modal open title="选择店铺" onClose={() => setChoosing(false)}>
          <ShopPicker
            onChoose={(id) => {
              save(apiBase, id)
              setChoosing(false)
            }}
          />
        </Modal>
      )}
      {creating && (
        <Modal open title="创建店铺" onClose={() => setCreating(false)}>
          <ShopForm
            onDone={(created) => {
              if (created?.id) save(apiBase, created.id)
              setCreating(false)
            }}
          />
        </Modal>
      )}
    </div>
  )
}
function ShopForm({ shop, onDone }: { shop?: Shop; onDone: (created?: Shop) => void }) {
  const currentShop = useConnectionStore((s) => s.shopId)
  const mutation = useApiMutation()
  const [validation, setValidation] = useState<unknown>()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      const body = {
        name: values.name.trim(),
        type: values.type.trim(),
        description: values.description.trim(),
      }
      if (!body.name || !body.type) throw new Error('请填写店铺名称和类型。')
      const result = await mutation.run(() =>
        shop ? api.updateShop(currentShop, body) : api.createShop(body),
      )
      if (result.ok) onDone(result.value)
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <form className="business-form" onSubmit={submit}>
      <div className="form-grid">
        <label>
          店铺名称
          <Input name="name" required defaultValue={shop?.name ?? ''} />
        </label>
        <label>
          店铺类型
          <select name="type" required defaultValue={shop?.type ?? 'clothing'}>
            {shop?.type === 'food' && <option value="food">餐饮（历史联调数据）</option>}
            <option value="clothing">服饰</option>
          </select>
        </label>
      </div>
      <label>
        店铺描述
        <Textarea name="description" defaultValue={shop?.description ?? ''} />
      </label>
      <ErrorNotice error={validation || mutation.error} />
      <div className="form-actions">
        <SubmitButton pending={mutation.pending}>
          {shop ? '保存店铺资料' : '创建并切换'}
        </SubmitButton>
      </div>
    </form>
  )
}
function ShopPicker({ onChoose }: { onChoose: (id: number) => void }) {
  const [page, setPage] = useState(1)
  const shops = useApiResource(
    useCallback((signal: AbortSignal) => api.shops({ page, page_size: 20 }, signal), [page]),
  )
  return (
    <ResourceView resource={shops}>
      {(result) => (
        <>
          <DataTable
            rows={result.data}
            rowKey={(shop) => shop.id}
            columns={[
              { key: 'id', label: '编号', render: (shop) => `#${shop.id}` },
              { key: 'name', label: '店铺名称', render: (shop) => shop.name },
              { key: 'type', label: '类型', render: (shop) => shop.type },
              {
                key: 'select',
                label: '操作',
                render: (shop) => (
                  <Button variant="outline" onClick={() => onChoose(shop.id)}>
                    切换店铺
                  </Button>
                ),
              },
            ]}
          />
          <Pager pagination={result.pagination} onPage={setPage} />
        </>
      )}
    </ResourceView>
  )
}
