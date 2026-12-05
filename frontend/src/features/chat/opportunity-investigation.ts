import { chatScopeKey } from './page-context'
import type { Opportunity } from '@/api/types'
import { useChatSettingsStore } from '@/stores/chat-settings-store'
import { EMPTY_CHAT, useChatStore } from '@/stores/chat-store'
import { useConnectionStore } from '@/stores/connection-store'
import { useWorkspaceStore } from '@/stores/workspace-store'
export function prepareOpportunityInvestigation(o: Opportunity, beforeOpen?: () => void) {
 const {apiBase,shopId}=useConnectionStore.getState();const {endpoint}=useChatSettingsStore.getState();const scope=chatScopeKey(apiBase,shopId,endpoint,{scope_type:'opportunity',scope_id:o.id});const value=useChatStore.getState().sessions[scope]??EMPTY_CHAT
 if(value.draft.trim())throw new Error('助手已有未发送草稿，请先处理当前问题。')
 beforeOpen?.();const apply=(open=true)=>{useChatStore.getState().update(scope,v=>({...v,draft:`请调查机会“${o.title}”（#${o.id}），先读取机会与反证，再制定待验证假设和调查计划；按结果动态核对关联商品、两期销量、规格库存、成本毛利、在途采购、预算与历史经营案例。比较推广现有商品、继续观察和采购验证，证据不足时明确未知。请保存结构化的待审核行动方案，包含假设、执行事项、观察期、成交验证目标及停止条件，未知金额含推广支出留待我补充；没有曝光数据不要推断转化率。`,draftOpportunity:{id:o.id,title:o.title},draftInvestigation:undefined}));if(open)useWorkspaceStore.getState().setChatOpen(true)}
 apply()
}
