import { useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '@/api/business'
import type { Product, SKUInput } from '@/api/types'
import { DataTable, ErrorNotice, SubmitButton } from '@/components/business/common'
import { useApiMutation, useIdempotencyKey } from '@/hooks/use-api-resource'
import { useConnectionStore } from '@/stores/connection-store'
import { SKUFields } from './sku-fields'

export function SKUDetail({ product }: { product: Product }) {
  const shop = useConnectionStore(s=>s.shopId)
  const [rows,setRows]=useState<SKUInput[]>([{color:'',size:'',stock:0}])
  const [validation,setValidation]=useState<unknown>()
  const mutation=useApiMutation()
  const key=useIdempotencyKey()
  if(!product.has_variants) return <p className="form-hint">此商品尚未跟踪颜色与尺码，不能据此判断断码。多规格款式请在新增商品时建档。</p>
  const summary=product.sku_stock_summary
  const submit=async(event:FormEvent<HTMLFormElement>)=>{
    event.preventDefault();setValidation(undefined)
    try {
      // Add one registered specification per atomic REST mutation.
      const body=rows[0]
      const result=await mutation.run(()=>api.createSKU(shop,product.id,body,key.get(body)))
      if(result.ok){key.reset();setRows([{color:'',size:'',stock:0}])}
    }catch(error){setValidation(error)}
  }
  return <div className="business-form">
    <h3 className="section-title">颜色 / 尺码库存</h3>
    <p className="form-hint">已建档 {summary?.registered_count??0} 个规格，其中 {summary?.out_of_stock_count??0} 个零库存。{summary?.state==='partial_out_of_stock'?'部分已建档规格缺货。':summary?.state==='all_out_of_stock'?'整款已建档规格均缺货。':''}未建档规格保持未知。</p>
    <DataTable rows={product.skus??[]} rowKey={s=>s.id} columns={[
      {key:'id',label:'SKU',render:s=>`#${s.id}`}, {key:'color',label:'颜色',render:s=>s.color}, {key:'size',label:'尺码',render:s=>s.size}, {key:'stock',label:'库存',render:s=><span className={s.stock===0?'warning-text':''}>{s.stock}{s.stock===0?' · 缺货':''}</span>},
    ]}/>
    <details><summary className="text-link">补充一个销售规格</summary>
      <form className="business-form" onSubmit={submit}>
        <SKUFields rows={rows} onChange={setRows} maxRows={1}/>
        <p className="form-hint">这里每次保存一个新规格；现有规格的库存通过“调整库存”登记。</p>
        <ErrorNotice error={validation||mutation.error}/>
        <SubmitButton pending={mutation.pending}>保存新增规格</SubmitButton>
      </form>
    </details>
  </div>
}
