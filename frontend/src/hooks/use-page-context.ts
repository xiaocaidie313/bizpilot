import { useEffect, useId } from 'react'
import { useLocation } from 'react-router'
import { useConnectionStore } from '@/stores/connection-store'
import { usePageContextStore } from '@/stores/page-context-store'
import type { PageContextValue } from '@/stores/page-context-store'

// A detail and its editable simulation own separate layers; closing a child
// releases only that layer and restores the parent's context.
export function usePageContext(value: PageContextValue | undefined, priority = 20) {
  const shop = useConnectionStore(s => s.shopId)
  const { pathname } = useLocation()
  const owner = useId()
  const serialized = JSON.stringify(value)
  useEffect(() => {
    const scope = `${shop}:${pathname}`
    usePageContextStore.getState().register(scope, owner, priority, serialized ? JSON.parse(serialized) : undefined)
    return () => usePageContextStore.getState().register(scope, owner, priority)
  }, [shop, pathname, owner, priority, serialized])
}
