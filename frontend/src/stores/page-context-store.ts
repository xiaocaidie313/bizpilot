import { create } from 'zustand'
import type { ChatContext } from '@/features/chat/types'
export type PageContextValue = Partial<ChatContext> & { pending?: boolean }
interface Layer { value: PageContextValue; priority: number }
interface PageContextState {
 contexts: Record<string, PageContextValue>
 layers: Record<string, Record<string, Layer>>
 detached: Record<string, string>
 set: (scope: string, value?: PageContextValue) => void
 register: (scope: string, owner: string, priority: number, value?: PageContextValue) => void
 detach: (scope: string, signature?: string) => void
}
export const usePageContextStore = create<PageContextState>(set => ({
 contexts: {}, layers: {}, detached: {},
 set: (scope,value) => set(s => { const contexts={...s.contexts};if(value)contexts[scope]=value;else delete contexts[scope];return {contexts} }),
 register: (scope,owner,priority,value) => set(s => {
  const entries={...s.layers[scope]};if(value)entries[owner]={value,priority};else delete entries[owner]
  const layers={...s.layers};if(Object.keys(entries).length)layers[scope]=entries;else delete layers[scope]
  return {layers}
 }),
 detach: (scope,signature) => set(s => {const detached={...s.detached};if(signature)detached[scope]=signature;else delete detached[scope];return {detached}}),
}))
export function mergePageContext(base?: PageContextValue,layers?: Record<string,Layer>): PageContextValue {
 return Object.values(layers??{}).sort((a,b)=>a.priority-b.priority).reduce((value,layer)=>({...value,...layer.value,filters:{...value.filters,...layer.value.filters}}),base??{})
}
