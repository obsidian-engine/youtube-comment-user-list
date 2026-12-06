import { splitEmojiShortcodes } from '../../utils/emojiShortcode'

const emojiStyle: React.CSSProperties = {
  display: 'inline-block',
  margin: '0 2px',
  padding: '0 6px',
  border: '1px solid var(--c-line-strong)',
  borderRadius: '999px',
  background: 'var(--c-bg-2)',
  fontFamily: 'var(--f-mono)',
  fontSize: '11px',
  lineHeight: 1.6,
  color: 'var(--c-ink-mute)',
  whiteSpace: 'nowrap',
}

// コメント本文を表示する
// 絵文字の記法は枠で囲み、普通の文字と区別できるようにする
export function CommentMessage({ message }: { message: string }) {
  return (
    <>
      {splitEmojiShortcodes(message).map((part, i) =>
        part.type === 'text' ? (
          part.text
        ) : (
          <span key={i} style={emojiStyle} title={`絵文字: ${part.name}`}>
            {part.name}
          </span>
        ),
      )}
    </>
  )
}
