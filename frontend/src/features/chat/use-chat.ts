import { useEffect, useMemo } from 'react'
import { useLocation } from 'react-router'
import { useBusinessModule } from '@/hooks/use-business-module'
import { useConnectionStore } from '@/stores/connection-store'
import { useChatSettingsStore } from '@/stores/chat-settings-store'
import { EMPTY_CHAT, useChatStore } from '@/stores/chat-store'
import { mergePageContext, usePageContextStore } from '@/stores/page-context-store'
import { resolveChatUrl } from './config'
import { clearChat, loadConversation, loadScopedConversation, retryChat, sendChat, stopAllChats, stopChat } from './chat-controller'
import { buildPageContext, chatScopeKey, contextLabel, contextQuestions, contextSignature, conversationScope, detachedContext } from './page-context'

export function useChat() {
 const apiBase=useConnectionStore(s=>s.apiBase),shopId=useConnectionStore(s=>s.shopId)
 const endpoint=useChatSettingsStore(s=>s.endpoint),connect=useChatSettingsStore(s=>s.connectTimeoutSeconds),idle=useChatSettingsStore(s=>s.idleTimeoutSeconds)
 const module=useBusinessModule();const {pathname,search}=useLocation();const pageScope=`${shopId}:${pathname}`
 const base=usePageContextStore(s=>s.contexts[pageScope]),layers=usePageContextStore(s=>s.layers[pageScope]),detached=usePageContextStore(s=>s.detached[pageScope])
 const extra=useMemo(()=>mergePageContext(base,layers),[base,layers])
 const page=useMemo(()=>buildPageContext(shopId,module?.id??'workspace',pathname,search,extra),[shopId,module?.id,pathname,search,extra])
 const signature=contextSignature(page),isDetached=detached===signature
 const context=useMemo(()=>isDetached?detachedContext(page):page,[isDetached,page])
 const businessScope=conversationScope(context)
 const scope=chatScopeKey(apiBase,shopId,endpoint,businessScope)
 const value=useChatStore(s=>s.sessions[scope]??EMPTY_CHAT)
 const resolved=!!value.scopeResolved
 const config=useMemo(()=>{try{return {url:resolveChatUrl(endpoint,apiBase,shopId,window.location.origin,Number(value.conversationId)||undefined),error:undefined}}catch(e){return {url:'',error:e instanceof Error?e.message:'聊天接口地址无效'}}},[apiBase,endpoint,shopId,value.conversationId])
 useEffect(()=>{if(detached && detached!==signature)usePageContextStore.getState().detach(pageScope)},[detached,signature,pageScope])
 useEffect(()=>{void loadScopedConversation(scope,shopId,{scope_type:businessScope.scope_type,scope_id:businessScope.scope_id})},[scope,shopId,businessScope.scope_type,businessScope.scope_id,resolved])
 useEffect(()=>{const stop=()=>stopAllChats();window.addEventListener('pagehide',stop);return()=>window.removeEventListener('pagehide',stop)},[])
 useEffect(()=>{if(!value.activeRunId||value.activeMessageId||!value.conversationId)return;const timer=window.setInterval(()=>void loadConversation(scope,shopId,Number(value.conversationId)),2000);return()=>window.clearInterval(timer)},[scope,shopId,value.activeRunId,value.activeMessageId,value.conversationId])
 const request={url:config.url,connectTimeoutMs:connect*1000,idleTimeoutMs:idle*1000}
 const contextPending=!isDetached&&!!extra.pending
 return {...value,scope,businessScope,context,contextLabel:contextLabel(context),suggestions:contextQuestions(context),contextPending,isDetached,
  busy:!!value.activeMessageId||!!value.activeRunId,configurationError:config.error,
  setDraft:(draft:string)=>useChatStore.getState().update(scope,v=>({...v,draft})),
  detachContext:()=>usePageContextStore.getState().detach(pageScope,signature),
  attachContext:()=>usePageContextStore.getState().detach(pageScope),
  clearInvestigation:()=>useChatStore.getState().update(scope,v=>({...v,draftInvestigation:undefined,draftOpportunity:undefined})),
  send:()=>!contextPending&&!config.error&&sendChat(scope,request,context,contextLabel(context),businessScope),
  stop:()=>stopChat(scope),retry:()=>!contextPending&&retryChat(scope,request,context),clear:()=>clearChat(scope,businessScope),
  selectConversation:(id:number)=>{stopChat(scope);useChatStore.getState().reset(scope);useChatStore.getState().update(scope,v=>({...v,businessScope,scopeResolved:true}));void loadConversation(scope,shopId,id)},
  loadOlder:()=>value.conversationId&&loadConversation(scope,shopId,Number(value.conversationId),true),
  reloadHistory:()=>value.conversationId?loadConversation(scope,shopId,Number(value.conversationId)):loadScopedConversation(scope,shopId,businessScope,true),
 }
}
