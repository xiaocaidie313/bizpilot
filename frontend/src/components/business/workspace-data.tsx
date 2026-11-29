import { useCallback } from 'react'
import type { ReactNode } from 'react'
import { api } from '@/api/business'
import { useConnectionStore } from '@/stores/connection-store'
import { useApiResource } from '@/hooks/use-api-resource'

import { WorkspaceDataContext, useWorkspaceData } from '@/hooks/use-workspace-data'

export function WorkspaceDataProvider({ children }: { children: ReactNode }) {
  const shopId = useConnectionStore((s) => s.shopId)
  const shop = useApiResource(
    useCallback((signal: AbortSignal) => api.shop(shopId, signal), [shopId]),
  )
  const health = useApiResource(useCallback((signal: AbortSignal) => api.health(signal), []))
  return (
    <WorkspaceDataContext.Provider value={{ shop, health }}>
      {children}
    </WorkspaceDataContext.Provider>
  )
}
export function ConnectionStatus() {
  const { health } = useWorkspaceData()
  return (
    <button
      type="button"
      className={`connection-status ${health.error ? 'is-error' : health.loading ? '' : 'is-connected'}`}
      onClick={health.reload}
      title="点击重新检查服务连接"
    >
      {health.loading ? '检查服务…' : health.error ? '服务未连接' : '服务可达'}
    </button>
  )
}
