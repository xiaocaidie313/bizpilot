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
  meta?: AnalyticsMeta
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
	 is_demo?: boolean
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
	 has_variants?: boolean
	 skus?: ProductSKU[]
	 sku_stock_summary?: { registered_count: number; out_of_stock_count: number; in_stock_count: number; state: string } | null
  id: Id
  shop_id: Id
  title: string
  description?: string
  price: number
  stock: number
  created_at?: string
}
export interface ProductInput {
	 has_variants?: boolean
	 skus?: SKUInput[]
  title: string
  description: string
  price: number
  stock?: number
}
export interface SKUInput { color: string; size: string; stock: number }
export interface ProductSKU extends SKUInput { id: Id; product_id: Id; shop_id: Id }
export interface ProductMetrics {
  product_id: Id; title: string; stock: number; price: number; sku_tracking: boolean
  registered_skus: number; zero_stock_skus: number
  current_units: number; previous_units: number; current_revenue: number; previous_revenue: number
  units_growth: number | null; growth_reason: string; daily_units: number; stock_cover_days: number | null
  inventory_cost: number | null; sales_gross_profit: number | null; signals: string[]
}
export interface MetricDefinition { key: string; label: string; unit: string; formula: string; missing_policy: string }
export interface RadarTopicInput { name: string; keywords: string[]; source_name: string; source_url?: string; metric_name: string; unit: string }
export interface RadarTopic extends RadarTopicInput { id: number; shop_id: number; created_at: string }
export interface RadarObservation { id: number; observed_at: string; value: number; source_url: string; source_mode: string; note: string }
export interface TrendAnalysis { current_samples: number; previous_samples: number; current_mean: number | null; previous_mean: number | null; growth: number | null; z_score: number | null; status: string; reason: string; eligible: boolean; start_at: string; end_at: string; previous_start_at: string }
export interface RadarTopicDetail extends RadarTopic { observations: RadarObservation[]; analysis: TrendAnalysis }
export interface Opportunity { signal_tier: string; entry_mode: string; recommendation: string; assessment_reasons: string[]; risks: string[]; gross_profit: number | null; cost_coverage: number | null; id: number; shop_id: number; kind: string; source_id: number; product_id: number | null; title: string; status: string; version: number; rule_version: string; match_reasons: string[]; signal_active: boolean; signal_summary: string; last_scanned_at: string }
export interface OpportunityEvidence { id: number; kind: string; text: string; source_name: string; source_url: string; source_mode: string; observed_at: string }
export interface OpportunityDetail extends Opportunity {
 action_plans?:import('./decisions').DecisionRecord[]; dossier?: { as_of: string; related_product_count: number; counter_evidence_count: number; validation_hint: string; checks: string[]; products: {product_id:number; title:string; stock:number; price:number; current_units:number; previous_units:number; zero_stock_skus:number; profit:{order_count:number;customer_count:number;status:string; gross_profit:number|null; cost_coverage:number|null};inventory:{inventory_cost:number|null;unknown_quantity:number}}[] }; external_sources?: {id:number;provider:string;platform:string;title:string;trend_reason:string;last_seen_at:string;growth:number|null;metric:string;snapshots?:{id:number;heat:number|null;fetched_at:string;metric:string}[]}[]; hotspot?: { snapshot_count:number; provider: string; platform: string; trend_reason: string; last_seen_at: string; growth: number | null; snapshots: { id: number;heat?:number|null;fetched_at:string }[] }; evidence: OpportunityEvidence[]; evidence_total: number; tasks: BusinessTask[]; store_profile: StoreProfile }
