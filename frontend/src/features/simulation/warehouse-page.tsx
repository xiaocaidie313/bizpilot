import { useCallback, useState } from 'react'
import type { FormEvent } from 'react'
import { CheckCircle2, LoaderCircle, Warehouse } from 'lucide-react'
import { api } from '@/api/business'
import type { Adjustment } from '@/api/types'
import { ErrorNotice, PageHeader, Pager, ResourceView } from '@/components/business/common'
import { MerchandiseImage } from '@/components/business/merchandise-image'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useApiMutation, useApiResource, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'

const operations = { restock: '补货入库', damage: '损耗出库', stocktake: '库存盘点' } as const
type Operation = keyof typeof operations

export function WarehouseSimulationPage() {
  const shop = useConnectionStore(s => s.shopId)
  const apiBase = useConnectionStore(s => s.apiBase)
  return <WarehouseForm key={`${apiBase}:${shop}`} shop={shop} />
}

function WarehouseForm({ shop }: { shop: number }) {
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const [productId, setProductId] = useState<number | null>(null)
  const [skuId, setSkuId] = useState<number | null>(null)
  const [operation, setOperation] = useState<Operation>('restock')
  const [quantity, setQuantity] = useState(1)
  const [note, setNote] = useState('')
  const [validation, setValidation] = useState<unknown>()
  const [result, setResult] = useState<Adjustment>()
  const mutation = useApiMutation()
  const key = useIdempotencyKey()
  const products = useApiResource(useCallback((signal: AbortSignal) =>
    api.products(shop, { keyword, page, page_size: 20 }, signal), [shop, keyword, page]))
  const selected = useApiResource(useCallback((signal: AbortSignal) =>
    productId ? api.product(shop, productId, signal) : Promise.resolve(null), [shop, productId]))
  const product = selected.data
  const sku = product?.skus?.find(s => s.id === skuId)
  const ready = !!product && (!product.has_variants || !!sku)
  const stock = product?.has_variants ? sku?.stock ?? 0 : product?.stock ?? 0
  const delta = operation === 'stocktake' ? quantity - stock : operation === 'damage' ? -quantity : quantity
  const valid = ready && Number.isSafeInteger(quantity) && quantity >= (operation === 'stocktake' ? 0 : 1)
    && Math.abs(delta) <= 100000000 && delta !== 0 && stock + delta >= 0

  function resetResult() { setResult(undefined); setValidation(undefined) }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (mutation.pending || result) return
    setValidation(undefined)
    if (!valid || !product) {
      setValidation(new Error('请选择商品和规格，填写有效数量；出库数量不能超过当前库存。'))
      return
    }
    const body = { product_id: product.id, sku_id: product.has_variants ? sku!.id : undefined,
      quantity_delta: delta, reason: operation, note: `仓库模拟 · ${operations[operation]}${note.trim() ? `：${note.trim()}` : ''}` }
    const response = await mutation.run(() => api.adjust(shop, body, key.get(body)))
    if (response.ok) { setResult(response.value); key.reset() }
  }

  return <div className="page-content business-page simulated-purchase-page warehouse-simulation-page">
    <PageHeader title="仓库模拟" description="选择商品和规格，模拟入库、损耗出库或库存盘点。" />
    {!result && <form onSubmit={submit}>
      <fieldset className="purchase-layout" disabled={mutation.pending || !!result}>
        <Card>
          <CardHeader><CardTitle><h2>仓库操作</h2></CardTitle><CardDescription>按具体商品和颜色尺码记录库存变动。</CardDescription></CardHeader>
          <CardContent className="flex flex-col gap-5">
            <FieldGroup>
              <Field><FieldLabel htmlFor="warehouse-search">搜索商品</FieldLabel><Input id="warehouse-search" placeholder="输入商品名称" value={keyword} onChange={e => { setKeyword(e.target.value); setPage(1) }} /></Field>
              <Field>
                <FieldLabel htmlFor="warehouse-product">选择商品</FieldLabel>
                <ResourceView resource={products}>{data => data.data.length ? <>
                  <Select value={productId} onValueChange={id => { setProductId(id); setSkuId(null); resetResult() }}>
                    <SelectTrigger id="warehouse-product" className="w-full"><SelectValue placeholder="请选择商品">{product?.title}</SelectValue></SelectTrigger>
                    <SelectContent alignItemWithTrigger={false}><SelectGroup>{data.data.map(p => <SelectItem key={p.id} value={p.id}>{p.title} · 库存 {p.stock}</SelectItem>)}</SelectGroup></SelectContent>
                  </Select>
                  <Pager pagination={data.pagination} onPage={setPage} />
                </> : <FieldDescription>没有找到商品，请更换关键词或先添加商品。</FieldDescription>}</ResourceView>
              </Field>
            </FieldGroup>
            {productId && <ResourceView resource={selected}>{p => p && <>
              <div className="purchase-product-preview"><MerchandiseImage title={p.title} /><div><strong>{p.title}</strong><p>整款库存 {p.stock} 件</p></div></div>
              {p.has_variants && <FieldGroup><Field>
                <FieldLabel htmlFor="warehouse-sku">颜色 / 尺码</FieldLabel>
                <Select value={skuId} onValueChange={id => { setSkuId(id); resetResult() }}>
                  <SelectTrigger id="warehouse-sku" className="w-full"><SelectValue placeholder="请选择颜色和尺码">{sku ? `${sku.color} / ${sku.size}` : undefined}</SelectValue></SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}><SelectGroup>{p.skus?.map(s => <SelectItem key={s.id} value={s.id}>{s.color} / {s.size} · 库存 {s.stock}</SelectItem>)}</SelectGroup></SelectContent>
                </Select>
              </Field></FieldGroup>}
            </>}</ResourceView>}
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="warehouse-operation">操作类型</FieldLabel>
                <Select value={operation} onValueChange={value => { if (value) { setOperation(value); setQuantity(1); resetResult() } }}>
                  <SelectTrigger id="warehouse-operation" className="w-full"><SelectValue>{operations[operation]}</SelectValue></SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}><SelectGroup>{Object.entries(operations).map(([value, label]) => <SelectItem key={value} value={value}>{label}</SelectItem>)}</SelectGroup></SelectContent>
                </Select>
              </Field>
              <Field>
                <FieldLabel htmlFor="warehouse-quantity">{operation === 'stocktake' ? '盘点后实际库存' : '操作数量'}</FieldLabel>
                <Input id="warehouse-quantity" type="number" min={operation === 'stocktake' ? 0 : 1} max={operation === 'damage' && ready ? stock : 100000000} step={1} required value={Number.isNaN(quantity) ? '' : quantity} onChange={e => { setQuantity(e.target.value === '' ? NaN : Number(e.target.value)); resetResult() }} />
                <FieldDescription>{operation === 'stocktake' ? '填写实盘数量，系统按与当前库存的差额调整。' : operation === 'damage' ? '记录损耗出库，数量不能超过当前规格库存。' : '增加库存；此处不登记采购付款或已知采购成本。'}</FieldDescription>
              </Field>
              <Field><FieldLabel htmlFor="warehouse-note">备注（选填）</FieldLabel><Textarea id="warehouse-note" maxLength={400} placeholder="记录本次模拟操作的原因" value={note} onChange={e => setNote(e.target.value)} /></Field>
            </FieldGroup>
          </CardContent>
        </Card>
        <Card className="purchase-summary">
          <CardHeader><CardTitle><h2>本次库存变动</h2></CardTitle><CardDescription>{operations[operation]}</CardDescription></CardHeader>
          <CardContent className="flex flex-col gap-5">
            <dl className="purchase-summary-details">
              <div><dt>当前库存</dt><dd>{ready ? `${stock} 件` : '尚未选择'}</dd></div>
              <div><dt>库存变化</dt><dd>{ready && Number.isSafeInteger(quantity) ? `${delta > 0 ? '+' : ''}${delta} 件` : '—'}</dd></div>
              <div><dt>操作后库存</dt><dd>{ready && Number.isSafeInteger(quantity) ? `${stock + delta} 件` : '—'}</dd></div>
            </dl>
            <ErrorNotice error={validation || mutation.error} />
            <Button type="submit" disabled={!valid || mutation.pending || !!result}>{mutation.pending ? <LoaderCircle className="animate-spin" data-icon="inline-start" /> : <Warehouse data-icon="inline-start" />}{mutation.pending ? '正在提交…' : '执行仓库模拟'}</Button>
            <p className="purchase-note">操作会更新当前店铺的库存并生成库存流水，不会产生销售订单。缺少采购成本的入库按未知成本记录。</p>
          </CardContent>
        </Card>
      </fieldset>
    </form>}
    {result && <Card className="warehouse-simulation-result">
      <CardHeader><CardTitle><h2><CheckCircle2 aria-hidden="true" />仓库模拟完成</h2></CardTitle><CardDescription>库存流水 #{result.id} · 变动 {result.quantity_delta > 0 ? '+' : ''}{result.quantity_delta} 件 · {result.sku_stock_after != null ? '规格' : '商品'}库存 {result.sku_stock_after ?? result.stock_after ?? '已更新'}</CardDescription></CardHeader>
      <CardContent><Button type="button" variant="outline" onClick={() => { setResult(undefined); setQuantity(1); setNote('') }}>继续仓库模拟</Button></CardContent>
    </Card>}
  </div>
}
