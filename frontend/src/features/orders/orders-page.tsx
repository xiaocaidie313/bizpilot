import { StatusBadge } from '@/components/business/status-badge'
import { MerchandiseLabel } from '@/components/business/merchandise-image'

import { formStrings, useListParams } from '@/lib/business-helpers'

import { useCallback, useMemo, useState } from 'react'

import type { FormEvent } from 'react'

import { Plus, RefreshCw, Trash2 } from 'lucide-react'

import { api } from '@/api/business'

import { orderStatuses } from '@/api/types'

import type { Order, OrderStatus, Product, ProductSKU, Query } from '@/api/types'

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

import { dateTime, money, positiveId, rangeQuery } from '@/lib/format'

import { OrderRefunds, OrderReviews } from './order-extras'

import { OrderCostSection } from '@/features/cost/order-cost'

import { costMoney } from '@/lib/costs'




export function OrdersPage() {

  const shop = useConnectionStore((s) => s.shopId)

  const { params, page, pageSize, update } = useListParams()

  const [creating, setCreating] = useState(false)

  const [validation, setValidation] = useState<unknown>()

  const selected = Number(params.get('order_id'))

  const query = useMemo(() => {

    const result: Query = {

      page,

      page_size: pageSize,

      status: params.get('status'),

      customer_id: params.get('customer_id'),

      product_id: params.get('product_id'),

      sort: params.get('sort') || 'created_at',

      order: params.get('order') || 'desc',

    }

    if (params.get('start_date')) result.start_at = `${params.get('start_date')}T00:00:00+08:00`

    if (params.get('end_date')) {

      try {

        result.end_at = rangeQuery(

          params.get('start_date') || params.get('end_date')!,

          params.get('end_date')!,

        ).end_at

      } catch {

        result.end_at = params.get('end_date')

      }

    }

    return result

  }, [params, page, pageSize])

  const orders = useApiResource(

    useCallback((signal: AbortSignal) => api.orders(shop, query, signal), [shop, query]),

  )

  const filter = (event: FormEvent<HTMLFormElement>) => {

    event.preventDefault()

    setValidation(undefined)

    try {

      const values = formStrings(event)

      if (values.start_date || values.end_date) rangeQuery(values.start_date, values.end_date)

      update({

        start_date: values.start_date,

        end_date: values.end_date,

        status: values.status,

        customer_id: values.customer_id ? positiveId(values.customer_id) : undefined,

        product_id: values.product_id ? positiveId(values.product_id) : undefined,

        sort: values.sort,

        order: values.order,

      })

    } catch (error) {

      setValidation(error)

    }

  }

  return (

    <div className="page-content business-page">

      <PageHeader title="订单管理" description="查询交易明细，创建订单并跟踪状态变化。">

        <Button variant="outline" onClick={orders.reload}>

          <RefreshCw />

          刷新

        </Button>

        <Button onClick={() => setCreating(true)}>

          <Plus />

          创建订单

        </Button>

      </PageHeader>

      <BusinessCard>

        <form className="filter-form" key={params.toString()} onSubmit={filter}>

          <label>

            开始日期

            <Input name="start_date" type="date" defaultValue={params.get('start_date') ?? ''} />

          </label>

          <label>

            结束日期

            <Input name="end_date" type="date" defaultValue={params.get('end_date') ?? ''} />

          </label>

          <label>

            订单状态

            <select name="status" defaultValue={params.get('status') ?? ''}>

              <option value="">全部状态</option>

              {Object.entries(orderStatuses).map(([value, label]) => (

                <option key={value} value={value}>

                  {label}

                </option>

              ))}

            </select>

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

          <label>

            商品编号

            <Input

              name="product_id"

              type="number"

              min="1"

              step="1"

              defaultValue={params.get('product_id') ?? ''}

            />

          </label>

          <label>

            排序

            <select name="sort" defaultValue={String(query.sort)}>

              <option value="created_at">创建时间</option>

              <option value="completed_at">完成时间</option>

              <option value="total_price">订单金额</option>

              <option value="id">订单编号</option>

            </select>

          </label>

          <label>

            顺序

            <select name="order" defaultValue={String(query.order)}>

              <option value="desc">降序</option>

              <option value="asc">升序</option>

            </select>

          </label>

          <Button type="submit">查询订单</Button>

          <Button

            variant="ghost"

            onClick={() =>

              update({

                start_date: undefined,

                end_date: undefined,

                status: undefined,

                customer_id: undefined,

                product_id: undefined,

                sort: undefined,

                order: undefined,

              })

            }

          >

            重置

          </Button>

        </form>

        <ErrorNotice error={validation} />

      </BusinessCard>

      <BusinessCard>

        <ResourceView resource={orders}>

          {(result) => (

            <>

              <DataTable

                rows={result.data}

                rowKey={(o) => o.id}

                columns={[

                  {

                    key: 'id',

                    label: '订单编号',

                    render: (o) => (

                      <button

                        className="text-link"

                        onClick={() => update({ order_id: o.id, page })}

                      >

                        #{o.id}

                      </button>

                    ),

                  },

                  {

                    key: 'customer',

                    label: '客户',

                    render: (o) => o.customer?.name || `#${o.customer_id}`,

                  },

                  { key: 'total', label: '订单金额', render: (o) => money(o.total_price) },

                  {

                    key: 'status',

                    label: '状态',

                    render: (o) => <StatusBadge domain="order" status={o.status} />,

                  },

                  { key: 'created', label: '创建时间', render: (o) => dateTime(o.created_at) },

                  { key: 'completed', label: '完成时间', render: (o) => dateTime(o.completed_at) },

                  {

                    key: 'action',

                    label: '操作',

                    render: (o) => (

                      <Button variant="link" onClick={() => update({ order_id: o.id, page })}>

                        查看详情

                      </Button>

                    ),

                  },

                ]}

              />

              <Pager pagination={result.pagination} onPage={(page) => update({ page })} />

            </>

          )}

        </ResourceView>

      </BusinessCard>

      {creating && (

        <Modal

          open

          wide

          title="创建订单"

          description="选择本店客户和商品。订单金额及库存处理以服务端结果为准。"

          onClose={() => setCreating(false)}

        >

          <OrderForm

            onDone={(id) => {

              setCreating(false)

              if (id) update({ order_id: id, page })

            }}

          />

        </Modal>

      )}

      {Number.isSafeInteger(selected) && selected > 0 && (

        <Modal

          open

          wide

          title={`订单详情 · #${selected}`}

          onClose={() => update({ order_id: undefined, page })}

        >

          <OrderDetail id={selected} />

        </Modal>

      )}

    </div>

  )

}

