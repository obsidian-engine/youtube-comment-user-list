import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, test, expect } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '../../mocks/setup'
import { __mock } from '../../mocks/handlers'
import { BotSettingsTab, formatPostTimes, postsPerHour } from '../BotSettingsTab'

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
    expect(screen.getAllByLabelText(/^文言 \d+$/)).toHaveLength(2)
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

  test('文言を追加して間隔を変えて保存すると、保存した内容を表示する', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.click(screen.getByRole('button', { name: '文言を追加' }))
    fireEvent.change(screen.getByLabelText('文言 3'), { target: { value: '三つ目' } })
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '30' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('保存しました')).toBeInTheDocument()
    expect(screen.getByText('毎時 00 分・30 分 (日本時間)')).toBeInTheDocument()
    expect(screen.getByLabelText('文言 3')).toHaveValue('三つ目')
  })

  test('空の文言は保存できず、6 件目は追加できない', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '  ' } })
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()
    expect(screen.getByText('空の文言は保存できません')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: 'a' } })
    for (let i = 0; i < 3; i++) fireEvent.click(screen.getByRole('button', { name: '文言を追加' }))
    expect(screen.getByRole('button', { name: '文言を追加' })).toBeDisabled()
  })

  test('文言は 1 件までしか減らせない', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.click(screen.getByRole('button', { name: '文言 2 を削除' }))
    expect(screen.getByRole('button', { name: '文言 1 を削除' })).toBeDisabled()
  })

  test('1 時間の投稿が 20 件以上になるときだけ注意を表示する', async () => {
    expect(postsPerHour(4, 10)).toBe(24)
    expect(postsPerHour(2, 10)).toBe(12)
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '10' } })
    expect(screen.queryByText(/API の 1 日の上限/)).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '文言を追加' }))
    fireEvent.click(screen.getByRole('button', { name: '文言を追加' }))
    expect(screen.getByText(/API の 1 日の上限/)).toBeInTheDocument()
  })

  test('保存に失敗したら入力を残し、エラーを表示する', async () => {
    server.use(http.put('*/bot-settings/config', () => new HttpResponse(null, { status: 500 })))
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '書き換えた' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('文言と間隔を保存できませんでした')
    expect(screen.getByLabelText('文言 1')).toHaveValue('書き換えた')
  })

  test('今の内容をテンプレートに登録し、後から呼び出せる', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '麻雀の文言' } })
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '麻雀配信用' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    expect(await screen.findByText('「麻雀配信用」を登録しました')).toBeInTheDocument()
    // 呼び出す前に、登録した文言そのものを一覧で確かめられる
    expect(screen.getByRole('list', { name: 'テンプレート 麻雀配信用 の文言' })).toHaveTextContent('麻雀の文言')

    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '別の文言' } })
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '60' } })
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 麻雀配信用 を呼び出す' }))
    expect(screen.getByLabelText('文言 1')).toHaveValue('麻雀の文言')
    expect(screen.getByRole('combobox')).toHaveValue('20')
    expect(screen.getByText(/「麻雀配信用」を読み込みました/)).toBeInTheDocument()

    // 呼び出した後に編集したら、テンプレートのままと誤解しないよう案内を消す
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '編集した' } })
    expect(screen.queryByText(/「麻雀配信用」を読み込みました/)).not.toBeInTheDocument()
  })

  test('登録に失敗したら理由を表示する', async () => {
    server.use(
      http.put('*/bot-settings/templates', () =>
        HttpResponse.json({ error: 'invalid_argument', message: 'テンプレートは 20 件までです', code: 'invalid_argument' }, { status: 400 }),
      ),
    )
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '超過' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('テンプレートを登録できませんでした: テンプレートは 20 件までです')
    expect(screen.queryByText('「超過」を登録しました')).not.toBeInTheDocument()
  })

  test('古い backend の応答に templates が無くても表示できる', async () => {
    server.use(
      http.get('*/bot-settings', () =>
        HttpResponse.json({ enabled: false, live: false, available: true, intervalMinutes: 20, messages: ['a'] }),
      ),
    )
    render(<BotSettingsTab />)
    expect(await screen.findByText('登録したテンプレートはありません')).toBeInTheDocument()
  })

  test('同じ名前で登録すると上書きし、削除もできる', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    const register = (name: string) => {
      fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: name } })
      fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    }
    register('雑談用')
    await screen.findByText('「雑談用」を登録しました')
    register('雑談用')
    await screen.findByText('「雑談用」を今の内容で上書きしました')
    expect(screen.getAllByRole('button', { name: 'テンプレート 雑談用 を削除' })).toHaveLength(1)
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を削除' }))
    expect(await screen.findByText('登録したテンプレートはありません')).toBeInTheDocument()
  })

  test('名前が空のときは登録できない', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(screen.getByRole('button', { name: '今の内容をテンプレートに登録' })).toBeDisabled()
  })
})
