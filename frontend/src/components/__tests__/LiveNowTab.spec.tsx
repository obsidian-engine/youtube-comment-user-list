import { render, screen, fireEvent, act } from '@testing-library/react'
import { vi, beforeEach, afterEach, describe, test, expect } from 'vitest'
import { LiveNowTab } from '../LiveNowTab'
import type { UseLiveNowReturn } from '../../hooks/useLiveNow'
import type { LiveStream } from '../../utils/api'

const mockLoad = vi.fn()

vi.mock('../../hooks/useLiveNow', () => ({
  useLiveNow: vi.fn(),
}))

import { useLiveNow } from '../../hooks/useLiveNow'
const mockUseLiveNow = vi.mocked(useLiveNow)

const withViewers: LiveStream = {
  channelId: 'UCa',
  channelName: 'チャンネル A',
  title: '雑談配信',
  url: 'https://www.youtube.com/watch?v=v1',
  startedAt: '2026-12-06T10:05:00Z',
  concurrentViewers: 12345,
}
const withoutViewers: LiveStream = {
  channelId: 'UCb',
  channelName: 'チャンネル B',
  title: 'ゲーム配信',
  url: 'https://www.youtube.com/watch?v=v2',
  startedAt: '2026-12-06T09:00:00Z',
}
const sameChannelSecond: LiveStream = {
  ...withoutViewers,
  title: 'ゲーム配信 (2 枠目)',
  url: 'https://www.youtube.com/watch?v=v3',
}

const base: UseLiveNowReturn = {
  streams: [],
  unconfirmedCount: 0,
  loading: false,
  errorKind: null,
  checkedAt: new Date('2026-12-06T12:34:56Z'),
  load: mockLoad,
}

beforeEach(() => {
  vi.clearAllMocks()
  mockUseLiveNow.mockReturnValue(base)
})

// test で差し替えたブラウザの機能を、ほかの test に引き継がないように元の状態へ復元する
const originalClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard')
const originalExecCommand = Object.getOwnPropertyDescriptor(document, 'execCommand')

function restoreProperty(target: object, key: string, descriptor: PropertyDescriptor | undefined) {
  if (descriptor) {
    Object.defineProperty(target, key, descriptor)
  } else {
    Reflect.deleteProperty(target, key)
  }
}

afterEach(() => {
  vi.useRealTimers()
  restoreProperty(navigator, 'clipboard', originalClipboard)
  restoreProperty(document, 'execCommand', originalExecCommand)
})

