export const dailyData = Array.from({ length: 30 }, (_, i) => {
  const date = new Date(2026, 9, 29 + i)
  const revenue = [
    5260, 4830, 6180, 5540, 6820, 8120, 7480, 6240, 7120, 6580, 7890, 8460, 9320, 8120, 7380, 8260,
    7540, 9180, 8720, 10320, 9840, 8760, 9420, 10580, 9840, 11460, 10240, 12680, 11840, 13260,
  ][i]
  return {
    date: `${date.getMonth() + 1}/${date.getDate()}`,
    revenue,
    previous: Math.round(revenue * (0.7 + (i % 4) * 0.055)),
    orders: Math.round(revenue / (168 + (i % 5) * 8)),
    profit: Math.round(revenue * (0.26 + (i % 4) * 0.015)),
    customers: Math.round(revenue / (240 + (i % 3) * 16)),
  }
})

export const channels = [
  { name: '线上商城', share: 42, color: '#4975ed' },
  { name: '线下门店', share: 28, color: '#8da9f4' },
  { name: '社交电商', share: 20, color: '#b8cbfa' },
  { name: '其他渠道', share: 10, color: '#e2e9fa' },
]

export const products = [
  {
    name: '日常随行保温杯',
    category: '生活器具',
    initials: '杯',
    color: '#e8edf5',
    sold: 326,
    revenue: 38468,
    change: '+18.6%',
  },
  {
    name: '经典帆布托特包',
    category: '出行配件',
    initials: '包',
    color: '#e9eee8',
    sold: 284,
    revenue: 28116,
    change: '+12.3%',
  },
  {
    name: '桌面收纳组合',
    category: '居家生活',
    initials: '物',
    color: '#eee9e4',
    sold: 218,
    revenue: 18748,
    change: '+8.2%',
  },
  {
    name: '香氛蜡烛礼盒',
    category: '生活方式',
    initials: '香',
    color: '#eeebf3',
    sold: 186,
    revenue: 29574,
    change: '+24.1%',
  },
]

export const currency = (value: number) =>
  new Intl.NumberFormat('zh-CN', {
    style: 'currency',
    currency: 'CNY',
    maximumFractionDigits: 0,
  }).format(value)
