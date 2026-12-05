import { StatusBadge } from '@/components/business/status-badge'
import { Link } from 'react-router'
import type { SimulationProposal } from '@/api/simulation'
import { InvestigationEvidence } from './investigation-evidence'
import { MerchandiseLabel } from '@/components/business/merchandise-image'
import { Search } from 'lucide-react'
import { dateTime, money, number } from '@/lib/format'
import type { ToolExecution } from './types'
import { profileMoneyLabels, profileRiskLabels, profileTextLabels } from '@/lib/store-profile'
import { PurchaseEvidence } from './purchase-evidence'
import { MetricEvidence } from './metric-evidence'
import { TaskEvidence } from './task-evidence'
import { RadarEvidence } from './radar-evidence'
import { DecisionEvidence } from './decision-evidence'
import { CostEvidence } from './cost-evidence'

function object(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {}
}
const numeric = (value: unknown) => typeof value === 'number' && Number.isFinite(value) ? value : undefined
const labels: Record<string, string> = { stock_lte: '库存上限', keyword: '关键词', page: '页码', page_size: '每页数量', product_id: '商品编号', sku_id: 'SKU 编号', purchase_id: '采购单编号', status: '状态', task_id: '任务编号', opportunity_id: '机会编号', window_days: '窗口天数', start_at: '开始时间', end_at: '截止时间（不含）', limit: '排名数量' }

export function ToolEvidence({ tools }: { tools: ToolExecution[] }) {
  return <div className="chat-tool-list" aria-label="查询依据">
    {tools.map((execution) => <details className="chat-tool" key={execution.id}>
      <summary>
        <strong>{execution.label}</strong><StatusBadge domain="tool" status={execution.status} size="compact" />
      </summary>
      <div className="chat-tool-body">
        <dl className="chat-evidence-meta">
          {Object.entries(object(execution.arguments)).map(([key, value]) => <div key={key}><dt>{labels[key] || key}</dt><dd>{String(value)}</dd></div>)}
        </dl>
        {execution.error && <p className="chat-tool-error">{execution.error}</p>}
        {execution.status === 'stopped' && <p>查询已停止，未取得完成结果。</p>}
        {execution.result !== undefined && <ToolResult execution={execution} />}
      </div>
    </details>)}
  </div>
}

