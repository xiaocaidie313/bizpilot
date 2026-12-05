import { StatusBadge } from '@/components/business/status-badge'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { BusinessCard, ErrorNotice } from '@/components/business/common'
import { useChatSettingsStore } from '@/stores/chat-settings-store'
import { useConnectionStore } from '@/stores/connection-store'
import { DEFAULT_CHAT_ENDPOINT, resolveChatUrl } from './config'

export function ChatSettings() {
  const endpoint = useChatSettingsStore((s) => s.endpoint)
  const connect = useChatSettingsStore((s) => s.connectTimeoutSeconds)
  const idle = useChatSettingsStore((s) => s.idleTimeoutSeconds)
  const save = useChatSettingsStore((s) => s.save)
  const apiBase = useConnectionStore((s) => s.apiBase)
  const shopId = useConnectionStore((s) => s.shopId)
  const [error, setError] = useState<unknown>()
  const [saved, setSaved] = useState(false)
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(undefined)
    setSaved(false)
    try {
      const form = new FormData(event.currentTarget)
      const path = String(form.get('chat_endpoint') ?? '')
      resolveChatUrl(path, apiBase, shopId, window.location.origin)
      save({
        endpoint: path,
        connectTimeoutSeconds: Number(form.get('chat_connect_timeout')),
        idleTimeoutSeconds: Number(form.get('chat_idle_timeout')),
      })
      setSaved(true)
    } catch (reason) {
      setError(reason)
    }
  }
  return (
    <BusinessCard>
      <h2 className="section-title">经营助手 · 流式对话</h2>
      <form className="business-form" key={`${endpoint}:${connect}:${idle}`} onSubmit={submit}>
        <label>
          聊天接口地址
          <Input
            name="chat_endpoint"
            required
            defaultValue={endpoint}
            placeholder={DEFAULT_CHAT_ENDPOINT}
          />
        </label>
        <p className="form-hint">
          支持接口根地址下的相对路径、以 / 开头的路径或完整 HTTP / HTTPS 地址。{'{shop_id}'}{' '}
          会替换成当前店铺 ID，{'{conversation_id}'} 会替换成所选历史会话 ID。
        </p>
        <div className="form-grid">
          <label>
            连接超时（秒）
            <Input
              name="chat_connect_timeout"
              type="number"
              required
              min="5"
              max="600"
              step="1"
              defaultValue={connect}
            />
          </label>
          <label>
            无数据超时（秒）
            <Input
              name="chat_idle_timeout"
              type="number"
              required
              min="5"
              max="600"
              step="1"
              defaultValue={idle}
            />
          </label>
        </div>
        <p className="form-hint">
          切换聊天接口、店铺或接口根地址会停止当前回复，并切换到对应会话。对话和查询记录保存在服务端，刷新后可从历史会话恢复。
        </p>
        <ErrorNotice error={error} />
        {saved && (
          <p className="success-notice" role="status"><StatusBadge status="saved" label="已保存" size="compact" />
            聊天配置已保存。
          </p>
        )}
        <div className="form-actions">
          <Button type="submit">保存聊天配置</Button>
        </div>
      </form>
    </BusinessCard>
  )
}
