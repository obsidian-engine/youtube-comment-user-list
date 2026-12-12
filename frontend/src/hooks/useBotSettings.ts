import { useCallback, useEffect, useState } from 'react'
import {
  getBotSettings,
  putBotSettings,
  postBotPhrase,
  putBotPhrase,
  deleteBotPhrase,
} from '../utils/api'
import { BackendError } from '../utils/api'
import type { BotPhraseChange, BotSettings } from '../domain/types'

// liveKey は配信の status と videoId。配信が終わるか切り替わるとサーバ側で自動でオフになるので、変わったら読み直す
export function useBotSettings(liveKey?: string) {
  const [settings, setSettings] = useState<BotSettings | null>(null)
  const [error, setError] = useState<string | null>(null)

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

  // 一言の登録・変更・削除。失敗の理由を返す (成功なら null)。
  // 理由は操作した行の近くに表示するので、hook では保持しない
  const request = useCallback(async (call: () => Promise<BotSettings>) => {
    try {
      setSettings(await call())
      return null
    } catch (e) {
      return e instanceof BackendError && e.httpCode === 400 ? e.message : ''
    }
  }, [])
  const addPhrase = useCallback((text: string) => request(() => postBotPhrase(text)), [request])
  const updatePhrase = useCallback(
    (id: string, change: BotPhraseChange) => request(() => putBotPhrase(id, change)),
    [request],
  )
  const deletePhrase = useCallback((id: string) => request(() => deleteBotPhrase(id)), [request])

  return { settings, error, toggle, addPhrase, updatePhrase, deletePhrase }
}
