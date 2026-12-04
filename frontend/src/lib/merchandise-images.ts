import catalog from './merchandise-images.json'

const normalize = (value: string) => value.normalize('NFKC').toLowerCase().replace(/\s+/g, '')
const stableHash = (value: string) => { let hash = 0; for (let i = 0; i < value.length; i++) hash = ((hash * 31) + value.charCodeAt(i)) >>> 0; return hash }

export function merchandiseImage(title: string, context = '') {
  const text = normalize(title)
  const exact = Object.entries(catalog.product_images).find(([name]) => text.includes(normalize(name)))
  if (exact) return catalog.base + exact[1]
  const keywords = normalize(title + ' ' + context)
  const rule = catalog.rules.find(rule => rule.keywords.some(word => keywords.includes(normalize(word))))
  const choices = rule?.assets ?? catalog.default_assets
  return catalog.base + choices[stableHash(text) % choices.length]
}
