import { render, screen, fireEvent } from '@testing-library/react'
import { describe, test, expect } from 'vitest'
import { HistoryCommentSearch } from '../HistoryTab/HistoryCommentSearch'
import type { Comment } from '../../domain/types'

const comments: Comment[] = [
  {
    id: 'c1',
    channelId: 'UCa',
    displayName: 'りんご',
    message: 'こんばんは',
    publishedAt: '2026-12-05T14:58:00Z',
  },
  {
    id: 'c2',
    channelId: 'UCb',
    displayName: 'みかん',
    message: 'おつかれさま',
    publishedAt: '2026-12-05T15:21:00Z',
  },
]

describe('HistoryCommentSearch', () => {
  test('キーワードを入力すると、本文か投稿者名に含む行だけを表示し、件数を更新する', () => {
    render(<HistoryCommentSearch comments={comments} />)
    expect(screen.getByText('2 / 2 件')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('コメント検索キーワード'), {
      target: { value: 'みかん' },
    })

    expect(screen.getByText('1 / 2 件')).toBeInTheDocument()
    expect(screen.getAllByRole('row')).toHaveLength(2)
    expect(screen.getByText('おつかれさま')).toBeInTheDocument()
    expect(screen.queryByRole('columnheader', { name: '済' })).not.toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('コメント検索キーワード'), {
      target: { value: 'こんばんは' },
    })

    expect(screen.getByText('1 / 2 件')).toBeInTheDocument()
    expect(screen.getByText('りんご')).toBeInTheDocument()
  })
})
