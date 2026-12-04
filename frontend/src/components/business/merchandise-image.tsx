import { useState } from 'react'
import type { ReactNode } from 'react'
import { merchandiseImage } from '@/lib/merchandise-images'

export function MerchandiseImage({ title, context = '', className = '', eager = false }: { title: string; context?: string; className?: string; eager?: boolean }) {
  const [failed, setFailed] = useState<string>()
  const selected = merchandiseImage(title, context)
  const fallback = '/demo-assets/cloth/cloth-13.png'
  const src = failed === selected && selected !== fallback ? fallback : selected
  return <img className={`merchandise-image ${className}`} src={src} alt={`${title || '服装商品'}的展示配图`} loading={eager ? 'eager' : 'lazy'} decoding="async" onError={() => { if (src === selected && selected !== fallback) setFailed(selected) }} />
}

export function MerchandiseLabel({ title, children, className = '' }: { title: string; children?: ReactNode; className?: string }) {
  return <span className={`merchandise-cell ${className}`}><MerchandiseImage title={title} /><span className="merchandise-cell-label">{children ?? title}</span></span>
}
