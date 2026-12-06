import { useMemo, useState } from 'react'
import { CommentRow } from './CommentRow'
import { SortableHeader } from './SortableHeader'
import type { Comment } from '../../utils/api'
import { sortComments, type CommentSortOrder } from '../../utils/sortComments'
import { TABLE_HEAD_STYLE } from '../../utils/styles'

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

const thStyle: React.CSSProperties = { ...TABLE_HEAD_STYLE, textAlign: 'center' }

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
            <SortableHeader
              label="時刻"
              order={order}
              onToggle={() => setOrder(order === 'newest' ? 'oldest' : 'newest')}
              variant="arrow"
              style={{ ...headStyle, width: showDate ? '140px' : '100px' }}
            />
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
