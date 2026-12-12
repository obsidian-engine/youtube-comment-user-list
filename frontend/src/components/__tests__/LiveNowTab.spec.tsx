import { render, screen, fireEvent, act, within } from '@testing-library/react'
import { vi, beforeEach, afterEach, describe, test, expect } from 'vitest'
import { LiveNowTab } from '../LiveNowTab'
import type { UseLiveNowReturn } from '../../hooks/useLiveNow'
import type { LiveStream } from '../../domain/types'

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

    // 名前は配信者のボタンにも表示されるので、表の中だけを確かめる
    expect(within(screen.getByRole('table')).getByText('チャンネル A')).toBeInTheDocument()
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
    mockUseLiveNow.mockReturnValue({
      ...base,
      errorKind: 'quota',
      streams: [withViewers],
      unconfirmedCount: 2,
    })
    render(<LiveNowTab />)

    expect(
      screen.getByText('確認できませんでした。YouTube API の 1 日の上限を超えています'),
    ).toBeInTheDocument()
    expect(screen.queryByText('配信中の人はいません')).not.toBeInTheDocument()
    expect(screen.queryByText('雑談配信')).not.toBeInTheDocument()
    expect(screen.queryByText(/人は確認できませんでした/)).not.toBeInTheDocument()
  })

  test('それ以外のエラーのときは人数を含まない文言を表示する', () => {
    mockUseLiveNow.mockReturnValue({
      ...base,
      errorKind: 'other',
      streams: [withViewers],
      unconfirmedCount: 2,
    })
    render(<LiveNowTab />)

    expect(
      screen.getByText('確認できませんでした。時間をおいて更新してください'),
    ).toBeInTheDocument()
    expect(screen.queryByText(/人は確認できませんでした/)).not.toBeInTheDocument()
  })
})