export interface BusinessTaskInput {
  title: string; objective: string; product_id: Id; sku_id?: Id; target_units: number; budget_max: number
  observation_days: number; check_every_minutes: number; quantity: number; unit_cost: number; sale_price: number; assumed_sell_bps: number
}
export interface BusinessTask {
  id: Id; shop_id: Id; product_id: Id; sku_id?: Id | null; title: string; objective: string
  source_kind: string; source_id: number; target_units: number; budget_max: number; observation_days: number; check_every_minutes: number
  status: string; plan_version: number; version: number; active_action_id: Id; next_run_at: string | null; deadline: string | null
  retry_count: number; last_error: string; created_at: string
}
export interface BusinessAction {
  id: Id; task_id: Id; plan_version: number; product_id: Id; sku_id?: Id | null; quantity: number; unit_cost: number
  sale_price: number; assumed_sell_bps: number; params_hash: string; status: string
}
export interface BusinessScenario {
  id: Id; name: string; sold_quantity: number; purchase_cost: number; revenue: number; assumed_sold_gross_profit: number
  net_cash_recovery: number; remaining_cost: number; break_even_units: number | null
}
export interface BusinessObservation {
  id: Id; plan_version: number; source: string; since: string; observed_at: string; sales_units: number; stock: number; target_reached: boolean; note: string
}
export interface BusinessTaskDetail extends BusinessTask {
  plans: { id: Id; version: number; objective: string; steps: string }[]
  actions: BusinessAction[]
  approvals: { id: Id; action_id: Id; params_hash: string; expires_at: string }[]
  executions: { id: Id; action_id: Id; mode: string; created_at: string; scenarios: BusinessScenario[] }[]
  observations: BusinessObservation[]; observation_total: number
  budget_gate: { status: string; planned_cost: number; effective_cap: number | null; profile_version: number; reason: string }
}
export interface DemoShopResult extends Shop { scenario: string; seed: number; product_count: number; customer_count: number; order_count: number }
export type PurchaseStatus = 'draft' | 'ordered' | 'received' | 'canceled'
export interface PurchaseLineInput {
  product_id: Id
  sku_id?: Id
  quantity: number
  unit_cost: number
}
export interface PurchaseItem extends Omit<PurchaseLineInput, 'sku_id'> {
  id: Id
  sku_id: Id | null
  purchase_order_id: Id
  product_title: string
  color: string
  size: string
  line_cost: number
}
export interface PurchaseReceipt {
  id: Id
  shop_id: Id
  purchase_order_id: Id
  total_cost: number
  total_quantity: number
  received_at: string
}
export interface PurchaseOrder {
  id: Id
  shop_id: Id
  supplier: string
  note: string
  status: PurchaseStatus
  total_cost: number
  total_quantity: number
  item_count: number
  expected_at: string | null
  ordered_at: string | null
  received_at: string | null
  created_at: string
  updated_at: string
  items?: PurchaseItem[]
  receipt?: PurchaseReceipt
}
export interface PurchaseInput {
  supplier: string
  note: string
  expected_at: string | null
  items: PurchaseLineInput[]
}
export interface Customer {
  age?: number | null
  gender?: string
  identity?: string
  preference_tags?: string[] | null
  id: Id
  name: string
  phone?: string | null
  email?: string | null
  address?: string
  created_at?: string
}
export interface CustomerInput {
  age?: number | null
  gender?: string
  identity?: string
  preference_tags?: string[] | null
  name: string
  phone: string | null
  email: string | null
  address: string
}
export const orderStatuses = {
  pending: '待处理',
  processing: '已付款待发货',
  shipped: '已发货',
  delivered: '已送到',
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
	 cost_snapshot?: import('./cost').CostSnapshot | null
	 sku_id?: Id | null
	 color?: string
	 size?: string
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
  status?: 'pending' | 'waiting_payment' | 'processing' | 'completed'
  customer_id: Id
  items: { product_id: Id; sku_id?: Id; quantity: number }[]
}
export interface Adjustment {
	 cost_tracked?: boolean
	 known_cost_amount?: number
	 unknown_cost_quantity?: number
	 cost_amount?: number | null
  sku_id?: Id | null
  sku_stock_after?: number | null
  stock_after?: number
  id: Id
  product_id: Id
  quantity_delta: number
  reason: string
  note?: string
  created_at?: string
}
export type AdjustmentInput = Omit<Adjustment, 'id' | 'created_at' | 'stock_after' | 'sku_stock_after' | 'cost_tracked' | 'known_cost_amount' | 'unknown_cost_quantity' | 'cost_amount'>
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

export interface RadarProductEvaluation { signal_tier: string; product_id: number; title: string; current_units: number; previous_units: number; units_growth: number | null; sales_share: number; matched_kind: string; reasons: string[] }
export interface RadarScanResult { internal_watch: number; internal_established: number; external_pool_count:number; external_filtered:number; internal_candidates: number; external_candidates: number; unmatched_topics: number; insufficient_topics: number; scanned_at: string; window: { start_at: string; end_at: string; previous_start_at: string }; internal_evaluations: RadarProductEvaluation[] }

export interface ProfileBucket { label: string; count: number }
export interface CustomerProfileSummary {
  total: number
  age_known: number
  gender_known: number
  identity_known: number
  preferences_known: number
  complete: number
  age: ProfileBucket[]
  gender: ProfileBucket[]
  identity: ProfileBucket[]
  preferences: ProfileBucket[]
}
