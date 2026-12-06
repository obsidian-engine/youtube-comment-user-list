import { render, screen, fireEvent } from '@testing-library/react'
import { describe, test, expect, vi } from 'vitest'
import { SortableHeader, type SortOrder } from '../common/SortableHeader'

function renderHeader(order: SortOrder, variant: 'label' | 'arrow', onToggle = vi.fn()) {
  render(
    <table>
      <thead>
        <tr>
          <SortableHeader
            label="開始"
            order={order}
            onToggle={onToggle}
            variant={variant}
            style={{}}
          />
        </tr>
      </thead>
    </table>,
  )
  return onToggle
}

describe('SortableHeader', () => {
  test('文言つきの形は、今の並び順を矢印と文言で表示する', () => {
    renderHeader('newest', 'label')
    expect(screen.getByRole('button')).toHaveTextContent('開始 ▼ 新しい順')
  })

  test('文言つきの形は、古い順のとき「▲ 古い順」を表示する', () => {
    renderHeader('oldest', 'label')
    expect(screen.getByRole('button')).toHaveTextContent('開始 ▲ 古い順')
  })

  test('矢印だけの形は、押したときの動作を title に表示する', () => {
    renderHeader('newest', 'arrow')
    const button = screen.getByRole('button')
    expect(button).toHaveTextContent('開始▼')
    expect(button).toHaveAttribute('title', '古い順に並べ替える')
  })

  test('読み上げソフト向けの並び順は、今の並び順と一致する', () => {
    renderHeader('oldest', 'arrow')
    expect(screen.getByRole('columnheader')).toHaveAttribute('aria-sort', 'ascending')
  })

  test('押すと、並び順の切り替えを使う側に伝える', () => {
    const onToggle = renderHeader('newest', 'label')
    fireEvent.click(screen.getByRole('button'))
    expect(onToggle).toHaveBeenCalledTimes(1)
  })
})
