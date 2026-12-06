import type { Comment } from './api'

export type CommentSortOrder = 'newest' | 'oldest'

// 投稿時刻が同じコメントは ID で順番を決める。サーバは同じ時刻のコメントを取得のたびに違う順で返すので、
// 自動更新のたびに行が入れ替わらないようにする
export function sortComments(comments: Comment[], order: CommentSortOrder): Comment[] {
  const sign = order === 'newest' ? -1 : 1
  return [...comments].sort((a, b) => {
    const diff = Date.parse(a.publishedAt) - Date.parse(b.publishedAt)
    if (diff !== 0) return sign * diff
    return a.id.localeCompare(b.id)
  })
}
