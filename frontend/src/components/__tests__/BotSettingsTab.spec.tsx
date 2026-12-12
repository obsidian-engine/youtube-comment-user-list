import { render, screen, fireEvent, waitFor, within, cleanup } from '@testing-library/react'
import { describe, test, expect } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '../../mocks/setup'
import { __mock } from '../../mocks/handlers'
import type { BotPhrase } from '../../domain/types'
import {
  BotSettingsTab,
  nextPostTime,
  postsPerHour,
  streamHoursWithinQuota,
} from '../BotSettingsTab'

const phrase = (id: string, usage: BotPhrase['usage'], intervalMinutes = 20): BotPhrase => ({
  id,
  text: `一言 ${id}`,
  intervalMinutes,
  usage,
})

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
          phrases: [phrase('a', 'always')],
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
          phrases: [phrase('a', 'always')],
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

  test('設定を読み込めなかったらエラーを表示する', async () => {
    server.use(http.get('*/bot-settings', () => new HttpResponse(null, { status: 500 })))
    render(<BotSettingsTab />)
    expect(await screen.findByRole('alert')).toHaveTextContent('Bot の設定を読み込めませんでした')
  })

  test('投稿の件数と足りる配信の長さを、使う一言の間隔から求める', () => {
    expect(postsPerHour([20, 20, 20])).toBe(9)
    expect(streamHoursWithinQuota([20, 20, 20])).toBe(13)
    expect(streamHoursWithinQuota([20, 60, 60])).toBe(16)
    // 2026-12-05 12:07 UTC = 21:07 JST
    const now = new Date('2026-12-05T12:07:00Z')
    expect(nextPostTime(20, now)).toBe('21:20')
    expect(nextPostTime(90, now)).toBe('22:30')
    expect(nextPostTime(120, new Date('2026-12-05T14:55:00Z'))).toBe('00:00')
  })

  const ready = async () => {
    render(<BotSettingsTab />)
    await screen.findByRole('checkbox', { name: '定期投稿 bot' })
  }

  const rows = () =>
    within(screen.getByRole('list', { name: '登録した一言' })).getAllByRole('listitem')

  const addPhrase = (text: string) => {
    fireEvent.change(screen.getByLabelText('新しい一言'), { target: { value: text } })
    fireEvent.click(screen.getByRole('button', { name: '一言を追加' }))
  }

  test('一言を追加すると一覧の最後に表示し、同じ文は登録の通信をせずに理由を表示する', async () => {
    let posts = 0
    server.use(
      http.post('*/bot-settings/phrases', () => {
        posts++
      }),
    )
    await ready()
    expect(rows()).toHaveLength(2)

    addPhrase('チャンネル登録よろしくね')
    await screen.findByText('一言を登録しました。投稿に使うときは「毎回」か「今回」にしてください')
    expect(rows()).toHaveLength(3)
    expect(rows()[2]).toHaveTextContent('チャンネル登録よろしくね')
    expect(posts).toBe(1)

    addPhrase('  チャンネル登録よろしくね  ')
    expect(await screen.findByRole('alert')).toHaveTextContent('同じ一言がすでに登録されています')
    expect(posts).toBe(1)
    expect(rows()).toHaveLength(3)
  })

  test('追加した一言は間隔が 20 分で、間隔は 20・30・60・90・120 分から指定できる', async () => {
    await ready()
    addPhrase('新しい一言')
    await screen.findByText('一言を登録しました。投稿に使うときは「毎回」か「今回」にしてください')
    const select = screen.getByLabelText('一言 3 の間隔') as HTMLSelectElement
    expect(select.value).toBe('20')
    expect(Array.from(select.options).map((o) => o.value)).toEqual(['20', '30', '60', '90', '120'])
    expect((screen.getByLabelText('一言 3 の使い方') as HTMLSelectElement).value).toBe('off')
  })

  test('一言の文を編集でき、ほかの一言と同じ文には変えられず、削除は 2 回押すと行が無くなる', async () => {
    let puts = 0
    server.use(
      http.put('*/bot-settings/phrases', () => {
        puts++
      }),
    )
    await ready()
    fireEvent.click(screen.getByRole('button', { name: '一言 1 を編集' }))
    fireEvent.change(screen.getByLabelText('一言 1 の文'), { target: { value: '書き換えた一言' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await screen.findByText('一言を保存しました')
    expect(rows()[0]).toHaveTextContent('書き換えた一言')

    const second = __mock.botPhrases[1].text
    fireEvent.click(screen.getByRole('button', { name: '一言 1 を編集' }))
    fireEvent.change(screen.getByLabelText('一言 1 の文'), { target: { value: second } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('同じ一言がすでに登録されています')
    expect(puts).toBe(1)
    expect(__mock.botPhrases[0].text).toBe('書き換えた一言')
    fireEvent.click(screen.getByRole('button', { name: 'キャンセル' }))

    fireEvent.click(screen.getByRole('button', { name: '一言 2 を削除' }))
    expect(screen.getByText('もう一度押すと一言 2 を削除します')).toBeInTheDocument()
    expect(rows()).toHaveLength(2)
    fireEvent.click(screen.getByRole('button', { name: '一言 2 を本当に削除' }))
    await screen.findByText('一言を削除しました')
    expect(rows()).toHaveLength(1)
  })

  const rejectWith = (message: string) =>
    HttpResponse.json(
      { error: 'invalid_argument', message, code: 'invalid_argument' },
      { status: 400 },
    )

  test('使い方の変更に backend が 400 を返したら理由を表示し、送るのは id と使い方だけにする', async () => {
    const bodies: unknown[] = []
    server.use(
      http.put('*/bot-settings/phrases', async ({ request }) => {
        bodies.push(await request.json())
        return rejectWith('テストの理由')
      }),
    )
    await ready()
    const id = __mock.botPhrases[0].id
    fireEvent.change(screen.getByLabelText('一言 1 の使い方'), { target: { value: 'off' } })
    expect(await screen.findByRole('alert')).toHaveTextContent(
      '使い方を変えられませんでした: テストの理由',
    )
    expect(bodies).toEqual([{ id, usage: 'off' }])
    expect((screen.getByLabelText('一言 1 の使い方') as HTMLSelectElement).value).toBe('always')
  })

  test('文の保存に backend が 400 を返したら、入力欄を開いたまま入力した文と理由を表示する', async () => {
    server.use(http.put('*/bot-settings/phrases', () => rejectWith('テストの理由')))
    await ready()
    fireEvent.click(screen.getByRole('button', { name: '一言 1 を編集' }))
    fireEvent.change(screen.getByLabelText('一言 1 の文'), { target: { value: '書きかけの一言' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      '一言を保存できませんでした: テストの理由',
    )
    expect(screen.getByLabelText('一言 1 の文')).toHaveValue('書きかけの一言')
  })

  test('削除に 400 以外の失敗が返ったら、もう一度試すよう案内し、行を残す', async () => {
    server.use(
      http.post('*/bot-settings/phrases/delete', () =>
        HttpResponse.json({ error: 'internal' }, { status: 500 }),
      ),
    )
    await ready()
    fireEvent.click(screen.getByRole('button', { name: '一言 2 を削除' }))
    fireEvent.click(screen.getByRole('button', { name: '一言 2 を本当に削除' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      '一言を削除できませんでした。もう一度試してください',
    )
    expect(rows()).toHaveLength(2)
  })

  test('空白だけの文では追加できず、30 件登録していれば追加できないと案内する', async () => {
    await ready()
    fireEvent.change(screen.getByLabelText('新しい一言'), { target: { value: '   ' } })
    expect(screen.getByRole('button', { name: '一言を追加' })).toBeDisabled()

    __mock.botPhrases = Array.from({ length: 30 }, (_, i) => phrase(`x${i}`, 'off'))
    cleanup()
    await ready()
    expect(screen.getByLabelText('新しい一言')).toBeDisabled()
    expect(screen.getByRole('button', { name: '一言を追加' })).toBeDisabled()
    expect(screen.getByText('一言は 30 件まで登録できます')).toBeInTheDocument()
  })

  test('使う一言が 3 件なら、使わない一言を今回にも毎回にもできない。毎回の一言は今回にできない', async () => {
    __mock.botPhrases = [
      phrase('a', 'always'),
      phrase('b', 'always'),
      phrase('c', 'once'),
      phrase('d', 'off'),
    ]
    await ready()
    expect(screen.getByText('使う一言 3 / 3 件')).toBeInTheDocument()
    const option = (n: number, label: string) =>
      within(screen.getByLabelText(`一言 ${n} の使い方`)).getByRole('option', { name: label })
    expect(option(4, '今回')).toBeDisabled()
    expect(option(4, '毎回')).toBeDisabled()
    expect(option(4, '使わない')).toBeEnabled()
    expect(option(3, '毎回')).toBeEnabled()
    expect(option(1, '今回')).toBeDisabled()
    expect(option(1, '使わない')).toBeEnabled()
  })

  test('使う一言が 0 件で配信中なら、オンにできない理由を表示する', async () => {
    __mock.botLive = true
    __mock.botPhrases = [phrase('a', 'off'), phrase('b', 'off')]
    await ready()
    expect(screen.getByRole('checkbox', { name: '定期投稿 bot' })).toBeDisabled()
    expect(
      screen.getByText(
        '使う一言が 0 件なのでオンにできません。一言を「毎回」か「今回」にしてください',
      ),
    ).toBeInTheDocument()
    // オフのときは、応答の投稿しない理由を重ねて表示しない
    expect(screen.queryByText(/0 件なので投稿しません/)).not.toBeInTheDocument()
  })

  test('オンのまま使う一言を 0 件にすると投稿しない理由を表示し、毎回に戻すと消す', async () => {
    __mock.botLive = true
    __mock.botEnabled = true
    await ready()
    expect(screen.queryByText(/0 件なので投稿しません/)).not.toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('一言 1 の使い方'), { target: { value: 'off' } })
    await screen.findByText('一言を「使わない」にしました。この一言は投稿しません')
    fireEvent.change(screen.getByLabelText('一言 2 の使い方'), { target: { value: 'off' } })
    expect(await screen.findByText(/0 件なので投稿しません/)).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: '定期投稿 bot' })).toBeEnabled()

    fireEvent.change(screen.getByLabelText('一言 1 の使い方'), { target: { value: 'always' } })
    await screen.findByText(/一言を「毎回」にしました。次の投稿は \d\d:\d\d です/)
    expect(screen.queryByText(/0 件なので投稿しません/)).not.toBeInTheDocument()
  })

  test('使う一言の間隔から、足りる配信の長さを表示する', async () => {
    __mock.botPhrases = [phrase('a', 'always'), phrase('b', 'always'), phrase('c', 'once')]
    await ready()
    expect(screen.getByText(/1 時間に 9 件投稿します/)).toHaveTextContent('約 13 時間')

    __mock.botPhrases = [phrase('a', 'always'), phrase('b', 'always', 60), phrase('c', 'once', 60)]
    cleanup()
    await ready()
    expect(screen.getByText(/時間の配信まで足ります/)).toHaveTextContent('約 16 時間')

    __mock.botPhrases = [phrase('a', 'off')]
    cleanup()
    await ready()
    expect(screen.queryByText(/時間の配信まで足ります/)).not.toBeInTheDocument()
  })

  test('予約中に一言を今回にしてオンにすると、配信が始まった後の回から投稿すると表示する', async () => {
    __mock.botReserved = true
    __mock.botPhrases = [phrase('a', 'off'), phrase('b', 'off')]
    await ready()
    const box = screen.getByRole('checkbox', { name: '定期投稿 bot' })
    expect(box).toBeDisabled()

    fireEvent.change(screen.getByLabelText('一言 1 の使い方'), { target: { value: 'once' } })
    await screen.findByText('一言を「今回」にしました。bot をオンにした後の回から投稿します')
    expect(box).toBeEnabled()
    fireEvent.click(box)
    await waitFor(() => expect(box).toBeChecked())
    expect(
      screen.getByText(
        '予約中です。配信が始まった後の回から、画面を開いていて名前読み上げの自動更新がオンの間に投稿します',
      ),
    ).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('一言 1 の間隔'), { target: { value: '60' } })
    await screen.findByText('間隔を 60 分にしました。配信が始まった後の回から投稿します')
  })
})
