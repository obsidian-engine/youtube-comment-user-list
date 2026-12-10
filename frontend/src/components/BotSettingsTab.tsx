import { useState } from 'react'
import { useBotSettings } from '../hooks/useBotSettings'
import type { BotTemplate } from '../utils/api'
import { LoadingButton } from './LoadingButton'
import { SELECT_CLASS } from '../utils/styles'

// 投稿する分を intervalMinutes から組み立てる (例: 20 なら「毎時 00 分・20 分・40 分」)
export function formatPostTimes(intervalMinutes: number): string {
  if (intervalMinutes <= 0) return ''
  const minutes: string[] = []
  for (let m = 0; m < 60; m += intervalMinutes) minutes.push(`${String(m).padStart(2, '0')} 分`)
  return `毎時 ${minutes.join('・')} (日本時間)`
}

// 直後の投稿の時刻 (日本時間の HH:MM)。投稿は毎時 0 分から interval 分ごとで、切り替えた後の最初の回から新しい内容になる
export function nextPostTime(intervalMinutes: number, now: Date): string {
  const jst = new Date(now.getTime() + 9 * 60 * 60 * 1000)
  const minutes = jst.getUTCHours() * 60 + jst.getUTCMinutes()
  const next = (Math.floor(minutes / intervalMinutes) + 1) * intervalMinutes
  const h = Math.floor(next / 60) % 24
  return `${String(h).padStart(2, '0')}:${String(next % 60).padStart(2, '0')}`
}

export function postsPerHour(messageCount: number, intervalMinutes: number): number {
  return (messageCount * 60) / intervalMinutes
}

const INTERVALS = [10, 15, 20, 30, 60]
const MAX_MESSAGES = 5
const MAX_MESSAGE_LENGTH = 200
// YouTube の API の 1 日の無料枠と消費量 (公式の determine_quota_cost の表の値)。
// 投稿 1 件で 20、コメントの取得は最短 60 秒ごとに 5 なので、配信中は 1 時間に 300 を消費する
const DAILY_QUOTA = 10000
const POST_COST = 20
const LIST_COST_PER_HOUR = 300
// 翻訳 bot の投稿 (1 日 100 件が上限) の分と、予備として残す分
const RESERVED_QUOTA = 100 * POST_COST + 1500
// 収まる配信の長さがこの時間より短い設定では、注意を表示する
const QUOTA_WARNING_HOURS = 10
const QUOTA_EXAMPLES: [number, number][] = [
  [2, 30],
  [2, 20],
  [2, 15],
  [3, 20],
  [2, 10],
  [3, 10],
  [5, 15],
  [5, 10],
]

// 翻訳 bot の分と予備を残したうえで、1 日の無料枠で足りる配信の長さ (時間、小数点以下は切り捨て)
export function streamHoursWithinQuota(messageCount: number, intervalMinutes: number): number {
  const perHour = LIST_COST_PER_HOUR + postsPerHour(messageCount, intervalMinutes) * POST_COST
  return Math.floor((DAILY_QUOTA - RESERVED_QUOTA) / perHour)
}
const MAX_TEMPLATES = 20
const MAX_TEMPLATE_NAME_LENGTH = 30
const DEFAULT_INTERVAL = 20

// 配信中は短い時間で画面を確かめるので、見出しと名前・操作の結果と注意・補足の順に文字の強さを分ける
const titleStyle: React.CSSProperties = {
  fontSize: '15px',
  fontWeight: 600,
  color: 'var(--c-ink)',
  marginBottom: '10px',
}
const subTitleStyle: React.CSSProperties = {
  fontSize: '13px',
  fontWeight: 600,
  color: 'var(--c-ink)',
  marginBottom: '6px',
}
const noteStyle: React.CSSProperties = {
  marginTop: '8px',
  fontSize: '12px',
  color: 'var(--c-ink-dim)',
}
const successStyle: React.CSSProperties = {
  marginTop: '8px',
  fontSize: '13px',
  fontWeight: 600,
  color: 'var(--c-success)',
}
// 注意 (保存前の確認や上限) は赤い細字、失敗は赤い太字にして、失敗の方を強く見せる
const warnStyle: React.CSSProperties = {
  marginTop: '8px',
  fontSize: '12px',
  color: 'var(--c-error)',
}
const errorStyle: React.CSSProperties = {
  marginTop: '8px',
  fontSize: '12px',
  fontWeight: 600,
  color: 'var(--c-error)',
}

