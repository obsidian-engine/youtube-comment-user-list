import { renderHook, act } from '@testing-library/react'
import { vi, describe, test, expect, beforeEach, afterEach } from 'vitest'
import { useLiveNow } from '../useLiveNow'
import { BackendError } from '../../utils/api'
import type { LiveNowResponse } from '../../utils/api'
import type { LiveStream } from '../../domain/types'

const mockGetLiveNow = vi.fn()

vi.mock('../../utils/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../utils/api')>()
  return {
    ...actual,
    getLiveNow: (...args: unknown[]) => mockGetLiveNow(...args),
  }
})

function stream(channelId: string, startedAt: string): LiveStream {
  return {
    channelId,
    channelName: channelId,
    title: `${channelId} の配信`,
    url: `https://www.youtube.com/watch?v=${channelId}`,
    startedAt,
  }
}

function abortError(): Error {
  const e = new Error('aborted')
  e.name = 'AbortError'
  return e
}

describe('useLiveNow', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => {})
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  test('取得した一覧を開始時刻の新しい順に並べ替える', async () => {
    const res: LiveNowResponse = {
      streams: [
        stream('old', '2026-12-06T08:00:00Z'),
        stream('mid', '2026-12-06T09:00:00Z'),
        stream('new', '2026-12-06T10:00:00Z'),
      ],
      unconfirmedCount: 2,
    }
    mockGetLiveNow.mockResolvedValue(res)
    const { result } = renderHook(() => useLiveNow())

    await act(async () => {
      await result.current.load()
    })

    expect(result.current.streams.map((s) => s.channelId)).toEqual(['new', 'mid', 'old'])
    expect(result.current.unconfirmedCount).toBe(2)
    expect(result.current.errorKind).toBeNull()
    expect(result.current.loading).toBe(false)
  })

  test('取得が終わった時刻を、成功のときに記録する', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-06T12:34:56Z'))
    mockGetLiveNow.mockResolvedValue({ streams: [], unconfirmedCount: 0 })
    const { result } = renderHook(() => useLiveNow())

    await act(async () => {
      await result.current.load()
    })

    expect(result.current.checkedAt?.toISOString()).toBe('2026-12-06T12:34:56.000Z')
  })

  test('code が quota_exceeded の 429 は「上限の超過」に分類し、一覧を消して時刻を記録する', async () => {
    mockGetLiveNow.mockResolvedValueOnce({
      streams: [stream('a', '2026-12-06T10:00:00Z')],
      unconfirmedCount: 1,
    })
    mockGetLiveNow.mockRejectedValueOnce(
      new BackendError('quota', { code: 'quota_exceeded', httpCode: 429 }),
    )
    const { result } = renderHook(() => useLiveNow())

    await act(async () => {
      await result.current.load()
    })
    const firstCheckedAt = result.current.checkedAt
    await act(async () => {
      await result.current.load()
    })

    expect(result.current.errorKind).toBe('quota')
    expect(result.current.streams).toEqual([])
    expect(result.current.unconfirmedCount).toBe(0)
    expect(result.current.checkedAt).not.toBeNull()
    expect(result.current.checkedAt).not.toBe(firstCheckedAt)
  })

  test.each([
    ['code の無い 502', new BackendError('bad gateway', { httpCode: 502 })],
    ['code の無い 500', new BackendError('internal', { httpCode: 500 })],
    ['通信の失敗', new TypeError('Failed to fetch')],
  ])('%s は「それ以外」に分類する', async (_name, err) => {
    mockGetLiveNow.mockRejectedValue(err)
    const { result } = renderHook(() => useLiveNow())

    await act(async () => {
      await result.current.load()
    })

    expect(result.current.errorKind).toBe('other')
    expect(result.current.streams).toEqual([])
    expect(result.current.checkedAt).not.toBeNull()
  })

  test('1 回目の取得が終わる前に 2 回目を呼ぶと、1 回目が中断されても 2 回目が終わるまで読み込み中のまま', async () => {
    let resolveSecond: (v: LiveNowResponse) => void = () => {}
    mockGetLiveNow.mockImplementationOnce(
      (signal: AbortSignal) =>
        new Promise((_resolve, reject) => {
          signal.addEventListener('abort', () => reject(abortError()))
        }),
    )
    mockGetLiveNow.mockImplementationOnce(
      () =>
        new Promise<LiveNowResponse>((resolve) => {
          resolveSecond = resolve
        }),
    )
    const { result } = renderHook(() => useLiveNow())

    let first: Promise<void> = Promise.resolve()
    act(() => {
      first = result.current.load()
    })
    let second: Promise<void> = Promise.resolve()
    act(() => {
      second = result.current.load()
    })
    await act(async () => {
      await first
    })

    expect(result.current.loading).toBe(true)
    expect(result.current.errorKind).toBeNull()
    expect(result.current.checkedAt).toBeNull()

    await act(async () => {
      resolveSecond({ streams: [stream('a', '2026-12-06T10:00:00Z')], unconfirmedCount: 0 })
      await second
    })

    expect(result.current.loading).toBe(false)
    expect(result.current.streams.map((s) => s.channelId)).toEqual(['a'])
    expect(result.current.checkedAt).not.toBeNull()
  })

  test('エラーの後に更新したときは、新しい取得が終わるまでエラーの分類を返し続ける', async () => {
    mockGetLiveNow.mockRejectedValueOnce(new BackendError('bad gateway', { httpCode: 502 }))
    mockGetLiveNow.mockImplementationOnce(() => new Promise(() => {}))
    const { result } = renderHook(() => useLiveNow())

    await act(async () => {
      await result.current.load()
    })
    act(() => {
      void result.current.load()
    })

    expect(result.current.loading).toBe(true)
    expect(result.current.errorKind).toBe('other')
  })

  test('読み込んでいる間は前回の一覧を返し続ける', async () => {
    mockGetLiveNow.mockResolvedValueOnce({
      streams: [stream('a', '2026-12-06T10:00:00Z')],
      unconfirmedCount: 0,
    })
    mockGetLiveNow.mockImplementationOnce(() => new Promise(() => {}))
    const { result } = renderHook(() => useLiveNow())

    await act(async () => {
      await result.current.load()
    })
    act(() => {
      void result.current.load()
    })

    expect(result.current.loading).toBe(true)
    expect(result.current.streams.map((s) => s.channelId)).toEqual(['a'])
  })
})
