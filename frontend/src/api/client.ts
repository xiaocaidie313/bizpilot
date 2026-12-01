import { useConnectionStore } from '@/stores/connection-store'
import type { ApiResponse, Query } from './types'

export class ApiError extends Error {
  status: number
  code: string
  requestId?: string
  constructor(message: string, status = 0, code = 'NETWORK_ERROR', requestId?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.requestId = requestId
  }
}
export function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : '请求失败，请重试。'
}
function normalizeKeys(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(normalizeKeys)
  if (!value || typeof value !== 'object') return value
  return Object.fromEntries(
    Object.entries(value).map(([key, item]) => [
      key
        .replace(/([A-Z]+)([A-Z][a-z])/g, '$1_$2')
        .replace(/([a-z\d])([A-Z])/g, '$1_$2')
        .toLowerCase(),
      normalizeKeys(item),
    ]),
  )
}
export function apiUrl(path: string, query?: Query) {
  const base = useConnectionStore.getState().apiBase
  const url = new URL(`${base}/${path.replace(/^\//, '')}`, window.location.origin)
  Object.entries(query ?? {}).forEach(([key, value]) => {
    if (value !== '' && value !== undefined && value !== null)
      url.searchParams.set(key, String(value))
  })
  return url.toString()
}
interface Options {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  query?: Query
  signal?: AbortSignal
  idempotencyKey?: string
  download?: boolean
  raw?: boolean
}
export async function request<T>(path: string, options: Options = {}): Promise<T> {
  const controller = new AbortController()
  let timedOut = false
  const abort = () => controller.abort()
  if (options.signal?.aborted) controller.abort()
  options.signal?.addEventListener('abort', abort, { once: true })
  const timer = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, 20000)
  const form = options.body instanceof FormData
  const headers = new Headers({ Accept: options.download ? '*/*' : 'application/json' })
  if (options.body !== undefined && !form) headers.set('Content-Type', 'application/json')
  if (options.idempotencyKey) headers.set('Idempotency-Key', options.idempotencyKey)
  try {
    const response = await fetch(apiUrl(path, options.query), {
      method: options.method ?? 'GET',
      headers,
      body:
        options.body === undefined
          ? undefined
          : form
            ? (options.body as FormData)
            : JSON.stringify(options.body),
      signal: controller.signal,
    })
    if (response.status === 204 && response.ok) {
      if (options.method !== 'DELETE')
        throw new ApiError(
          '接口返回了空响应，无法确认业务结果，请核对接口约定。',
          204,
          'INVALID_RESPONSE',
        )
      return undefined as T
    }
    if (response.ok && options.download) {
      const blob = await response.blob()
      const disposition = response.headers.get('Content-Disposition') ?? ''
      return { blob, disposition } as T
    }
    const text = await response.text()
    let payload: unknown
    try {
      payload = text ? normalizeKeys(JSON.parse(text)) : undefined
    } catch {
      payload = undefined
    }
    if (!response.ok) {
      const error = (
        payload as { error?: { message?: string; code?: string; request_id?: string } }
      )?.error
      const unavailable = !error && [404, 405, 501].includes(response.status)
      throw new ApiError(
        error?.message ||
          (unavailable
            ? '服务端尚未提供此接口。'
            : `请求失败（HTTP ${response.status}），请稍后重试。`),
        response.status,
        error?.code || (unavailable ? 'ENDPOINT_UNAVAILABLE' : 'HTTP_ERROR'),
        error?.request_id || response.headers.get('X-Request-ID') || undefined,
      )
    }
    if (options.raw) return payload as T
    if (!payload || typeof payload !== 'object' || !('data' in payload))
      throw new ApiError(
        '接口响应缺少 data 字段，请核对接口约定。',
        response.status,
        'INVALID_RESPONSE',
      )
    return payload as T
  } catch (error) {
    if (options.signal?.aborted) throw new DOMException('Request aborted', 'AbortError')
    if (timedOut) throw new ApiError('请求超时，请检查服务连接后重试。', 0, 'TIMEOUT')
    if (error instanceof ApiError) throw error
    throw new ApiError('无法连接接口服务，请检查服务是否启动及接口地址。')
  } finally {
    clearTimeout(timer)
    options.signal?.removeEventListener('abort', abort)
  }
}
export async function dataRequest<T>(path: string, options?: Options): Promise<T> {
  const response = await request<ApiResponse<T> | undefined>(path, options)
  const data = response?.data
  if (data && typeof data === 'object' && !Array.isArray(data) && response?.meta) {
    return { ...response.meta, ...data } as T
  }
  return data as T
}
export function shopPath(shop: number, path = '') {
  return `shops/${encodeURIComponent(shop)}${path ? `/${path}` : ''}`
}
export async function downloadFile(path: string, fallbackName: string) {
  const { blob, disposition } = await request<{ blob: Blob; disposition: string }>(path, {
    download: true,
  })
  const match = disposition.match(/filename\*=UTF-8''([^;]+)|filename="?([^";]+)"?/i)
  let name = fallbackName
  try {
    name = decodeURIComponent(match?.[1] || match?.[2] || fallbackName).replace(/[\\/]/g, '_')
  } catch {
    /* keep fallback */
  }
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
