export type Id = number
export interface Pagination {
  page: number
  page_size: number
  total: number
}
export interface ApiResponse<T> {
  data: T
  pagination?: Pagination
  meta?: AnalyticsMeta
}
export interface Page<T> {
  data: T[]
  pagination: Pagination
}
export type Query = Record<string, string | number | boolean | undefined | null>
export type InventorySignalKind = 'out_of_stock' | 'low_stock'
export interface InventorySignal {
  id: string
  kind: InventorySignalKind
  severity: 'critical' | 'warning'
  product_id: Id
  product_title: string
  stock: number
  threshold: number
  observed_at: string
  rule_version: string
}
export interface Shop {
  id: Id
  name: string
  type: string
  description?: string
}
export interface StoreProfileInput {
  version: number
  target_customer: string
  main_categories: string
  style_positioning: string
  operating_goal: string
  available_cash: number | null
  minimum_cash_reserve: number | null
  max_trial_budget: number | null
  risk_preference: 'cautious' | 'balanced' | 'aggressive' | null
}
export interface StoreProfile extends StoreProfileInput {
  shop_id: Id
  updated_at: string | null
  currency: 'CNY'
  source: 'owner_declared'
  planning_cash: number | null
  effective_trial_cap: number | null
  missing_fields: string[]
}
export interface Product {
  id: Id
  shop_id: Id
  title: string
  description?: string
  price: number
  stock: number
  created_at?: string
}
export interface ProductInput {
  title: string
  description: string
  price: number
  stock: number
}
export interface Customer {
  id: Id
  name: string
  phone?: string | null
  email?: string | null
  address?: string
  created_at?: string
}
export interface CustomerInput {
  name: string
  phone: string | null
  email: string | null
  address: string
}
export const orderStatuses = {
  pending: '待处理',
  processing: '处理中',
  shipped: '已发货',
  delivered: '已送达',
  canceled: '已取消',
  waiting_payment: '待付款',
  returned: '已退货',
  refund_only: '仅退款',
  waiting_return: '待退货',
  refunded: '已退款退货',
  completed: '已完成',
  failed: '失败',
} as const
export type OrderStatus = keyof typeof orderStatuses
export interface OrderItem {
  id?: Id
  product_id: Id
  product_title: string
  quantity: number
  unit_price: number
}
export interface Order {
  id: Id
  customer_id: Id
  customer?: Customer
  status: OrderStatus
  total_price: number
  created_at?: string
  completed_at?: string | null
  items?: OrderItem[]
  allowed_statuses?: OrderStatus[]
  source?: 'manual' | 'import'
}
export interface OrderInput {
  customer_id: Id
  items: { product_id: Id; quantity: number }[]
}
export interface Adjustment {
  id: Id
  product_id: Id
  quantity_delta: number
  reason: string
  note?: string
  created_at?: string
}
export type AdjustmentInput = Omit<Adjustment, 'id' | 'created_at'>
export interface PurchaseSummary extends AnalyticsMeta {
  sales_amount?: number
  order_count?: number
  last_purchase_at?: string | null
  definition?: string
}
export interface Preference {
  product_id: Id
  product_title: string
  order_count: number
  quantity: number
  sales_amount: number
}
export interface Preferences {
  customer_id: Id
  shop_id: Id
  records: Preference[]
}
export interface MetricValues {
  sales_amount: number | null
  order_count: number | null
  customer_count: number | null
  average_order_value: number | null
}
export interface AnalyticsMeta {
  start_at?: string
  end_at?: string
  timezone?: string
  generated_at?: string
  definition?: string
  currency?: string
  money_unit?: string
  sales_basis?: string
  new_customer_basis?: string
  repeat_rate_basis?: string
  low_stock_basis?: string
  review_time_basis?: string
  poor_rating_threshold?: number
}
export interface Overview extends AnalyticsMeta {
  current: MetricValues
  previous?: MetricValues
  refund_amount?: number
  net_sales_amount?: number
  comparison?: Partial<
    Record<keyof MetricValues, { growth_rate: number | null; reason?: string; unit?: 'percent' }>
  >
}
export interface TrendPoint {
  bucket_start: string
  sales_amount: number
  order_count: number
}
export interface ProductRanking {
  product_id: Id
  product_title: string
  quantity: number
  sales_amount: number
}
export interface CustomerSummary extends AnalyticsMeta {
  new_customer_count?: number
  returning_customer_count?: number
  repeat_customer_count?: number
  repeat_purchase_rate?: number | null
  definition?: string
}
export interface CustomerRanking {
  customer_id: Id
  name: string
  sales_amount: number
  order_count: number
}
export interface InventorySummary {
  product_count?: number
  stock_quantity?: number
  out_of_stock_count?: number
  low_stock_count?: number
  stock_lte?: number
}
export interface Review {
  id: Id
  order_id: Id
  customer_id?: Id
  rating: number
  comment: string
  created_at?: string
}
export interface ReviewSummary {
  average_rating?: number | null
  review_count?: number
  poor_review_count?: number
  rating_distribution?: Record<string, number>
  definition?: string
}
export interface Refund {
  id: Id
  order_id: Id
  amount: number
  status: string
  reason?: string
  restock?: boolean
  refunded_at?: string | null
  created_at?: string
}
export interface DataTask {
  id: Id
  status: string
  resource?: string
  kind?: 'import' | 'export'
  filename?: string
  total_rows?: number
  success_count?: number
  failure_count?: number
  message?: string
  created_at?: string
}
export interface ImportError {
  line: number
  message: string
  field?: string
}
