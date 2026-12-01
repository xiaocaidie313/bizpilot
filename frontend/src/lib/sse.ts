export interface SseEvent {
  event: string
  data: string
  id: string
}

/** Incremental SSE framing. UTF-8 decoding belongs to the byte reader. */
export function createSseParser(onEvent: (event: SseEvent) => void) {
  let line = ''
  let skipLineFeed = false
  let firstCharacter = true
  let eventType = ''
  let lastId = ''
  let data: string[] = []

  const processLine = (value: string) => {
    if (value === '') {
      const frame = { event: eventType || 'message', data: data.join('\n'), id: lastId }
      const dispatch = data.length > 0
      data = []
      eventType = ''
      if (dispatch) onEvent(frame)
      return
    }
    if (value.startsWith(':')) return
    const colon = value.indexOf(':')
    const field = colon < 0 ? value : value.slice(0, colon)
    let content = colon < 0 ? '' : value.slice(colon + 1)
    if (content.startsWith(' ')) content = content.slice(1)
    if (field === 'data') data.push(content)
    else if (field === 'event') eventType = content
    else if (field === 'id' && !content.includes('\0')) lastId = content
    // retry is intentionally not used: POST chat requests are never auto-replayed.
  }

  return {
    push(chunk: string) {
      if (!chunk) return
      if (firstCharacter) {
        firstCharacter = false
        if (chunk.startsWith('\uFEFF')) chunk = chunk.slice(1)
      }
      let start = 0
      for (let index = 0; index < chunk.length; index += 1) {
        const character = chunk[index]
        if (skipLineFeed) {
          skipLineFeed = false
          if (character === '\n') {
            start = index + 1
            continue
          }
        }
        if (character === '\r' || character === '\n') {
          const completeLine = line + chunk.slice(start, index)
          line = ''
          start = index + 1
          skipLineFeed = character === '\r'
          processLine(completeLine)
        }
      }
      line += chunk.slice(start)
    },
    finish() {
      // The SSE specification discards an event not terminated by a blank line.
      line = ''
      data = []
      eventType = ''
    },
  }
}
