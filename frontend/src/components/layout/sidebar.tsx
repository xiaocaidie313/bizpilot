import { ChevronDown, Command, PanelLeftClose, PanelLeftOpen, Sparkles } from 'lucide-react'
import { Link } from 'react-router'
import { Button } from '@/components/ui/button'
import { businessNavigation, getBusinessModule, workspaceNavigation } from '@/config/navigation'
import { useBusinessModule } from '@/hooks/use-business-module'
import { useWorkspaceStore } from '@/stores/workspace-store'
import { cn } from '@/lib/utils'
import { useWorkspaceData } from '@/components/business/workspace-data'
import { useConnectionStore } from '@/stores/connection-store'

export function Sidebar() {
  const { shop } = useWorkspaceData()
  const shopId = useConnectionStore((s) => s.shopId)
  const activeModule = useBusinessModule()
  const collapsed = useWorkspaceStore((s) => s.sidebarCollapsed)
  const toggle = useWorkspaceStore((s) => s.toggleSidebar)
  const openChat = useWorkspaceStore((s) => s.setChatOpen)

  const renderGroup = (items: typeof businessNavigation | typeof workspaceNavigation) =>
    items.map((item) => (
      <Link
        key={item.id}
        to={item.path}
        className={cn('nav-item', activeModule?.id === item.id && 'is-active')}
        aria-current={activeModule?.id === item.id ? 'page' : undefined}
        aria-label={item.label}
        title={item.label}
      >
        <item.icon size={19} strokeWidth={1.7} />
        <span className="sidebar-label">{item.label}</span>
        {activeModule?.id === item.id && <span className="nav-active-dot sidebar-label" />}
      </Link>
    ))

  return (
    <aside className={cn('sidebar', collapsed && 'is-collapsed')} aria-label="业务导航">
      <div className="brand">
        <span className="brand-symbol">
          <Command size={22} strokeWidth={2.4} />
        </span>
        <span className="sidebar-label brand-wordmark">
          BizPilot<span>.</span>
        </span>
      </div>
      <Link className="workspace-switch" to={getBusinessModule('settings').path} title="工作区设置">
        <span className="workspace-avatar">B</span>
        <span className="sidebar-label workspace-name">
          <strong>{shop.data?.name || `店铺 #${shopId}`}</strong>
          <small>{shop.data?.type || '当前业务店铺'}</small>
        </span>
        <ChevronDown className="sidebar-label" size={15} />
      </Link>
      <nav className="sidebar-navigation">
        <div className="nav-group-label sidebar-label">业务空间</div>
        {renderGroup(businessNavigation)}
        <div className="nav-divider" />
        <div className="nav-group-label sidebar-label">工作区</div>
        {renderGroup(workspaceNavigation)}
      </nav>
      <div className="sidebar-bottom">
        {!collapsed && (
          <div className="assistant-invite">
            <span className="invite-icon">
              <Sparkles size={18} />
            </span>
            <strong>多一个思考的伙伴</strong>
            <p>让数据与对话，在同一处发生。</p>
            <Button variant="outline" className="w-full bg-white" onClick={() => openChat(true)}>
              打开经营助手
            </Button>
          </div>
        )}
        <div className="sidebar-footer">
          <span className="sidebar-label sidebar-version">BizPilot Workspace</span>
          <Button
            variant="ghost"
            size="icon"
            onClick={toggle}
            aria-label={collapsed ? '展开导航栏' : '收起导航栏'}
            title={collapsed ? '展开导航栏' : '收起导航栏'}
          >
            {collapsed ? <PanelLeftOpen /> : <PanelLeftClose />}
          </Button>
        </div>
        <div className="profile-row">
          <span className="profile-avatar">L</span>
          <span className="sidebar-label">
            <strong>我的账户</strong>
            <small>本地工作空间</small>
          </span>
          <span className="sidebar-label profile-plan">LOCAL</span>
        </div>
      </div>
    </aside>
  )
}