// 「使う」「保存」以外の操作は、黒塗りのボタンより弱く見せる
const subtleButtonStyle: React.CSSProperties = {
  border: '1px solid var(--c-line-strong)',
  color: 'var(--c-ink-dim)',
}
const dangerButtonStyle: React.CSSProperties = {
  border: '1px solid var(--c-error)',
  color: 'var(--c-error)',
}

const withReason = (message: string, reason: string) =>
  reason ? `${message}: ${reason}` : `${message}。もう一度試してください`

// 投票タブなどと同じ、英字のラベル付きの枠 (例: 投票タブの TALLY)
function Card({
  label,
  title,
  children,
}: {
  label: string
  title: string
  children: React.ReactNode
}) {
  return (
    <section className="card-editorial">
      <div className="eyebrow">
        {label}
        <div className="eyebrow__rule" />
      </div>
      <div style={{ padding: '16px 20px 20px' }}>
        <h2 style={titleStyle}>{title}</h2>
        {children}
      </div>
    </section>
  )
}

function sameContent(t: BotTemplate, messages: string[], intervalMinutes: number): boolean {
  return (
    t.intervalMinutes === intervalMinutes &&
    t.messages.length === messages.length &&
    t.messages.every((m, i) => m === messages[i])
  )
}

// 編集中の行。originalName はテンプレートの元の名前で、新しく追加する行と名前の無い投稿中の行では null
type Draft = {
  key: string
  originalName: string | null
  name: string
  messages: string[]
  intervalMinutes: number
  // 投稿中の内容の行か。保存すると、投稿の内容も同じ内容に切り替える
  inUse: boolean
}

const NEW_KEY = '__new__'
const LIVE_KEY = '__live__'

type EditorProps = {
  draft: Draft
  busy: boolean
  error: string | null
  onSave: (d: Draft) => void
  onCancel: () => void
}

