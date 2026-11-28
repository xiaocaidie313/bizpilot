import { useCallback, useEffect, useRef, useState } from 'react'
import { useConnectionStore } from '@/stores/connection-store'

export interface Resource<T> {
  data?: T
  error?: unknown
  loading: boolean
  reload: () => void
}
export function useApiResource<T>(load: (signal: AbortSignal) => Promise<T>): Resource<T> {
  const apiBase = useConnectionStore((s) => s.apiBase)
  const shopId = useConnectionStore((s) => s.shopId)
  const revision = useConnectionStore((s) => s.revision)
  const [refresh, setRefresh] = useState(0)
  const stamp = `${apiBase}:${shopId}:${revision}:${refresh}`
  const [state, setState] = useState<{
    loader: typeof load
    stamp: string
    data?: T
    error?: unknown
    loading: boolean
  }>({ loader: load, stamp, loading: true })
  useEffect(() => {
    const controller = new AbortController()
    setState({ loader: load, stamp, loading: true })
    load(controller.signal).then(
      (data) => {
        if (!controller.signal.aborted) setState({ loader: load, stamp, data, loading: false })
      },
      (error) => {
        if (!controller.signal.aborted) setState({ loader: load, stamp, error, loading: false })
      },
    )
    return () => controller.abort()
  }, [load, stamp])
  const reload = useCallback(() => setRefresh((v) => v + 1), [])
  return state.loader === load && state.stamp === stamp
    ? { ...state, reload }
    : { loading: true, reload }
}
export function useApiMutation(invalidate = true) {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<unknown>()
  const inFlight = useRef(false)
  const run = async <T>(
    operation: () => Promise<T>,
  ): Promise<{ ok: true; value: T } | { ok: false }> => {
    if (inFlight.current) return { ok: false }
    inFlight.current = true
    setPending(true)
    setError(undefined)
    try {
      const value = await operation()
      if (invalidate) useConnectionStore.getState().invalidate()
      return { ok: true, value }
    } catch (error) {
      setError(error)
      return { ok: false }
    } finally {
      inFlight.current = false
      setPending(false)
    }
  }
  return { run, pending, error }
}
export function useIdempotencyKey() {
  const current = useRef<{ fingerprint: string; key: string } | null>(null)
  return Object.assign(
    (value: unknown) => {
      const fingerprint = JSON.stringify(value)
      if (current.current?.fingerprint !== fingerprint)
        current.current = { fingerprint, key: createRequestKey() }
      return current.current.key
    },
    {
      reset: () => {
        current.current = null
      },
    },
  )
}

function createRequestKey() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 15) | 64
  bytes[8] = (bytes[8] & 63) | 128
  const hex = Array.from(bytes, (value) => value.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}
