import { NavLink } from 'react-router'

const sections = {
  actions: [{ path: '/decisions', label: '行动方案' }, { path: '/tasks', label: '经营任务' }],
  customers: [{ path: '/customers', label: '客户洞察' }, { path: '/reviews', label: '客户评价' }],
}

export function RelatedPageNavigation({ section }: { section: keyof typeof sections }) {
  return <nav className="related-page-navigation" aria-label={section === 'actions' ? '行动中心页面' : '客户洞察页面'}>
    {sections[section].map(item => <NavLink key={item.path} to={item.path} end>{item.label}</NavLink>)}
  </nav>
}
