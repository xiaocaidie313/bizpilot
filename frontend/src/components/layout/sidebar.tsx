import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { ChevronDown, Command, PanelLeftClose, PanelLeftOpen, Sparkles } from 'lucide-react'
import { Link } from 'react-router'
import { Button } from '@/components/ui/button'
import { getBusinessModule, sidebarSections } from '@/config/navigation'
import { useBusinessModule } from '@/hooks/use-business-module'
import { useWorkspaceStore } from '@/stores/workspace-store'
import { cn } from '@/lib/utils'
import { useWorkspaceData } from '@/hooks/use-workspace-data'
import { useConnectionStore } from '@/stores/connection-store'

export function Sidebar() {
  const { shop } = useWorkspaceData()
  const shopId = useConnectionStore((s) => s.shopId)
  const activeModule = useBusinessModule()
  const collapsed = useWorkspaceStore((s) => s.sidebarCollapsed)
  const toggle = useWorkspaceStore((s) => s.toggleSidebar)
  const openChat = useWorkspaceStore((s) => s.setChatOpen)

  const activeNavId = activeModule?.id === 'tasks' ? 'decisions' : activeModule?.id === 'reviews' ? 'customers' : activeModule?.id
  const renderGroup = (items: (typeof sidebarSections)[number]['items']) =>
    items.map(item => {
      const children = 'children' in item ? item.children : undefined
      const parentActive = children?.some(child => child.id === activeModule?.id)
      if (children) return <Collapsible key={item.id} className="nav-parent-group">
        <CollapsibleTrigger
          className={cn('nav-item nav-parent-trigger', parentActive && 'is-parent-active')}
          aria-label={item.label}
          title={item.label}
        >
          <item.icon size={19} strokeWidth={1.7} />
          <span className="sidebar-label">{item.label}</span>
          <ChevronDown className="nav-parent-chevron sidebar-label" size={15} aria-hidden="true" />
        </CollapsibleTrigger>
        <CollapsibleContent className="nav-children-panel">
          <div className="nav-children" role="group" aria-label={`${item.label}子页面`}>
            {children.map(child => <Link
              key={child.id}
              to={child.path}
              className={cn('nav-item nav-subitem', activeModule?.id === child.id && 'is-active')}
              aria-current={activeModule?.id === child.id ? 'page' : undefined}
              aria-label={child.label}
              title={child.label}
            >
              <child.icon size={16} strokeWidth={1.7} />
              <span className="sidebar-label">{child.label}</span>
              {activeModule?.id === child.id && <span className="nav-active-dot sidebar-label" />}
            </Link>)}
          </div>
        </CollapsibleContent>
      </Collapsible>
      return <Link
        key={item.id}
        to={item.path}
        className={cn('nav-item', activeNavId === item.id && 'is-active')}
        aria-current={activeModule?.id === item.id ? 'page' : undefined}
        aria-label={item.label}
        title={item.label}
      >
        <item.icon size={19} strokeWidth={1.7} />
        <span className="sidebar-label">{item.label}</span>
        {activeNavId === item.id && <span className="nav-active-dot sidebar-label" />}
      </Link>
    })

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
        {sidebarSections.map(section => <section className="nav-section" key={section.id} aria-label={section.label}>
          <div className="nav-group-label sidebar-label">{section.label}</div>
          {renderGroup(section.items)}
        </section>)}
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
