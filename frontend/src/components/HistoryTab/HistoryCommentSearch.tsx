import { useState, useMemo } from 'react'
import type { Comment } from '../../domain/types'
import { CommentList } from '../common/CommentList'

interface HistoryCommentSearchProps {
  comments: Comment[]
}

export function HistoryCommentSearch({ comments }: HistoryCommentSearchProps) {
  const [keyword, setKeyword] = useState('')

  const filtered = useMemo(() => {
    const trimmed = keyword.trim()
    if (!trimmed) return comments
    const lower = trimmed.toLowerCase()
    return comments.filter(
      (c) => c.message.toLowerCase().includes(lower) || c.displayName.toLowerCase().includes(lower),
    )
  }, [comments, keyword])

  return (
    <section
      style={{
        border: '1px solid var(--c-line-strong)',
        background: 'var(--c-bg-2)',
        padding: '20px 24px',
      }}
      className="space-y-3"
    >
      <h3
        style={{
          fontFamily: 'var(--f-mono)',
          fontSize: '11px',
          letterSpacing: '0.2em',
          textTransform: 'uppercase',
          color: 'var(--c-accent-2)',
        }}
      >
        コメント検索
      </h3>
      <input
        type="text"
        value={keyword}
        onChange={(e) => setKeyword(e.target.value)}
        placeholder="キーワードで絞り込み"
        aria-label="コメント検索キーワード"
        className="input-rule"
        style={{ width: '100%' }}
      />
      <div
        style={{
          fontFamily: 'var(--f-mono)',
          fontSize: '11px',
          letterSpacing: '0.1em',
          color: 'var(--c-ink-mute)',
        }}
      >
        {filtered.length} / {comments.length} 件
      </div>
      {/* 日付をまたぐ配信があるので月日を表示し、読み上げないので「済」の列は渡さない */}
      <CommentList comments={filtered} showDate maxHeight="384px" />
    </section>
  )
}