// 1 行の中で開く入力欄。名前・間隔・文言をまとめて保存する
function TemplateEditor({ draft, busy, error, onSave, onCancel }: EditorProps) {
  const [name, setName] = useState(draft.name)
  const [messages, setMessages] = useState(draft.messages)
  const [interval, setInterval] = useState(draft.intervalMinutes)

  const filled = messages.every((m) => m.trim() !== '')
  const named = name.trim() !== ''
  const hours = streamHoursWithinQuota(messages.length, interval)

  return (
    <div style={{ display: 'grid', gap: '12px' }}>
      <label style={{ fontSize: '13px', color: 'var(--c-ink)' }}>
        <span style={subTitleStyle}>名前</span>{' '}
        <input
          type="text"
          className="input-rule"
          aria-label="テンプレートの名前"
          placeholder="例: 雑談配信用"
          value={name}
          maxLength={MAX_TEMPLATE_NAME_LENGTH}
          onChange={(e) => setName(e.target.value)}
          style={{ width: '60%' }}
        />
      </label>

      <div>
        <label style={{ fontSize: '13px', color: 'var(--c-ink)' }}>
          <span style={subTitleStyle}>間隔</span>{' '}
          <select
            className={SELECT_CLASS}
            value={interval}
            onChange={(e) => setInterval(Number(e.target.value))}
          >
            {INTERVALS.map((m) => (
              <option key={m} value={m}>
                {m} 分
              </option>
            ))}
          </select>
        </label>
        <p style={{ marginTop: '6px', fontSize: '13px', color: 'var(--c-ink)' }}>
          {formatPostTimes(interval)}
        </p>
      </div>

      <div>
        <h4 style={subTitleStyle}>文言</h4>
        <ol style={{ paddingLeft: '20px', fontSize: '13px', display: 'grid', gap: '6px' }}>
          {messages.map((m, i) => (
            <li key={i}>
              <input
                type="text"
                className="input-rule"
                aria-label={`文言 ${i + 1}`}
                value={m}
                maxLength={MAX_MESSAGE_LENGTH}
                onChange={(e) =>
                  setMessages(messages.map((d, j) => (j === i ? e.target.value : d)))
                }
                style={{ width: 'calc(100% - 88px)' }}
              />{' '}
              <LoadingButton
                variant="outline"
                size="sm"
                ariaLabel={`文言 ${i + 1} を削除`}
                disabled={messages.length <= 1}
                style={subtleButtonStyle}
                onClick={() => setMessages(messages.filter((_, j) => j !== i))}
              >
                削除
              </LoadingButton>
            </li>
          ))}
        </ol>
        <div style={{ marginTop: '8px' }}>
          <LoadingButton
            variant="outline"
            size="sm"
            ariaLabel="文言を追加"
            disabled={messages.length >= MAX_MESSAGES}
            style={subtleButtonStyle}
            onClick={() => setMessages([...messages, ''])}
          >
            文言を追加
          </LoadingButton>
        </div>
      </div>

      <div style={{ display: 'flex', gap: '8px', alignItems: 'center', flexWrap: 'wrap' }}>
        <LoadingButton
          ariaLabel="保存"
          disabled={!filled || !named || busy}
          onClick={() =>
            onSave({
              ...draft,
              name: name.trim(),
              messages: messages.map((m) => m.trim()),
              intervalMinutes: interval,
            })
          }
        >
          保存
        </LoadingButton>
        <LoadingButton
          variant="outline"
          ariaLabel="キャンセル"
          disabled={busy}
          style={subtleButtonStyle}
          onClick={onCancel}
        >
          キャンセル
        </LoadingButton>
        {draft.inUse && (
          <span style={{ fontSize: '12px', color: 'var(--c-ink-dim)' }}>
            保存すると、投稿の内容もこの内容に切り替えます
          </span>
        )}
      </div>
      {!named && <p style={{ ...warnStyle, marginTop: 0 }}>名前を入力してください</p>}
      {!filled && <p style={{ ...warnStyle, marginTop: 0 }}>空の文言は保存できません</p>}
      <p style={{ ...(hours < QUOTA_WARNING_HOURS ? warnStyle : noteStyle), marginTop: 0 }}>
        1 時間に {postsPerHour(messages.length, interval)} 件投稿します。YouTube の API
        の無料枠で、約 {hours} 時間の配信まで足ります (翻訳 bot の分を残した目安)
      </p>
      {error && (
        <p role="alert" style={{ ...errorStyle, marginTop: 0 }}>
          {error}
        </p>
      )}
    </div>
  )
}

type Props = {
  status?: string
  videoId?: string
}