describe('LiveNowTab', () => {
  test('表示したときに 1 回だけ取得し、10 分たっても自動では取得しない', () => {
    vi.useFakeTimers()
    render(<LiveNowTab />)
    act(() => {
      vi.advanceTimersByTime(10 * 60 * 1000)
    })
    expect(mockLoad).toHaveBeenCalledTimes(1)
  })

  test('各行にチャンネル名・タイトル・開始時刻 (日本時間の時と分)・人数を表示し、人数が無い行は「非公開」', () => {
    mockUseLiveNow.mockReturnValue({ ...base, streams: [withViewers, withoutViewers] })
    render(<LiveNowTab />)

    expect(screen.getByText('チャンネル A')).toBeInTheDocument()
    expect(screen.getByText('雑談配信')).toBeInTheDocument()
    expect(screen.getByText('19:05')).toBeInTheDocument()
    expect(screen.getByText('12,345')).toBeInTheDocument()
    expect(screen.getByText('非公開')).toBeInTheDocument()
  })

  test('同じチャンネルの 2 本の配信を 2 行とも表示する', () => {
    mockUseLiveNow.mockReturnValue({ ...base, streams: [withoutViewers, sameChannelSecond] })
    render(<LiveNowTab />)

    expect(screen.getByText('ゲーム配信')).toBeInTheDocument()
    expect(screen.getByText('ゲーム配信 (2 枠目)')).toBeInTheDocument()
  })

  test('コピーボタンを押すと、その配信の URL だけをクリップボードへ書き込み、1.5 秒だけ「コピーしました」にする', async () => {
    vi.useFakeTimers()
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    mockUseLiveNow.mockReturnValue({ ...base, streams: [withViewers] })
    render(<LiveNowTab />)

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'コピー' }))
    })

    expect(writeText).toHaveBeenCalledWith('https://www.youtube.com/watch?v=v1')
    expect(screen.getByRole('button', { name: 'コピーしました' })).toBeInTheDocument()
    act(() => {
      vi.advanceTimersByTime(1500)
    })
    expect(screen.getByRole('button', { name: 'コピー' })).toBeInTheDocument()
  })

  test('clipboard の API が使えないときは、選択範囲のコピーで URL を書き込む', async () => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
    let copiedValue = ''
    const execCommand = vi.fn(() => {
      copiedValue = document.querySelector('textarea')?.value ?? ''
      return true
    })
    Object.defineProperty(document, 'execCommand', { value: execCommand, configurable: true })
    mockUseLiveNow.mockReturnValue({ ...base, streams: [withViewers] })
    render(<LiveNowTab />)

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'コピー' }))
    })

    expect(execCommand).toHaveBeenCalledWith('copy')
    expect(copiedValue).toBe('https://www.youtube.com/watch?v=v1')
    expect(screen.getByRole('button', { name: 'コピーしました' })).toBeInTheDocument()
  })

  test('更新ボタンを押すと取得を呼ぶ', async () => {
    render(<LiveNowTab />)
    mockLoad.mockClear()

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: '更新' }))
    })

    expect(mockLoad).toHaveBeenCalledTimes(1)
  })

  test('確認した時刻を秒まで表示する', () => {
    render(<LiveNowTab />)
    expect(screen.getByText(/21:34:56/)).toBeInTheDocument()
  })

  test('一覧が 0 件なら「配信中の人はいません」と表示する', () => {
    render(<LiveNowTab />)
    expect(screen.getByText('配信中の人はいません')).toBeInTheDocument()
  })

  test('一度も確認が終わっていない間は、0 件の文言を表示せずに「確認しています」と表示する', () => {
    mockUseLiveNow.mockReturnValue({ ...base, loading: true, checkedAt: null })
    render(<LiveNowTab />)
    expect(screen.getByText('確認しています')).toBeInTheDocument()
    expect(screen.queryByText('配信中の人はいません')).not.toBeInTheDocument()
  })

  test('確認できなかった人が 1 人以上なら「n 人は確認できませんでした」と表示する', () => {
    mockUseLiveNow.mockReturnValue({ ...base, streams: [withViewers], unconfirmedCount: 3 })
    render(<LiveNowTab />)
    expect(screen.getByText('3 人は確認できませんでした')).toBeInTheDocument()
    expect(screen.getByText('雑談配信')).toBeInTheDocument()
  })

  test('上限の超過のときは原因を表示し、一覧と人数を表示しない', () => {
    mockUseLiveNow.mockReturnValue({ ...base, errorKind: 'quota', streams: [withViewers], unconfirmedCount: 2 })
    render(<LiveNowTab />)

    expect(
      screen.getByText('確認できませんでした。YouTube API の 1 日の上限を超えています'),
    ).toBeInTheDocument()
    expect(screen.queryByText('配信中の人はいません')).not.toBeInTheDocument()
    expect(screen.queryByText('雑談配信')).not.toBeInTheDocument()
    expect(screen.queryByText(/人は確認できませんでした/)).not.toBeInTheDocument()
  })

  test('それ以外のエラーのときは人数を含まない文言を表示する', () => {
    mockUseLiveNow.mockReturnValue({ ...base, errorKind: 'other', streams: [withViewers], unconfirmedCount: 2 })
    render(<LiveNowTab />)

    expect(
      screen.getByText('確認できませんでした。時間をおいて更新してください'),
    ).toBeInTheDocument()
    expect(screen.queryByText(/人は確認できませんでした/)).not.toBeInTheDocument()
  })
})
