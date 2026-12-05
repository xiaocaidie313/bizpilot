import { usePageContext } from '@/hooks/use-page-context'
import { MerchandiseImage } from '@/components/business/merchandise-image'
import { formStrings, useListParams } from '@/lib/business-helpers'
import { useCallback, useMemo, useState, useEffect, useRef } from 'react'
import type { FormEvent } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import { api } from '@/api/business'
import type { Adjustment, Product, ProductInput, SKUInput, Query } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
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
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { dateTime, money, positiveId, toCents } from '@/lib/format'
import { InventorySignals } from '@/features/inventory/inventory-signals'
import { SKUFields } from './sku-fields'
import { SKUDetail } from './sku-detail'
import { ProductMetricsWorkspace } from './product-metrics'
import { usePageContextStore } from '@/stores/page-context-store'
import { prepareInventoryInvestigation } from '@/features/chat/inventory-investigation'
import { InventoryCostSection } from '@/features/cost/inventory-cost'
import { CostWorkspace } from '@/features/cost/cost-workspace'
import { costMoney } from '@/lib/costs'
import './product-location.css'

export function ProductsPage() {
  const shop = useConnectionStore((s) => s.shopId)
  const { params, page, pageSize, update } = useListParams()
  const isProductList = !['inventory', 'signals', 'metrics', 'costs'].includes(params.get('view') ?? '')
  const requestedProduct = Number(params.get('product_id'))
  const locatedProductId = isProductList && Number.isSafeInteger(requestedProduct) && requestedProduct > 0 ? requestedProduct : undefined
  const productLocation = useRef<HTMLDivElement>(null)
  const contextScope = `${shop}:/products`
  const analysisContext = usePageContextStore(s => s.contexts[contextScope])
  useEffect(() => () => usePageContextStore.getState().set(contextScope), [contextScope])
  const [editing, setEditing] = useState<Product | 'new' | null>(null)
  const [detail, setDetail] = useState<number | null>(null)
  const [adjusting, setAdjusting] = useState<Product | null>(null)
  const [validation, setValidation] = useState<unknown>()
  const query = useMemo(
    () => ({
      page,
      page_size: pageSize,
      keyword: params.get('keyword'),
      min_price: params.get('min_price'),
      max_price: params.get('max_price'),
      stock_lte: params.get('stock_lte'),
      sort: params.get('sort') || 'id',
      order: params.get('order') || 'desc',
    }),
    [params, page, pageSize],
  )
  const products = useApiResource(
    useCallback(async (signal: AbortSignal) => {
      if (locatedProductId) {
        const product = await api.product(shop, locatedProductId, signal)
        return { data: [product], pagination: { page: 1, page_size: pageSize, total: 1 } }
      }
      return api.products(shop, query, signal)
    }, [shop, query, locatedProductId, pageSize]),
  )
  useEffect(() => {
    if (!locatedProductId || products.loading) return
    const location = productLocation.current
    if (!location) return
    const target = location.querySelector<HTMLButtonElement>(`button[data-product-id="${locatedProductId}"]`)
    const frame = requestAnimationFrame(() => {
      // Scope scrolling to the workspace; keep the destination keyboard-accessible.
      ;(target ?? location).focus({ preventScroll: true })
      ;(target?.closest('tr') ?? location).scrollIntoView({ block: 'center', behavior: 'instant' })
    })
    return () => cancelAnimationFrame(frame)
  }, [locatedProductId, products.data, products.error, products.loading])
  const filters = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const data = formStrings(event)
      const min = data.min_price ? toCents(data.min_price) : undefined
      const max = data.max_price ? toCents(data.max_price) : undefined
      if (min !== undefined && max !== undefined && min > max)
        throw new Error('最低价格不能高于最高价格。')
      update({
        product_id: undefined,
        keyword: data.keyword.trim(),
        min_price: min,
        max_price: max,
        stock_lte: data.stock_lte,
        sort: data.sort,
        order: data.order,
      })
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <div className="page-content business-page">
      <PageHeader title="商品与库存" description="查询商品、维护价格，并记录每一次库存调整。">
        <Button variant="outline" onClick={() => useConnectionStore.getState().invalidate()}>
          <RefreshCw />
          刷新
        </Button>
        <Button onClick={() => setEditing('new')}>
          <Plus />
          新增商品
        </Button>
      </PageHeader>
      {analysisContext?.selected_product_id && <p className="form-hint" role="status">助手当前商品对象：#{analysisContext.selected_product_id}{analysisContext.filters?.sku_id ? ` / SKU #${analysisContext.filters.sku_id}` : ''}；可在详情关闭后继续询问此商品。<Button variant="ghost" size="sm" onClick={() => {usePageContextStore.getState().set(contextScope); if (params.get('view') === 'costs') update({product_id: undefined, sku_id: undefined})}}>清除分析对象</Button></p>}
      <div className="business-tabs">
        <button
          type="button"
          aria-pressed={!['inventory', 'signals', 'metrics', 'costs'].includes(params.get('view') ?? '')}
          onClick={() => update({ view: undefined })}
        >
          商品列表
        </button>
        <button
          type="button"
          aria-pressed={params.get('view') === 'inventory'}
          onClick={() => update({ view: 'inventory' })}
        >
          库存记录
        </button>
        <button type="button" aria-pressed={params.get('view') === 'signals'} onClick={() => update({ view: 'signals' })}>库存信号</button>
        <button type="button" aria-pressed={params.get('view') === 'metrics'} onClick={() => update({ view: 'metrics' })}>经营指标</button>
        <button type="button" aria-pressed={params.get('view') === 'costs'} onClick={() => update({ view: 'costs' })}>成本与毛利</button>
      </div>
      {params.get('view') === 'costs' ? (
        <CostWorkspace/>
      ) : params.get('view') === 'inventory' ? (
        <InventoryHistory />
      ) : params.get('view') === 'metrics' ? (
        <ProductMetricsWorkspace />
      ) : params.get('view') === 'signals' ? (
        <InventorySignals onInvestigate={prepareInventoryInvestigation} />
      ) : (
        <>
          <BusinessCard>
            <form className="filter-form" key={params.toString()} onSubmit={filters}>
              <label>
                关键词
                <Input
                  name="keyword"
                  placeholder="商品名称"
                  defaultValue={params.get('keyword') ?? ''}
                />
              </label>
              <label>
                最低价格（元）
                <Input
                  name="min_price"
                  inputMode="decimal"
                  defaultValue={
                    params.has('min_price') ? String(Number(params.get('min_price')) / 100) : ''
                  }
                />
              </label>
              <label>
                最高价格（元）
                <Input
                  name="max_price"
                  inputMode="decimal"
                  defaultValue={
                    params.has('max_price') ? String(Number(params.get('max_price')) / 100) : ''
                  }
                />
              </label>
              <label>
                库存不高于
                <Input
                  name="stock_lte"
                  type="number"
                  min="0"
                  step="1"
                  defaultValue={params.get('stock_lte') ?? ''}
                />
              </label>
              <label>
                排序
                <select name="sort" defaultValue={query.sort}>
                  <option value="id">商品编号</option>
                  <option value="price">价格</option>
                  <option value="stock">库存</option>
                  <option value="created_at">创建时间</option>
                </select>
              </label>
              <label>
                顺序
                <select name="order" defaultValue={query.order}>
                  <option value="desc">降序</option>
                  <option value="asc">升序</option>
                </select>
              </label>
              <Button type="submit">查询</Button>
              <Button
                variant="ghost"
                onClick={() =>
                  update({
                    product_id: undefined,
                    keyword: undefined,
                    min_price: undefined,
                    max_price: undefined,
                    stock_lte: undefined,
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
          <div ref={productLocation} className="product-location" data-located={locatedProductId ? 'true' : undefined} tabIndex={locatedProductId ? -1 : undefined}>
          <BusinessCard>
            {locatedProductId && <div className="product-location-banner" role="status">
              <div><strong>{products.loading ? '正在定位' : products.error ? '无法定位' : '已定位'}商品 #{locatedProductId}</strong><p>仅展示本次跳转的商品，查看全部商品可恢复完整列表。</p></div>
              <Button variant="outline" onClick={() => update({ product_id: undefined, page: 1 })}>查看全部商品</Button>
            </div>}
            <ResourceView resource={products}>
              {(result) => (
                <>
                  <DataTable
                    rows={result.data}
                    rowKey={(p) => p.id}
                    columns={[
                      { key: 'id', label: '编号', render: (p) => `#${p.id}` },
                      {
                        key: 'title',
                        label: '商品名称',
                        image: p => p.title,
                        render: (p) => (
                          <button className="text-link" data-product-id={p.id} onClick={() => { usePageContextStore.getState().set(contextScope, { ...usePageContextStore.getState().contexts[contextScope], selected_product_id: p.id }); setDetail(p.id) }}>
                            {p.title || '未提供名称'}
                          </button>
                        ),
                      },
                      { key: 'price', label: '售价', render: (p) => money(p.price) },
                      {
                        key: 'stock',
                        label: '库存',
                        render: (p) => (
                          <span className={p.stock <= 10 ? 'warning-text' : ''}>
                            {p.stock ?? '—'}
                          </span>
                        ),
                      },
                      { key: 'mode', label: '库存方式', render: (p) => p.has_variants ? '颜色 / 尺码' : '未分规格' },
                      { key: 'created', label: '创建时间', render: (p) => dateTime(p.created_at) },
                      {
                        key: 'actions',
                        label: '操作',
                        render: (p) => (
                          <div className="row-actions">
                            <Button variant="ghost" onClick={() => setEditing(p)}>
                              编辑
                            </Button>
                            <Button variant="ghost" onClick={() => setAdjusting(p)}>
                              调整库存
                            </Button>
                            <ConfirmDelete
                              label="商品"
                              action={() => api.deleteProduct(shop, p.id)}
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
          </div>
        </>
      )}
      {editing && (
        <Modal
          open
          wide
          title={editing === 'new' ? '新增服装款式' : '编辑商品'}
          onClose={() => setEditing(null)}
        >
          <ProductForm
            product={editing === 'new' ? undefined : editing}
            onDone={() => setEditing(null)}
          />
        </Modal>
      )}
      {detail !== null && (
        <Modal open wide contextual title="商品详情" onClose={() => setDetail(null)}>
          <ProductDetail id={detail} />
        </Modal>
      )}
      {adjusting && (
        <Modal open title={`调整库存 · ${adjusting.title}`} onClose={() => setAdjusting(null)}>
          <AdjustmentForm product={adjusting} onDone={() => setAdjusting(null)} />
        </Modal>
      )}
    </div>
  )
}

function ProductForm({ product, onDone }: { product?: Product; onDone: () => void }) {
  const shop=useConnectionStore(s=>s.shopId)
  const mutation=useApiMutation()
  const [validation,setValidation]=useState<unknown>()
  const [variants,setVariants]=useState(!product)
  const [rows,setRows]=useState<SKUInput[]>([{color:'',size:'',stock:0}])
  const submit=async(event:FormEvent<HTMLFormElement>)=>{
    event.preventDefault();setValidation(undefined)
    try {
      const values=formStrings(event)
      const body:ProductInput={title:values.title.trim(),description:values.description.trim(),price:toCents(values.price)}
      if(!body.title)throw new Error('请填写款式名称。')
      if(!product) {
        if(variants){body.has_variants=true;body.skus=rows}
        else {body.stock=Number(values.stock);if(!Number.isSafeInteger(body.stock)||body.stock<0)throw new Error('初始库存必须为非负整数。')}
      }
      const result=await mutation.run(()=>product?api.updateProduct(shop,product.id,{title:body.title,description:body.description,price:body.price}):api.createProduct(shop,body))
      if(result.ok)onDone()
    }catch(error){setValidation(error)}
  }
  return <form className="business-form" onSubmit={submit}>
    {product && <MerchandiseImage title={product.title} className="merchandise-preview" />}
    <label>商品名称<Input name="title" aria-label="商品名称" required maxLength={200} defaultValue={product?.title??''}/></label>
    <label>商品描述<Textarea name="description" aria-label="商品描述" defaultValue={product?.description??''}/></label>
    <label>售价（元）<Input name="price" aria-label="售价（元）" required inputMode="decimal" defaultValue={product?(product.price/100).toFixed(2):''}/></label>
    {!product&&<>
      <label>库存方式<select aria-label="库存方式" value={variants?'sku':'simple'} onChange={e=>setVariants(e.target.value==='sku')}><option value="sku">服装颜色 / 尺码规格库存</option><option value="simple">未分规格的商品库存</option></select></label>
      {variants?<SKUFields rows={rows} onChange={setRows}/>:<label>初始库存<Input name="stock" type="number" required min="0" step="1" defaultValue="0"/></label>}
    </>}
    <p className="form-hint">{product?'库存通过调整库存登记；多规格款式可在商品详情补充新规格。':'多规格款式的总库存自动汇总，各颜色尺码共用款式售价。'}</p>
    <ErrorNotice error={validation||mutation.error}/>
    <div className="form-actions"><SubmitButton pending={mutation.pending}/></div>
  </form>
}
function ProductDetail({ id }: { id: number }) {
    const shop = useConnectionStore((s) => s.shopId)
  const product = useApiResource(
    useCallback((signal: AbortSignal) => api.product(shop, id, signal), [shop, id]),
  )
  usePageContext({page:"product_detail",entity:{type:"product",id,name:product.data?.title}})
  return (
    <ResourceView resource={product}>
      {(p) => (<>
        <MerchandiseImage title={p.title} className="merchandise-hero" eager />
        <dl className="detail-grid">
          <dt>商品编号</dt>
          <dd>#{p.id}</dd>
          <dt>商品名称</dt>
          <dd>{p.title}</dd>
          <dt>售价</dt>
          <dd>{money(p.price)}</dd>
          <dt>库存</dt>
          <dd>{p.stock ?? '—'}</dd>
          <dt>描述</dt>
          <dd>{p.description || '—'}</dd>
          <dt>创建时间</dt>
          <dd>{dateTime(p.created_at)}</dd>
        </dl>
        <SKUDetail product={p}/>
        <InventoryCostSection key={p.id} product={p}/>
      </>)}
    </ResourceView>
  )
}
function AdjustmentForm({ product, onDone }: { product: Product; onDone: () => void }) {
  const shop=useConnectionStore(s=>s.shopId)
  const mutation=useApiMutation()
  const key=useIdempotencyKey()
  const [validation,setValidation]=useState<unknown>()
  const detail=useApiResource(useCallback((signal:AbortSignal)=>api.product(shop,product.id,signal),[shop,product.id]))
  const submit=async(event:FormEvent<HTMLFormElement>)=>{
    event.preventDefault();setValidation(undefined)
    try {
      const values=formStrings(event)
      const body={product_id:product.id,sku_id:product.has_variants?positiveId(values.sku_id):undefined,quantity_delta:Number(values.quantity_delta),reason:values.reason.trim(),note:values.note.trim()}
      if(!Number.isSafeInteger(body.quantity_delta)||body.quantity_delta===0)throw new Error('调整量必须为非零整数。')
      const result=await mutation.run(()=>api.adjust(shop,body,key.get(body)))
      if(result.ok){key.reset();onDone()}
    }catch(error){setValidation(error)}
  }
  return <ResourceView resource={detail}>{p=><form className="business-form" onSubmit={submit}>
    <p className="form-hint">整款库存：{p.stock}。正数增加，负数减少；规格款式必须选择实际调整的颜色尺码。</p>
    {p.has_variants&&<label>选择颜色尺码<select name="sku_id" aria-label="选择颜色尺码" required defaultValue=""><option value="">请选择规格</option>{p.skus?.map(s=><option key={s.id} value={s.id}>{s.color} / {s.size} · 库存 {s.stock} · SKU #{s.id}</option>)}</select></label>}
    <label>调整数量<Input aria-label="调整数量" name="quantity_delta" type="number" step="1" required/></label>
    <label>调整原因<select name="reason" aria-label="调整原因" required><option value="restock">补货</option><option value="stocktake">盘点</option><option value="damage">损耗</option></select></label>
    <label>备注<Textarea name="note" aria-label="备注"/></label>
    <ErrorNotice error={validation||mutation.error}/>
    <div className="form-actions"><SubmitButton pending={mutation.pending}>确认调整</SubmitButton></div>
  </form>}</ResourceView>
}
function InventoryHistory() {
  const shop = useConnectionStore((s) => s.shopId)
  const { params, page, pageSize, update } = useListParams()
  const [selected, setSelected] = useState<number | null>(null)
  const [validation, setValidation] = useState<unknown>()
  const query = useMemo<Query>(
    () => ({
      page,
      page_size: pageSize,
      product_id: params.get('product_id'),
      reason: params.get('reason'),
      start_at: params.get('start_at'),
      end_at: params.get('end_at'),
    }),
    [params, page, pageSize],
  )
  const history = useApiResource(
    useCallback((signal: AbortSignal) => api.adjustments(shop, query, signal), [shop, query]),
  )
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setValidation(undefined)
    try {
      const values = formStrings(event)
      update({
        product_id: values.product_id ? positiveId(values.product_id) : undefined,
        reason: values.reason.trim(),
      })
    } catch (error) {
      setValidation(error)
    }
  }
  return (
    <>
      <BusinessCard>
        <form className="filter-form" key={params.toString()} onSubmit={submit}>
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
            调整原因
            <Input name="reason" defaultValue={params.get('reason') ?? ''} />
          </label>
          <Button type="submit">查询记录</Button>
          <Button variant="outline" onClick={history.reload}>
            <RefreshCw />
            刷新
          </Button>
        </form>
        <ErrorNotice error={validation} />
      </BusinessCard>
      <BusinessCard>
        <ResourceView resource={history}>
          {(result) => (
            <>
              <DataTable<Adjustment>
                rows={result.data}
                rowKey={(a) => a.id}
                columns={[
                  {
                    key: 'id',
                    label: '记录编号',
                    render: (a) => (
                      <button className="text-link" onClick={() => setSelected(a.id)}>
                        #{a.id}
                      </button>
                    ),
                  },
                  { key: 'product', label: '商品 / 规格编号', render: (a) => `#${a.product_id}${a.sku_id ? ' / SKU #'+a.sku_id : ''}` },
                  {
                    key: 'delta',
                    label: '调整量',
                    render: (a) =>
                      a.quantity_delta > 0 ? `+${a.quantity_delta}` : a.quantity_delta,
                  },
                  { key: 'reason', label: '原因', render: (a) => a.reason === 'purchase_delivery' ? '采购到货' : a.reason },
                  { key: 'note', label: '备注', render: (a) => a.note || '—' },
                  { key: 'date', label: '时间', render: (a) => dateTime(a.created_at) },
                ]}
              />
              <Pager pagination={result.pagination} onPage={(page) => update({ page })} />
            </>
          )}
        </ResourceView>
      </BusinessCard>
      {selected !== null && (
        <Modal open title="库存调整详情" onClose={() => setSelected(null)}>
          <AdjustmentDetail id={selected} />
        </Modal>
      )}
    </>
  )
}
function AdjustmentDetail({ id }: { id: number }) {
  const shop = useConnectionStore((s) => s.shopId)
  const resource = useApiResource(
    useCallback((signal: AbortSignal) => api.adjustment(shop, id, signal), [shop, id]),
  )
  return (
    <ResourceView resource={resource}>
      {(a) => (
        <dl className="detail-grid">
          <dt>记录编号</dt>
          <dd>#{a.id}</dd>
          <dt>商品编号</dt>
          <dd>#{a.product_id}</dd>
          <dt>规格编号</dt>
          <dd>{a.sku_id ? `#${a.sku_id}` : '未分规格'}</dd>
          <dt>调整后规格库存</dt>
          <dd>{a.sku_stock_after ?? '—'}</dd>
          <dt>调整后整款库存</dt>
          <dd>{a.stock_after ?? '—'}</dd>
          <dt>调整量</dt>
          <dd>{a.quantity_delta}</dd>
          <dt>本次变动成本（绝对值）</dt>
          <dd>{a.cost_tracked ? costMoney(a.cost_amount) : '尚无成本记录'}</dd>
          <dt>其中未知成本件数</dt>
          <dd>{a.cost_tracked ? a.unknown_cost_quantity : '未知'}</dd>
          <dt>原因</dt>
          <dd>{a.reason === 'purchase_delivery' ? '采购到货' : a.reason}</dd>
          <dt>备注</dt>
          <dd>{a.note || '—'}</dd>
          <dt>创建时间</dt>
          <dd>{dateTime(a.created_at)}</dd>
        </dl>
      )}
    </ResourceView>
  )
}
