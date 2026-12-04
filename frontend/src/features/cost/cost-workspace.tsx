import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { useCallback } from 'react'
import { api } from '@/api/business'
import { BusinessCard, ResourceView } from '@/components/business/common'
import { useApiResource } from '@/hooks/use-api-resource'
import { useListParams } from '@/lib/business-helpers'
import { useConnectionStore } from '@/stores/connection-store'
import { InventoryCostSection } from './inventory-cost'

export function CostWorkspace() {
  const shop = useConnectionStore(s => s.shopId)
  const {params, update} = useListParams()
  const id = Number(params.get('product_id')) || 0
  const products = useApiResource(useCallback(signal => api.products(shop, {page: 1, page_size: 100}, signal), [shop]))
  const selected = useApiResource(useCallback(signal => id > 0 ? api.product(shop, id, signal) : Promise.resolve(null), [shop, id]))
  return <BusinessCard><h2 className="section-title">商品成本与毛利</h2><label>选择成本分析商品<select aria-label="成本分析商品" value={id || ''} onChange={e => update({product_id: e.target.value, page: 1})}><option value="">请选择商品</option>{products.data?.data.map(p => <option value={p.id} key={p.id}>{p.title} · #{p.id}</option>)}{selected.data && !products.data?.data.some(p => p.id === id) && <option value={id}>{selected.data.title} · #{id}</option>}</select></label>
    {id > 0 ? <ResourceView resource={selected}>{p => p && <><MerchandiseLabel title={p.title}/><InventoryCostSection key={`${shop}:${id}`} product={p}/></>}</ResourceView> : <p className="form-hint">选择商品后查看各规格成本、来源批次和成交毛利。</p>}
  </BusinessCard>
}