function OrderForm({ onDone }: { onDone: (id?: number) => void }) {

  const shop = useConnectionStore((s) => s.shopId)

  const [customerKeyword, setCustomerKeyword] = useState('')

  const [productKeyword, setProductKeyword] = useState('')

  const [customerId, setCustomerId] = useState('')

  const [productId, setProductId] = useState('')

  const [items, setItems] = useState<{ product: Product; sku?: ProductSKU; quantity: number }[]>([])

  const [skuId,setSkuId]=useState('')

  const selected=useApiResource(useCallback((signal:AbortSignal)=>productId?api.product(shop,Number(productId),signal):Promise.resolve(null),[shop,productId]))

  const [validation, setValidation] = useState<unknown>()

  const customers = useApiResource(

    useCallback(

      (signal: AbortSignal) =>

        api.customers(shop, { keyword: customerKeyword, page: 1, page_size: 20 }, signal),

      [shop, customerKeyword],

    ),

  )

  const products = useApiResource(

    useCallback(

      (signal: AbortSignal) =>

        api.products(shop, { keyword: productKeyword, page: 1, page_size: 20 }, signal),

      [shop, productKeyword],

    ),

  )

  const mutation = useApiMutation()

  const key = useIdempotencyKey()

  const add = () => {

    const product=selected.data

    if(!product)return

    const sku=product.has_variants?product.skus?.find(s=>s.id===Number(skuId)):undefined

    if(product.has_variants&&!sku){setValidation(new Error('请选择颜色尺码。'));return}

    setItems(previous=>{

      const exists=previous.some(line=>line.product.id===product.id&&line.sku?.id===sku?.id)

      return exists?previous.map(line=>line.product.id===product.id&&line.sku?.id===sku?.id?{...line,quantity:line.quantity+1}:line):[...previous,{product,sku,quantity:1}]

    })

    setProductId('');setSkuId('')

  }

  const submit = async (event: FormEvent<HTMLFormElement>) => {

    event.preventDefault()

    setValidation(undefined)

    try {

      const body = {

        customer_id: positiveId(customerId),

        items: items.map((line) => ({ product_id: line.product.id, sku_id: line.sku?.id, quantity: line.quantity })),

      }

      if (!body.items.length) throw new Error('请至少添加一件商品。')

      if (items.some((line) => !Number.isSafeInteger(line.quantity) || line.quantity <= 0))

        throw new Error('商品数量必须为正整数。')

      const result = await mutation.run(() => api.createOrder(shop, body, key.get(body)))

      if (result.ok) {

        key.reset()

        onDone(result.value?.id)

      }

    } catch (error) {

      setValidation(error)

    }

  }

  return (

    <form className="business-form" onSubmit={submit}>

      <div className="form-grid">

        <label>

          搜索客户

          <Input

            placeholder="姓名或手机号"

            value={customerKeyword}

            onChange={(e) => {

              setCustomerKeyword(e.target.value)

              setCustomerId('')

            }}

          />

        </label>

        <label>

          选择客户

          <select required value={customerId} onChange={(e) => setCustomerId(e.target.value)}>

            <option value="">请选择客户</option>

            {customers.data?.data.map((c) => (

              <option key={c.id} value={c.id}>

                {c.name} · #{c.id}

              </option>

            ))}

          </select>

        </label>

      </div>

      <ErrorNotice error={customers.error} retry={customers.reload} />

      <div className="form-grid">

        <label>

          搜索商品

          <Input

            placeholder="商品名称"

            value={productKeyword}

            onChange={(e) => {

              setProductKeyword(e.target.value)

              setProductId(''); setSkuId('')

            }}

          />

        </label>

        <label>

          选择商品

          <select value={productId} aria-label="选择商品" onChange={(e) => {setProductId(e.target.value);setSkuId('')}}>

            <option value="">请选择商品</option>

            {products.data?.data.map((p) => (

              <option key={p.id} value={p.id}>

                {p.title} · {money(p.price)} · 库存 {p.stock}

              </option>

            ))}

          </select>

        </label>

      </div>

      <ErrorNotice error={products.error} retry={products.reload} />

      {selected.data && <MerchandiseLabel title={selected.data.title}/>}

      {selected.data?.has_variants&&<label>选择颜色尺码<select aria-label="选择颜色尺码" value={skuId} onChange={e=>setSkuId(e.target.value)}><option value="">请选择规格</option>{selected.data.skus?.map(s=><option key={s.id} value={s.id} disabled={s.stock===0}>{s.color} / {s.size} · 库存 {s.stock}{s.stock===0?'（缺货）':''}</option>)}</select></label>}

      <ErrorNotice error={selected.error} retry={selected.reload}/>

      <p className="form-hint">选择器显示当前搜索的前 20 条结果，可继续输入关键词缩小范围。</p>

      <Button variant="outline" disabled={!productId || selected.loading || !selected.data || (selected.data.has_variants && !skuId)} onClick={add}>

        <Plus />

        添加商品

      </Button>

      <div className="order-lines">

        {items.map((line) => (

          <div key={`${line.product.id}:${line.sku?.id??0}`}>

            <span>

              <MerchandiseLabel title={line.product.title}><strong>{line.product.title}{line.sku?` · ${line.sku.color} / ${line.sku.size}`: ''}</strong></MerchandiseLabel>

              <small>

                {money(line.product.price)} / 件 · 当前库存 {line.sku?.stock??line.product.stock}

              </small>

            </span>

            <Input

              aria-label={`${line.product.title}${line.sku?line.sku.color+line.sku.size:''}数量`}

              type="number"

              required

              min="1"

              step="1"

              value={line.quantity}

              onChange={(e) =>

                setItems((previous) =>

                  previous.map((item) =>

                    item.product.id === line.product.id && item.sku?.id === line.sku?.id

                      ? { ...item, quantity: Number(e.target.value) }

                      : item,

                  ),

                )

              }

            />

            <Button

              variant="ghost"

              size="icon"

              aria-label={`移除${line.product.title}${line.sku ? line.sku.color + line.sku.size : ''}`}

              onClick={() =>

                setItems((previous) =>

                  previous.filter((item) => item.product.id !== line.product.id || item.sku?.id !== line.sku?.id),

                )

              }

            >

              <Trash2 />

            </Button>

          </div>

        ))}

      </div>

      <p className="form-hint">

        参考合计：{money(items.reduce((sum, line) => sum + line.product.price * line.quantity, 0))}

        ；最终金额由服务端计算。

      </p>

      <ErrorNotice error={validation || mutation.error} />

      <div className="form-actions">

        <SubmitButton pending={mutation.pending}>提交订单</SubmitButton>

      </div>

    </form>

  )

}

