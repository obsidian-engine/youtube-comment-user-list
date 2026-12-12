import { describe, test, expect } from 'vitest'
import { sortComments } from './sortComments'
import type { Comment } from '../domain/types'

const comment = (id: string, publishedAt: string): Comment => ({
  id,
  channelId: `UC-${id}`,
  displayName: `User-${id}`,
  message: 'メモ',
  publishedAt,
})

describe('コメントの並び順', () => {
  const comments = [
    comment('b', '2026-12-06T10:01:00Z'),
    comment('a', '2026-12-06T10:00:00Z'),
    comment('c', '2026-12-06T10:02:00Z'),
  ]

  test('新しい順では投稿時刻の新しいコメントが先頭になる', () => {
    expect(sortComments(comments, 'newest').map((c) => c.id)).toEqual(['c', 'b', 'a'])
  })

  test('古い順では投稿時刻の古いコメントが先頭になる', () => {
    expect(sortComments(comments, 'oldest').map((c) => c.id)).toEqual(['a', 'b', 'c'])
  })

  test('投稿時刻が同じコメントは、受け取った順に関係なく ID の順に並ぶ', () => {
    const same = '2026-12-06T10:00:00Z'
    const forward = [comment('x', same), comment('y', same)]
    const backward = [comment('y', same), comment('x', same)]

    for (const order of ['newest', 'oldest'] as const) {
      expect(sortComments(forward, order).map((c) => c.id)).toEqual(['x', 'y'])
      expect(sortComments(backward, order).map((c) => c.id)).toEqual(['x', 'y'])
    }
  })

  test('受け取った配列は並べ替えない', () => {
    const input = [...comments]
    sortComments(input, 'newest')
    expect(input.map((c) => c.id)).toEqual(['b', 'a', 'c'])
  })
})
