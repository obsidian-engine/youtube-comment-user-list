import { useMemo, useState } from 'react'
import { CommentRow } from './CommentRow'
import type { Comment } from '../../utils/api'
import { sortComments, type CommentSortOrder } from '../../utils/sortComments'

interface CommentListProps {
  comments: Comment[]
  // 渡したときだけ「済」の列を表示する。履歴の画面は読み上げないので渡さない
  isChecked?: (id: string) => boolean
  onToggle?: (id: string) => void
  isLoading?: boolean
  // 履歴は日付をまたぐ配信もあるので、時刻に月日を含める
  showDate?: boolean
  // 指定すると表の中だけをスクロールさせ、見出しを上に固定する
  maxHeight?: string
}

const thStyle: React.CSSProperties = {
  padding: '12px 16px',
  fontFamily: 'var(--f-mono)',
  fontWeight: 700,
  fontSize: '11px',
  letterSpacing: '0.18em',
  textTransform: 'uppercase',
  color: '#fff',
  background: 'var(--c-ink)',
  textAlign: 'center',
}

export function CommentList({
  comments,
  isChecked,
  onToggle,
  isLoading = false,
  showDate = false,
  maxHeight,
}: CommentListProps) {
  const [order, setOrder] = useState<CommentSortOrder>('newest')
  const sortedComments = useMemo(() => sortComments(comments, order), [comments, order])
  const checkable = isChecked !== undefined && onToggle !== undefined
  const headStyle: React.CSSProperties =
    maxHeight === undefined ? thStyle : { ...thStyle, position: 'sticky', top: 0, zIndex: 1 }

  return (
    <section
      className="card-editorial"
      style={maxHeight === undefined ? undefined : { maxHeight, overflowY: 'auto' }}
    >
      <table className="w-full table-fixed" style={{ fontSize: '14px', lineHeight: 1.7 }}>
        <thead>
          <tr>
            {checkable && <th style={{ ...headStyle, width: '80px' }}>済</th>}
            <th
              style={{ ...headStyle, width: showDate ? '140px' : '100px' }}
              aria-sort={order === 'newest' ? 'descending' : 'ascending'}
            >
              <button
                type="button"
                onClick={() => setOrder(order === 'newest' ? 'oldest' : 'newest')}
                title={order === 'newest' ? '古い順に並べ替える' : '新しい順に並べ替える'}
                style={{
                  // 見出しの文字の見た目を引き継ぐ。outline は打ち消さず、キーボードで移動したときの枠を表示する
                  font: 'inherit',
                  color: 'inherit',
                  letterSpacing: 'inherit',
                  textTransform: 'inherit',
                  background: 'none',
                  border: 0,
                  padding: 0,
                  cursor: 'pointer',
                  position: 'relative',
                }}
              >
                時刻
                {/* 矢印を文字の流れから外し、「時刻」の文字を下の時刻の値と同じ中央に置く */}
                <span
                  aria-hidden="true"
                  style={{ position: 'absolute', left: '100%', marginLeft: '6px' }}
                >
                  {order === 'newest' ? '▼' : '▲'}
                </span>
              </button>
            </th>
            <th style={{ ...headStyle, width: '150px', textAlign: 'left' }}>投稿者</th>
            <th style={{ ...headStyle, textAlign: 'left' }}>コメント</th>
          </tr>
        </thead>
        <tbody>
          {sortedComments.map((comment, i) => (
            <CommentRow
              key={comment.id}
              comment={comment}
              index={i}
              showDate={showDate}
              check={
                checkable
                  ? { isChecked: isChecked(comment.id), onToggle: () => onToggle(comment.id) }
                  : undefined
              }
            />
          ))}
        </tbody>
      </table>

      {comments.length === 0 && !isLoading && (
        <p
          style={{
            padding: '20px 16px',
            fontFamily: 'var(--f-mono)',
            fontSize: '12px',
            color: 'var(--c-ink-mute)',
          }}
        >
          該当するコメントがありません。
        </p>
      )}

      {isLoading && (
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            padding: '32px',
          }}
        >
          <div
            style={{
              width: '28px',
              height: '28px',
              border: '2px solid var(--c-line-strong)',
              borderTopColor: 'var(--c-ink)',
              borderRadius: '50%',
              animation: 'spin 0.7s linear infinite',
            }}
          />
        </div>
      )}
    </section>
  )
}
