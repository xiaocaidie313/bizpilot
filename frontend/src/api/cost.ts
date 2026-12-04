import { dataRequest, request, shopPath } from './client'
import type { Page, Query } from './types'

export interface CostSnapshot {
  id: number; order_item_id: number; quantity: number; known_quantity: number; unknown_quantity: number
  known_cost_amount: number; sales_cost: number | null; method: string; captured_at: string
}
export interface CostAllocation {
  id: number; adjustment_id: number; batch_id: number; order_item_id: number | null
  quantity: number; unit_cost: number | null; cost_amount: number | null
}
export interface InventoryCostUnit {
  sku_id: number | null; color: string; size: string; stock: number; known_quantity: number; unknown_quantity: number
  known_inventory_cost: number; inventory_cost: number | null; latest_received_unit_cost: number | null; status: string
}
export interface InventoryCost {
  product_id: number; stock: number; known_quantity: number; unknown_quantity: number; known_inventory_cost: number
  inventory_cost: number | null; method: string; status: string; units: InventoryCostUnit[]
}
export interface CostBatch {
  id: number; product_id: number; sku_id: number | null; quantity: number; remaining_quantity: number
  unit_cost: number | null; source: string; source_id: number; purchase_order_id: number | null
  purchase_item_id: number | null; origin_batch_id: number | null; order_item_id: number | null; created_at: string
}
export interface ProfitSummary {
  product_id?: number; sku_id: number | null; sales_amount: number; refund_amount: number | null; net_sales_amount: number | null
  sales_units: number; retained_units: number; known_cost_units: number; unknown_cost_units: number; missing_item_orders: number
  known_sales_cost: number; sales_cost: number | null; gross_profit: number | null; gross_margin: number | null
  cost_coverage: number | null; order_count: number; customer_count: number; average_order_value: number | null
  status: string; missing_fields: string[]
}
export interface OrderCost {
  order_id: number; status: string; known_quantity: number; unknown_quantity: number; known_cost_amount: number
  original_sales_cost: number | null; recognized_sales_cost: number | null; net_sales_amount: number | null; gross_profit: number | null
  restocked: boolean; items: {order_item_id: number; product_id: number; sku_id: number | null; product_title: string; color: string; size: string; quantity: number; snapshot: CostSnapshot | null; allocations: CostAllocation[]}[]
}
export const costApi = {
  inventory: (shop: number, product: number, sku?: number, signal?: AbortSignal) => dataRequest<InventoryCost>(shopPath(shop, `products/${product}/inventory-cost`), {query: {sku_id: sku}, signal}),
  batches: (shop: number, product: number, query: Query, signal?: AbortSignal) => request<Page<CostBatch>>(shopPath(shop, `products/${product}/cost-batches`), {query, signal}),
  profit: (shop: number, query: Query, signal?: AbortSignal) => dataRequest<ProfitSummary>(shopPath(shop, 'analytics/profit'), {query, signal}),
  order: (shop: number, order: number, signal?: AbortSignal) => dataRequest<OrderCost>(shopPath(shop, `orders/${order}/cost`), {signal}),
  allocations: (shop: number, adjustment: number, signal?: AbortSignal) => dataRequest<CostAllocation[]>(shopPath(shop, `inventory-adjustments/${adjustment}/cost-allocations`), {signal}),
}
