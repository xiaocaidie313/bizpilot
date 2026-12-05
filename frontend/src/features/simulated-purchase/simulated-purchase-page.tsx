import { useCallback, useState } from 'react'
import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { CheckCircle2, LoaderCircle, Plus, ShoppingCart, Trash2 } from 'lucide-react'
import { api } from '@/api/business'
import type { Customer, Order, Product, ProductSKU } from '@/api/types'
import { ErrorNotice, PageHeader, Pager, ResourceView } from '@/components/business/common'
import { MerchandiseImage } from '@/components/business/merchandise-image'
import { StatusBadge } from '@/components/business/status-badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { money } from '@/lib/format'

interface Line { product: Product; sku?: ProductSKU; quantity: number }
const lineKey = (line: Line) => `${line.product.id}:${line.sku?.id ?? 0}`
const stockOf = (line: Line) => line.sku?.stock ?? line.product.stock

export function SimulatedPurchasePage() {
  const shop = useConnectionStore(s => s.shopId)
  const apiBase = useConnectionStore(s => s.apiBase)
  // Changing connections must never carry a buyer or basket into another store.
  return <PurchaseForm key={`${apiBase}:${shop}`} shop={shop} />
}

function PurchaseForm({ shop }: { shop: number }) {
  const [customerSearch, setCustomerSearch] = useState('')
  const [customerPage, setCustomerPage] = useState(1)
  const [buyer, setBuyer] = useState<Customer>()
  const [productSearch, setProductSearch] = useState('')
  const [productPage, setProductPage] = useState(1)
  const [productId, setProductId] = useState<number | null>(null)
  const [skuId, setSkuId] = useState<number | null>(null)
  const [quantity, setQuantity] = useState(1)
  const [lines, setLines] = useState<Line[]>([])
  const [validation, setValidation] = useState<unknown>()
  const [receipt, setReceipt] = useState<Order>()
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const customers = useApiResource(useCallback((signal: AbortSignal) =>
    api.customers(shop, { keyword: customerSearch, page: customerPage, page_size: 20 }, signal),
  [shop, customerSearch, customerPage]))
  const products = useApiResource(useCallback((signal: AbortSignal) =>
    api.products(shop, { keyword: productSearch, page: productPage, page_size: 20 }, signal),
  [shop, productSearch, productPage]))
  const selected = useApiResource(useCallback((signal: AbortSignal) =>
    productId ? api.product(shop, productId, signal) : Promise.resolve(null), [shop, productId]))
  const product = selected.data
  const sku = product?.skus?.find(s => s.id === skuId)
  const available = product ? (product.has_variants ? sku?.stock ?? 0 : product.stock) : 0
  const units = lines.reduce((sum, line) => sum + line.quantity, 0)
  const total = lines.reduce((sum, line) => sum + line.product.price * line.quantity, 0)
  const validLines = lines.length > 0 && lines.every(line =>
    Number.isSafeInteger(line.quantity) && line.quantity > 0 && line.quantity <= stockOf(line))

  function add() {
    setValidation(undefined)
    if (!product || (product.has_variants && !sku)) return
    const line = { product, sku: product.has_variants ? sku : undefined, quantity }
    const previous = lines.find(item => lineKey(item) === lineKey(line))
    if (!Number.isSafeInteger(quantity) || quantity < 1 || quantity + (previous?.quantity ?? 0) > available) {
      setValidation(new Error('购买数量须为正整数，且清单中的累计数量不能超过库存。'))
      return
    }
    if (!previous && lines.length >= 100) {
      setValidation(new Error('每次购买最多支持 100 条商品规格。'))
      return
    }
    setLines(items => previous
      ? items.map(item => lineKey(item) === lineKey(line) ? { ...line, quantity: item.quantity + quantity } : item)
      : [...items, line])
    setQuantity(1)
  }

  async function purchase(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (mutation.pending || receipt) return
    setValidation(undefined)
    if (!buyer || !validLines) {
      setValidation(new Error('请选择购买者，并检查商品清单和数量。'))
      return
    }
    const body = {
      customer_id: buyer.id,
      status: 'completed' as const,
      items: lines.map(line => ({ product_id: line.product.id, sku_id: line.sku?.id, quantity: line.quantity })),
    }
    const result = await mutation.run(() => api.createOrder(shop, body, key.get(body)))
    if (result.ok) {
      setReceipt(result.value)
      key.reset()
    }
  }

  return <div className="page-content business-page simulated-purchase-page">
    <PageHeader title="购买模拟" description="选择购买者和商品，模拟完成一笔店铺交易。" />
    {receipt ? <Card className="purchase-receipt">
      <CardHeader>
        <CheckCircle2 className="purchase-receipt-icon" aria-hidden="true" />
        <CardTitle><h2>购买成功</h2></CardTitle>
        <CardDescription>订单已生成，库存与销售数据已更新。</CardDescription>
      </CardHeader>
      <CardContent>
        <dl className="purchase-receipt-details" role="status">
          <div><dt>订单编号</dt><dd>#{receipt.id}</dd></div>
          <div><dt>购买者</dt><dd>{buyer?.name}</dd></div>
          <div><dt>订单金额</dt><dd>{money(receipt.total_price)}</dd></div>
          <div><dt>订单状态</dt><dd><StatusBadge domain="order" status={receipt.status} /></dd></div>
        </dl>
      </CardContent>
      <CardFooter className="purchase-receipt-actions">
        <Button nativeButton={false} render={<Link to={`/orders?order_id=${receipt.id}`} />}>查看订单</Button>
        <Button variant="outline" onClick={() => { setReceipt(undefined); setLines([]); setProductId(null); setSkuId(null); setQuantity(1) }}>继续模拟购买</Button>
      </CardFooter>
    </Card> : <form onSubmit={purchase}>
      <fieldset disabled={mutation.pending} className="purchase-layout">
        <div className="purchase-fields">
          <Card>
            <CardHeader>
              <CardTitle><h2><span className="purchase-step">01</span>购买者信息</h2></CardTitle>
              <CardDescription>从当前店铺的客户中选择一位购买者。</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="buyer-search">搜索购买者</FieldLabel>
                  <Input id="buyer-search" placeholder="输入姓名或手机号" value={customerSearch} onChange={e => { setCustomerSearch(e.target.value); setCustomerPage(1) }} />
                </Field>
                <Field>
                  <FieldLabel htmlFor="purchase-buyer">选择购买者</FieldLabel>
                  <ResourceView resource={customers}>{result => result.data.length ? <>
                    <Select value={buyer?.id ?? null} onValueChange={id => setBuyer(result.data.find(c => c.id === id))}>
                      <SelectTrigger id="purchase-buyer" className="w-full"><SelectValue placeholder="请选择购买者">{buyer ? `${buyer.name} · ${buyer.phone || `#${buyer.id}`}` : undefined}</SelectValue></SelectTrigger>
                      <SelectContent alignItemWithTrigger={false}><SelectGroup>{result.data.map(c =>
                        <SelectItem key={c.id} value={c.id}>{c.name} · {c.phone || `#${c.id}`}</SelectItem>)}</SelectGroup></SelectContent>
                    </Select>
                    <Pager pagination={result.pagination} onPage={setCustomerPage} />
                  </> : <FieldDescription>没有找到购买者，请更换关键词，或先在客户洞察中新增客户。</FieldDescription>}</ResourceView>
                </Field>
              </FieldGroup>
              {buyer && <dl className="purchase-buyer-details">
                <div><dt>姓名</dt><dd>{buyer.name}</dd></div>
                <div><dt>手机号</dt><dd>{buyer.phone || '未填写'}</dd></div>
                <div><dt>邮箱</dt><dd>{buyer.email || '未填写'}</dd></div>
                <div><dt>地址</dt><dd>{buyer.address || '未填写'}</dd></div>
              </dl>}
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle><h2><span className="purchase-step">02</span>购买商品</h2></CardTitle>
              <CardDescription>支持多件商品；服装商品请选择具体颜色和尺码。</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="purchase-product-search">搜索商品</FieldLabel>
                  <Input id="purchase-product-search" placeholder="输入商品名称" value={productSearch} onChange={e => { setProductSearch(e.target.value); setProductPage(1) }} />
                </Field>
                <Field>
                  <FieldLabel htmlFor="purchase-product">选择商品</FieldLabel>
                  <ResourceView resource={products}>{result => result.data.length ? <>
                    <Select value={productId} onValueChange={id => { setProductId(id); setSkuId(null); setQuantity(1); setValidation(undefined) }}>
                      <SelectTrigger id="purchase-product" className="w-full"><SelectValue placeholder="请选择商品">{product?.title}</SelectValue></SelectTrigger>
                      <SelectContent alignItemWithTrigger={false}><SelectGroup>{result.data.map(p =>
                        <SelectItem key={p.id} value={p.id} disabled={p.stock <= 0}>{p.title} · {money(p.price)} · 库存 {p.stock}</SelectItem>)}</SelectGroup></SelectContent>
                    </Select>
                    <Pager pagination={result.pagination} onPage={setProductPage} />
                  </> : <FieldDescription>没有找到商品，请更换关键词，或先在商品与库存中添加商品。</FieldDescription>}</ResourceView>
                </Field>
              </FieldGroup>
              {productId && <ResourceView resource={selected}>{p => p && <>
                <div className="purchase-product-preview"><MerchandiseImage title={p.title} /><div><strong>{p.title}</strong><p>{money(p.price)} / 件</p></div></div>
                <FieldGroup className="purchase-product-options">
                  {p.has_variants && <Field>
                    <FieldLabel htmlFor="purchase-sku">颜色 / 尺码</FieldLabel>
                    <Select value={skuId} onValueChange={id => { setSkuId(id); setQuantity(1) }}>
                      <SelectTrigger id="purchase-sku" className="w-full"><SelectValue placeholder="请选择颜色和尺码">{sku ? `${sku.color} / ${sku.size}` : undefined}</SelectValue></SelectTrigger>
                      <SelectContent alignItemWithTrigger={false}><SelectGroup>{p.skus?.map(s =>
                        <SelectItem key={s.id} value={s.id} disabled={s.stock <= 0}>{s.color} / {s.size} · 库存 {s.stock}{s.stock <= 0 ? '（缺货）' : ''}</SelectItem>)}</SelectGroup></SelectContent>
                    </Select>
                  </Field>}
                  <Field>
                    <FieldLabel htmlFor="purchase-quantity">购买数量</FieldLabel>
                    <Input id="purchase-quantity" type="number" min={1} max={available || undefined} step={1} value={quantity || ''} onChange={e => setQuantity(Number(e.target.value))} />
                    <FieldDescription>{p.has_variants && !sku ? '请先选择规格' : `当前可购 ${available} 件`}</FieldDescription>
                  </Field>
                </FieldGroup>
                <Button type="button" variant="outline" disabled={!available || !Number.isSafeInteger(quantity) || quantity < 1 || quantity > available} onClick={add}><Plus data-icon="inline-start" />加入购买清单</Button>
              </>}</ResourceView>}
              <Separator />
              <h3 className="purchase-list-heading">购买清单 <span>{lines.length} 项</span></h3>
              {!lines.length ? <p className="purchase-empty">选择商品后加入清单，即可在这里调整数量。</p> : <ul className="purchase-lines">
                {lines.map(line => <li key={lineKey(line)}>
                  <MerchandiseImage title={line.product.title} />
                  <div className="purchase-line-description"><strong>{line.product.title}</strong><small>{line.sku ? `${line.sku.color} / ${line.sku.size}` : '标准规格'} · {money(line.product.price)} / 件</small></div>
                  <Input aria-label={`${line.product.title}${line.sku ? ` ${line.sku.color} ${line.sku.size}` : ''}数量`} type="number" min={1} max={stockOf(line)} step={1} required value={line.quantity || ''} aria-invalid={!Number.isSafeInteger(line.quantity) || line.quantity < 1 || line.quantity > stockOf(line)} onChange={e => setLines(items => items.map(item => lineKey(item) === lineKey(line) ? { ...item, quantity: Number(e.target.value) } : item))} />
                  <strong className="purchase-line-total">{money(line.quantity * line.product.price)}</strong>
                  <Button type="button" size="icon" variant="ghost" aria-label={`移除${line.product.title}${line.sku ? ` ${line.sku.color} ${line.sku.size}` : ''}`} onClick={() => setLines(items => items.filter(item => lineKey(item) !== lineKey(line)))}><Trash2 /></Button>
                </li>)}
              </ul>}
            </CardContent>
          </Card>
        </div>
        <Card className="purchase-summary">
          <CardHeader><CardTitle><h2>本次购买</h2></CardTitle><CardDescription>核对购买信息后提交。</CardDescription></CardHeader>
          <CardContent className="flex flex-col gap-5">
            <dl className="purchase-summary-details">
              <div><dt>购买者</dt><dd>{buyer?.name || '尚未选择'}</dd></div>
              <div><dt>商品数量</dt><dd>{units} 件 / {lines.length} 项</dd></div>
            </dl>
            <Separator />
            <div className="purchase-total"><span>合计金额</span><strong>{money(total)}</strong><small>最终金额以提交时的商品价格为准。</small></div>
            <ErrorNotice error={validation || mutation.error} />
            <Button type="submit" disabled={!buyer || !validLines || mutation.pending}>
              {mutation.pending ? <LoaderCircle className="animate-spin" data-icon="inline-start" /> : <ShoppingCart data-icon="inline-start" />}{mutation.pending ? '正在购买…' : '购买'}
            </Button>
            <p className="purchase-note">模拟购买会生成已完成订单，扣减当前店铺库存并计入销售统计，不会发起真实支付。</p>
          </CardContent>
        </Card>
      </fieldset>
    </form>}
  </div>
}
