import type { ReactNode } from 'react'
import { X } from 'lucide-react'
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'

export function DecisionDialog({id,onClose,children}:{id:number;onClose:()=>void;children:ReactNode}) {
 return <Dialog open onOpenChange={open=>{if(!open)onClose()}}>
  <DialogContent className="decision-dialog" showCloseButton={false}>
   <header className="decision-dialog-header"><div><DialogTitle>行动方案详情 · #{id}</DialogTitle><DialogDescription>核对经营判断、执行事项与停止条件。</DialogDescription></div><Button variant="ghost" size="icon" aria-label="关闭行动方案详情" onClick={onClose}><X/></Button></header>
   <div className="decision-dialog-body">{children}</div>
  </DialogContent>
 </Dialog>
}
