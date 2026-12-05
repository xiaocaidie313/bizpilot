// This is display protection, never a parser or a tool execution mechanism.
export function hasToolProtocol(text: string) {
  return /<\s*[/\\]*\s*(?:[|｜]+|tool_calls?\b|function_calls\b)/i.test(text)
}
export const toolProtocolNotice = '这条回复未正确提交工具调用，无法据此确认保存成功。请查看已有草稿，或重新生成。'
