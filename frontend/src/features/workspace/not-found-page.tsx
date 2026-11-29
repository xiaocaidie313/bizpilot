import { FileQuestionMark } from 'lucide-react'
import { Link } from 'react-router'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/variants'
import { Card, CardContent } from '@/components/ui/card'
import { getBusinessModule } from '@/config/navigation'

export function NotFoundPage() {
  return (
    <div className="page-content module-page">
      <div className="page-heading">
        <div>
          <div className="page-kicker">BIZPILOT WORKSPACE</div>
          <h1>页面未找到</h1>
          <p>这个地址没有对应的业务页面。</p>
        </div>
        <Badge variant="outline" className="sample-badge">
          404
        </Badge>
      </div>
      <Card className="module-placeholder">
        <CardContent>
          <div className="empty-state-icon">
            <FileQuestionMark size={30} strokeWidth={1.4} />
          </div>
          <h2>换个方向，继续探索</h2>
          <p>可以返回经营概览，或从左侧导航选择业务。</p>
          <Link
            to={getBusinessModule('overview').path}
            className={buttonVariants({ variant: 'outline' })}
            data-slot="button"
          >
            返回经营概览
          </Link>
        </CardContent>
      </Card>
    </div>
  )
}
