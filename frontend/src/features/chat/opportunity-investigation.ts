import type { Opportunity } from '@/api/types'
import { useChatSettingsStore } from '@/stores/chat-settings-store'
import { EMPTY_CHAT, useChatStore } from '@/stores/chat-store'
import { useConnectionStore } from '@/stores/connection-store'
import { useWorkspaceStore } from '@/stores/workspace-store'
export function prepareOpportunityInvestigation(o: Opportunity) {
 const {apiBase,shopId}=useConnectionStore.getState();const {endpoint}=useChatSettingsStore.getState();const scope=JSON.stringify([apiBase,shopId,endpoint]);const value=useChatStore.getState().sessions[scope]??EMPTY_CHAT
 if(value.draft.trim())throw new Error('助手已有未发送草稿，请先处理当前问题。')
 useChatStore.getState().update(scope,v=>({...v,draft:`请调查机会“${o.title}”（#${o.id}），核对趋势来源与反证、本店商品规格和销量、采购及预算，并参考历史决策反馈。请形成一份待审核的经营建议草稿，明确数据不足与风险，未知成本和金额留待店主补充。`,draftOpportunity:{id:o.id,title:o.title},draftInvestigation:undefined}));useWorkspaceStore.getState().setChatOpen(true)
}
