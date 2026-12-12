import type { Comment } from '../../domain/types'
import { CommentMessage } from './CommentMessage'

interface CommentRowProps {
  comment: Comment
  index: number
  showDate?: boolean
  // 渡さないときは「済」の列を表示しない
  check?: { isChecked: boolean; onToggle: () => void }
}

export function CommentRow({ comment, index, showDate = false, check }: CommentRowProps) {
  const date = new Date(comment.publishedAt)
  // 日付として読めない値は、整形せずにそのまま表示する
  const time = Number.isNaN(date.getTime())
    ? comment.publishedAt
    : date.toLocaleString('ja-JP', {
        ...(showDate ? { month: '2-digit', day: '2-digit' } : {}),
        hour: '2-digit',
        minute: '2-digit',
      })
  const isChecked = check?.isChecked ?? false

  const rowBg = isChecked
    ? 'rgba(45, 122, 63, 0.06)'
    : index % 2 === 0
      ? 'var(--c-bg)'
      : 'var(--c-bg-2)'

  return (
    <tr
      style={{
        borderBottom: '1px solid var(--c-line)',
        background: rowBg,
        opacity: isChecked ? 0.55 : 1,
        transition: 'background 0.15s',
      }}
    >
      {check && (
        <td style={{ padding: '10px 16px', textAlign: 'center' }}>
          <input
            type="checkbox"
            checked={isChecked}
            onChange={check.onToggle}
            style={{
              width: '16px',
              height: '16px',
              cursor: 'pointer',
              accentColor: 'var(--c-accent-2)',
            }}
            aria-label="読み上げ済み"
          />
        </td>
      )}
      <td
        style={{
          padding: '10px 16px',
          fontFamily: 'var(--f-mono)',
          fontSize: '12px',
          color: 'var(--c-ink-mute)',
          textAlign: 'center',
        }}
      >
        {time}
      </td>
      <td
        style={{
          padding: '10px 16px',
          fontSize: '13px',
          color: 'var(--c-ink)',
          fontWeight: 500,
        }}
      >
        {comment.displayName}
      </td>
      <td
        style={{
          padding: '10px 16px',
          fontSize: '13px',
          color: 'var(--c-ink-dim)',
        }}
      >
        <CommentMessage message={comment.message} />
      </td>
    </tr>
  )
}
