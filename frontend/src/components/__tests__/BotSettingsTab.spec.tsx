import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, test, expect } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '../../mocks/setup'
import { __mock } from '../../mocks/handlers'
import { BotSettingsTab, formatPostTimes } from '../BotSettingsTab'

describe('BotSettingsTab', () => {
  test('配信中でないときはチェックボックスを無効にし、理由を表示する', async () => {
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeDisabled()
    expect(screen.getByText('配信中だけオンにできます')).toBeInTheDocument()
  })

  test('投稿する時刻と文言を一覧で表示する', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(screen.getByText('毎時 00 分・20 分・40 分 (日本時間)')).toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
  })

  test('配信中ならオンにでき、保存した状態を表示する', async () => {
    __mock.botLive = true
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeEnabled()
    fireEvent.click(box)
    await waitFor(() => expect(box).toBeChecked())
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  test('保存に失敗したら元の状態に戻し、エラーを表示する', async () => {
    __mock.botLive = true
    // 保存の後の読み直しも失敗させ、元の状態に戻す処理だけで表示が戻ることを確かめる
    let getCount = 0
    server.use(
      http.get('*/bot-settings', () => {
        getCount++
        if (getCount > 1) return new HttpResponse(null, { status: 500 })
        return HttpResponse.json({ enabled: false, live: true, available: true, intervalMinutes: 20, messages: [] })
      }),
      http.put('*/bot-settings', () =>
        HttpResponse.json({ error: 'not live' }, { status: 409 }),
      ),
    )
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.click(box)
    expect(await screen.findByRole('alert')).toHaveTextContent('Bot の設定を保存できませんでした')
    expect(box).not.toBeChecked()
  })

  test('配信が終わった後もオンのままなら、オフに戻せる', async () => {
    __mock.botEnabled = true
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeEnabled()
    fireEvent.click(box)
    await waitFor(() => expect(box).not.toBeChecked())
  })

  test('配信の status か videoId が変わったら設定を読み直す', async () => {
    __mock.botEnabled = true
    __mock.botLive = true
    const { rerender } = render(<BotSettingsTab status="ACTIVE" videoId="v1" />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeChecked()
    // 配信が終わり、サーバ側で自動でオフになった
    __mock.botEnabled = false
    __mock.botLive = false
    rerender(<BotSettingsTab status="WAITING" videoId="v1" />)
    await waitFor(() => expect(box).not.toBeChecked())
  })

  test('bot アカウントが無いときはオンにできない', async () => {
    server.use(
      http.get('*/bot-settings', () =>
        HttpResponse.json({ enabled: false, live: true, available: false, intervalMinutes: 20, messages: [] }),
      ),
    )
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeDisabled()
    expect(screen.getByText('bot アカウントが設定されていないので使えません')).toBeInTheDocument()
  })

  test('投稿の条件を表示する', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(screen.getByText('画面を開いていて、名前読み上げの自動更新がオンの間に投稿します')).toBeInTheDocument()
  })

  test('投稿の時刻を間隔から組み立てる', () => {
    expect(formatPostTimes(20)).toBe('毎時 00 分・20 分・40 分 (日本時間)')
    expect(formatPostTimes(30)).toBe('毎時 00 分・30 分 (日本時間)')
  })

  test('設定を読み込めなかったらエラーを表示する', async () => {
    server.use(http.get('*/bot-settings', () => new HttpResponse(null, { status: 500 })))
    render(<BotSettingsTab />)
    expect(await screen.findByRole('alert')).toHaveTextContent('Bot の設定を読み込めませんでした')
  })
})
