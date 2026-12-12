import type { Comment } from '../domain/types'

export type CommentSortOrder = 'newest' | 'oldest'

// 日付として読めない投稿時刻は最も古い時刻として扱う
function toTime(iso: string): number {
  const t = Date.parse(iso)
  return Number.isNaN(t) ? 0 : t
}

export function sortComments(comments: Comment[], order: CommentSortOrder): Comment[] {
  const sign = order === 'newest' ? -1 : 1
  return [...comments].sort((a, b) => {
    const diff = toTime(a.publishedAt) - toTime(b.publishedAt)
    if (diff !== 0) return sign * diff
    // サーバは投稿時刻が同じコメントを取得のたびに違う順で返す
    // ID で順番を決めないと、自動更新のたびに行が入れ替わる
    return a.id.localeCompare(b.id)
  })
}
