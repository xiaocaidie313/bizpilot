import {
  ChartNoAxesCombined,
  Database,
  LayoutDashboard,
  Package,
  MessageSquareText,
  Settings2,
  ShoppingBag,
  ShoppingCart,
  Warehouse,
  FlaskConical,
  UsersRound,
  Truck,
  ClipboardList,
  Radar,
  ListChecks,
} from 'lucide-react'

export const simulationNavigation = [
  { id: 'simulated-purchase', path: '/simulation/purchase', label: '购买模拟', icon: ShoppingCart, description: '选择购买者与商品，模拟完成购买。' },
  { id: 'simulated-warehouse', path: '/simulation/warehouse', label: '仓库模拟', icon: Warehouse, description: '模拟入库、损耗出库与库存盘点。' },
] as const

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
    id: 'simulation',
    path: '/simulation',
    label: '模拟操作',
    icon: FlaskConical,
    description: '模拟购买和仓库库存操作。',
    children: simulationNavigation,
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
  { id: 'decisions', path: '/decisions', label: '行动中心', icon: ListChecks, description: '审核建议、记录行动、评估结果并保留历史反馈。' },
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

export const navigation = [...businessNavigation, ...simulationNavigation, ...workspaceNavigation]
export type ModuleId = (typeof navigation)[number]['id']

export function getBusinessModule(id: ModuleId) {
  return navigation.find((item) => item.id === id) ?? businessNavigation[0]
}

// Display groups are independent of route definitions; task/review pages retain their URLs.
export const sidebarSections = [
  { id: 'workbench', label: '工作台', items: [getBusinessModule('overview')] },
  { id: 'intelligence', label: '智能经营', items: [getBusinessModule('radar'), getBusinessModule('decisions')] },
  { id: 'analytics', label: '经营分析', items: [getBusinessModule('sales'), getBusinessModule('customers')] },
  { id: 'management', label: '店铺管理', items: [getBusinessModule('orders'), getBusinessModule('products'), getBusinessModule('purchases')] },
  { id: 'workspace', label: '工作区', items: [getBusinessModule('simulation'), getBusinessModule('data'), getBusinessModule('settings')] },
] as const
