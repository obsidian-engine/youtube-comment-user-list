import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, test, expect } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '../../mocks/setup'
import { __mock } from '../../mocks/handlers'
import {
  BotSettingsTab,
  formatPostTimes,
  nextPostTime,
  postsPerHour,
  streamHoursWithinQuota,
} from '../BotSettingsTab'

describe('BotSettingsTab', () => {
  test('配信中でないときはチェックボックスを無効にし、理由を表示する', async () => {
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeDisabled()
    expect(
      screen.getByText('配信中か、名前読み上げで配信を予約している間だけオンにできます'),
    ).toBeInTheDocument()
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
        return HttpResponse.json({
          enabled: false,
          live: true,
          available: true,
          intervalMinutes: 20,
          messages: [],
        })
      }),
      http.put('*/bot-settings', () => HttpResponse.json({ error: 'not live' }, { status: 409 })),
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
        HttpResponse.json({
          enabled: false,
          live: true,
          available: false,
          intervalMinutes: 20,
          messages: [],
        }),
      ),
    )
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeDisabled()
    expect(screen.getByText('bot アカウントが設定されていないので使えません')).toBeInTheDocument()
  })

  test('予約中ならオンにでき、配信が始まってから投稿することを表示する', async () => {
    __mock.botReserved = true
    render(<BotSettingsTab />)
    const box = await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeEnabled()
    expect(
      screen.queryByText('配信中か、名前読み上げで配信を予約している間だけオンにできます'),
    ).not.toBeInTheDocument()
    fireEvent.click(box)
    await waitFor(() => expect(box).toBeChecked())
    expect(
      screen.getByText(
        '予約中です。配信が始まった後の回から、画面を開いていて名前読み上げの自動更新がオンの間に投稿します',
      ),
    ).toBeInTheDocument()
  })

  test('使えるときは投稿の条件を表示し、使えない理由と同時には表示しない', async () => {
    __mock.botLive = true
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
    expect(
      screen.getByText('画面を開いていて、名前読み上げの自動更新がオンの間に投稿します'),
    ).toBeInTheDocument()
    expect(
      screen.queryByText('配信中か、名前読み上げで配信を予約している間だけオンにできます'),
    ).not.toBeInTheDocument()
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

  test('投稿の時刻を数える関数と、次の投稿時刻を返す関数', () => {
    expect(postsPerHour(4, 10)).toBe(24)
    expect(postsPerHour(2, 10)).toBe(12)
    // 2026-12-05 12:07 UTC = 21:07 JST
    const now = new Date('2026-12-05T12:07:00Z')
    expect(nextPostTime(20, now)).toBe('21:20')
    expect(nextPostTime(60, now)).toBe('22:00')
    expect(nextPostTime(10, new Date('2026-12-05T14:55:00Z'))).toBe('00:00')
  })

  const ready = async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
  }

  // 「+ テンプレートを追加」で行の中の入力欄を開き、名前と文言を入力して保存する
  const addTemplate = async (name: string, message: string, interval = '30') => {
    fireEvent.click(screen.getByRole('button', { name: 'テンプレートを追加' }))
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: name } })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: message } })
    fireEvent.change(screen.getByRole('combobox'), { target: { value: interval } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await screen.findByText(`「${name}」を保存しました`)
  }

  test('初期は麻雀配信用を使用中として表示し、入力欄は開かない', async () => {
    await ready()
    expect(screen.getByText('麻雀配信用')).toBeInTheDocument()
    expect(screen.getByText('● 使用中')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'テンプレート 麻雀配信用 を使う' }),
    ).not.toBeInTheDocument()
    expect(screen.queryByLabelText('文言 1')).not.toBeInTheDocument()
  })

  test('テンプレートを追加しても投稿の内容は変わらず、「使う」で切り替える', async () => {
    __mock.botEnabled = true
    __mock.botLive = true
    await ready()
    await addTemplate('雑談用', '雑談の文言')
    expect(screen.getByRole('list', { name: 'テンプレート 雑談用 の文言' })).toHaveTextContent(
      '雑談の文言',
    )
    expect(screen.getAllByText('● 使用中')).toHaveLength(1)
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' }))
    expect(
      await screen.findByText(/「雑談用」に切り替えました。次の投稿は \d\d:\d\d です/),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'テンプレート 雑談用 を使う' })).toBeNull()
    expect(
      screen.getByRole('button', { name: 'テンプレート 麻雀配信用 を使う' }),
    ).toBeInTheDocument()
  })

  test('bot がオフなら、次の投稿時刻の代わりにオンにした後から投稿すると表示する', async () => {
    await ready()
    await addTemplate('雑談用', '雑談の文言')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' }))
    expect(
      await screen.findByText(
        '「雑談用」に切り替えました。bot をオンにした後の回から、この内容で投稿します',
      ),
    ).toBeInTheDocument()
  })

  test('使っていないテンプレートを編集しても、投稿の内容は変わらない', async () => {
    await ready()
    await addTemplate('雑談用', '雑談の文言')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を編集' }))
    expect(screen.getByLabelText('文言 1')).toHaveValue('雑談の文言')
    // 編集中は、ほかの行の操作を無効にする
    expect(screen.getByRole('button', { name: 'テンプレート 麻雀配信用 を編集' })).toBeDisabled()
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '雑談の文言 (改)' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('「雑談用」を保存しました')).toBeInTheDocument()
    expect(screen.getByRole('list', { name: 'テンプレート 雑談用 の文言' })).toHaveTextContent(
      '雑談の文言 (改)',
    )
    expect(
      screen.queryByRole('list', { name: 'テンプレート 麻雀配信用 の文言' }),
    ).toBeInTheDocument()
    expect(screen.getAllByText('● 使用中')).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' })).toBeInTheDocument()
  })

  test('使用中のテンプレートを編集して保存すると、投稿の内容も切り替える', async () => {
    await ready()
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 麻雀配信用 を編集' }))
    expect(screen.getByText('保存すると、投稿の内容もこの内容に切り替えます')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '新しい文言' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText(/^「麻雀配信用」を保存しました。/)).toBeInTheDocument()
    // 名前なしの行は表示せず、麻雀配信用が使用中のまま
    expect(screen.queryByText('名前なし')).not.toBeInTheDocument()
    expect(screen.getByRole('list', { name: 'テンプレート 麻雀配信用 の文言' })).toHaveTextContent(
      '新しい文言',
    )
    expect(screen.getByText('● 使用中')).toBeInTheDocument()
  })

  test('名前を変えて保存すると、元の名前のテンプレートは消える', async () => {
    await ready()
    await addTemplate('雑談用', '雑談の文言')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を編集' }))
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '雑談配信' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('「雑談配信」を保存しました')).toBeInTheDocument()
    expect(screen.queryByText('雑談用')).not.toBeInTheDocument()
  })

  test('ほかのテンプレートと同じ名前には変えられない', async () => {
    await ready()
    await addTemplate('雑談用', '雑談の文言')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を編集' }))
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), {
      target: { value: '麻雀配信用' },
    })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      '「麻雀配信用」という名前のテンプレートがすでにあります',
    )
  })

  test('キャンセルすると入力欄を閉じ、テンプレートは変わらない', async () => {
    await ready()
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 麻雀配信用 を編集' }))
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: '捨てる文言' } })
    fireEvent.click(screen.getByRole('button', { name: 'キャンセル' }))
    expect(screen.queryByLabelText('文言 1')).not.toBeInTheDocument()
    expect(screen.queryByText('捨てる文言')).not.toBeInTheDocument()
  })

  test('名前か文言が空なら保存できず、文言は 1〜5 件に限る', async () => {
    await ready()
    fireEvent.click(screen.getByRole('button', { name: 'テンプレートを追加' }))
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()
    expect(screen.getByText('名前を入力してください')).toBeInTheDocument()
    expect(screen.getByText('空の文言は保存できません')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '文言 1 を削除' })).toBeDisabled()
    for (let i = 0; i < 4; i++) fireEvent.click(screen.getByRole('button', { name: '文言を追加' }))
    expect(screen.getAllByLabelText(/^文言 \d+$/)).toHaveLength(5)
    expect(screen.getByRole('button', { name: '文言を追加' })).toBeDisabled()
  })

  test('無料枠で足りる配信の長さを、設定から計算して表示する', async () => {
    // (10000 - 2000 - 1500) / (300 + 6 * 20) = 15.4
    expect(streamHoursWithinQuota(2, 20)).toBe(15)
    expect(streamHoursWithinQuota(5, 10)).toBe(7)
    await ready()
    fireEvent.click(screen.getByRole('button', { name: 'テンプレートを追加' }))
    expect(
      screen.getByText(
        /1 時間に 3 件投稿します。YouTube の API の無料枠で、約 18 時間の配信まで足ります/,
      ),
    ).toBeInTheDocument()
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '10' } })
    for (let i = 0; i < 4; i++) fireEvent.click(screen.getByRole('button', { name: '文言を追加' }))
    expect(
      screen.getByText(
        /1 時間に 30 件投稿します。YouTube の API の無料枠で、約 7 時間の配信まで足ります/,
      ),
    ).toBeInTheDocument()
    // 設定ごとの目安の表
    expect(
      screen.getByText('設定ごとの目安 (YouTube の API の無料枠で足りる配信の長さ)'),
    ).toBeInTheDocument()
    expect(screen.getAllByRole('row')).toHaveLength(9)
  })

  test('保存に失敗したら入力を残し、理由を表示する', async () => {
    server.use(
      http.put('*/bot-settings/templates', () =>
        HttpResponse.json(
          {
            error: 'invalid_argument',
            message: 'テンプレートは 20 件までです',
            code: 'invalid_argument',
          },
          { status: 400 },
        ),
      ),
    )
    await ready()
    fireEvent.click(screen.getByRole('button', { name: 'テンプレートを追加' }))
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), { target: { value: '超過' } })
    fireEvent.change(screen.getByLabelText('文言 1'), { target: { value: 'a' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'テンプレートを保存できませんでした: テンプレートは 20 件までです',
    )
    expect(screen.getByLabelText('文言 1')).toHaveValue('a')
  })

  test('切り替えに失敗したら理由を表示する', async () => {
    server.use(
      http.put('*/bot-settings/config', () =>
        HttpResponse.json(
          { error: 'invalid_argument', message: '文言が長すぎます', code: 'invalid_argument' },
          { status: 400 },
        ),
      ),
    )
    await ready()
    await addTemplate('雑談用', '雑談の文言')
    fireEvent.click(screen.getByRole('button', { name: 'テンプレート 雑談用 を使う' }))
    const alerts = await screen.findAllByRole('alert')
    expect(alerts).toHaveLength(1)
    expect(alerts[0]).toHaveTextContent('「雑談用」に切り替えできませんでした: 文言が長すぎます')
  })

  test('削除は 2 回押しで消す', async () => {
    await ready()
    await addTemplate('雑談用', '雑談の文言')
    const del = screen.getByRole('button', { name: 'テンプレート 雑談用 を削除' })
    fireEvent.click(del)
    expect(del).toHaveTextContent('本当に削除')
    expect(del).toHaveAccessibleName('テンプレート 雑談用 を本当に削除')
    expect(screen.getByRole('status')).toHaveTextContent('もう一度押すと「雑談用」を削除します')
    fireEvent.click(del)
    expect(await screen.findByText('「雑談用」を削除しました')).toBeInTheDocument()
    expect(
      screen.queryByRole('list', { name: 'テンプレート 雑談用 の文言' }),
    ).not.toBeInTheDocument()
  })

  test('テンプレートに無い内容で投稿中なら「名前なし」の行を表示し、名前を付けて登録できる', async () => {
    server.use(
      http.get('*/bot-settings', () =>
        HttpResponse.json({
          enabled: false,
          live: false,
          available: true,
          intervalMinutes: 15,
          messages: ['昔の文言'],
          templates: [],
        }),
      ),
    )
    await ready()
    expect(screen.getByText('名前なし')).toBeInTheDocument()
    expect(screen.getByRole('list', { name: '投稿中の文言' })).toHaveTextContent('昔の文言')
    fireEvent.click(screen.getByRole('button', { name: '投稿中の内容に名前を付けて登録' }))
    expect(screen.getByLabelText('文言 1')).toHaveValue('昔の文言')
    fireEvent.change(screen.getByLabelText('テンプレートの名前'), {
      target: { value: '昔の配信用' },
    })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText(/^「昔の配信用」を保存しました/)).toBeInTheDocument()
  })

  test('古い backend の応答に templates が無くても表示できる', async () => {
    server.use(
      http.get('*/bot-settings', () =>
        HttpResponse.json({
          enabled: false,
          live: false,
          available: true,
          intervalMinutes: 20,
          messages: ['a'],
        }),
      ),
    )
    await ready()
    expect(screen.getByText('名前なし')).toBeInTheDocument()
  })
})
