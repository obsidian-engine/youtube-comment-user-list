import { render, screen, fireEvent } from '@testing-library/react'
import { describe, test, expect, vi } from 'vitest'
import { Tabs } from '../Tabs'
import type { TabType } from '../Tabs'

const TABS: TabType[] = ['users', 'votes', 'comments', 'live', 'history', 'bot', 'logs', 'help']

describe('Tabs', () => {
  test('アクティブタブに aria-selected=true が付く', () => {
    render(<Tabs activeTab="users" onTabChange={vi.fn()} />)
    const activeBtn = screen.getByRole('tab', { name: '名前読み上げ' })
    expect(activeBtn).toHaveAttribute('aria-selected', 'true')
    expect(activeBtn).toHaveAttribute('tabIndex', '0')
  })

  test('非アクティブタブは tabIndex=-1', () => {
    render(<Tabs activeTab="users" onTabChange={vi.fn()} />)
    const inactiveBtn = screen.getByRole('tab', { name: 'コメント検索' })
    expect(inactiveBtn).toHaveAttribute('tabIndex', '-1')
  })

  test('配信で使うタブ、振り返りのタブ、設定と管理のタブの順に並ぶ', () => {
    render(<Tabs activeTab="users" onTabChange={vi.fn()} />)
    const labels = screen.getAllByRole('tab').map((t) => t.textContent)
    expect(labels).toEqual([
      '名前読み上げ',
      '投票',
      'コメント検索',
      '配信中',
      '履歴',
      'Bot 設定',
      'ログ',
      'ヘルプ',
    ])
  })

  test('グループ名を表示する', () => {
    render(<Tabs activeTab="users" onTabChange={vi.fn()} />)
    expect(screen.getByText('配信で使う')).toBeInTheDocument()
    expect(screen.getByText('振り返り')).toBeInTheDocument()
    expect(screen.getByText('設定と管理')).toBeInTheDocument()
  })

  test('グループの右端の配信中のタブで ArrowRight を押すと、次のグループの履歴のタブに移る', () => {
    const onChange = vi.fn()
    render(<Tabs activeTab="live" onTabChange={onChange} />)
    fireEvent.keyDown(screen.getByRole('tab', { name: '配信中' }), { key: 'ArrowRight' })
    expect(onChange).toHaveBeenCalledWith('history')
  })

  test('ArrowRight で次のタブに onTabChange が呼ばれる', () => {
    const onChange = vi.fn()
    render(<Tabs activeTab="users" onTabChange={onChange} />)
    const firstTab = screen.getByRole('tab', { name: '名前読み上げ' })
    fireEvent.keyDown(firstTab, { key: 'ArrowRight' })
    expect(onChange).toHaveBeenCalledWith('votes')
  })

  test('ArrowLeft で前のタブに wrapping される', () => {
    const onChange = vi.fn()
    render(<Tabs activeTab="users" onTabChange={onChange} />)
    const firstTab = screen.getByRole('tab', { name: '名前読み上げ' })
    fireEvent.keyDown(firstTab, { key: 'ArrowLeft' })
    expect(onChange).toHaveBeenCalledWith(TABS[TABS.length - 1])
  })

  test('Home キーで先頭タブに移動', () => {
    const onChange = vi.fn()
    render(<Tabs activeTab="logs" onTabChange={onChange} />)
    const logsTab = screen.getByRole('tab', { name: 'ログ' })
    fireEvent.keyDown(logsTab, { key: 'Home' })
    expect(onChange).toHaveBeenCalledWith('users')
  })

  test('End キーで末尾タブに移動', () => {
    const onChange = vi.fn()
    render(<Tabs activeTab="users" onTabChange={onChange} />)
    const firstTab = screen.getByRole('tab', { name: '名前読み上げ' })
    fireEvent.keyDown(firstTab, { key: 'End' })
    expect(onChange).toHaveBeenCalledWith('help')
  })
})
