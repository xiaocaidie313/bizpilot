import { RelatedPageNavigation } from '@/components/business/related-page-navigation'
import { StatusBadge } from '@/components/business/status-badge'
import { CustomerProfile } from './customer-profile'
import { formStrings, useListParams } from '@/lib/business-helpers'
import { useCallback, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import { Link } from 'react-router'
import { api } from '@/api/business'

import type { Customer } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  BusinessCard,
  ConfirmDelete,
  DataTable,
  ErrorNotice,
  Modal,
  PageHeader,
  Pager,
  ResourceView,
  SubmitButton,

} from '@/components/business/common'
import { useApiMutation, useApiResource } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { dateTime, money, number, percent, presetRange, rangeQuery } from '@/lib/format'

const genderLabels: Record<string, string> = { female: '女性', male: '男性', other: '其他' }

export function CustomersPage() {
  const shop = useConnectionStore((s) => s.shopId)
  const { params, page, pageSize, update } = useListParams()
  const [editing, setEditing] = useState<Customer | 'new' | null>(null)
  const [detail, setDetail] = useState<number | null>(null)
  const query = useMemo(
    () => ({ page, page_size: pageSize, keyword: params.get('keyword') }),
    [page, pageSize, params],
  )
  const customers = useApiResource(
    useCallback((signal: AbortSignal) => api.customers(shop, query, signal), [shop, query]),
  )
  return (
    <div className="page-content business-page customer-insights-page">
      <PageHeader title="客户洞察" description="了解客户年龄、性别、身份与穿搭偏好，辅助选品与日常经营。">
        <Button variant="outline" onClick={() => useConnectionStore.getState().invalidate()}>
          <RefreshCw />
          刷新
        </Button>
        <Button onClick={() => setEditing('new')}>
          <Plus />
          新增客户
        </Button>
      </PageHeader>
      <RelatedPageNavigation section="customers" />
      <div className="business-tabs">
        <button type="button" aria-pressed={!params.get('view') || params.get('view') === 'profile'} onClick={() => update({ view: undefined })}>客户画像</button>
        <button
          type="button"
          aria-pressed={params.get('view') === 'list'}
          onClick={() => update({ view: 'list' })}
        >
          客户列表
        </button>
        <button
          type="button"
          aria-pressed={params.get('view') === 'analysis'}
          onClick={() => update({ view: 'analysis' })}
        >
          购买分析
        </button>
      </div>
      {!params.get('view') || params.get('view') === 'profile' ? (
        <CustomerProfile onCustomers={() => update({ view: 'list' })} />
      ) : params.get('view') === 'analysis' ? (
        <CustomerAnalytics onDetail={setDetail} />
      ) : (
        <>
          <BusinessCard>
            <form
              className="filter-form"
              key={params.toString()}
              onSubmit={(event) => {
                event.preventDefault()
                update({ keyword: formStrings(event).keyword.trim() })
              }}
            >
              <label>
                姓名或手机号
                <Input
                  name="keyword"
                  placeholder="搜索本店客户"
                  defaultValue={params.get('keyword') ?? ''}
                />
              </label>
              <Button type="submit">查询客户</Button>
              <Button variant="ghost" onClick={() => update({ keyword: undefined })}>
                重置
              </Button>
            </form>
          </BusinessCard>
          <BusinessCard>
            <ResourceView resource={customers}>
              {(result) => (
                <>
                  <DataTable
                    rows={result.data}
                    rowKey={(c) => c.id}
                    columns={[
                      { key: 'id', label: '编号', render: (c) => `#${c.id}` },
                      {
                        key: 'name',
                        label: '客户姓名',
                        render: (c) => (
                          <button className="text-link" onClick={() => setDetail(c.id)}>
                            {c.name || '未提供姓名'}
                          </button>
                        ),
                      },
                      { key: 'phone', label: '手机号', render: (c) => c.phone || '—' },
                      { key: 'profile', label: '年龄 / 性别', render: (c) => `${c.age == null ? '年龄未知' : `${c.age} 岁`} · ${genderLabels[c.gender ?? ''] || '性别未知'}` },
                      { key: 'identity', label: '身份', render: (c) => c.identity || '未填写' },
                      { key: 'preferences', label: '穿搭偏好', render: (c) => c.preference_tags?.join('、') || '未填写' },
                      { key: 'address', label: '地址', render: (c) => c.address || '—' },
                      {
                        key: 'actions',
                        label: '操作',
                        render: (c) => (
                          <div className="row-actions">
                            <Button variant="ghost" onClick={() => setEditing(c)}>
                              编辑
                            </Button>
                            <Button variant="link" onClick={() => setDetail(c.id)}>
                              购买记录
                            </Button>
                            <ConfirmDelete
                              label="客户"
                              action={() => api.deleteCustomer(shop, c.id)}
                            />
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
        </>
      )}
      {editing && (
        <Modal
          open
          title={editing === 'new' ? '新增客户' : '编辑客户'}
          onClose={() => setEditing(null)}
        >
          <CustomerForm
            customer={editing === 'new' ? undefined : editing}
            onDone={() => setEditing(null)}
          />
        </Modal>
      )}
      {detail !== null && (
        <Modal open wide title="客户详情" onClose={() => setDetail(null)}>
          <CustomerDetail id={detail} />
        </Modal>
      )}
    </div>
  )
}
function CustomerForm({ customer, onDone }: { customer?: Customer; onDone: () => void }) {
  const shop = useConnectionStore((s) => s.shopId)
  const mutation = useApiMutation()
  const [validation, setValidation] = useState<unknown>()
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      const body = {
        name: values.name.trim(),
        phone: values.phone.trim() || null,
        email: values.email.trim() || null,
        address: values.address.trim(),
        age: values.age.trim() ? Number(values.age) : null,
        gender: values.gender,
        identity: values.identity.trim(),
        preference_tags: values.preference_tags.split(/[,，、;；\n]+/).map(v => v.trim()).filter(Boolean),
      }
      if (!body.name) throw new Error('请填写客户姓名。')
      if (body.age !== null && (!Number.isInteger(body.age) || body.age < 0 || body.age > 120)) throw new Error('年龄须为 0～120 的整数。')
      const result = await mutation.run(() =>
        customer ? api.updateCustomer(shop, customer.id, body) : api.createCustomer(shop, body),
      )
      if (result.ok) onDone()
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <form className="business-form" onSubmit={submit}>
      <label>
        客户姓名
        <Input name="name" required defaultValue={customer?.name ?? ''} />
      </label>
      <div className="form-grid">
        <label>
          手机号
          <Input name="phone" type="tel" defaultValue={customer?.phone ?? ''} />
        </label>
        <label>
          邮箱
          <Input name="email" type="email" defaultValue={customer?.email ?? ''} />
        </label>
      </div>
      <label>
        地址
        <Input name="address" defaultValue={customer?.address ?? ''} />
      </label>
      <fieldset className="customer-profile-fields">
        <legend>客户画像（选填）</legend>
        <div className="form-grid">
          <label>年龄<Input name="age" type="number" min="0" max="120" step="1" placeholder="未填写" defaultValue={customer?.age ?? ''} /></label>
          <label>性别<select name="gender" defaultValue={customer?.gender ?? ''}><option value="">未知 / 未填写</option><option value="female">女性</option><option value="male">男性</option><option value="other">其他</option></select></label>
        </div>
        <label>身份<Input name="identity" maxLength={40} placeholder="如：学生、上班族、自由职业者" defaultValue={customer?.identity ?? ''} /></label>
        <label>穿搭偏好<Input name="preference_tags" placeholder="如：日常通勤、简约、宽松舒适（用逗号分隔）" defaultValue={customer?.preference_tags?.join('，') ?? ''} /></label>
        <p className="form-hint">仅填写客户已提供的资料。每个偏好最多 30 字，最多 12 项。</p>
      </fieldset>
      <ErrorNotice error={validation || mutation.error} />
      <div className="form-actions">
        <SubmitButton pending={mutation.pending} />
      </div>
    </form>
  )
}
function CustomerDetail({ id }: { id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const customer = useApiResource(
    useCallback((signal: AbortSignal) => api.customer(shop, id, signal), [shop, id]),
  )
  const [tab, setTab] = useState('orders')
  return (
    <>
      <ResourceView resource={customer}>
        {(c) => (
          <dl className="detail-grid">
            <dt>客户</dt>
            <dd>
              {c.name} · #{c.id}
            </dd>
            <dt>手机号</dt>
            <dd>{c.phone || '—'}</dd>
            <dt>邮箱</dt>
            <dd>{c.email || '—'}</dd>
            <dt>地址</dt>
            <dd>{c.address || '—'}</dd>
            <dt>年龄</dt><dd>{c.age == null ? '未知' : `${c.age} 岁`}</dd>
            <dt>性别</dt><dd>{genderLabels[c.gender ?? ''] || '未知'}</dd>
            <dt>身份</dt><dd>{c.identity || '未填写'}</dd>
            <dt>穿搭偏好</dt><dd>{c.preference_tags?.join('、') || '未填写'}</dd>
          </dl>
        )}
      </ResourceView>
      <div className="business-tabs">
        {[
          ['orders', '购买记录'],
          ['summary', '购买统计'],
          ['preferences', '商品偏好'],
        ].map(([value, label]) => (
          <button
            type="button"
            key={value}
            aria-pressed={tab === value}
            onClick={() => setTab(value)}
          >
            {label}
          </button>
        ))}
      </div>
      {tab === 'orders' ? (
        <CustomerOrders id={id} />
      ) : tab === 'summary' ? (
        <CustomerPurchaseSummary id={id} />
      ) : (
        <CustomerPreferences id={id} />
      )}
    </>
  )
}
function CustomerOrders({ id }: { id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const [page, setPage] = useState(1)
  const orders = useApiResource(
    useCallback(
      (signal: AbortSignal) =>
        api.customerOrders(
          shop,
          id,
          { page, page_size: 10, sort: 'created_at', order: 'desc' },
          signal,
        ),
      [shop, id, page],
    ),
  )
  return (
    <ResourceView resource={orders}>
      {(result) => (
        <>
          <DataTable
            rows={result.data}
            rowKey={(o) => o.id}
            columns={[
              {
                key: 'id',
                label: '订单',
                render: (o) => (
                  <Link className="text-link" to={`/orders?order_id=${o.id}`}>
                    #{o.id}
                  </Link>
                ),
              },
              { key: 'amount', label: '订单金额', render: (o) => money(o.total_price) },
              { key: 'status', label: '状态', render: (o) => <StatusBadge domain="order" status={o.status} /> },
              { key: 'date', label: '创建时间', render: (o) => dateTime(o.created_at) },
            ]}
          />
          <Pager pagination={result.pagination} onPage={setPage} />
        </>
      )}
    </ResourceView>
  )
}
function CustomerPurchaseSummary({ id }: { id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const summary = useApiResource(
    useCallback((signal: AbortSignal) => api.purchaseSummary(shop, id, signal), [shop, id]),
  )
  return (
    <ResourceView resource={summary}>
      {(s) => (
        <>
          <dl className="detail-grid">
            <dt>累计成交金额</dt>
            <dd>{money(s.sales_amount)}</dd>
            <dt>成交次数</dt>
            <dd>{number(s.order_count)}</dd>
            <dt>最近购买</dt>
            <dd>{dateTime(s.last_purchase_at)}</dd>
          </dl>
          {(s.definition || s.new_customer_basis || s.repeat_rate_basis) && (
            <p className="form-hint">
              {s.definition ||
                [s.new_customer_basis, s.repeat_rate_basis].filter(Boolean).join('；')}
            </p>
          )}
        </>
      )}
    </ResourceView>
  )
}
function CustomerPreferences({ id }: { id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const preferences = useApiResource(
    useCallback((signal: AbortSignal) => api.preferences(shop, id, signal), [shop, id]),
  )
  return (
    <ResourceView resource={preferences}>
      {(p) => (
        <DataTable
          rows={Array.isArray(p.records) ? p.records : []}
          rowKey={(r) => r.product_id}
          columns={[
            { key: 'title', label: '商品', image: r => r.product_title, render: (r) => r.product_title },
            { key: 'count', label: '购买次数', render: (r) => r.order_count },
            { key: 'quantity', label: '累计数量', render: (r) => r.quantity },
            { key: 'amount', label: '明细金额', render: (r) => money(r.sales_amount) },
          ]}
        />
      )}
    </ResourceView>
  )
}
function CustomerAnalytics({ onDetail }: { onDetail: (id: number) => void }) {
  const shop = useConnectionStore((s) => s.shopId)
  const [days, setDays] = useState(30)
  const query = useMemo(() => {
    const range = presetRange(days)
    return rangeQuery(range.start, range.end)
  }, [days])
  const summary = useApiResource(
    useCallback((signal: AbortSignal) => api.customerSummary(shop, query, signal), [shop, query]),
  )
  const rankings = useApiResource(
    useCallback(
      (signal: AbortSignal) =>
        api.customerRankings(
          shop,
          { ...query, sort: 'sales_amount', order: 'desc', limit: 20 },
          signal,
        ),
      [shop, query],
    ),
  )
  return (
    <>
      <BusinessCard>
        <div className="filter-form">
          <label>
            统计周期
            <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
              <option value={7}>近 7 天</option>
              <option value={30}>近 30 天</option>
              <option value={90}>近 90 天</option>
            </select>
          </label>
        </div>
        <ResourceView resource={summary}>
          {(s) => (
            <>
              <div className="inline-stats">
                {[
                  ['新成交客户', number(s.new_customer_count)],
                  ['老成交客户', number(s.returning_customer_count)],
                  ['复购客户', number(s.repeat_customer_count)],
                  [
                    '复购率',
                    percent(s.repeat_purchase_rate == null ? null : s.repeat_purchase_rate / 100),
                  ],
                ].map(([label, value]) => (
                  <div key={label}>
                    <span>{label}</span>
                    <strong>{value}</strong>
                  </div>
                ))}
              </div>
              {(s.definition || s.new_customer_basis || s.repeat_rate_basis) && (
                <p className="form-hint">
                  {s.definition ||
                    [s.new_customer_basis, s.repeat_rate_basis].filter(Boolean).join('；')}
                </p>
              )}
            </>
          )}
        </ResourceView>
      </BusinessCard>
      <BusinessCard>
        <h2 className="section-title">客户成交排名</h2>
        <ResourceView resource={rankings}>
          {(rows) => (
            <DataTable
              rows={rows}
              rowKey={(c) => c.customer_id}
              columns={[
                {
                  key: 'customer',
                  label: '客户',
                  render: (c) => (
                    <button className="text-link" onClick={() => onDetail(c.customer_id)}>
                      {c.name || `#${c.customer_id}`}
                    </button>
                  ),
                },
                { key: 'amount', label: '成交金额', render: (c) => money(c.sales_amount) },
                { key: 'count', label: '成交次数', render: (c) => number(c.order_count) },
              ]}
            />
          )}
        </ResourceView>
      </BusinessCard>
    </>
  )
}
