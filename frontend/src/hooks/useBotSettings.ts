import { useCallback, useEffect, useState } from 'react'
import { getBotSettings, putBotConfig, putBotSettings, putBotTemplate, deleteBotTemplate } from '../utils/api'
import { BackendError } from '../utils/api'
import type { BotSettings, BotTemplate } from '../utils/api'

// liveKey は配信の status と videoId。配信が終わるか切り替わるとサーバ側で自動でオフになるので、変わったら読み直す
export function useBotSettings(liveKey?: string) {
  const [settings, setSettings] = useState<BotSettings | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [configError, setConfigError] = useState<string | null>(null)
  const [templateError, setTemplateError] = useState<string | null>(null)

  const load = useCallback(async () => {
    try {
      setSettings(await getBotSettings())
    } catch {
      setError('Bot の設定を読み込めませんでした')
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load, liveKey])

  // 画面を先に切り替え、保存に失敗したら元の状態に戻す
  const toggle = useCallback(async () => {
    if (!settings) return
    const before = settings
    setError(null)
    setSettings({ ...settings, enabled: !settings.enabled })
    try {
      setSettings(await putBotSettings(!before.enabled))
    } catch {
      setSettings(before)
      setError('Bot の設定を保存できませんでした。もう一度試してください')
      // 配信が終わって保存を断られた場合に備え、配信中かどうかを読み直す。
      // 読み直しに失敗しても、表示中の保存のエラーは上書きしない
      getBotSettings().then(setSettings, () => {})
    }
  }, [settings])

  // 文言と間隔を保存する。成功なら true。失敗したら入力を残したまま、理由を configError に設定する
  const saveConfig = useCallback(async (messages: string[], intervalMinutes: number) => {
    setConfigError(null)
    try {
      setSettings(await putBotConfig(messages, intervalMinutes))
      return true
    } catch (e) {
      const detail = e instanceof BackendError && e.httpCode === 400 ? `: ${e.message}` : ''
      setConfigError(`文言と間隔を保存できませんでした${detail}`)
      return false
    }
  }, [])

  // テンプレートの登録。成功なら true。失敗したら理由を templateError に設定する
  const changeTemplate = useCallback(async (request: () => Promise<BotSettings>, action: string) => {
    setTemplateError(null)
    try {
      setSettings(await request())
      return true
    } catch (e) {
      const detail = e instanceof BackendError && e.httpCode === 400 ? `: ${e.message}` : ''
      setTemplateError(`テンプレートを${action}できませんでした${detail}`)
      return false
    }
  }, [])
  const saveTemplate = useCallback((t: BotTemplate) => changeTemplate(() => putBotTemplate(t), '登録'), [changeTemplate])

  // テンプレートの切り替えと削除。テンプレートの枠だけに理由を表示するため、configError と templateError を使わず、
  // 失敗の理由を返す (成功なら null)
  const request = useCallback(async (call: () => Promise<BotSettings>) => {
    // 切り替えか削除を始めた時点で、表示中の前の失敗を消す。失敗したときは、テンプレートの枠に理由を表示する
    setConfigError(null)
    setTemplateError(null)
    try {
      setSettings(await call())
      return null
    } catch (e) {
      return e instanceof BackendError && e.httpCode === 400 ? e.message : ''
    }
  }, [])
  const applyTemplate = useCallback((t: BotTemplate) => request(() => putBotConfig(t.messages, t.intervalMinutes)), [request])
  const deleteTemplate = useCallback((name: string) => request(() => deleteBotTemplate(name)), [request])

  return { settings, error, configError, templateError, toggle, saveConfig, saveTemplate, applyTemplate, deleteTemplate }
}
