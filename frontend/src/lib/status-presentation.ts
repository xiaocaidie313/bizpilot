import { Ban, CircleAlert, CircleCheck, CircleHelp, Clock3, CreditCard, Eye, FileText, KeyRound, LoaderCircle, LockKeyhole, PackageCheck, PackageOpen, PackageX, PauseCircle, PlayCircle, ReceiptText, RotateCcw, Search, ShieldCheck, ShieldQuestion, TrendingUp, Truck, Wifi, WifiOff } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { orderStatuses } from '@/api/types'
import { businessTaskLabels } from '@/lib/business-tasks'
import { opportunityLabels, recommendationLabels, signalTierLabels } from '@/lib/radar'
import { purchaseStatusLabels } from '@/lib/purchases'
import { decisionLabels } from '@/api/decisions'

export type StatusTone = 'success' | 'active' | 'pending' | 'warning' | 'danger' | 'neutral' | 'shipping' | 'delivered' | 'returned' | 'refunding' | 'returning' | 'refunded'
interface Presentation { label: string; tone: StatusTone; icon: LucideIcon; busy?: boolean }
type Definitions = Record<string, Presentation>
const state = (label: string, tone: StatusTone, icon: LucideIcon, busy = false): Presentation => ({ label, tone, icon, busy })
const success = (label: string) => state(label, 'success', CircleCheck)
const pending = (label: string) => state(label, 'pending', Clock3)
const active = (label: string) => state(label, 'active', LoaderCircle, true)
const warning = (label: string) => state(label, 'warning', CircleAlert)
const danger = (label: string) => state(label, 'danger', CircleAlert)
const neutral = (label: string) => state(label, 'neutral', Ban)

const general: Definitions = {
  unknown: state('未知状态', 'neutral', CircleHelp), draft: state('草稿', 'neutral', FileText),
  pending: pending('待处理'), queued: pending('排队中'), loading: active('加载中'), processing: active('处理中'), running: active('处理中'),
  completed: success('已完成'), success: success('已完成'), succeeded: success('已完成'), saved: success('已保存'),
  failed: danger('失败'), error: danger('失败'), rejected: danger('已拒绝'), canceled: neutral('已取消'), cancelled: neutral('已取消'),
  paused: state('已暂停', 'neutral', PauseCircle), stopped: neutral('已停止'), partial: warning('部分完成'),
  ready: state('已就绪', 'active', PlayCircle), accepted: success('已接受'), confirmed: success('已确认'),
  waiting_approval: state('待审批', 'pending', ShieldQuestion), approved: state('已批准', 'success', ShieldCheck),
  archived: state('已归档', 'neutral', FileText), observing: state('观察中', 'active', Eye),
}
const withLabels = (definitions: Definitions, labels: Record<string, string>): Definitions => Object.fromEntries(Object.entries(definitions).map(([key, definition]) => [key, { ...definition, label: labels[key] ?? definition.label }]))
const order: Definitions = withLabels({
  pending: pending(''), processing: state('', 'active', LoaderCircle), shipped: state('', 'shipping', Truck),
  delivered: state('', 'delivered', PackageCheck), canceled: neutral(''), waiting_payment: state('', 'warning', CreditCard),
  returned: state('', 'returned', PackageX), refund_only: state('', 'refunding', ReceiptText), waiting_return: state('', 'returning', PackageOpen),
  refunded: state('', 'refunded', RotateCcw), completed: success(''), failed: danger(''),
}, orderStatuses)

