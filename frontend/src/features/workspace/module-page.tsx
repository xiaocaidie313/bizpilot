import { Check, Columns3, Database, LayoutTemplate, PanelRightOpen, RotateCcw } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { getBusinessModule } from '@/config/navigation'
import type { ModuleId } from '@/config/navigation'
import { CHAT_DEFAULT_WIDTH, useWorkspaceStore } from '@/stores/workspace-store'

const moduleSections: Partial<Record<ModuleId, string[]>> = {
  orders: ['订单列表', '订单状态', '交易明细'],
  products: ['商品列表', '库存概况', '商品表现'],
  customers: ['客户概况', '客户分群', '复购分析'],
  data: ['数据来源', '导入记录', '数据预览'],
}

export function ModulePage({
  moduleId,
  embedded = false,
}: {
  moduleId: ModuleId
  embedded?: boolean
}) {
  const module = getBusinessModule(moduleId)
  const sidebarCollapsed = useWorkspaceStore((s) => s.sidebarCollapsed)
  const chatWidth = useWorkspaceStore((s) => s.chatWidth)
  const resetLayout = useWorkspaceStore((s) => s.resetLayout)
  const toggleSidebar = useWorkspaceStore((s) => s.toggleSidebar)
  const openChat = useWorkspaceStore((s) => s.setChatOpen)
  const setChatWidth = useWorkspaceStore((s) => s.setChatWidth)

  return (
    <div className={embedded ? 'layout-settings-embedded' : 'page-content module-page'}>
      {!embedded && (
        <div className="page-heading">
          <div>
            <div className="page-kicker">YOUR BUSINESS WORKSPACE</div>
            <h1>
              {module.label}
              <span className="heading-dot" />
            </h1>
            <p>{module.description}</p>
          </div>
          <Badge variant="outline" className="sample-badge">
            {moduleId === 'settings' ? '布局偏好' : '页面预留'}
          </Badge>
        </div>
      )}
      {moduleId === 'settings' ? (
        <Card className="settings-card">
          <CardHeader>
            <div>
              <CardTitle>让工作区适合你</CardTitle>
              <p className="card-subtitle">布局偏好会保存在当前浏览器。</p>
            </div>
            <Columns3 size={20} className="text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="setting-row">
              <div>
                <strong>左侧导航栏</strong>
                <p>收起后以图标显示，为主要内容留出空间。</p>
              </div>
              <Button variant="outline" onClick={toggleSidebar}>
                {sidebarCollapsed ? '展开导航' : '收起导航'}
              </Button>
            </div>
            <div className="setting-row">
              <div>
                <strong>对话区默认宽度</strong>
                <p>当前保存为 {chatWidth}px，实际宽度随窗口空间调整。</p>
              </div>
              <Button
                variant="outline"
                disabled={chatWidth === CHAT_DEFAULT_WIDTH}
                onClick={() => setChatWidth(CHAT_DEFAULT_WIDTH)}
              >
                恢复 {CHAT_DEFAULT_WIDTH}px
              </Button>
            </div>
            <div className="setting-row">
              <div>
                <strong>经营助手</strong>
                <p>右侧展开，与业务页面并排显示。</p>
              </div>
              <Button variant="outline" onClick={() => openChat(true)}>
                <PanelRightOpen />
                打开助手
              </Button>
            </div>
            <div className="setting-footer">
              <span>
                <Check size={14} />
                仅布局偏好在本地保存
              </span>
              <Button variant="secondary" onClick={resetLayout}>
                <RotateCcw />
                重置布局
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : (
        <>
          <div className="module-sections">
            {(moduleSections[moduleId] ?? []).map((label) => (
              <div key={label}>
                <LayoutTemplate size={19} />
                <strong>{label}</strong>
                <span>待接入业务数据</span>
              </div>
            ))}
          </div>
          <Card className="module-placeholder">
            <CardContent>
              <div className="empty-state-icon">
                {moduleId === 'data' ? (
                  <Database size={30} strokeWidth={1.4} />
                ) : (
                  <module.icon size={30} strokeWidth={1.4} />
                )}
              </div>
              <Badge variant="secondary">业务展示区域</Badge>
              <h2>为「{module.label}」留好位置</h2>
              <p>
                页面框架已就绪，后续可在这里接入业务组件和数据。
                <br />
                现在可以展开右侧助手，体验并排布局与宽度调整。
              </p>
              <Button variant="outline" onClick={() => openChat(true)}>
                <PanelRightOpen />
                展开对话区
              </Button>
            </CardContent>
          </Card>
        </>
      )}
    </div>
  )
}
