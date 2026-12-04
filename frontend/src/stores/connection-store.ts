import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export function normalizeApiBase(value: string) {
  const base = value.trim().replace(/\/+$/, '')
  if (!base || base.includes('?') || base.includes('#'))
    throw new Error('请输入不含查询参数的接口根地址。')
  if (base.startsWith('/') && !base.startsWith('//')) return base
  const url = new URL(base)
  if (!['http:', 'https:'].includes(url.protocol)) throw new Error('接口地址只支持 HTTP 或 HTTPS。')
  return base
}
const envShop = Number(import.meta.env.VITE_SHOP_ID)
const defaults = {
  preset: import.meta.env.VITE_CONNECTION_PRESET?.trim() || '',
  apiBase: import.meta.env.VITE_API_BASE_URL || '/api/v1',
  shopId: Number.isSafeInteger(envShop) && envShop > 0 ? envShop : 1,
}
interface ConnectionState {
  preset: string
  apiBase: string
  shopId: number
  revision: number
  save: (base: string, shop: number) => void
  invalidate: () => void
}
export const useConnectionStore = create<ConnectionState>()(
  persist(
    (set) => ({
      ...defaults,
      revision: 0,
      save: (apiBase, shopId) => {
        if (!Number.isSafeInteger(shopId) || shopId <= 0) throw new Error('店铺 ID 必须为正整数。')
        set((s) => ({ apiBase: normalizeApiBase(apiBase), shopId, revision: s.revision + 1 }))
      },
      invalidate: () => set((s) => ({ revision: s.revision + 1 })),
    }),
    {
      name: 'bizpilot-connection-v1',
      partialize: ({ apiBase, shopId, preset }) => ({ apiBase, shopId, preset }),
      merge: (saved, current) => {
        const value = saved as Partial<ConnectionState> | undefined
        // A new local data preset replaces the previous saved connection once.
        // Later manual changes retain this preset and survive refreshes.
        if (defaults.preset && value?.preset !== defaults.preset) return current
        try {
          return {
            ...current,
            apiBase: normalizeApiBase(value?.apiBase ?? defaults.apiBase),
            shopId:
              Number.isSafeInteger(value?.shopId) && Number(value?.shopId) > 0
                ? Number(value?.shopId)
                : defaults.shopId,
          }
        } catch {
          return current
        }
      },
    },
  ),
)
