# BizPilot 前端

基于 React + TypeScript + Vite、shadcn/ui（沿用项目的 Base UI 风格）、Tailwind CSS、ECharts 和 Zustand 的经营工作空间。

## 本地运行

```powershell
cd C:\Users\Liam\Desktop\BizPilot\frontend
npm install
npm run dev
```

生产构建：`npm run build`。生产预览：`npm run preview`。

## 三列布局

- 左侧：业务导航，支持展开和收起；业务入口集中在 `src/config/navigation.ts`。
- 中间：业务展示区，独立滚动。经营概览、销售分析提供 ECharts 演示看板；订单、商品、客户和数据中心保留页面位置。
- 右侧：经营助手，默认收起。从右侧滑出时压缩中间区域，不覆盖主要内容。中间与右侧之间的分界线可以拖动。

点击顶部「经营助手」或按 `Ctrl / ⌘ + J` 展开和收起；`Esc` 收起。

对话区默认宽度为 380px，最小为 320px，中间区域至少保留 420px。拖动时按可用空间限制最大宽度。分界线可用左右方向键调整，按住 Shift 加快调整；Home / End 调至边界；双击恢复默认宽度。ECharts 通过 ResizeObserver 跟随容器调整尺寸。

可用空间不足以并排展示时，展开助手会临时切换为单独展示对话区；收起后恢复中间内容。左侧导航在小窗口下自动使用图标模式。

Zustand 管理业务导航、对话区开关、宽度和输入草稿。导航收起状态和对话区宽度保存在当前浏览器；每次刷新后对话区仍默认关闭。输入草稿只保存在当前页面内存中。

## 当前范围

这是前端展示框架。看板使用明确标注的本地演示数据，可切换近 7 天 / 近 30 天和图表指标，也可导出当前周期 CSV。商品排名和渠道占比是独立静态演示数据。

对话区提供当前业务上下文、建议问题和草稿输入。尚未接入 LLM、Agent 或后端业务接口，发送按钮保持禁用。

## 目录

```text
src/
  components/
    charts/chart.tsx          # ECharts 生命周期与尺寸观察
    layout/
      app-shell.tsx           # 三列框架、快捷键、空间限制
      sidebar.tsx             # 业务导航
      chat-panel.tsx          # 对话预留区、拖动和键盘调整
    ui/                       # shadcn/ui 官方组件
  config/navigation.ts        # 业务模块定义
  features/
    overview/                 # 演示经营看板和数据
    workspace/module-page.tsx # 业务预留页、布局设置
  hooks/use-element-width.ts  # 可用空间观察
  stores/workspace-store.ts   # Zustand 布局状态
  index.css                   # Tailwind 与 shadcn 主题
  workspace.css               # 工作区布局和响应式样式
```

后续业务页面可在 `features/` 中扩展；模型接入可从 `chat-panel.tsx` 的草稿与当前业务上下文开始。