describe('LiveNowTab の並べ替え・検索・配信者の絞り込み', () => {
  const mahjong: LiveStream = {
    channelId: 'UCc',
    channelName: 'チャンネル C',
    title: '【麻雀】段位戦',
    url: 'https://www.youtube.com/watch?v=v4',
    startedAt: '2026-12-06T08:00:00Z',
    concurrentViewers: 7,
  }
  // 開始時刻: withViewers 10:05 > withoutViewers 09:00 = sameChannelSecond 09:00 > mahjong 08:00
  const all = [withViewers, withoutViewers, sameChannelSecond, mahjong]

  function titlesInOrder(): string[] {
    const rows = screen.getAllByRole('row').slice(1)
    return rows.map((r) => within(r).getByRole('link').textContent ?? '')
  }

  beforeEach(() => {
    mockUseLiveNow.mockReturnValue({ ...base, streams: all })
  })

  test('開始の見出しを押すたびに、新しい順と古い順が切り替わる', () => {
    render(<LiveNowTab />)
    expect(titlesInOrder()[0]).toBe('雑談配信')

    fireEvent.click(screen.getByRole('button', { name: /開始/ }))
    expect(titlesInOrder()[0]).toBe('【麻雀】段位戦')
    expect(titlesInOrder()[3]).toBe('雑談配信')

    fireEvent.click(screen.getByRole('button', { name: /開始/ }))
    expect(titlesInOrder()[0]).toBe('雑談配信')
  })

  test('検索した語をタイトルに含む配信だけを表示する', () => {
    render(<LiveNowTab />)
    fireEvent.change(screen.getByRole('textbox', { name: 'タイトルで検索' }), {
      target: { value: '麻雀' },
    })

    expect(titlesInOrder()).toEqual(['【麻雀】段位戦'])
  })

  test('英字の検索は大文字と小文字を区別しない', () => {
    mockUseLiveNow.mockReturnValue({
      ...base,
      streams: [{ ...withViewers, title: 'APEX ランク' }, mahjong],
    })
    render(<LiveNowTab />)
    fireEvent.change(screen.getByRole('textbox', { name: 'タイトルで検索' }), {
      target: { value: 'apex' },
    })

    expect(titlesInOrder()).toEqual(['APEX ランク'])
  })

  test('検索に合う配信が無いときは、配信中の人がいない文言と区別して表示する', () => {
    render(<LiveNowTab />)
    fireEvent.change(screen.getByRole('textbox', { name: 'タイトルで検索' }), {
      target: { value: '存在しない語' },
    })

    expect(screen.getByText('条件に合う配信はありません')).toBeInTheDocument()
    expect(screen.queryByText('配信中の人はいません')).not.toBeInTheDocument()
  })

  test('配信者のボタンは 1 人 1 つで、2 本配信している人には枠の数を表示する', () => {
    render(<LiveNowTab />)
    const group = screen.getByRole('group', { name: '配信者で絞り込む' })

    expect(
      within(group)
        .getAllByRole('button')
        .map((b) => b.textContent),
    ).toEqual(['全員', 'チャンネル A', 'チャンネル B 2 枠', 'チャンネル C'])
    expect(screen.getByText('配信中 3 人')).toBeInTheDocument()
  })

  test('名前を押すとその人だけを表示し、別の人を押すとその人だけに切り替わる', () => {
    render(<LiveNowTab />)

    fireEvent.click(screen.getByRole('button', { name: /チャンネル B/ }))
    expect(titlesInOrder()).toEqual(['ゲーム配信', 'ゲーム配信 (2 枠目)'])
    expect(screen.getByRole('button', { name: /チャンネル B/ })).toHaveAttribute(
      'aria-pressed',
      'true',
    )

    fireEvent.click(screen.getByRole('button', { name: 'チャンネル C' }))
    expect(titlesInOrder()).toEqual(['【麻雀】段位戦'])
    expect(screen.getByRole('button', { name: /チャンネル B/ })).toHaveAttribute(
      'aria-pressed',
      'false',
    )
  })

  test('同じ名前をもう一度押すか「全員」を押すと、全員の配信を表示する', () => {
    render(<LiveNowTab />)

    fireEvent.click(screen.getByRole('button', { name: 'チャンネル C' }))
    fireEvent.click(screen.getByRole('button', { name: 'チャンネル C' }))
    expect(titlesInOrder()).toHaveLength(4)

    fireEvent.click(screen.getByRole('button', { name: 'チャンネル A' }))
    fireEvent.click(screen.getByRole('button', { name: '全員' }))
    expect(titlesInOrder()).toHaveLength(4)
    expect(screen.getByRole('button', { name: '全員' })).toHaveAttribute('aria-pressed', 'true')
  })

  test('配信者の絞り込みと検索を同時に使える', () => {
    render(<LiveNowTab />)
    fireEvent.click(screen.getByRole('button', { name: /チャンネル B/ }))
    fireEvent.change(screen.getByRole('textbox', { name: 'タイトルで検索' }), {
      target: { value: '2 枠目' },
    })

    expect(titlesInOrder()).toEqual(['ゲーム配信 (2 枠目)'])
  })

  test('検索で一致した部分を、元の表記のまま一致した数だけ強調する', () => {
    mockUseLiveNow.mockReturnValue({
      ...base,
      streams: [{ ...withViewers, title: 'APEX 練習のあと apex 大会' }],
    })
    render(<LiveNowTab />)
    fireEvent.change(screen.getByRole('textbox', { name: 'タイトルで検索' }), {
      target: { value: 'apex' },
    })

    const marks = within(screen.getByRole('link')).getAllByText(/apex/i, { selector: 'mark' })
    expect(marks.map((m) => m.textContent)).toEqual(['APEX', 'apex'])
    expect(screen.getByRole('link').textContent).toBe('APEX 練習のあと apex 大会')
  })

  test('選んだ人が消えた後に配信中へ戻っても、全員の表示のままにする', () => {
    const { rerender } = render(<LiveNowTab />)
    fireEvent.click(screen.getByRole('button', { name: 'チャンネル C' }))

    mockUseLiveNow.mockReturnValue({ ...base, streams: [withViewers, withoutViewers] })
    rerender(<LiveNowTab />)
    mockUseLiveNow.mockReturnValue({ ...base, streams: all })
    rerender(<LiveNowTab />)

    expect(titlesInOrder()).toHaveLength(4)
    expect(screen.getByRole('button', { name: '全員' })).toHaveAttribute('aria-pressed', 'true')
  })

  test('選んだ人が更新で一覧から消えたら、全員の配信を表示する', () => {
    const { rerender } = render(<LiveNowTab />)
    fireEvent.click(screen.getByRole('button', { name: 'チャンネル C' }))

    mockUseLiveNow.mockReturnValue({ ...base, streams: [withViewers, withoutViewers] })
    rerender(<LiveNowTab />)

    expect(titlesInOrder()).toEqual(['雑談配信', 'ゲーム配信'])
    expect(screen.getByRole('button', { name: '全員' })).toHaveAttribute('aria-pressed', 'true')
  })
})
