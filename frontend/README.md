# BizPilot 前端

基于 React + TypeScript + Vite、React Router、shadcn/ui（沿用项目的 Base UI 风格）、Tailwind CSS、ECharts 和 Zustand 的经营工作空间。

## 本地运行

```powershell
cd C:\Users\Liam\Desktop\BizPilot\frontend
npm install
npm run dev
```

生产构建：`npm run build`。生产预览：`npm run preview`。

## 业务路由

使用 BrowserRouter 和嵌套布局路由。左侧导航和右侧对话区属于共享的 AppShell，只有中间区域通过 Outlet 切换；页面切换会保留导航折叠状态、对话区开关、宽度和草稿。

| 路径         | 页面       |
| ------------ | ---------- |
| `/overview`  | 经营概览   |
| `/sales`     | 销售分析   |
| `/orders`    | 订单管理   |
| `/products`  | 商品与库存 |
| `/customers` | 客户洞察   |
| `/data`      | 数据中心   |
| `/settings`  | 工作区设置 |

访问 `/` 会替换当前历史记录并跳转到 `/overview`。未知路径显示 404 页面，可以返回经营概览。业务地址支持直接访问、刷新定位和浏览器前进后退；面包屑、导航高亮、页面标题和聊天上下文由 URL 决定。

路径与业务信息统一定义在 `src/config/navigation.ts`，路由装配位于 `src/router/routes.tsx`。新增业务页面时，在导航配置中添加路径，并在路由装配中指定对应组件。评价管理对应 `/reviews`。

Vite 开发和预览服务支持前端路由回退。部署 `dist` 时，Web 服务器需要将非静态资源、非 API 的前端路径回退到 `index.html`，否则直接访问或刷新 `/orders` 等地址可能返回服务器 404。

## 三列布局

- 左侧：业务导航，支持展开和收起；业务入口集中在 `src/config/navigation.ts`。
- 中间：业务展示区，独立滚动。经营概览、销售、订单、商品库存、客户、评价、数据任务及设置均通过 RESTful 接口读取和写入数据。
- 右侧：经营助手，默认收起。从右侧滑出时压缩中间区域，不覆盖主要内容。中间与右侧之间的分界线可以拖动。

点击顶部「经营助手」或按 `Ctrl / ⌘ + J` 展开和收起；`Esc` 收起。

对话区默认宽度为 380px，最小为 320px，中间区域至少保留 420px。拖动时按可用空间限制最大宽度。分界线可用左右方向键调整，按住 Shift 加快调整；Home / End 调至边界；双击恢复默认宽度。ECharts 通过 ResizeObserver 跟随容器调整尺寸。

可用空间不足以并排展示时，展开助手会临时切换为单独展示对话区；收起后恢复中间内容。左侧导航在小窗口下自动使用图标模式。

Zustand 管理导航折叠、对话区开关、宽度、聊天会话和输入草稿；当前业务页面由路由管理。导航收起状态和对话区宽度保存在当前浏览器；每次刷新后对话区仍默认关闭。聊天和草稿只保存在当前页面内存中，切换业务路由不会清空。

## 当前范围

默认接口根地址为 `/api/v1`，当前店铺 ID 为 `1`。开发和预览服务将 `/api` 转发至 `http://127.0.0.1:8080`；可复制 `.env.example` 为 `.env.local` 调整代理，修改后重启 Vite。在「工作区设置」中也可修改接口根地址与当前店铺 ID。

前端已接入接口清单中的商品、客户、订单、库存、统计、评价、退款、店铺与导入导出资源。请求、DTO、错误解析分别位于 `src/api/`，页面均有加载、错误重试、空数据与表单提交状态。旧演示数据文件仍保留，但业务页面不再导入它，不会在服务失败时回退到演示数字。

看板按已完成订单展示成交额、成交订单数、成交客户数和客单价。金额按整数分传输、按元显示；日期按 Asia/Shanghai 转换为左闭右开的接口范围。利润和渠道分析不在本阶段接口中，已从看板移除。导出按钮创建服务端导出任务，而不是导出当前分页或静态样本。

