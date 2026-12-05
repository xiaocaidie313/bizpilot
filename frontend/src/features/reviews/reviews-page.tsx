import { RelatedPageNavigation } from '@/components/business/related-page-navigation'
import { formStrings, useListParams } from '@/lib/business-helpers'
import { useCallback, useMemo, useState } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import { api } from '@/api/business'
import type { Review } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  BusinessCard,
  ConfirmDelete,
  DataTable,
  Modal,
  PageHeader,
  Pager,
  ResourceView,


} from '@/components/business/common'
import { useApiResource } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { dateTime, number } from '@/lib/format'
import { ReviewForm } from '@/features/orders/order-extras'

export function ReviewsPage() {
  const shop = useConnectionStore((s) => s.shopId)
  const { params, page, pageSize, update } = useListParams()
  const [editing, setEditing] = useState<Review | 'new' | null>(null)
  const [detail, setDetail] = useState<number | null>(null)
  const query = useMemo(
    () => ({
      page,
      page_size: pageSize,
      rating: params.get('rating'),
      order_id: params.get('order_id'),
      customer_id: params.get('customer_id'),
    }),
    [params, page, pageSize],
  )
  const reviews = useApiResource(
    useCallback((signal: AbortSignal) => api.reviews(shop, query, signal), [shop, query]),
  )
  const summary = useApiResource(
    useCallback((signal: AbortSignal) => api.reviewSummary(shop, {}, signal), [shop]),
  )
  return (
    <div className="page-content business-page">
      <PageHeader title="客户评价" description="查看订单反馈，了解客户的真实体验。">
        <Button variant="outline" onClick={reviews.reload}>
          <RefreshCw />
          刷新
        </Button>
        <Button onClick={() => setEditing('new')}>
          <Plus />
          登记评价
        </Button>
      </PageHeader>
      <RelatedPageNavigation section="customers" />
      <BusinessCard>
        <ResourceView resource={summary}>
          {(s) => (
            <>
              <div className="inline-stats">
                <div>
                  <span>评价数量</span>
                  <strong>{number(s.review_count)}</strong>
                </div>
                <div>
                  <span>平均评分</span>
                  <strong>{number(s.average_rating)}</strong>
                </div>
                <div>
                  <span>差评数量</span>
                  <strong>{number(s.poor_review_count)}</strong>
                </div>
              </div>
              {s.definition && <p className="form-hint">{s.definition}</p>}
            </>
          )}
        </ResourceView>
      </BusinessCard>
      <BusinessCard>
        <form
          className="filter-form"
          key={params.toString()}
          onSubmit={(e) => {
            e.preventDefault()
            update(formStrings(e))
          }}
        >
          <label>
            评分
            <select name="rating" defaultValue={params.get('rating') ?? ''}>
              <option value="">全部</option>
              {[5, 4, 3, 2, 1].map((r) => (
                <option key={r} value={r}>
                  {r} 分
                </option>
              ))}
            </select>
          </label>
          <label>
            订单编号
            <Input
              name="order_id"
              type="number"
              min="1"
              step="1"
              defaultValue={params.get('order_id') ?? ''}
            />
          </label>
          <label>
            客户编号
            <Input
              name="customer_id"
              type="number"
              min="1"
              step="1"
              defaultValue={params.get('customer_id') ?? ''}
            />
          </label>
          <Button type="submit">查询评价</Button>
        </form>
      </BusinessCard>
      <BusinessCard>
        <ResourceView resource={reviews}>
          {(result) => (
            <>
              <DataTable
                rows={result.data}
                rowKey={(r) => r.id}
                columns={[
                  {
                    key: 'id',
                    label: '编号',
                    render: (r) => (
                      <button className="text-link" onClick={() => setDetail(r.id)}>
                        #{r.id}
                      </button>
                    ),
                  },
                  { key: 'order', label: '订单', render: (r) => `#${r.order_id}` },
                  { key: 'rating', label: '评分', render: (r) => `${r.rating} 分` },
                  { key: 'comment', label: '评价内容', render: (r) => r.comment },
                  { key: 'time', label: '时间', render: (r) => dateTime(r.created_at) },
                  {
                    key: 'actions',
                    label: '操作',
                    render: (r) => (
                      <div className="row-actions">
                        <Button variant="ghost" onClick={() => setEditing(r)}>
                          编辑
                        </Button>
                        <ConfirmDelete label="评价" action={() => api.deleteReview(shop, r.id)} />
                      </div>
                    ),
                  },
                ]}
              />
              <Pager pagination={result.pagination} onPage={(page) => update({ page })} />
            </>
          )}
        </ResourceView>
      </BusinessCard>
      {editing && (
        <Modal
          open
          title={editing === 'new' ? '登记订单评价' : '编辑评价'}
          onClose={() => setEditing(null)}
        >
          <ReviewForm
            review={editing === 'new' ? undefined : editing}
            onDone={() => setEditing(null)}
          />
        </Modal>
      )}
      {detail !== null && (
        <Modal open title="评价详情" onClose={() => setDetail(null)}>
          <ReviewDetail id={detail} />
        </Modal>
      )}
    </div>
  )
}
function ReviewDetail({ id }: { id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const detail = useApiResource(
    useCallback((signal: AbortSignal) => api.review(shop, id, signal), [shop, id]),
  )
  return (
    <ResourceView resource={detail}>
      {(r) => (
        <dl className="detail-grid">
          <dt>评价编号</dt>
          <dd>#{r.id}</dd>
          <dt>订单编号</dt>
          <dd>#{r.order_id}</dd>
          <dt>评分</dt>
          <dd>{r.rating} 分</dd>
          <dt>内容</dt>
          <dd>{r.comment}</dd>
          <dt>时间</dt>
          <dd>{dateTime(r.created_at)}</dd>
        </dl>
      )}
    </ResourceView>
  )
}
