import { formStrings, useListParams } from '@/lib/business-helpers'
import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '@/api/business'
import type { DataTask, Query } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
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
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { dateTime, number, positiveId, rangeQuery } from '@/lib/format'
import { ClothingDemoCreator } from './clothing-demo'

export function DataPage() {
  const { params, update } = useListParams()
  const exports = params.get('tab') === 'exports'
  return (
    <div className="page-content business-page">
      <PageHeader title="数据中心" description="提交数据导入与导出任务，查看处理进度与失败原因。" />
      <ClothingDemoCreator />
      <div className="business-tabs">
        <button type="button" aria-pressed={!exports} onClick={() => update({ tab: 'imports' })}>
          数据导入
        </button>
        <button type="button" aria-pressed={exports} onClick={() => update({ tab: 'exports' })}>
          数据导出
        </button>
      </div>
      {exports ? <ExportWorkspace /> : <ImportWorkspace />}
    </div>
  )
}
function ImportWorkspace() {
  const shop = useConnectionStore((s) => s.shopId)
  const { page, pageSize, update } = useListParams()
  const tasks = useApiResource(
    useCallback(
      (signal: AbortSignal) => api.imports(shop, { page, page_size: pageSize }, signal),
      [shop, page, pageSize],
    ),
  )
  const [selected, setSelected] = useState<number | null>(null)
  const [validation, setValidation] = useState<unknown>()
  const [resource, setResource] = useState('products')
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const body = new FormData(event.currentTarget)
      const file = body.get('file')
      if (!(file instanceof File) || file.size === 0) throw new Error('请选择一个非空文件。')
      if (file.size > 5 * 1024 * 1024) throw new Error('CSV 文件不能超过 5 MiB。')
      const fingerprint = {
        type: body.get('resource'),
        name: file.name,
        size: file.size,
        modified: file.lastModified,
      }
      const result = await mutation.run(() => api.createImport(shop, body, key.get(fingerprint)))
      if (result.ok && result.value?.id) {
        key.reset()
        setSelected(result.value.id)
      }
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <>
      <BusinessCard>
        <h2 className="section-title">上传业务数据</h2>
        <form className="business-form" onSubmit={submit}>
          <div className="form-grid">
            <label>
              数据类型
              <select
                name="resource"
                value={resource}
                onChange={(event) => {
                  setResource(event.target.value)
                  key.reset()
                }}
              >
                <option value="products">商品</option>
                <option value="customers">客户</option>
                <option value="orders">历史订单</option>
              </select>
            </label>
            <label>
              选择文件
              <Input
                name="file"
                type="file"
                accept=".csv,text/csv"
                required
                onChange={() => key.reset()}
              />
            </label>
          </div>
          <p className="form-hint">
            支持 UTF-8 CSV，最多 5 MiB、10000 行，external_id 必填；金额字段使用整数分。历史订单使用
            items_json 提交商品快照，导入不扣减当前库存。
          </p>
          <ErrorNotice error={validation || mutation.error} />
          <div className="form-actions">
            <Button
              variant="outline"
              onClick={() => {
                const headers: Record<string, string> = {
                  products: 'external_id,title,description,price,stock',
                  customers: 'external_id,name,email,phone,address',
                  orders: 'external_id,customer_id,status,completed_at,items_json',
                }
                const url = URL.createObjectURL(
                  new Blob(['\uFEFF' + headers[resource] + '\r\n'], {
                    type: 'text/csv;charset=utf-8',
                  }),
                )
                const link = document.createElement('a')
                link.href = url
                link.download = `${resource}-template.csv`
                link.click()
                setTimeout(() => URL.revokeObjectURL(url), 1000)
              }}
            >
              下载 CSV 模板
            </Button>
            <SubmitButton pending={mutation.pending}>提交导入任务</SubmitButton>
          </div>
        </form>
      </BusinessCard>
      <BusinessCard>
        <div className="section-heading">
          <h2 className="section-title">导入记录</h2>
          <Button variant="outline" onClick={tasks.reload}>
            刷新任务
          </Button>
        </div>
        <ResourceView resource={tasks}>
          {(result) => (
            <>
              <DataTable
                rows={result.data}
                rowKey={(task) => task.id}
                columns={[
                  {
                    key: 'id',
                    label: '任务',
                    render: (task) => (
                      <button className="text-link" onClick={() => setSelected(task.id)}>
                        #{task.id}
                      </button>
                    ),
                  },
                  { key: 'type', label: '类型', render: (task) => task.resource || '—' },
                  { key: 'status', label: '状态', render: (task) => taskLabel(task.status) },
                  { key: 'success', label: '成功行', render: (task) => number(task.success_count) },
                  { key: 'failed', label: '失败行', render: (task) => number(task.failure_count) },
                  { key: 'time', label: '创建时间', render: (task) => dateTime(task.created_at) },
                ]}
              />
              <Pager pagination={result.pagination} onPage={(page) => update({ page })} />
            </>
          )}
        </ResourceView>
      </BusinessCard>
      {selected !== null && (
        <Modal open wide title={`导入任务 · #${selected}`} onClose={() => setSelected(null)}>
          <TaskDetail kind="import" id={selected} />
        </Modal>
      )}
    </>
  )
}
function ExportWorkspace() {
  const shop = useConnectionStore((s) => s.shopId)
  const { params, update } = useListParams()
  const [resourceType, setResourceType] = useState('orders')
  const [validation, setValidation] = useState<unknown>()
  const mutation = useApiMutation()
  const selected = Number(params.get('export_id'))
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      const filters: Query = {}
      if (resourceType === 'orders') {
        if (values.start_date || values.end_date) {
          const { start_at, end_at } = rangeQuery(values.start_date, values.end_date)
          Object.assign(filters, { start_at, end_at })
        }
        if (values.status) filters.status = values.status
      } else if (values.keyword?.trim()) filters.keyword = values.keyword.trim()
      const result = await mutation.run(() =>
        api.createExport(shop, { resource: resourceType, filters }),
      )
      if (result.ok && result.value?.id) update({ export_id: result.value.id })
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <>
      <BusinessCard>
        <h2 className="section-title">创建导出任务</h2>
        <form className="business-form" onSubmit={submit}>
          <label>
            导出内容
            <select value={resourceType} onChange={(e) => setResourceType(e.target.value)}>
              <option value="orders">订单</option>
              <option value="products">商品</option>
              <option value="customers">客户</option>
            </select>
          </label>
          {resourceType === 'orders' ? (
            <>
              <div className="form-grid">
                <label>
                  开始日期
                  <Input
                    name="start_date"
                    type="date"
                    defaultValue={params.get('start_date') ?? ''}
                  />
                </label>
                <label>
                  结束日期
                  <Input name="end_date" type="date" defaultValue={params.get('end_date') ?? ''} />
                </label>
              </div>
              <label>
                订单状态
                <select name="status" defaultValue={params.has('start_date') ? 'completed' : ''}>
                  <option value="">全部</option>
                  <option value="completed">已完成</option>
                  <option value="pending">待处理</option>
                  <option value="canceled">已取消</option>
                </select>
              </label>
            </>
          ) : (
            <label>
              关键词
              <Input name="keyword" placeholder="留空表示不按关键词筛选" />
            </label>
          )}
          <ErrorNotice error={validation || mutation.error} />
          <div className="form-actions">
            <SubmitButton pending={mutation.pending}>创建导出</SubmitButton>
          </div>
        </form>
      </BusinessCard>
      <BusinessCard>
        <h2 className="section-title">查询导出任务</h2>
        <form
          className="filter-form"
          onSubmit={(event) => {
            event.preventDefault()
            setValidation(undefined)
            try {
              update({ export_id: positiveId(formStrings(event).export_id) })
            } catch (error) {
              setValidation(error)
            }
          }}
        >
          <label>
            任务编号
            <Input
              name="export_id"
              type="number"
              required
              min="1"
              step="1"
              defaultValue={selected > 0 ? selected : ''}
            />
          </label>
          <Button type="submit">查询任务</Button>
        </form>
        {Number.isSafeInteger(selected) && selected > 0 && (
          <TaskDetail kind="export" id={selected} />
        )}
      </BusinessCard>
    </>
  )
}
function taskLabel(status: string) {
  return (
    (
      {
        pending: '等待处理',
        queued: '排队中',
        processing: '处理中',
        running: '处理中',
        completed: '已完成',
        succeeded: '已完成',
        failed: '失败',
        partial: '部分完成',
      } as Record<string, string>
    )[status] || status
  )
}
function TaskDetail({ kind, id }: { kind: 'import' | 'export'; id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const task = useApiResource(
    useCallback(
      (signal: AbortSignal) =>
        kind === 'import' ? api.import(shop, id, signal) : api.export(shop, id, signal),
      [shop, kind, id],
    ),
  )
  const [showErrors, setShowErrors] = useState(false)
  const download = useApiMutation(false)
  const running = ['pending', 'queued', 'processing', 'running'].includes(task.data?.status ?? '')
  useEffect(() => {
    if (!running) return
    const interval = setInterval(task.reload, 3000)
    return () => clearInterval(interval)
  }, [running, task.reload])
  return (
    <>
      <ResourceView resource={task}>
        {(data: DataTask) => (
          <>
            <dl className="detail-grid">
              <dt>任务编号</dt>
              <dd>#{data.id}</dd>
              <dt>状态</dt>
              <dd>{taskLabel(data.status)}</dd>
              <dt>数据类型</dt>
              <dd>{data.resource || '—'}</dd>
              {kind === 'import' && (
                <>
                  <dt>总行数</dt>
                  <dd>{number(data.total_rows)}</dd>
                  <dt>成功行</dt>
                  <dd>{number(data.success_count)}</dd>
                  <dt>失败行</dt>
                  <dd>{number(data.failure_count)}</dd>
                </>
              )}
              {data.message && (
                <>
                  <dt>说明</dt>
                  <dd>{data.message}</dd>
                </>
              )}
            </dl>
            <div className="row-actions">
              <Button variant="outline" onClick={task.reload}>
                刷新进度
              </Button>
              {kind === 'import' ? (
                <Button variant="outline" onClick={() => setShowErrors(!showErrors)}>
                  查看失败行
                </Button>
              ) : (
                <Button
                  disabled={!['completed', 'succeeded'].includes(data.status) || download.pending}
                  onClick={() => download.run(() => api.exportFile(shop, id))}
                >
                  下载文件
                </Button>
              )}
            </div>
          </>
        )}
      </ResourceView>
      <ErrorNotice error={download.error} />
      {showErrors && <ImportErrors id={id} />}
    </>
  )
}
function ImportErrors({ id }: { id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const [page, setPage] = useState(1)
  const errors = useApiResource(
    useCallback(
      (signal: AbortSignal) => api.importErrors(shop, id, { page, page_size: 20 }, signal),
      [shop, id, page],
    ),
  )
  return (
    <ResourceView resource={errors}>
      {(result) => (
        <>
          <DataTable
            rows={result.data}
            rowKey={(error, index) => `${error.line}-${index}`}
            columns={[
              { key: 'row', label: '行号', render: (error) => error.line },
              { key: 'message', label: '失败原因', render: (error) => error.message },
            ]}
          />
          <Pager pagination={result.pagination} onPage={setPage} />
        </>
      )}
    </ResourceView>
  )
}