function OrderDetail({ id }: { id: number }) {

  const shop = useConnectionStore((s) => s.shopId)

  const [tab, setTab] = useState('items')

  const order = useApiResource(

    useCallback((signal: AbortSignal) => api.order(shop, id, signal), [shop, id]),

  )

  return (

    <ResourceView resource={order}>

      {(o) => (

        <>

          <dl className="detail-grid">

            <dt>客户</dt>

            <dd>{o.customer?.name || `#${o.customer_id}`}</dd>

            <dt>订单金额</dt>

            <dd>{money(o.total_price)}</dd>

            <dt>当前状态</dt>

            <dd><StatusBadge domain="order" status={o.status} /></dd>

            <dt>完成时间</dt>

            <dd>{dateTime(o.completed_at)}</dd>

          </dl>

          <OrderStatusForm key={o.status} order={o} />

          <div className="business-tabs">

            {[

              ['items', '商品明细'],

              ['cost', '成本与毛利'],

              ['reviews', '订单评价'],

              ['refunds', '退款记录'],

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

          {tab === 'items' ? (

            Array.isArray(o.items) ? (

              <DataTable

                rows={o.items}

                rowKey={(item, index) => item.id || `${item.product_id}-${index}`}

                columns={[

                  { key: 'title', label: '下单商品名称', image: item => item.product_title, render: (item) => item.product_title },

                  { key: 'spec', label: '成交规格', render: (item) => item.sku_id ? `${item.color} / ${item.size} · SKU #${item.sku_id}` : '未分规格' },

                  { key: 'unit', label: '成交单价', render: (item) => money(item.unit_price) },

                  { key: 'quantity', label: '数量', render: (item) => item.quantity },

                  { key: 'cost', label: '原始销售成本', render: (item) => costMoney(item.cost_snapshot?.sales_cost) },

                  {

                    key: 'sum',

                    label: '明细金额',

                    render: (item) => money(item.unit_price * item.quantity),

                  },

                ]}

              />

            ) : (

              <ErrorNotice error={new Error('订单详情未返回商品明细。')} />

            )

          ) : tab === 'cost' ? (

            <OrderCostSection id={id} orderStatus={o.status}/>

          ) : tab === 'reviews' ? (

            <OrderReviews orderId={id} />

          ) : (

            <OrderRefunds order={o} />

          )}

        </>

      )}

    </ResourceView>

  )

}

function OrderStatusForm({ order }: { order: Order }) {
  const shop = useConnectionStore((s) => s.shopId)
  const [status, setStatus] = useState<OrderStatus>(order.status)
  const mutation = useApiMutation()
  const transitions: Partial<Record<OrderStatus, OrderStatus[]>> = {
    pending: ['processing', 'waiting_payment', 'canceled', 'failed'],
    waiting_payment: ['processing', 'canceled', 'failed'],
    processing: ['shipped', 'canceled', 'failed'],
    shipped: ['delivered'],
  }
  const allowed = transitions[order.status] ?? []
  const choices = [order.status, ...allowed.filter(value => !order.allowed_statuses || order.allowed_statuses.includes(value))]

  if (order.status === 'delivered') return (
    <div className="business-form">
      <p className="form-hint">商品已送到，等待用户确认收货。确认后订单才会变为已完成，并记录完成时间、确认销售成本与毛利。</p>
      <div className="form-actions">
        <Button disabled={mutation.pending} onClick={() => mutation.run(() => api.updateOrder(shop, order.id, 'completed'))}>
          {mutation.pending ? '正在确认…' : '确认收货'}
        </Button>
      </div>
      <ErrorNotice error={mutation.error} />
    </div>
  )
  if (choices.length === 1) return null

  return (
    <form className="business-form" onSubmit={async event => {
      event.preventDefault()
      await mutation.run(() => api.updateOrder(shop, order.id, status))
    }}>
      <p className="form-hint">待付款 → 已付款待发货 → 已发货 → 已送到 → 用户确认收货 → 已完成。登记已付款表示已核实收款。</p>
      <div className="inline-form">
        <label>更新状态
          <select value={status} onChange={event => setStatus(event.target.value as OrderStatus)}>
            {choices.map(value => <option key={value} value={value}>{orderStatuses[value]}</option>)}
          </select>
        </label>
        <Button type="submit" disabled={status === order.status || mutation.pending}>
          {status === 'processing' && status !== order.status ? '登记已付款' : status === 'delivered' ? '登记已送到' : '更新订单状态'}
        </Button>
      </div>
      <ErrorNotice error={mutation.error} />
    </form>
  )
}