export function BotSettingsTab({ status, videoId }: Props) {
  const { settings, error, toggle, applyTemplate, putTemplate, deleteTemplate } = useBotSettings(
    `${status ?? ''}|${videoId ?? ''}`,
  )
  // 一度に開く入力欄は 1 行だけ。開いている間は、ほかの行の操作を無効にして書きかけが消えないようにする
  const [editing, setEditing] = useState<Draft | null>(null)
  const [editError, setEditError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null)
  // 通信中は全部のボタンを無効にし、続けて押した操作の応答の順序が入れ替わらないようにする
  const [busy, setBusy] = useState(false)

  if (!settings) {
    return (
      <div className="card-editorial" style={{ padding: '16px 20px' }}>
        {error ? (
          <p role="alert" style={{ ...errorStyle, marginTop: 0 }}>
            {error}
          </p>
        ) : (
          <p style={{ ...noteStyle, marginTop: 0 }}>読み込み中…</p>
        )}
      </div>
    )
  }

  const templates = settings.templates ?? []
  const liveMatches = templates.some((t) =>
    sameContent(t, settings.messages, settings.intervalMinutes),
  )
  // 投稿が実際に動くときだけ、次の投稿時刻を案内する
  const posting = settings.enabled && settings.live
  const locked = busy || editing !== null

  // オンのときは、配信が終わっていてもオフにできるようにする
  const canTurnOn = settings.live || settings.reserved === true
  const disabled = !settings.enabled && (!canTurnOn || !settings.available)
  // 使えない理由があるときは理由だけを表示し、使えるときだけ投稿の条件を表示する
  const reason = !settings.available
    ? 'bot アカウントが設定されていないので使えません'
    : !canTurnOn && !settings.enabled
      ? '配信中か、名前読み上げで配信を予約している間だけオンにできます'
      : null

  const clearMessages = () => {
    setNotice(null)
    setActionError(null)
    setConfirmDelete(null)
  }

  const startEdit = (d: Draft) => {
    clearMessages()
    setEditError(null)
    setEditing(d)
  }

  const whenPosted = (intervalMinutes: number) =>
    posting
      ? `次の投稿は ${nextPostTime(intervalMinutes, new Date())} です`
      : 'bot をオンにした後の回から、この内容で投稿します'

  const apply = async (t: BotTemplate) => {
    clearMessages()
    setBusy(true)
    const r = await applyTemplate(t)
    setBusy(false)
    if (r === null) setNotice(`「${t.name}」に切り替えました。${whenPosted(t.intervalMinutes)}`)
    else setActionError(withReason(`「${t.name}」に切り替えできませんでした`, r))
  }

  const remove = async (t: BotTemplate) => {
    if (confirmDelete !== t.name) {
      setNotice(null)
      setActionError(null)
      setConfirmDelete(t.name)
      return
    }
    clearMessages()
    setBusy(true)
    const r = await deleteTemplate(t.name)
    setBusy(false)
    if (r === null) setNotice(`「${t.name}」を削除しました`)
    else setActionError(withReason(`「${t.name}」を削除できませんでした`, r))
  }

  // テンプレートを保存する。名前を変えたら元の名前を削除し、投稿中の行なら投稿の内容も切り替える
  const save = async (d: Draft) => {
    if (templates.some((t) => t.name === d.name && t.name !== d.originalName)) {
      setEditError(`「${d.name}」という名前のテンプレートがすでにあります`)
      return
    }
    const entry = { name: d.name, messages: d.messages, intervalMinutes: d.intervalMinutes }
    setEditError(null)
    setBusy(true)
    const fail = (message: string, r: string) => {
      setBusy(false)
      setEditError(withReason(message, r))
    }
    let r = await putTemplate(entry)
    if (r !== null) return fail('テンプレートを保存できませんでした', r)
    if (d.originalName !== null && d.originalName !== d.name) {
      r = await deleteTemplate(d.originalName)
      if (r !== null)
        return fail(
          `「${d.name}」は保存しましたが、元の「${d.originalName}」を削除できませんでした`,
          r,
        )
    }
    if (d.inUse) {
      r = await applyTemplate(entry)
      if (r !== null)
        return fail(`「${d.name}」は保存しましたが、投稿の内容を切り替えできませんでした`, r)
    }
    setBusy(false)
    setEditing(null)
    setNotice(
      d.inUse
        ? `「${d.name}」を保存しました。${whenPosted(d.intervalMinutes)}`
        : `「${d.name}」を保存しました`,
    )
  }

  const rowStyle = (inUse: boolean, first: boolean): React.CSSProperties => ({
    padding: '12px',
    borderTop: first ? 'none' : '1px solid var(--c-line)',
    borderLeft: `3px solid ${inUse ? 'var(--c-accent-2)' : 'transparent'}`,
    background: inUse ? 'var(--c-bg-3)' : 'transparent',
  })

  const summary = (
    name: string,
    t: { messages: string[]; intervalMinutes: number },
    inUse: boolean,
    listLabel: string,
  ) => (
    <div style={{ flex: 1, minWidth: 0 }}>
      <div style={{ display: 'flex', alignItems: 'baseline', gap: '8px', flexWrap: 'wrap' }}>
        <span style={{ fontSize: '15px', fontWeight: 700, color: 'var(--c-ink)' }}>{name}</span>
        <span style={{ fontSize: '12px', color: 'var(--c-ink-dim)' }}>
          {t.intervalMinutes} 分ごと
        </span>
        {inUse && (
          <span
            style={{
              fontFamily: 'var(--f-mono)',
              fontSize: '11px',
              fontWeight: 700,
              letterSpacing: '0.08em',
              color: 'var(--c-accent-2)',
            }}
          >
            ● 使用中
          </span>
        )}
      </div>
      <ol
        aria-label={listLabel}
        style={{
          margin: '4px 0 0',
          paddingLeft: '20px',
          fontSize: '12px',
          color: 'var(--c-ink-dim)',
          overflowWrap: 'anywhere',
        }}
      >
        {t.messages.map((m, i) => (
          <li key={i}>{m}</li>
        ))}
      </ol>
    </div>
  )

  const editor = (d: Draft) => (
    <TemplateEditor
      key={d.key}
      draft={d}
      busy={busy}
      error={editError}
      onSave={(next) => void save(next)}
      onCancel={() => setEditing(null)}
    />
  )

  return (
    <div className="space-y-4">
      <Card label="BOT" title="定期投稿">
        <label
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '8px',
            fontSize: '15px',
            fontWeight: 700,
            color: 'var(--c-ink)',
            cursor: disabled ? 'not-allowed' : 'pointer',
          }}
        >
          <input
            type="checkbox"
            checked={settings.enabled}
            disabled={disabled}
            onChange={() => void toggle()}
            style={{ accentColor: 'var(--c-ink)' }}
          />
          定期投稿 bot
        </label>
        {reason ? (
          <p style={{ ...noteStyle, fontWeight: 600, color: 'var(--c-ink)' }}>{reason}</p>
        ) : (
          <p style={noteStyle}>
            {settings.enabled && settings.reserved
              ? '予約中です。配信が始まった後の回から、画面を開いていて名前読み上げの自動更新がオンの間に投稿します'
              : '画面を開いていて、名前読み上げの自動更新がオンの間に投稿します'}
          </p>
        )}
        {error && (
          <p role="alert" style={errorStyle}>
            {error}
          </p>
        )}
      </Card>

      {/* 投稿の内容は「使用中」のテンプレート。テンプレートの編集はその行の中で行う */}
      <Card label="TEMPLATES" title="投稿するテンプレート">
        <ul style={{ listStyle: 'none', padding: 0, margin: 0 }}>
          {!liveMatches && (
            <li style={rowStyle(true, true)}>
              {editing?.key === LIVE_KEY ? (
                editor(editing)
              ) : (
                <div style={{ display: 'flex', gap: '12px', alignItems: 'center' }}>
                  {summary('名前なし', settings, true, '投稿中の文言')}
                  <LoadingButton
                    variant="outline"
                    ariaLabel="投稿中の内容に名前を付けて登録"
                    disabled={locked || templates.length >= MAX_TEMPLATES}
                    style={subtleButtonStyle}
                    onClick={() =>
                      startEdit({
                        key: LIVE_KEY,
                        originalName: null,
                        name: '',
                        messages: settings.messages,
                        intervalMinutes: settings.intervalMinutes,
                        inUse: true,
                      })
                    }
                  >
                    名前を付けて登録
                  </LoadingButton>
                </div>
              )}
            </li>
          )}
          {templates.map((t, idx) => {
            const inUse = sameContent(t, settings.messages, settings.intervalMinutes)
            return (
              <li key={t.name} style={rowStyle(inUse, liveMatches && idx === 0)}>
                {editing?.key === t.name ? (
                  editor(editing)
                ) : (
                  <div style={{ display: 'flex', gap: '12px', alignItems: 'center' }}>
                    {summary(t.name, t, inUse, `テンプレート ${t.name} の文言`)}
                    {!inUse && (
                      <LoadingButton
                        ariaLabel={`テンプレート ${t.name} を使う`}
                        disabled={locked}
                        onClick={() => apply(t)}
                      >
                        使う
                      </LoadingButton>
                    )}
                    <LoadingButton
                      variant="outline"
                      size="sm"
                      ariaLabel={`テンプレート ${t.name} を編集`}
                      disabled={locked}
                      style={subtleButtonStyle}
                      onClick={() =>
                        startEdit({
                          key: t.name,
                          originalName: t.name,
                          name: t.name,
                          messages: t.messages,
                          intervalMinutes: t.intervalMinutes,
                          inUse,
                        })
                      }
                    >
                      編集
                    </LoadingButton>
                    <LoadingButton
                      variant="outline"
                      size="sm"
                      ariaLabel={
                        confirmDelete === t.name
                          ? `テンプレート ${t.name} を本当に削除`
                          : `テンプレート ${t.name} を削除`
                      }
                      disabled={locked}
                      style={confirmDelete === t.name ? dangerButtonStyle : subtleButtonStyle}
                      onClick={() => remove(t)}
                    >
                      {confirmDelete === t.name ? '本当に削除' : '削除'}
                    </LoadingButton>
                  </div>
                )}
              </li>
            )
          })}
          {editing?.key === NEW_KEY && <li style={rowStyle(false, false)}>{editor(editing)}</li>}
        </ul>

        {editing?.key !== NEW_KEY && (
          <div style={{ marginTop: '12px' }}>
            <LoadingButton
              variant="outline"
              ariaLabel="テンプレートを追加"
              disabled={locked || templates.length >= MAX_TEMPLATES}
              style={subtleButtonStyle}
              onClick={() =>
                startEdit({
                  key: NEW_KEY,
                  originalName: null,
                  name: '',
                  messages: [''],
                  intervalMinutes: DEFAULT_INTERVAL,
                  inUse: false,
                })
              }
            >
              + テンプレートを追加
            </LoadingButton>
            {templates.length >= MAX_TEMPLATES && (
              <p style={noteStyle}>テンプレートは {MAX_TEMPLATES} 件まで登録できます</p>
            )}
          </div>
        )}

        <details style={{ marginTop: '16px' }}>
          <summary style={{ fontSize: '12px', color: 'var(--c-ink-dim)', cursor: 'pointer' }}>
            設定ごとの目安 (YouTube の API の無料枠で足りる配信の長さ)
          </summary>
          <table
            style={{
              marginTop: '8px',
              fontSize: '12px',
              color: 'var(--c-ink)',
              borderCollapse: 'collapse',
            }}
          >
            <thead>
              <tr>
                {['文言', '間隔', '1 時間の投稿', '足りる配信の長さ'].map((h) => (
                  <th
                    key={h}
                    style={{
                      textAlign: 'left',
                      padding: '4px 12px 4px 0',
                      borderBottom: '1px solid var(--c-line)',
                    }}
                  >
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {QUOTA_EXAMPLES.map(([count, minutes]) => {
                const h = streamHoursWithinQuota(count, minutes)
                return (
                  <tr
                    key={`${count}-${minutes}`}
                    style={h < QUOTA_WARNING_HOURS ? { color: 'var(--c-error)' } : undefined}
                  >
                    <td style={{ padding: '4px 12px 4px 0' }}>{count} 件</td>
                    <td style={{ padding: '4px 12px 4px 0' }}>{minutes} 分ごと</td>
                    <td style={{ padding: '4px 12px 4px 0' }}>{postsPerHour(count, minutes)} 件</td>
                    <td style={{ padding: '4px 12px 4px 0' }}>約 {h} 時間</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          <p style={noteStyle}>
            翻訳 bot の投稿 (1 日 100 件まで) と予備の分を残した目安です。1 日に 2
            回配信するときは、合計の時間で確かめてください
          </p>
        </details>

        {/* 2 回押しの確認と操作の結果は、画面の読み上げでも伝わるように status にする */}
        <div role="status">
          {confirmDelete && <p style={warnStyle}>もう一度押すと「{confirmDelete}」を削除します</p>}
          {notice && !actionError && <p style={successStyle}>{notice}</p>}
        </div>
        {actionError && (
          <p role="alert" style={errorStyle}>
            {actionError}
          </p>
        )}
      </Card>
    </div>
  )
}
