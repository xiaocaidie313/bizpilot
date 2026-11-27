import { ChevronDown, Command, PanelLeftClose, PanelLeftOpen, Sparkles } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { businessNavigation, workspaceNavigation } from '@/config/navigation'
import { useWorkspaceStore } from '@/stores/workspace-store'
import { cn } from '@/lib/utils'

export function Sidebar() {
  const activeModule = useWorkspaceStore((s) => s.activeModule)
  const collapsed = useWorkspaceStore((s) => s.sidebarCollapsed)
  const navigate = useWorkspaceStore((s) => s.setActiveModule)
  const toggle = useWorkspaceStore((s) => s.toggleSidebar)
  const openChat = useWorkspaceStore((s) => s.setChatOpen)

  const renderGroup = (items: typeof businessNavigation | typeof workspaceNavigation) =>
    items.map((item) => (
      <button
        key={item.id}
        type="button"
        className={cn('nav-item', activeModule === item.id && 'is-active')}
        aria-label={item.label}
        aria-current={activeModule === item.id ? 'page' : undefined}
        title={item.label}
        onClick={() => navigate(item.id)}
      >
        <item.icon size={19} strokeWidth={1.7} />
        <span className="sidebar-label">{item.label}</span>
        {activeModule === item.id && <span className="nav-active-dot sidebar-label" />}
      </button>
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
      <button
        className="workspace-switch"
        type="button"
        title="工作区设置"
        onClick={() => navigate('settings')}
      >
        <span className="workspace-avatar">B</span>
        <span className="sidebar-label workspace-name">
          <strong>我的经营空间</strong>
          <small>个人工作区</small>
        </span>
        <ChevronDown className="sidebar-label" size={15} />
      </button>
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
