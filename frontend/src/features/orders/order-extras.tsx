import { StatusBadge } from '@/components/business/status-badge'
import { formStrings } from '@/lib/business-helpers'
import { useCallback, useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '@/api/business'
import type { Order, Review } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import {
  DataTable,
  ErrorNotice,
  Pager,
  ResourceView,
  SubmitButton,
} from '@/components/business/common'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { dateTime, money, positiveId, toCents } from '@/lib/format'

export function ReviewForm({
  orderId,
  review,
  onDone,
}: {
  orderId?: number
  review?: Review
  onDone: () => void
}) {
  const shop = useConnectionStore((s) => s.shopId)
  const mutation = useApiMutation()
  const [validation, setValidation] = useState<unknown>()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      const body = { rating: Number(values.rating), comment: values.comment.trim() }
      if (!Number.isInteger(body.rating) || body.rating < 1 || body.rating > 5 || !body.comment)
        throw new Error('请填写 1～5 分评分和评价内容。')
      const order = orderId ?? (review ? review.order_id : positiveId(values.order_id))
      const result = await mutation.run(() =>
        review ? api.updateReview(shop, review.id, body) : api.createReview(shop, order, body),
      )
      if (result.ok) onDone()
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <form className="business-form" onSubmit={submit}>
      {!orderId && !review && (
        <label>
          订单编号
          <Input name="order_id" type="number" min="1" step="1" required />
        </label>
      )}
      <label>
        评分
        <select name="rating" defaultValue={review?.rating ?? 5}>
          {[5, 4, 3, 2, 1].map((rating) => (
            <option key={rating} value={rating}>
              {rating} 分
            </option>
          ))}
        </select>
      </label>
      <label>
        评价内容
        <Textarea name="comment" required defaultValue={review?.comment ?? ''} />
      </label>
      <ErrorNotice error={validation || mutation.error} />
      <div className="form-actions">
        <SubmitButton pending={mutation.pending}>保存评价</SubmitButton>
      </div>
    </form>
  )
}
export function OrderReviews({ orderId }: { orderId: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const [page, setPage] = useState(1)
  const [adding, setAdding] = useState(false)
  const reviews = useApiResource(
    useCallback(
      (signal: AbortSignal) =>
        api.reviews(shop, { order_id: orderId, page, page_size: 10 }, signal),
      [shop, orderId, page],
    ),
  )
  return (
    <>
      <ResourceView resource={reviews}>
        {(result) => (
          <>
            <DataTable
              rows={result.data}
              rowKey={(r) => r.id}
              columns={[
                { key: 'rating', label: '评分', render: (r) => `${r.rating} 分` },
                { key: 'comment', label: '内容', render: (r) => r.comment },
                { key: 'date', label: '时间', render: (r) => dateTime(r.created_at) },
              ]}
            />
            <Pager pagination={result.pagination} onPage={setPage} />
          </>
        )}
      </ResourceView>
      <Button variant="outline" onClick={() => setAdding(!adding)}>
        {adding ? '收起评价表单' : '新增评价'}
      </Button>
      {adding && <ReviewForm orderId={orderId} onDone={() => setAdding(false)} />}
    </>
  )
}
export function OrderRefunds({ order }: { order: Order }) {
  const shop = useConnectionStore((s) => s.shopId)
  const [page, setPage] = useState(1)
  const refunds = useApiResource(
    useCallback(
      (signal: AbortSignal) => api.refunds(shop, order.id, { page, page_size: 10 }, signal),
      [shop, order.id, page],
    ),
  )
  const [adding, setAdding] = useState(false)
  const [validation, setValidation] = useState<unknown>()
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      const body = {
        amount: toCents(values.amount),
        reason: values.reason.trim(),
        restock: values.restock === 'on',
      }
      if (body.amount <= 0 || body.amount > order.total_price)
        throw new Error('退款金额须大于零，且不能超过订单剩余可退金额。')
      const result = await mutation.run(() => api.createRefund(shop, order.id, body, key.get(body)))
      if (result.ok) {
        key.reset()
        setAdding(false)
      }
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <>
      <p className="form-hint">这里登记退款业务记录，支付渠道的实际退款由对应服务处理。</p>
      <ResourceView resource={refunds}>
        {(result) => (
          <>
            <DataTable
              rows={result.data}
              rowKey={(r) => r.id}
              columns={[
                { key: 'id', label: '记录', render: (r) => `#${r.id}` },
                { key: 'amount', label: '金额', render: (r) => money(r.amount) },
                { key: 'status', label: '状态', render: (r) => <StatusBadge domain="refund" status={r.status} /> },
                { key: 'reason', label: '原因', render: (r) => r.reason || '—' },
                { key: 'time', label: '退款时间', render: (r) => dateTime(r.refunded_at) },
              ]}
            />
            <Pager pagination={result.pagination} onPage={setPage} />
          </>
        )}
      </ResourceView>
      <Button variant="outline" onClick={() => setAdding(!adding)}>
        {adding ? '收起退款表单' : '登记退款'}
      </Button>
      {adding && (
        <form className="business-form" onSubmit={submit}>
          <label>
            退款金额（元）
            <Input name="amount" required inputMode="decimal" />
          </label>
          <label>
            退款原因
            <Input name="reason" required />
          </label>
          <label className="refund-restock">
            <input name="restock" type="checkbox" disabled={order.source === 'import'} />
            普通订单累计全额退款时整单回补库存
          </label>
          <p className="form-hint">
            历史导入订单请单独盘点；剩余可退金额和库存回补条件由服务端校验。
          </p>
          <ErrorNotice error={validation || mutation.error} />
          <div className="form-actions">
            <SubmitButton pending={mutation.pending}>提交退款记录</SubmitButton>
          </div>
        </form>
      )}
    </>
  )
}
