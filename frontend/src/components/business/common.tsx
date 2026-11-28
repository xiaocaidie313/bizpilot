import type { FormEvent, ReactNode } from 'react'
import { useState } from 'react'
import { AlertCircle, Inbox, LoaderCircle, RefreshCw } from 'lucide-react'
import { useSearchParams } from 'react-router'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { ApiError, errorMessage } from '@/api/client'
import type { Pagination, Query } from '@/api/types'
import type { Resource } from '@/hooks/use-api-resource'
import { useApiMutation } from '@/hooks/use-api-resource'

export function PageHeader({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children?: ReactNode
}) {
  return (
    <div className="page-heading business-heading">
      <div>
        <div className="page-kicker">BIZPILOT BUSINESS</div>
        <h1>
          {title}
          <span className="heading-dot" />
        </h1>
        <p>{description}</p>
      </div>
      <div className="page-heading-actions">{children}</div>
    </div>
  )
}
export function ErrorNotice({ error, retry }: { error?: unknown; retry?: () => void }) {
  if (!error) return null
  return (
    <div className="api-error" role="alert">
      <AlertCircle size={18} />
      <div>
        <strong>{errorMessage(error)}</strong>
        {error instanceof ApiError && error.requestId && <small>请求编号：{error.requestId}</small>}
      </div>
      {retry && (
        <Button variant="outline" onClick={retry}>
          <RefreshCw />
          重试
        </Button>
      )}
    </div>
  )
}
export function EmptyState({ text = '当前筛选条件下暂无数据。' }: { text?: string }) {
  return (
    <div className="business-empty">
      <Inbox size={28} />
      <p>{text}</p>
    </div>
  )
}
export function ResourceView<T>({
  resource,
  children,
  empty = false,
}: {
  resource: Resource<T>
  children: (data: T) => ReactNode
  empty?: boolean
}) {
  if (resource.loading)
    return (
      <div className="api-loading" role="status">
        <LoaderCircle size={19} className="spin" />
        正在加载…
      </div>
    )
  if (resource.error) return <ErrorNotice error={resource.error} retry={resource.reload} />
  if (resource.data === undefined || resource.data === null || empty) return <EmptyState />
  return children(resource.data)
}
export interface Column<T> {
  key: string
  label: string
  render: (row: T) => ReactNode
  right?: boolean
}
export function DataTable<T>({
  rows,
  columns,
  rowKey,
}: {
  rows: T[]
  columns: Column<T>[]
  rowKey: (row: T, index: number) => string | number
}) {
  if (!rows.length) return <EmptyState />
  return (
    <div className="table-scroll">
      <table className="business-table">
        <thead>
          <tr>
            {columns.map((column) => (
              <th key={column.key} className={column.right ? 'align-right' : ''}>
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) => (
            <tr key={rowKey(row, index)}>
              {columns.map((column) => (
                <td key={column.key} className={column.right ? 'align-right' : ''}>
                  {column.render(row)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
export function Pager({
  pagination,
  onPage,
}: {
  pagination: Pagination
  onPage: (page: number) => void
}) {
  const pages = Math.max(1, Math.ceil(pagination.total / pagination.page_size))
  return (
    <div className="business-pagination">
      <span>
        共 {pagination.total} 条 · 第 {pagination.page} / {pages} 页
      </span>
      <div>
        <Button
          variant="outline"
          disabled={pagination.page <= 1}
          onClick={() => onPage(pagination.page - 1)}
        >
          上一页
        </Button>
        <Button
          variant="outline"
          disabled={pagination.page >= pages}
          onClick={() => onPage(pagination.page + 1)}
        >
          下一页
        </Button>
      </div>
    </div>
  )
}
export function Modal({
  open,
  onClose,
  title,
  description = '',
  children,
  wide = false,
}: {
  open: boolean
  onClose: () => void
  title: string
  description?: string
  children: ReactNode
  wide?: boolean
}) {
  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        if (!value) onClose()
      }}
    >
      <DialogContent className={`business-modal ${wide ? 'business-modal-wide' : ''}`}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description || '查看并管理当前店铺的业务记录。'}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}
export function SubmitButton({
  pending,
  children = '保存',
}: {
  pending: boolean
  children?: ReactNode
}) {
  return (
    <Button type="submit" disabled={pending} aria-busy={pending}>
      {pending ? (
        <>
          <LoaderCircle className="spin" />
          提交中…
        </>
      ) : (
        children
      )}
    </Button>
  )
}
export function ConfirmDelete({
  label,
  action,
  onDone,
}: {
  label: string
  action: () => Promise<void>
  onDone?: () => void
}) {
  const [open, setOpen] = useState(false)
  const mutation = useApiMutation()
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const result = await mutation.run(action)
    if (result.ok) {
      setOpen(false)
      onDone?.()
    }
  }
  return (
    <>
      <Button variant="ghost" className="danger-text" onClick={() => setOpen(true)}>
        删除
      </Button>
      {open && (
        <Modal
          open
          onClose={() => setOpen(false)}
          title={`删除${label}`}
          description="删除后将不再出现在当前列表中，历史业务记录由服务端保留。"
        >
          <form className="business-form" onSubmit={submit}>
            <p>确定删除这条{label}记录？</p>
            <ErrorNotice error={mutation.error} />
            <div className="form-actions">
              <Button variant="outline" onClick={() => setOpen(false)}>
                取消
              </Button>
              <SubmitButton pending={mutation.pending}>确认删除</SubmitButton>
            </div>
          </form>
        </Modal>
      )}
    </>
  )
}
export function BusinessCard({ children }: { children: ReactNode }) {
  return (
    <Card className="business-card">
      <CardContent>{children}</CardContent>
    </Card>
  )
}
export function useListParams() {
  const [params, setParams] = useSearchParams()
  const parsedPage = Number(params.get('page'))
  const parsedSize = Number(params.get('page_size'))
  const page = Number.isSafeInteger(parsedPage) && parsedPage > 0 ? parsedPage : 1
  const pageSize = [10, 20, 50, 100].includes(parsedSize) ? parsedSize : 20
  const update = (values: Query) =>
    setParams((previous) => {
      const next = new URLSearchParams(previous)
      Object.entries(values).forEach(([key, value]) => {
        if (value === undefined || value === null || value === '') next.delete(key)
        else next.set(key, String(value))
      })
      if (!('page' in values)) next.delete('page')
      return next
    })
  return { params, page, pageSize, update, pageQuery: { page, page_size: pageSize } }
}
export function formStrings(event: FormEvent<HTMLFormElement>) {
  return Object.fromEntries(new FormData(event.currentTarget).entries()) as Record<string, string>
}