export const statusDomains = {
  general,
  order,
  purchase: withLabels({ draft: general.draft, ordered: state('', 'shipping', Truck), received: state('', 'success', PackageCheck), canceled: general.canceled }, purchaseStatusLabels),
  task: withLabels({ waiting_approval: general.waiting_approval, ready_to_simulate: state('', 'active', PlayCircle), observing: general.observing, paused: general.paused, needs_replan: state('', 'warning', RotateCcw), completed: general.completed, canceled: general.canceled, failed: general.failed }, businessTaskLabels),
  decision: withLabels({ pending: state('', 'pending', ShieldQuestion), accepted: state('', 'active', ShieldCheck), rejected: general.rejected, executed: state('', 'active', Eye), canceled: general.canceled, evaluated: general.completed }, decisionLabels),
  dataTask: { pending: pending('等待处理'), queued: general.queued, processing: general.processing, running: general.running, completed: general.completed, succeeded: general.succeeded, failed: general.failed, partial: general.partial },
  opportunity: withLabels({ discovered: state('', 'active', Search), watching: state('', 'pending', Eye), investigating: state('', 'active', Search), validating: state('', 'shipping', PlayCircle), archived: general.archived, inactive: neutral('信号已结束') }, opportunityLabels),
  recommendation: withLabels({ follow_up: success(''), observe: state('', 'pending', Eye), do_not_follow: danger(''), unknown: pending('待评估') }, recommendationLabels),
  signalTier: withLabels({ established: success(''), watch: state('', 'pending', Eye) }, signalTierLabels),
  trend: { rising: state('上升趋势', 'success', TrendingUp), observing: state('持续观察', 'active', Eye), insufficient: pending('历史不足'), stale: neutral('已过期') },
  candidate: { ready: success('达到自动入选门槛'), collecting: state('继续积累证据', 'pending', Eye), unmatched: warning('缺少店铺关联'), stale: neutral('信号已过期') },
  collection: { running: active('采集中'), completed: general.completed, failed: general.failed, outcome_unknown: warning('结果待核对') },
  source: { enabled: success('定时已启用'), disabled: neutral('定时已关闭'), blocked: state('采集已暂停', 'danger', LockKeyhole), configured: success('密钥已配置'), unconfigured: state('密钥未配置', 'pending', KeyRound) },
  memory: { candidate: pending('待确认'), confirmed: success('已确认'), rejected: general.rejected, superseded: neutral('已被替代') },
  inventory: { out_of_stock: state('缺货', 'danger', PackageX), low_stock: state('低库存', 'warning', PackageOpen), in_stock: state('库存充足', 'success', PackageCheck) },
  profit: { known: success('成本依据完整'), no_sales: neutral('本期无成交'), partial_unknown_cost: warning('部分成本未知'), unknown_revenue_allocation: warning('收入分摊待核对'), not_completed: pending('尚未确认销售'), unknown: warning('成本未知'), partial: warning('部分成本未知') },
  budget: { ready: state('预算条件满足', 'success', ShieldCheck), unknown: state('预算待补齐', 'pending', ShieldQuestion), exceeds: danger('超出预算'), exceeded: danger('超出预算'), blocked: danger('预算条件未满足') },
  tool: { running: active('查询中'), success: success('已完成'), error: danger('查询失败'), stopped: neutral('已停止') },
  chat: { connecting: active('连接中'), streaming: active('生成中'), complete: success('已完成'), stopped: neutral('已停止'), error: danger('连接异常'), ready: state('就绪', 'success', CircleCheck), idle: pending('待发送') },
  connection: { loading: active('检查服务…'), connected: state('服务可达', 'success', Wifi), disconnected: state('服务未连接', 'danger', WifiOff) },
  goal: { reached: success('已达标'), pending: pending('尚未达标') },
  evaluation: { target_reached: success('观察期目标已达到'), target_not_reached: warning('观察期目标尚未达到'), pending: pending('观察期尚未结束') },
  simulation: { prepared: pending('待确认方案'), editing: warning('方案调整中') },
  evidence: { support: success('支持依据'), counter: warning('反证 / 风险'), unverified: pending('来源未核验') },
  signal: { active: success('本次命中'), inactive: neutral('本次未继续命中') },
  refund: { pending: pending('待退款'), processing: general.processing, completed: state('已退款', 'refunded', RotateCcw), succeeded: state('已退款', 'refunded', RotateCcw), success: state('已退款', 'refunded', RotateCcw), failed: danger('退款失败'), refunded: state('已退款', 'refunded', RotateCcw) },
} satisfies Record<string, Definitions>

export type StatusDomain = keyof typeof statusDomains
export function statusPresentation(status: string, domain: StatusDomain = 'general'): Presentation {
  const key = status || 'unknown'
  const definitions: Definitions = statusDomains[domain]
  return (Object.hasOwn(definitions, key) ? definitions[key] : undefined)
    ?? (Object.hasOwn(general, key) ? general[key] : undefined)
    ?? state(status || '未知状态', 'neutral', CircleHelp)
}
