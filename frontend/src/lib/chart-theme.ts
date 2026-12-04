/** Resolve CSS tokens to concrete colors for ECharts' canvas renderer. */
export function chartTheme() {
  const style = getComputedStyle(document.documentElement)
  const color = (token: string) => style.getPropertyValue(token).trim()
  return {
    current: color('--chart-1'),
    comparison: color('--chart-2'),
    palette: [1, 2, 3, 4, 5].map((index) => color(`--chart-${index}`)),
    foreground: color('--foreground'),
    muted: color('--muted-foreground'),
    border: color('--border'),
    surface: color('--card'),
    area: color('--ui-highlight-soft'),
  }
}
