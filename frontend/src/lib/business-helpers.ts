import type { FormEvent } from 'react'
import { useSearchParams } from 'react-router'
import type { Query } from '@/api/types'

export function useListParams() {
  const [params, setParams] = useSearchParams()
  const parsedPage = Number(params.get('page'))
  const parsedSize = Number(params.get('page_size'))
  const page = Number.isSafeInteger(parsedPage) && parsedPage > 0 ? parsedPage : 1
  const pageSize = [10, 20, 50, 100].includes(parsedSize) ? parsedSize : 20
  const update = (values: Query) =>
    setParams((previous) => {
      const next = new URLSearchParams(previous)
      Object.entries(values).forEach(([key, value]) => {
        if (value === undefined || value === null || value === '') next.delete(key)
        else next.set(key, String(value))
      })
      if (!('page' in values)) next.delete('page')
      return next
    })
  return { params, page, pageSize, update, pageQuery: { page, page_size: pageSize } }
}
export function formStrings(event: FormEvent<HTMLFormElement>) {
  return Object.fromEntries(new FormData(event.currentTarget).entries()) as Record<string, string>
}