商品、客户和订单支持查询、录入、详情及对应管理动作。库存调整、客户偏好、评价、退款和数据任务分别通过其独立接口处理。订单创建不提交客户端计算的金额，库存和状态转换由服务端判断。未提供的接口显示错误，不会显示虚构的成功。

后端业务实现及 `backend/openapi.json` 已具备，前端按其实际字段接入概览指标、增长率、分页、库存、客户偏好及导入导出。2026-11-29 已在真实 PostgreSQL 和浏览器中验证商品、客户、订单、库存、评价、退款、统计及文件任务，构建与 lint 通过。接口细节见 [前端接口接入说明](docs/api-contract.md)，本机启动地址和验证结果见 [真实联调记录](docs/integration-2026-11-29.md)。

对话区已适配可配置的 POST SSE：支持消息历史、逐段回复、停止生成、保留部分内容、错误提示、手动重新生成及新建对话。Enter 发送，Shift + Enter 换行，兼容中文输入法。收起侧栏或切换业务页面会保留当前请求；切换接口或店铺会停止原回复并隔离会话。

在「工作区设置 → 经营助手 · 流式对话」配置聊天地址和连接 / 无数据超时。默认路径为 `shops/{shop_id}/chat/stream`，基于当前接口根地址解析，也支持完整 URL。同仓库后端现已提供该默认接口并复用 agent 模型配置，支持本文请求及会话关联元数据。真实模型当前返回 HTTP 402（余额不足），真实生成尚未验收通过。请求体、事件样例、环境变量和生命周期详见 [聊天 SSE 接入约定](docs/chat-sse.md)。

## 目录

```text
src/
  api/                       # 统一 HTTP 请求、业务服务和 DTO
  components/
    charts/chart.tsx          # ECharts 生命周期与尺寸观察
    layout/
      app-shell.tsx           # 三列框架、快捷键、空间限制
      sidebar.tsx             # 业务导航
      chat-panel.tsx          # 流式对话、拖动和键盘调整
    ui/                       # shadcn/ui 官方组件
  config/navigation.ts        # 业务模块定义
  features/
    chat/                     # POST SSE 协议、请求状态、消息与聊天配置
    overview/                 # 接口经营看板
    products/                 # 商品与库存
    customers/                # 客户与购买分析
    orders/                   # 订单、评价与退款登记
    reviews/                  # 评价列表和统计
    data/                     # 导入导出任务
    settings/                 # 接口连接与店铺设置
    workspace/module-page.tsx # 业务预留页、布局设置
    workspace/not-found-page.tsx # 未知路由的 404 页面
  router/routes.tsx           # 嵌套路由与首页跳转
  hooks/use-business-module.ts # 从 URL 获取当前业务上下文
  hooks/use-element-width.ts  # 可用空间观察
  stores/workspace-store.ts   # Zustand 布局状态
  stores/connection-store.ts  # 当前店铺、接口地址与数据失效通知
  stores/chat-store.ts        # 按连接和店铺隔离的内存会话
  stores/chat-settings-store.ts # 聊天接口与超时配置
  index.css                   # Tailwind 与 shadcn 主题
  workspace.css               # 工作区布局和响应式样式
```

后续业务页面可在 `features/` 中扩展；聊天服务协议适配集中在 `features/chat/stream-protocol.ts`。

推荐从仓库根目录运行 `start-local.ps1`，使用 http://localhost:5173 → http://127.0.0.1:8080；脚本每次编译当前后端。2026-12-01 已重新通过前端全部 46 个业务 API 方法及页面交互验证，范围与限制见 [本地联调记录](docs/integration-2026-12-01.md)。

库存助手第一步已接入 Eino ADK 事件：查询过程展示工具名称、状态、条件及可展开依据，库存/商品/销量按业务字段展示；失败或停止后保留已完成结果。最终答案整段返回。聊天与工具记录仅在页面内存保存，刷新清空。参见 [第一步记录](../docs/steps/01-inventory-agent.md)。
