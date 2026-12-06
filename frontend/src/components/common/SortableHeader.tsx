import type { CSSProperties } from 'react'

export type SortOrder = 'newest' | 'oldest'

interface SortableHeaderProps {
  label: string
  order: SortOrder
  onToggle: () => void
  // label は「▼ 新しい順」の文言まで表示する
  // arrow は列の幅が狭い表のために矢印だけを表示する
  variant: 'label' | 'arrow'
  // 列の幅と見出しの固定は表ごとに違うので、使う側が書式に含めて渡す
  style: CSSProperties
}

const buttonStyle: CSSProperties = {
  // 見出しの文字の見た目を引き継ぐ
  // outline は打ち消さず、キーボードで移動したときの枠を表示する
  font: 'inherit',
  color: 'inherit',
  letterSpacing: 'inherit',
  textTransform: 'inherit',
  background: 'none',
  border: 0,
  padding: 0,
  cursor: 'pointer',
}

export function SortableHeader({ label, order, onToggle, variant, style }: SortableHeaderProps) {
  const isNewest = order === 'newest'
  return (
    <th style={style} aria-sort={isNewest ? 'descending' : 'ascending'}>
      {variant === 'label' ? (
        <button type="button" onClick={onToggle} style={buttonStyle}>
          {label} {isNewest ? '▼ 新しい順' : '▲ 古い順'}
        </button>
      ) : (
        <button
          type="button"
          onClick={onToggle}
          title={isNewest ? '古い順に並べ替える' : '新しい順に並べ替える'}
          style={{ ...buttonStyle, position: 'relative' }}
        >
          {label}
          {/* 矢印を文字の流れから外し、列名の文字を下の値と同じ位置に置く */}
          <span
            aria-hidden="true"
            style={{ position: 'absolute', left: '100%', marginLeft: '6px' }}
          >
            {isNewest ? '▼' : '▲'}
          </span>
        </button>
      )}
    </th>
  )
}
