import {
  ChartNoAxesCombined,
  Database,
  LayoutDashboard,
  Package,
  MessageSquareText,
  Settings2,
  ShoppingBag,
  UsersRound,
  Truck,
  ClipboardList,
  Radar,
  ListChecks,
} from 'lucide-react'

export const businessNavigation = [
  {
    id: 'overview',
    path: '/overview',
    label: '经营概览',
    icon: LayoutDashboard,
    description: '从全局了解你的业务表现。',
  },
  {
    id: 'sales',
    path: '/sales',
    label: '销售分析',
    icon: ChartNoAxesCombined,
    description: '关注销售趋势，发现增长机会。',
  },
  {
    id: 'orders',
    path: '/orders',
    label: '订单管理',
    icon: ShoppingBag,
    description: '查看订单状态与交易明细。',
  },
  {
    id: 'products',
    path: '/products',
    label: '商品与库存',
    icon: Package,
    description: '了解商品表现，掌握库存变化。',
  },
  {
    id: 'purchases',
    path: '/purchases',
    label: '采购入库',
    icon: Truck,
    description: '按颜色尺码记录采购、到货与采购成本。',
  },
  {
    id: 'tasks',
    path: '/tasks',
    label: '经营任务',
    icon: ClipboardList,
    description: '管理目标、审批、模拟方案和持续观测。',
  },
  {
    id: 'radar',
    path: '/radar',
    label: '机会雷达',
    icon: Radar,
    description: '对照店铺经营与来源证据，发现并验证机会。',
  },
  { id: 'decisions', path: '/decisions', label: '经营决策', icon: ListChecks, description: '审核建议、记录行动、评估结果并保留历史反馈。' },
  {
    id: 'reviews',
    path: '/reviews',
    label: '客户评价',
    icon: MessageSquareText,
    description: '查看订单反馈与客户评价。',
  },
  {
    id: 'customers',
    path: '/customers',
    label: '客户洞察',
    icon: UsersRound,
    description: '了解客户，建立长久的连接。',
  },
] as const

export const workspaceNavigation = [
  {
    id: 'data',
    path: '/data',
    label: '数据中心',
    icon: Database,
    description: '集中管理业务数据和数据来源。',
  },
  {
    id: 'settings',
    path: '/settings',
    label: '工作区设置',
    icon: Settings2,
    description: '按你的习惯调整工作空间。',
  },
] as const

export const navigation = [...businessNavigation, ...workspaceNavigation]
export type ModuleId = (typeof navigation)[number]['id']

export function getBusinessModule(id: ModuleId) {
  return navigation.find((item) => item.id === id) ?? businessNavigation[0]
}
