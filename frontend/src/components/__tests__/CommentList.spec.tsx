import { render, screen, fireEvent, within } from '@testing-library/react'
import { describe, test, expect, vi } from 'vitest'
import { CommentList } from '../CommentTab/CommentList'
import type { Comment } from '../../utils/api'

const older: Comment = {
  id: 'c1',
  channelId: 'UCa',
  displayName: '古い人',
  message: '最初のコメント',
  publishedAt: '2026-12-05T14:58:00Z',
}
const newer: Comment = {
  id: 'c2',
  channelId: 'UCb',
  displayName: '新しい人',
  message: '次のコメント',
  publishedAt: '2026-12-05T15:21:00Z',
}

function rowNames() {
  return screen
    .getAllByRole('row')
    .slice(1)
    .map((row) => {
      const cells = within(row).getAllByRole('cell')
      return cells[cells.length - 2].textContent
    })
}

describe('CommentList', () => {
  test('開いたときは新しい順に並び、時刻の見出しを押すと古い順になる', () => {
    render(<CommentList comments={[older, newer]} />)
    const header = screen.getByRole('columnheader', { name: /時刻/ })
    expect(rowNames()).toEqual(['新しい人', '古い人'])
    expect(header).toHaveAttribute('aria-sort', 'descending')

    fireEvent.click(within(header).getByRole('button'))

    expect(rowNames()).toEqual(['古い人', '新しい人'])
    expect(header).toHaveAttribute('aria-sort', 'ascending')
  })

  test('チェックの状態と切り替えを渡したときだけ「済」の列を表示する', () => {
    const { unmount } = render(<CommentList comments={[older]} />)
    expect(screen.queryByRole('columnheader', { name: '済' })).not.toBeInTheDocument()
    unmount()

    const onToggle = vi.fn()
    render(<CommentList comments={[older]} isChecked={() => false} onToggle={onToggle} />)
    expect(screen.getByRole('columnheader', { name: '済' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('checkbox', { name: '読み上げ済み' }))
    expect(onToggle).toHaveBeenCalledWith('c1')
  })

  test('月日の表示を指定したときだけ、時刻に月日を含める', () => {
    const expected = new Date(older.publishedAt).toLocaleString('ja-JP', {
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    })
    const { unmount } = render(<CommentList comments={[older]} />)
    expect(screen.queryByText(expected)).not.toBeInTheDocument()
    unmount()

    render(<CommentList comments={[older]} showDate />)
    expect(screen.getByText(expected)).toBeInTheDocument()
  })
})
