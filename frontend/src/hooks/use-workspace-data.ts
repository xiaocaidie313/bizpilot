import { createContext, useContext } from 'react'
import type { Shop } from '@/api/types'
import type { Resource } from '@/hooks/use-api-resource'

export const WorkspaceDataContext = createContext<{
  shop: Resource<Shop>
  health: Resource<{ message: string }>
} | null>(null)

export function useWorkspaceData() {
  const context = useContext(WorkspaceDataContext)
  if (!context) throw new Error('WorkspaceDataProvider missing')
  return context
}
