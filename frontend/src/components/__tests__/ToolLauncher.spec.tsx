import { render, screen, fireEvent } from '@testing-library/react'
import { describe, test, expect } from 'vitest'
import { ToolLauncher } from '../ToolLauncher'

describe('ToolLauncher', () => {
  test('最初はメニューを閉じている', () => {
    render(<ToolLauncher />)
    expect(screen.getByRole('button', { name: 'ツール' })).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('navigation', { name: 'ほかのツール' })).not.toBeInTheDocument()
  })

  test('ツールのボタンを押すと、4 つのツールへのリンクを別のタブで開く形で表示する', () => {
    render(<ToolLauncher />)
    fireEvent.click(screen.getByRole('button', { name: 'ツール' }))

    const links = screen.getAllByRole('link')
    expect(links.map((a) => a.querySelector('.launcher__name')?.textContent)).toEqual([
      'Discord立ち絵CSS生成',
      '配信用くじびき',
      'コメント用CSS',
      '週間予定表の作成',
    ])
    for (const a of links) {
      expect(a).toHaveAttribute('target', '_blank')
      expect(a.getAttribute('rel')).toContain('noopener')
    }
  })

  test('Escape キーでメニューを閉じ、ボタンへ戻る', () => {
    render(<ToolLauncher />)
    const button = screen.getByRole('button', { name: 'ツール' })
    fireEvent.click(button)
    fireEvent.keyDown(document, { key: 'Escape' })

    expect(screen.queryByRole('navigation', { name: 'ほかのツール' })).not.toBeInTheDocument()
    expect(button).toHaveFocus()
  })

  test('メニューの外を押すと閉じる', () => {
    render(
      <>
        <ToolLauncher />
        <p>外側</p>
      </>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'ツール' }))
    fireEvent.pointerDown(screen.getByText('外側'))

    expect(screen.queryByRole('navigation', { name: 'ほかのツール' })).not.toBeInTheDocument()
  })

  test('メニューの中を押しても閉じない', () => {
    render(<ToolLauncher />)
    fireEvent.click(screen.getByRole('button', { name: 'ツール' }))
    fireEvent.pointerDown(screen.getByText('ほかのツール', { selector: 'p' }))

    expect(screen.getByRole('navigation', { name: 'ほかのツール' })).toBeInTheDocument()
  })
})
