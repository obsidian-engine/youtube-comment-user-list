import { render, screen, fireEvent } from '@testing-library/react'
import { describe, test, expect, vi } from 'vitest'
import { Tabs } from '../Tabs'
import type { TabType } from '../Tabs'

const TABS: TabType[] = ['users', 'bot', 'live', 'comments', 'votes', 'logs', 'history', 'help']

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

  test('先頭から「名前読み上げ」「Bot 設定」「配信中」の順に並ぶ', () => {
    render(<Tabs activeTab="users" onTabChange={vi.fn()} />)
    const labels = screen.getAllByRole('tab').map((t) => t.textContent)
    expect(labels.slice(0, 3)).toEqual(['名前読み上げ', 'Bot 設定', '配信中'])
  })

  test('Bot 設定のタブで ArrowRight を押すと配信中のタブに移る', () => {
    const onChange = vi.fn()
    render(<Tabs activeTab="bot" onTabChange={onChange} />)
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Bot 設定' }), { key: 'ArrowRight' })
    expect(onChange).toHaveBeenCalledWith('live')
  })

  test('ArrowRight で次のタブに onTabChange が呼ばれる', () => {
    const onChange = vi.fn()
    render(<Tabs activeTab="users" onTabChange={onChange} />)
    const firstTab = screen.getByRole('tab', { name: '名前読み上げ' })
    fireEvent.keyDown(firstTab, { key: 'ArrowRight' })
    expect(onChange).toHaveBeenCalledWith('bot')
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
