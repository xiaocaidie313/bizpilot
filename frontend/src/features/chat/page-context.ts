import type { ChatContext, ConversationScope, PageEntity } from './types'
import type { PageContextValue } from '@/stores/page-context-store'

export const GLOBAL_SCOPE: ConversationScope = { scope_type: 'global', scope_id: 0 }
export function chatScopeKey(base: string, shop: number, endpoint: string, scope: ConversationScope) {
  return JSON.stringify([base, shop, endpoint, scope.scope_type, scope.scope_id])
}
export function conversationScope(context: ChatContext): ConversationScope {
  const id = context.selected_opportunity_id ?? context.related_opportunity_id
  return id ? { scope_type: 'opportunity', scope_id: id } : GLOBAL_SCOPE
}
export function buildPageContext(shop: number, module: string, pathname: string, search: string, extra: PageContextValue): ChatContext {
  const params = new URLSearchParams(search)
  const id = (name: string) => { const value = Number(params.get(name)); return Number.isSafeInteger(value) && value > 0 ? value : undefined }
  let entity: PageEntity | undefined = extra.entity
  if (!entity) {
    if (pathname === '/radar' && id('opportunity_id')) entity = { type: 'opportunity', id: id('opportunity_id')! }
    else if (pathname === '/radar' && id('topic_id')) entity = { type: 'topic', id: id('topic_id')! }
    else if (pathname === '/decisions' && id('decision_id')) entity = { type: 'decision', id: id('decision_id')! }
    else if (pathname === '/tasks' && id('task_id')) entity = { type: 'task', id: id('task_id')! }
    else if (pathname === '/products' && (id('product_id') ?? extra.selected_product_id)) entity = { type: 'product', id: (id('product_id') ?? extra.selected_product_id)! }
  }
  const { pending: _pending, ...metadata } = extra
  void _pending
  const context: ChatContext = { ...metadata, shop_id: shop, module, path: pathname, page: extra.page ?? module, entity, filters: { ...extra.filters, ...Object.fromEntries(params.entries()) } }
  if (entity?.type === 'opportunity') context.selected_opportunity_id = entity.id
  if (entity?.type === 'product') context.selected_product_id = entity.id
  if (entity?.type === 'decision') context.selected_decision_id = entity.id
  if (entity?.type === 'task') context.selected_task_id = entity.id
  if (entity?.type === 'topic') context.selected_topic_id = entity.id
  if (entity && entity.type !== 'opportunity' && id('opportunity_id') && !context.related_opportunity_id) context.related_opportunity_id = id('opportunity_id')
  if (context.selected_product_id) context.selected_sku_id = extra.selected_sku_id ?? id('sku_id') ?? (Number(extra.filters?.sku_id) > 0 ? Number(extra.filters?.sku_id) : undefined)
  return context
}
export function contextSignature(context: ChatContext) {
  return `${context.page}:${context.entity?.type ?? ''}:${context.entity?.id ?? ''}:${context.related_opportunity_id ?? ''}`
}
export function detachedContext(context: ChatContext): ChatContext {
  const filters = { ...context.filters }
  for (const key of ['product_id', 'sku_id', 'opportunity_id', 'decision_id', 'task_id', 'topic_id', 'create_from_opportunity']) delete filters[key]
  return { shop_id: context.shop_id, module: context.module, path: context.path, page: context.module, date_range: context.date_range, filters }
}
export function contextLabel(context: ChatContext) {
  const e = context.entity
  if (!e) return context.module === 'radar' && context.filters?.view === 'topics' ? '手工趋势记录' : '店铺经营对话'
  const names = { product: '商品', opportunity: '机会', decision: '行动方案', task: '验证任务', topic: '观察主题' }
  return `${names[e.type]} #${e.id}${e.name ? ` · ${e.name}` : ''}`
}
export function contextQuestions(context: ChatContext): string[] {
  if (context.simulation) return ['如果只进5件呢？', '保守情景下资金能回收多少？', '哪些假设还需要确认？']
  switch (context.entity?.type) {
    case 'opportunity': return ['这个机会靠谱吗？', '目前有哪些风险和未知？', '帮我制定待审核行动方案']
    case 'product': return ['这个商品值得补货吗？', '哪些规格需要关注？', '结合当前时间范围分析销量和库存']
    case 'decision': return ['这个方案还缺哪些条件？', '为什么还没达到目标？', '帮我核对停止条件']
    case 'task': return ['当前验证进度怎么样？', '离目标还差多少？', '什么时候需要重新规划？']
    case 'topic': return ['这个主题有哪些趋势依据？', '这些记录的口径能比较吗？', '它与本店哪些商品有关？']
    default: return context.date_range ? ['这个时间段收入为什么变化？', '哪些商品影响最大？', '库存有哪些需要关注的变化？'] : ['检查当前店铺低库存和缺货商品', '结合销量，我应关注哪些库存变化？', '还缺哪些数据，才能判断是否补货？']
  }
}
