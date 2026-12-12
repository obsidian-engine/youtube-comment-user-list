import { useState, useCallback, useRef } from 'react'
import { getLiveNow, BackendError } from '../utils/api'
import type { LiveStream } from '../domain/types'
import { logger } from '../utils/logger'

export type LiveNowErrorKind = 'quota' | 'other'

export interface UseLiveNowReturn {
  streams: LiveStream[]
  unconfirmedCount: number
  loading: boolean
  errorKind: LiveNowErrorKind | null
  checkedAt: Date | null
  load: () => Promise<void>
}

// 'quota_exceeded' は backend の domain.ErrCodeQuotaExceeded と同じ値
function classifyError(e: unknown): LiveNowErrorKind {
  return e instanceof BackendError && e.code === 'quota_exceeded' ? 'quota' : 'other'
}

export function useLiveNow(): UseLiveNowReturn {
  const [streams, setStreams] = useState<LiveStream[]>([])
  const [unconfirmedCount, setUnconfirmedCount] = useState(0)
  const [loading, setLoading] = useState(false)
  const [errorKind, setErrorKind] = useState<LiveNowErrorKind | null>(null)
  const [checkedAt, setCheckedAt] = useState<Date | null>(null)

  const controllerRef = useRef<AbortController | null>(null)

  const load = useCallback(async () => {
    controllerRef.current?.abort()
    const controller = new AbortController()
    controllerRef.current = controller
    setLoading(true)
    // 中断した取得が新しい取得より後に終わると、古い結果と読み込み終了の表示で新しい取得の状態を上書きしてしまう
    // そのため、最後に始めた取得のときだけ状態を更新する
    const isCurrent = () => controllerRef.current === controller

    try {
      const res = await getLiveNow(controller.signal)
      if (!isCurrent()) return
      const sorted = [...res.streams].sort(
        (a, b) => Date.parse(b.startedAt) - Date.parse(a.startedAt),
      )

      setStreams(sorted)
      setUnconfirmedCount(res.unconfirmedCount)
      setErrorKind(null)
    } catch (e) {
      if (!isCurrent()) return
      logger.error('useLiveNow.load failed:', e)
      setStreams([])
      setUnconfirmedCount(0)
      setErrorKind(classifyError(e))
    } finally {
      if (isCurrent()) {
        setCheckedAt(new Date())
        setLoading(false)
      }
    }
  }, [])

  return { streams, unconfirmedCount, loading, errorKind, checkedAt, load }
}
