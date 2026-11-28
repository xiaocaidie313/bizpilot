export function money(cents: number | null | undefined) {
  if (cents == null || !Number.isFinite(cents)) return '—'
  return new Intl.NumberFormat('zh-CN', {
    style: 'currency',
    currency: 'CNY',
    minimumFractionDigits: 2,
  }).format(cents / 100)
}
export function toCents(text: string) {
  const value = text.trim()
  if (!/^\d+(\.\d{1,2})?$/.test(value)) throw new Error('金额必须为非负数，最多两位小数。')
  const [whole, fraction = ''] = value.split('.')
  const cents = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  if (!Number.isSafeInteger(cents)) throw new Error('金额超出可处理范围。')
  return cents
}
export function number(value: number | null | undefined) {
  return value == null || !Number.isFinite(value) ? '—' : value.toLocaleString('zh-CN')
}
export function percent(value: number | null | undefined) {
  return value == null || !Number.isFinite(value) ? '—' : `${(value * 100).toFixed(1)}%`
}
export function dateTime(value?: string | null) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.valueOf())
    ? '—'
    : new Intl.DateTimeFormat('zh-CN', {
        dateStyle: 'short',
        timeStyle: 'short',
        timeZone: 'Asia/Shanghai',
      }).format(date)
}
export function positiveId(value: string) {
  const id = Number(value)
  if (!Number.isSafeInteger(id) || id <= 0) throw new Error('ID 必须为正整数。')
  return id
}
function dateParts(value: Date) {
  const parts = new Intl.DateTimeFormat('en', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(value)
  return Object.fromEntries(parts.map((part) => [part.type, part.value]))
}
export function dayOffset(value: string, offset: number) {
  const [y, m, d] = value.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d + offset)).toISOString().slice(0, 10)
}
export function presetRange(days: number) {
  const p = dateParts(new Date())
  const end = `${p.year}-${p.month}-${p.day}`
  return { start: dayOffset(end, 1 - days), end }
}
export function rangeQuery(start: string, end: string) {
  if (
    !/^\d{4}-\d{2}-\d{2}$/.test(start) ||
    !/^\d{4}-\d{2}-\d{2}$/.test(end) ||
    start > end ||
    dayOffset(start, 0) !== start ||
    dayOffset(end, 0) !== end
  )
    throw new Error('请选择有效的起止日期。')
  return {
    start_at: `${start}T00:00:00+08:00`,
    end_at: `${dayOffset(end, 1)}T00:00:00+08:00`,
    timezone: 'Asia/Shanghai',
  }
}
