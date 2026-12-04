import { dataRequest, request, shopPath } from './client'
import type { Page } from './types'
export interface StoreMemory { id: number; type: string; key: string; value: string; status: string; version: number; expires_at: string | null; source_message_id: number | null; source_conversation_id: number | null }
export interface StoreMemoryInput { type: string; key: string; value: string; status: string; expires_at: string | null }
export const memoryApi = {
  list: (shop: number, status: string, page: number, signal?: AbortSignal) => request<Page<StoreMemory>>(shopPath(shop, 'memories'), { query: { status, page, page_size: 20 }, signal }),
  create: (shop: number, body: StoreMemoryInput, key: string) => dataRequest<StoreMemory>(shopPath(shop, 'memories'), { method: 'POST', body, idempotencyKey: key }),
  patch: (shop: number, row: StoreMemory, body: { value?: string; status: string; expires_at: string | null }, key: string) => dataRequest<StoreMemory>(shopPath(shop, `memories/${row.id}`), { method: 'PATCH', body: { ...body, version: row.version }, idempotencyKey: key }),
  remove: (shop: number, id: number) => dataRequest(shopPath(shop, `memories/${id}`), { method: 'DELETE' }),
}
