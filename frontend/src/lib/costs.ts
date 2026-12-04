import { money } from './format'

export const costMoney = (value: number | null | undefined) => value == null ? '未知' : money(value)