function ToolResult({ execution }: { execution: ToolExecution }) {
  if(['prepare_opportunity_simulation','preview_opportunity_simulation'].includes(execution.name)) {
    const p=(execution.result as {data:SimulationProposal}).data
    return <><strong>{p.product_title||'待关联商品'}</strong><p>{p.summary}</p><p>假设采购 {p.params.quantity} 件 · 观察 {p.params.observation_days} 天 · 目标成交 {p.params.target_units} 件</p>{p.scenarios.map(s=><p key={s.name}>{s.name}：售出 {s.sold_quantity} 件，资金净回流 {money(s.net_cash_recovery)}</p>)}<p>情景只读计算；金额和销量为假设，尚未启动验证。</p><Link className="text-link" to={`/radar?opportunity_id=${String(object(execution.arguments).opportunity_id)}`}>查看机会与验证方案 →</Link></>
  }
  if(execution.name==='get_radar_topic') { const t=object(object(execution.result).data);return <><strong>{String(t.name)}</strong><p>{String(t.source_name)} · {String(t.metric_name)} · 手工记录，来源未核验</p><Link className="text-link" to={`/radar?view=topics&topic_id=${String(t.id)}`}>查看主题与观测 →</Link></> }

  if (['get_inventory_cost', 'get_profit_analysis'].includes(execution.name)) return <CostEvidence execution={execution}/>
  if (['plan_opportunity_investigation','get_opportunity_business_context','search_external_events','get_topic_trend'].includes(execution.name)) return <InvestigationEvidence execution={execution}/>
  if (['create_decision_draft','get_decision','get_decision_history'].includes(execution.name)) return <DecisionEvidence execution={execution}/>
  if (['get_store_memories', 'propose_store_memory', 'get_conversation_history', 'get_tool_evidence', 'get_sales_trend', 'compare_periods', 'get_return_analysis', 'get_profit_analysis'].includes(execution.name)) return <><p>{execution.name === 'propose_store_memory' ? '已保存待确认候选，请在店铺设置确认后生效。' : '以下为本轮查询快照，当前业务状态需重新查询。'}</p><pre className="chat-evidence-json">{JSON.stringify(execution.result, null, 2)}</pre></>
  if (execution.name === 'query_business_tasks' || execution.name === 'get_business_task') return <TaskEvidence execution={execution} />
  if (execution.name === 'query_opportunities' || execution.name === 'get_opportunity') return <RadarEvidence execution={execution} />
  if (execution.name === 'get_product_metrics') return <MetricEvidence execution={execution} />
  if (execution.name === 'query_purchase_orders' || execution.name === 'get_purchase_order') {
    return <PurchaseEvidence execution={execution} />
  }
  const result = object(execution.result)
  const data = object(result.data)
  const meta = object(result.meta)
  const pagination = object(result.pagination)
  const rows = Array.isArray(result.data) ? result.data.map(object) : data.id ? [data] : []
  const ranking = execution.name === 'get_product_sales_rankings'
  const metrics: Record<string, string> = { product_count: '商品数', stock_quantity: '库存总件数', out_of_stock_count: '缺货商品数', low_stock_count: '低库存商品数', stock_lte: '低库存阈值' }
  return <>
    {execution.name === 'get_store_profile' ? <>
      <dl className="chat-evidence-metrics">
        {Object.entries(profileTextLabels).map(([key, label]) => <div key={key}><dt>{label}</dt><dd>{typeof data[key] === 'string' && data[key] ? data[key] as string : '未填写'}</dd></div>)}
        {Object.entries(profileMoneyLabels).map(([key, label]) => <div key={key}><dt>{label}</dt><dd>{numeric(data[key]) === undefined ? '未知' : money(numeric(data[key]))}</dd></div>)}
        <div><dt>风险偏好</dt><dd>{profileRiskLabels[data.risk_preference as keyof typeof profileRiskLabels] ?? '未填写'}</dd></div>
        <div><dt>规划可用额</dt><dd>{numeric(data.planning_cash) === undefined ? '未知' : money(numeric(data.planning_cash))}</dd></div>
        <div><dt>单次试错上限</dt><dd>{numeric(data.effective_trial_cap) === undefined ? '未知' : money(numeric(data.effective_trial_cap))}</dd></div>
      </dl>
      <p>店主填写的规划约束，资金不随订单自动增减；未填写项保持未知。</p>
      <p>资料保存时间：{typeof data.updated_at === 'string' ? dateTime(data.updated_at) : '尚未保存'}</p>
    </> : execution.name === 'get_inventory_summary' ? <dl className="chat-evidence-metrics">
      {Object.entries(metrics).map(([key, label]) => <div key={key}><dt>{label}</dt><dd>{number(numeric(data[key]))}</dd></div>)}
      <p>缺货与低库存分开统计；低库存为 0 &lt; 库存 ≤ 阈值。</p>
    </dl> : rows.length ? <div className="chat-evidence-table"><table>
      <thead><tr><th>商品</th><th>{ranking ? '销量' : '库存'}</th><th>{ranking ? '销售额' : '售价'}</th></tr></thead>
      <tbody>{rows.map((row, i) => <tr key={String(row.id ?? row.product_id ?? i)}>
        <td><MerchandiseLabel title={String(row.title ?? row.product_title ?? '未命名商品')}/><small>#{String(row.id ?? row.product_id ?? '')}</small></td>
        <td>{number(numeric(ranking ? row.quantity : row.stock))}</td>
        <td>{money(numeric(ranking ? row.sales_amount : row.price))}</td>
      </tr>)}</tbody>
    </table></div> : <p><Search size={12} /> 当前查询条件下没有商品记录。</p>}
    {pagination.total !== undefined && <p>第 {String(pagination.page)} 页 · 共 {String(pagination.total)} 条，当前展示 {rows.length} 条。</p>}
    {execution.name === 'get_product' && (data.has_variants ? <>
      <div className="chat-evidence-table"><table><thead><tr><th>颜色</th><th>尺码</th><th>库存</th></tr></thead><tbody>
        {Array.isArray(data.skus) && data.skus.map(object).map(sku => <tr key={String(sku.id)}><td>{String(sku.color)}</td><td>{String(sku.size)}</td><td>{number(numeric(sku.stock))}{sku.stock === 0 ? ' · 缺货' : ''}</td></tr>)}
      </tbody></table></div>
      <p>{object(data.sku_stock_summary).state === 'partial_out_of_stock' ? '部分已建档规格缺货。' : object(data.sku_stock_summary).state === 'all_out_of_stock' ? '所有已建档规格均缺货。' : '以上为已建档规格。'}未建档颜色或尺码保持未知。</p>
    </> : <p>此商品未跟踪颜色尺码，无法判断规格缺货。</p>)}
    {typeof meta.start_at === 'string' && typeof meta.end_at === 'string' && <p>销量范围：{dateTime(meta.start_at)} 至 {dateTime(meta.end_at)}（不含截止时刻）。</p>}
    {typeof meta.generated_at === 'string' && <p>查询时间：{dateTime(meta.generated_at)}</p>}
    {ranking && <p>仅展示销量排名，未上榜不代表没有销售。</p>}
  </>
}
