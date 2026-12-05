import { dataRequest, shopPath } from './client'
import type { BusinessScenario, BusinessTaskDetail, BusinessTaskInput } from './types'

export interface SimulationAdjustment {
  product_id?: number; sku_id?: number; strategy?: 'purchase_simulation' | 'observe_existing'
  quantity?: number; unit_cost?: number; sale_price?: number; budget_max?: number
  target_units?: number; observation_days?: number; assumed_sell_bps?: number
}
export interface SimulationProposal {
  hash: string; strategy: 'purchase_simulation' | 'observe_existing'; summary: string; product_title: string
  params: Omit<BusinessTaskInput, 'sku_id' | 'unit_cost' | 'sale_price' | 'budget_max'> & {
    sku_id: number | null; unit_cost: number | null; sale_price: number | null; budget_max: number | null
  }
  references: { unit_cost: number | null; sale_price: number | null; budget_max: number | null }
  sources: Record<string, string>; missing_fields: string[]; risks: string[]; validation_rules: string[]
  can_start: boolean; budget_gate: BusinessTaskDetail['budget_gate']; scenarios: BusinessScenario[]
  stock: number; pending_units: number; current_units: number; previous_units: number; unassigned_sku_units: number
  skus: { id: number; label: string; stock: number; sales_units: number }[]
}
export const simulationApi = {
  prepare: (shop: number, id: number, signal?: AbortSignal) =>
    dataRequest<SimulationProposal>(shopPath(shop, `opportunities/${id}/simulation-proposal`), { signal }),
  preview: (shop: number, id: number, body: SimulationAdjustment) =>
    dataRequest<SimulationProposal>(shopPath(shop, `opportunities/${id}/simulation-preview`), { method: 'POST', body }),
  start: (shop: number, id: number, body: { adjustments: SimulationAdjustment; proposal_hash: string }, key: string) =>
    dataRequest<{ id: number; kind: 'task' | 'decision'; status: string }>(shopPath(shop, `opportunities/${id}/simulation-start`), { method: 'POST', body, idempotencyKey: key }),
}
