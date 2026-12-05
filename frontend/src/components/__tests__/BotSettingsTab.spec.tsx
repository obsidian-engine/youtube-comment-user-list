import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, test, expect } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '../../mocks/setup'
import { __mock } from '../../mocks/handlers'
import { BotSettingsTab, formatPostTimes, nextPostTime, postsPerHour } from '../BotSettingsTab'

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

  test('使えるときは投稿の条件を表示し、使えない理由と同時には表示しない', async () => {
    __mock.botLive = true
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(screen.getByText('画面を開いていて、名前読み上げの自動更新がオンの間に投稿します')).toBeInTheDocument()
    expect(screen.queryByText('配信中だけオンにできます')).not.toBeInTheDocument()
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
    expect(await screen.findByText(/^保存しました/)).toBeInTheDocument()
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

  test('今の内容をテンプレートに登録し、1 回押すだけで切り替えられる', async () => {
    __mock.botEnabled = true
    __mock.botLive = true
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '雑談の文言' } })
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '30' } })
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '雑談用' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    expect(await screen.findByText('「雑談用」を登録しました')).toBeInTheDocument()
    // 呼び出す前に、登録した文言そのものを一覧で確かめられる
    expect(screen.getByRole('list', { name: 'テンプレート 雑談用 の文言' })).toHaveTextContent('雑談の文言')

    // 入力欄は保存していないので、書きかけの破棄を 1 回確かめてから切り替える
    const use = screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' })
    fireEvent.click(use)
    expect(use).toHaveTextContent('書きかけを破棄して使う')
    fireEvent.click(use)
    expect(await screen.findByText(/「雑談用」に切り替えました。次の投稿は \d\d:\d\d です/)).toBeInTheDocument()
    // 使用中のテンプレートには「使う」を表示しない
    expect(screen.queryByRole('button', { name: 'テンプレート 雑談用 を使う' })).not.toBeInTheDocument()
    expect(screen.getByLabelText('文言 1')).toHaveValue('雑談の文言')
    expect(screen.getByRole('combobox')).toHaveValue('30')
  })

  test('書きかけが無ければ、確認なしで切り替える', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '別の文言' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('今はテンプレートに無い内容で投稿しています')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 麻雀配信用 を使う' }))
    expect(await screen.findByText(/「麻雀配信用」に切り替えました/)).toBeInTheDocument()
    expect(screen.getByText('● 使用中')).toBeInTheDocument()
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
    expect(await screen.findByText(/^登録したテンプレートはありません/)).toBeInTheDocument()
  })

  test('同じ名前で登録すると上書きし、削除は 2 回押しで消す', async () => {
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
    const del = screen.getByRole('button', { name: 'テンプレート 雑談用 を削除' })
    fireEvent.click(del)
    expect(del).toHaveTextContent('本当に削除')
    expect(del).toHaveAccessibleName('テンプレート 雑談用 を本当に削除')
    expect(screen.getByRole('status')).toHaveTextContent('もう一度押すと「雑談用」を削除します')
    expect(screen.getByRole('list', { name: 'テンプレート 雑談用 の文言' })).toBeInTheDocument()
    fireEvent.click(del)
    expect(await screen.findByText('「雑談用」を削除しました')).toBeInTheDocument()
    expect(screen.queryByRole('list', { name: 'テンプレート 雑談用 の文言' })).not.toBeInTheDocument()
  })

  test('破棄の確認中に書きかけを保存したら、確認を取り消す', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '雑談の文言' } })
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '雑談用' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    await screen.findByText('「雑談用」を登録しました')
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '別の文言' } })
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' }))
    expect(screen.getByText(/入力欄に保存していない変更があります/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await screen.findByText(/^保存しました/)
    expect(screen.queryByText(/入力欄に保存していない変更があります/)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' })).toHaveTextContent('使う')
  })

  test('切り替えに失敗したら、テンプレートの枠だけに理由を表示する', async () => {
    server.use(
      http.put('*/bot-settings/config', () =>
        HttpResponse.json({ error: 'invalid_argument', message: '文言が長すぎます', code: 'invalid_argument' }, { status: 400 }),
      ),
    )
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '雑談用' } })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '別の文言' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    await screen.findByText('「雑談用」を登録しました')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' }))
    fireEvent.click(screen.getByRole('button', { name: '書きかけを破棄してテンプレート 雑談用 を使う' }))
    const alerts = await screen.findAllByRole('alert')
    expect(alerts).toHaveLength(1)
    expect(alerts[0]).toHaveTextContent('「雑談用」に切り替えできませんでした: 文言が長すぎます')
  })

  test('bot がオフのときは、次の投稿時刻の代わりにオンにした後から投稿すると表示する', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '別の文言' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await screen.findByText(/^保存しました/)
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 麻雀配信用 を使う' }))
    expect(await screen.findByText('「麻雀配信用」に切り替えました。bot をオンにした後の回から、この内容で投稿します')).toBeInTheDocument()
  })

  test('保存に失敗した後でも、切り替えが成功したら前の失敗の表示を消す', async () => {
    server.use(
      http.put('*/bot-settings/config', () =>
        HttpResponse.json({ error: 'invalid_argument', message: '文言が長すぎます', code: 'invalid_argument' }, { status: 400 }),
        { once: true },
      ),
    )
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '雑談の文言' } })
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '雑談用' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    await screen.findByText('「雑談用」を登録しました')
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('文言と間隔を保存できませんでした')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' }))
    fireEvent.click(screen.getByRole('button', { name: '書きかけを破棄してテンプレート 雑談用 を使う' }))
    await screen.findByText(/「雑談用」に切り替えました/)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  test('「編集」で投稿を変えずに入力欄へ読み込み、同じ名前で上書きできる', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '雑談の文言' } })
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '雑談用' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    await screen.findByText('「雑談用」を登録しました')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を編集' }))
    // 書きかけがあるので、1 回目は確認だけ
    expect(screen.getByRole('status')).toHaveTextContent('変更を破棄して読み込みます')
    fireEvent.click(screen.getByRole('button', { name: '書きかけを破棄してテンプレート 雑談用 を編集' }))
    expect(screen.getByText(/「雑談用」を編集中です/)).toBeInTheDocument()
    expect(screen.getByLabelText('文言 1')).toHaveValue('雑談の文言')
    expect(screen.getByLabelText('テンプレートの名前')).toHaveValue('雑談用')

    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '雑談の文言 (改)' } })
    fireEvent.click(screen.getByRole('button', { name: '今の内容をテンプレートに登録' }))
    expect(await screen.findByText('「雑談用」を今の内容で上書きしました')).toBeInTheDocument()
    expect(screen.getByRole('list', { name: 'テンプレート 雑談用 の文言' })).toHaveTextContent('雑談の文言 (改)')
    // 投稿中の内容は麻雀配信用のまま
    expect(screen.getByText('● 使用中')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: '編集をやめる' }))
    expect(screen.queryByText(/を編集中です/)).not.toBeInTheDocument()
    expect(screen.getByLabelText('文言 1')).not.toHaveValue('雑談の文言 (改)')
  })

  test('nextPostTime は日本時間で次の回の時刻を返す', () => {
    // 2026-12-05 12:07 UTC = 21:07 JST
    const now = new Date('2026-12-05T12:07:00Z')
    expect(nextPostTime(20, now)).toBe('21:20')
    expect(nextPostTime(60, now)).toBe('22:00')
    expect(nextPostTime(10, new Date('2026-12-05T14:55:00Z'))).toBe('00:00')
  })

  test('名前が空のときは登録できない', async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(screen.getByRole('button', { name: '今の内容をテンプレートに登録' })).toBeDisabled()
  })
})
