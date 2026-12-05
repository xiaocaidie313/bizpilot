import { Badge } from '@/components/ui/badge'
import { statusPresentation } from '@/lib/status-presentation'
import type { StatusDomain } from '@/lib/status-presentation'
import './status-badge.css'

export function StatusBadge({ status, domain = 'general', label, size = 'default' }: {
  status: string
  domain?: StatusDomain
  label?: string
  size?: 'default' | 'compact'
}) {
  const presentation = statusPresentation(status, domain)
  const Icon = presentation.icon
  return <Badge variant="outline" className="status-badge" data-status={status} data-domain={domain} data-tone={presentation.tone} data-size={size} data-busy={presentation.busy || undefined}>
    <Icon data-icon="inline-start" aria-hidden="true" />
    {label ?? presentation.label}
  </Badge>
}
