import { ApiError, dataRequest, downloadFile, request, shopPath } from './client'
import type {
  Adjustment,
  AdjustmentInput,
  ApiResponse,
  Customer,
  CustomerInput,
  CustomerRanking,
  CustomerSummary,
  DataTask,
  ImportError,
  InventorySummary,
  InventorySignal,
  Order,
  OrderInput,
  OrderStatus,
  Overview,
  Page,
  Pagination,
  Preferences,
  Product,
  ProductInput,
  ProductRanking,
  PurchaseSummary,
  Query,
  Refund,
  Review,
  ReviewSummary,
  Shop,
  StoreProfile,
  StoreProfileInput,
  TrendPoint,
} from './types'

async function list<T>(path: string, query: Query = {}, signal?: AbortSignal): Promise<Page<T>> {
  const response = await request<ApiResponse<T[]>>(path, { query, signal })
  const p = response.pagination
  if (
    !Array.isArray(response.data) ||
    !p ||
    !Number.isSafeInteger(p.total) ||
    p.total < 0 ||
    !Number.isSafeInteger(p.page) ||
    p.page < 1 ||
    !Number.isSafeInteger(p.page_size) ||
    p.page_size < 1
  )
    throw new ApiError('列表响应缺少有效的 data 或 pagination。', 200, 'INVALID_RESPONSE')
  return response as Page<T>
}
async function rows<T>(path: string, query?: Query, signal?: AbortSignal) {
  const data = await dataRequest<T[]>(path, { query, signal })
  if (!Array.isArray(data))
    throw new ApiError('接口响应应提供 data 数组。', 200, 'INVALID_RESPONSE')
  return data
}
async function entity<T>(path: string, signal?: AbortSignal) {
  const value = await dataRequest<T>(path, { signal })
  if (!value || typeof value !== 'object' || Array.isArray(value))
    throw new ApiError('接口响应应提供 data 对象。', 200, 'INVALID_RESPONSE')
  return value
}
export const api = {
  storeProfile: (shop: number, signal?: AbortSignal) =>
    entity<StoreProfile>(shopPath(shop, 'profile'), signal),
  saveStoreProfile: (shop: number, body: StoreProfileInput, key: string) =>
    dataRequest<StoreProfile>(shopPath(shop, 'profile'), { method: 'PUT', body, idempotencyKey: key }),
  inventorySignals: (shop: number, query: Query, signal?: AbortSignal) =>
    list<InventorySignal>(shopPath(shop, 'insights/inventory'), query, signal),
  health: async (signal?: AbortSignal) => {
    const value = await request<{ message: string }>('health', { raw: true, signal })
    if (!value || typeof value.message !== 'string')
      throw new ApiError('健康检查响应格式无效。', 200, 'INVALID_RESPONSE')
    return value
  },
  shops: (query: Query, signal?: AbortSignal) => list<Shop>('shops', query, signal),
  shop: (shop: number, signal?: AbortSignal) => entity<Shop>(shopPath(shop), signal),
  createShop: (body: Omit<Shop, 'id'>) => dataRequest<Shop>('shops', { method: 'POST', body }),
  updateShop: (shop: number, body: Partial<Omit<Shop, 'id'>>) =>
    dataRequest<Shop>(shopPath(shop), { method: 'PATCH', body }),
  products: (shop: number, query: Query, signal?: AbortSignal) =>
    list<Product>(shopPath(shop, 'products'), query, signal),
  product: (shop: number, id: number, signal?: AbortSignal) =>
    entity<Product>(shopPath(shop, `products/${id}`), signal),
  createProduct: (shop: number, body: ProductInput) =>
    dataRequest<Product>(shopPath(shop, 'products'), { method: 'POST', body }),
  updateProduct: (shop: number, id: number, body: Omit<ProductInput, 'stock'>) =>
    dataRequest<Product>(shopPath(shop, `products/${id}`), { method: 'PATCH', body }),
  deleteProduct: (shop: number, id: number) =>
    dataRequest<void>(shopPath(shop, `products/${id}`), { method: 'DELETE' }),
  customers: (shop: number, query: Query, signal?: AbortSignal) =>
    list<Customer>(shopPath(shop, 'customers'), query, signal),
  customer: (shop: number, id: number, signal?: AbortSignal) =>
    entity<Customer>(shopPath(shop, `customers/${id}`), signal),
  createCustomer: (shop: number, body: CustomerInput) =>
    dataRequest<Customer>(shopPath(shop, 'customers'), { method: 'POST', body }),
  updateCustomer: (shop: number, id: number, body: CustomerInput) =>
    dataRequest<Customer>(shopPath(shop, `customers/${id}`), { method: 'PATCH', body }),
  deleteCustomer: (shop: number, id: number) =>
    dataRequest<void>(shopPath(shop, `customers/${id}`), { method: 'DELETE' }),
  customerOrders: (shop: number, id: number, query: Query, signal?: AbortSignal) =>
    list<Order>(shopPath(shop, `customers/${id}/orders`), query, signal),
  purchaseSummary: (shop: number, id: number, signal?: AbortSignal) =>
    entity<PurchaseSummary>(shopPath(shop, `customers/${id}/purchase-summary`), signal),
  preferences: (shop: number, id: number, signal?: AbortSignal) =>
    entity<Preferences>(shopPath(shop, `customers/${id}/product-preferences`), signal),
  orders: (shop: number, query: Query, signal?: AbortSignal) =>
    list<Order>(shopPath(shop, 'orders'), query, signal),
  order: (shop: number, id: number, signal?: AbortSignal) =>
    entity<Order>(shopPath(shop, `orders/${id}`), signal),
  createOrder: (shop: number, body: OrderInput, key: string) =>
    dataRequest<Order>(shopPath(shop, 'orders'), { method: 'POST', body, idempotencyKey: key }),
  updateOrder: (shop: number, id: number, status: OrderStatus) =>
    dataRequest<Order>(shopPath(shop, `orders/${id}`), { method: 'PATCH', body: { status } }),
  adjustments: (shop: number, query: Query, signal?: AbortSignal) =>
    list<Adjustment>(shopPath(shop, 'inventory-adjustments'), query, signal),
  adjustment: (shop: number, id: number, signal?: AbortSignal) =>
    entity<Adjustment>(shopPath(shop, `inventory-adjustments/${id}`), signal),
  adjust: (shop: number, body: AdjustmentInput, key: string) =>
    dataRequest<Adjustment>(shopPath(shop, 'inventory-adjustments'), {
      method: 'POST',
      body,
      idempotencyKey: key,
    }),
  overview: async (shop: number, query: Query, signal?: AbortSignal) => {
    const data = await dataRequest<Overview>(shopPath(shop, 'analytics/overview'), {
      query,
      signal,
    })
    if (!data?.current || typeof data.current !== 'object')
      throw new ApiError('概览响应缺少 current 指标。', 200, 'INVALID_RESPONSE')
    return data
  },
  trend: (shop: number, query: Query, signal?: AbortSignal) =>
    rows<TrendPoint>(shopPath(shop, 'analytics/sales-trend'), query, signal),
  productRankings: (shop: number, query: Query, signal?: AbortSignal) =>
    rows<ProductRanking>(shopPath(shop, 'analytics/product-rankings'), query, signal),
  customerSummary: (shop: number, query: Query, signal?: AbortSignal) =>
    dataRequest<CustomerSummary>(shopPath(shop, 'analytics/customer-summary'), { query, signal }),
  customerRankings: (shop: number, query: Query, signal?: AbortSignal) =>
    rows<CustomerRanking>(shopPath(shop, 'analytics/customer-rankings'), query, signal),
  inventorySummary: (shop: number, signal?: AbortSignal) =>
    dataRequest<InventorySummary>(shopPath(shop, 'analytics/inventory-summary'), { signal }),
  reviews: (shop: number, query: Query, signal?: AbortSignal) =>
    list<Review>(shopPath(shop, 'reviews'), query, signal),
  review: (shop: number, id: number, signal?: AbortSignal) =>
    entity<Review>(shopPath(shop, `reviews/${id}`), signal),
  createReview: (shop: number, order: number, body: Pick<Review, 'rating' | 'comment'>) =>
    dataRequest<Review>(shopPath(shop, `orders/${order}/reviews`), { method: 'POST', body }),
  updateReview: (shop: number, id: number, body: Pick<Review, 'rating' | 'comment'>) =>
    dataRequest<Review>(shopPath(shop, `reviews/${id}`), { method: 'PATCH', body }),
  deleteReview: (shop: number, id: number) =>
    dataRequest<void>(shopPath(shop, `reviews/${id}`), { method: 'DELETE' }),
  reviewSummary: (shop: number, query: Query, signal?: AbortSignal) =>
    dataRequest<ReviewSummary>(shopPath(shop, 'analytics/review-summary'), { query, signal }),
  refunds: (shop: number, order: number, query: Query, signal?: AbortSignal) =>
    list<Refund>(shopPath(shop, `orders/${order}/refunds`), query, signal),
  createRefund: (
    shop: number,
    order: number,
    body: { amount: number; reason: string; restock?: boolean },
    key: string,
  ) =>
    dataRequest<Refund>(shopPath(shop, `orders/${order}/refunds`), {
      method: 'POST',
      body,
      idempotencyKey: key,
    }),
  imports: (shop: number, query: Query, signal?: AbortSignal) =>
    list<DataTask>(shopPath(shop, 'imports'), query, signal),
  import: (shop: number, id: number, signal?: AbortSignal) =>
    entity<DataTask>(shopPath(shop, `imports/${id}`), signal),
  importErrors: (shop: number, id: number, query: Query, signal?: AbortSignal) =>
    list<ImportError>(shopPath(shop, `imports/${id}/errors`), query, signal),
  createImport: (shop: number, body: FormData, key: string) =>
    dataRequest<DataTask>(shopPath(shop, 'imports'), { method: 'POST', body, idempotencyKey: key }),
  createExport: (shop: number, body: { resource: string; filters: Query }) =>
    dataRequest<DataTask>(shopPath(shop, 'exports'), {
      method: 'POST',
      body: {
        resource: body.resource,
        filters: Object.fromEntries(
          Object.entries(body.filters)
            .filter(([, value]) => value !== undefined && value !== null)
            .map(([key, value]) => [key, String(value)]),
        ),
      },
    }),
  export: (shop: number, id: number, signal?: AbortSignal) =>
    entity<DataTask>(shopPath(shop, `exports/${id}`), signal),
  exportFile: (shop: number, id: number) =>
    downloadFile(shopPath(shop, `exports/${id}/file`), `BizPilot-export-${id}.csv`),
}
export const emptyPagination: Pagination = { page: 1, page_size: 20, total: 0 }
