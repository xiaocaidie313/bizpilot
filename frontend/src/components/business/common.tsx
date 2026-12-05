import { StatusBadge } from '@/components/business/status-badge'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import type { FormEvent, ReactNode } from 'react'
import { useState } from 'react'
import { ContextFrame } from './context-frame'
import { AlertCircle, Inbox, LoaderCircle, RefreshCw } from 'lucide-react'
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
import type { Pagination } from '@/api/types'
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
        <StatusBadge status="loading" label="正在加载…" size="compact" />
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
  image?: (row: T) => string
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
                  {column.image ? <MerchandiseLabel title={column.image(row)}>{column.render(row)}</MerchandiseLabel> : column.render(row)}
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
  contextual = false,
}: {
  open: boolean
  onClose: () => void
  title: string
  description?: string
  children: ReactNode
  wide?: boolean
  contextual?: boolean
}) {
  if(contextual) return open ? <ContextFrame label={title}><header className="context-frame-header"><div><h2>{title}</h2>{description&&<p>{description}</p>}</div><Button variant="ghost" size="sm" aria-label="关闭详情" onClick={onClose}>关闭</Button></header><div className="context-frame-body">{children}</div></ContextFrame> : null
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
