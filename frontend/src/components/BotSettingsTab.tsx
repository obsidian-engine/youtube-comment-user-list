import { useState } from 'react'
import { useBotSettings } from '../hooks/useBotSettings'
import type { BotPhrase, BotSettings, PhraseUsage } from '../domain/types'
import { LoadingButton } from './LoadingButton'
import { SELECT_CLASS } from '../utils/styles'

// 直後の投稿の時刻 (日本時間の HH:MM)。回は日本時間の 0 時から間隔ごとに区切り、変えた後の最初の区切りから新しい内容で投稿する
export function nextPostTime(intervalMinutes: number, now: Date): string {
  const jst = new Date(now.getTime() + 9 * 60 * 60 * 1000)
  const minutes = jst.getUTCHours() * 60 + jst.getUTCMinutes()
  const next = (Math.floor(minutes / intervalMinutes) + 1) * intervalMinutes
  const h = Math.floor(next / 60) % 24
  return `${String(h).padStart(2, '0')}:${String(next % 60).padStart(2, '0')}`
}

// 使う一言ごとの「60 ÷ 間隔」の合計
export function postsPerHour(intervals: number[]): number {
  return intervals.reduce((sum, m) => sum + 60 / m, 0)
}

const INTERVALS = [20, 30, 60, 90, 120]
const MAX_PHRASES = 30
const MAX_ACTIVE_PHRASES = 3
const MAX_PHRASE_LENGTH = 200
// YouTube の API の 1 日の無料枠と消費量 (公式の determine_quota_cost の表の値)。
// 投稿 1 件で 20、コメントの取得は最短 60 秒ごとに 5 なので、配信中は 1 時間に 300 を消費する
const DAILY_QUOTA = 10000
const POST_COST = 20
const LIST_COST_PER_HOUR = 300
// 翻訳 bot の投稿 (1 日 100 件が上限) の分と、予備として残す分
const RESERVED_QUOTA = 100 * POST_COST + 1500
// 足りる配信の長さがこの時間より短い設定では、注意を表示する
const QUOTA_WARNING_HOURS = 10

// 翻訳 bot の分と予備を残したうえで、1 日の無料枠で足りる配信の長さ (時間、小数点以下は切り捨て)
export function streamHoursWithinQuota(intervals: number[]): number {
  const perHour = LIST_COST_PER_HOUR + postsPerHour(intervals) * POST_COST
  return Math.floor((DAILY_QUOTA - RESERVED_QUOTA) / perHour)
}

const USAGES: PhraseUsage[] = ['off', 'once', 'always']
const USAGE_LABELS: Record<PhraseUsage, string> = { off: '使わない', once: '今回', always: '毎回' }
const DUPLICATE_REASON = '同じ一言がすでに登録されています'

// 配信中は短い時間で画面を確かめるので、見出し・操作の結果と注意・補足の順に文字の強さを分ける
const titleStyle: React.CSSProperties = {
  fontSize: '15px',
  fontWeight: 600,
  color: 'var(--c-ink)',
  marginBottom: '10px',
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

// 「保存」以外の操作は、黒塗りのボタンより弱く見せる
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

// 前後の空白を除いて、ほかの一言と同じ文か。backend と同じ比べ方にする
function isDuplicate(phrases: BotPhrase[], text: string, selfId: string | null): boolean {
  return phrases.some((p) => p.id !== selfId && p.text.trim() === text)
}

// 使う一言が上限の件数なら、使わない一言を今回にも毎回にもできない。
// 毎回の一言は今回に指定できない仕様なので、選択肢を無効にする
function isUsageDisabled(phrase: BotPhrase, usage: PhraseUsage, activeCount: number): boolean {
  if (usage === 'off' || usage === phrase.usage) return false
  if (phrase.usage === 'off') return activeCount >= MAX_ACTIVE_PHRASES
  return phrase.usage === 'always' && usage === 'once'
}

// 変えた後の一言がいつ投稿されるかの案内。投稿の処理は、変えた時刻の後の区切りから変えた一言を使う
function whenPosted(settings: BotSettings, usage: PhraseUsage, intervalMinutes: number): string {
  if (usage === 'off') return 'この一言は投稿しません'
  if (!settings.enabled) return 'bot をオンにした後の回から投稿します'
  if (settings.live) return `次の投稿は ${nextPostTime(intervalMinutes, new Date())} です`
  return '配信が始まった後の回から投稿します'
}

// 小数の投稿件数 (90 分の一言は 1 時間に 0.67 件) を、小数点以下 1 桁で表示する
const formatCount = (n: number) => String(Math.round(n * 10) / 10)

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

type EditorProps = {
  index: number
  initial: string
  busy: boolean
  error: string | null
  onSave: (text: string) => void
  onCancel: () => void
}

// 1 行の中で開く文の入力欄
function PhraseEditor({ index, initial, busy, error, onSave, onCancel }: EditorProps) {
  const [text, setText] = useState(initial)
  const trimmed = text.trim()
  return (
    <div style={{ display: 'grid', gap: '8px' }}>
      <input
        type="text"
        className="input-rule"
        aria-label={`一言 ${index} の文`}
        value={text}
        maxLength={MAX_PHRASE_LENGTH}
        onChange={(e) => setText(e.target.value)}
      />
      <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
        <LoadingButton
          ariaLabel="保存"
          disabled={trimmed === '' || busy}
          onClick={() => onSave(trimmed)}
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
      </div>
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
  const { settings, error, toggle, addPhrase, updatePhrase, deletePhrase } = useBotSettings(
    `${status ?? ''}|${videoId ?? ''}`,
  )
  // 一度に開く入力欄は 1 行だけ。開いている間は、ほかの操作を無効にして書きかけが消えないようにする
  const [editingId, setEditingId] = useState<string | null>(null)
  const [editError, setEditError] = useState<string | null>(null)
  const [newText, setNewText] = useState('')
  const [addError, setAddError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [confirmingDeleteId, setConfirmingDeleteId] = useState<string | null>(null)
  // 通信中は一言の操作と追加を全部無効にし、続けて押した操作の応答の順序が入れ替わらないようにする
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

  const phrases = settings.phrases
  const activeIntervals = phrases.filter((p) => p.usage !== 'off').map((p) => p.intervalMinutes)
  const activeCount = activeIntervals.length
  const locked = busy || editingId !== null
  const full = phrases.length >= MAX_PHRASES

  // オンのときは、配信が終わっていても、使う一言が 0 件でもオフにできるようにする
  const canTurnOn = settings.live || settings.reserved === true
  const disabled = !settings.enabled && (!canTurnOn || !settings.available || activeCount === 0)
  // 使えない理由があるときは理由だけを表示し、使えるときだけ投稿の条件を表示する
  const reason = !settings.available
    ? 'bot アカウントが設定されていないので使えません'
    : !canTurnOn && !settings.enabled
      ? '配信中か、名前読み上げで配信を予約している間だけオンにできます'
      : !settings.enabled && activeCount === 0
        ? '使う一言が 0 件なのでオンにできません。一言を「毎回」か「今回」にしてください'
        : null
  const hours = activeCount > 0 ? streamHoursWithinQuota(activeIntervals) : null

  const clearMessages = () => {
    setNotice(null)
    setActionError(null)
    setConfirmingDeleteId(null)
    setAddError(null)
  }

  const run = async (call: () => Promise<string | null>) => {
    clearMessages()
    setBusy(true)
    const r = await call()
    setBusy(false)
    return r
  }

  const changeUsage = async (p: BotPhrase, usage: PhraseUsage) => {
    const r = await run(() => updatePhrase(p.id, { usage }))
    if (r !== null) return setActionError(withReason('使い方を変えられませんでした', r))
    setNotice(
      `一言を「${USAGE_LABELS[usage]}」にしました。${whenPosted(settings, usage, p.intervalMinutes)}`,
    )
  }

  const changeInterval = async (p: BotPhrase, intervalMinutes: number) => {
    const r = await run(() => updatePhrase(p.id, { intervalMinutes }))
    if (r !== null) return setActionError(withReason('間隔を変えられませんでした', r))
    setNotice(
      `間隔を ${intervalMinutes} 分にしました。${whenPosted(settings, p.usage, intervalMinutes)}`,
    )
  }

  const add = async () => {
    const text = newText.trim()
    if (isDuplicate(phrases, text, null)) {
      clearMessages()
      setAddError(DUPLICATE_REASON)
      return
    }
    const r = await run(() => addPhrase(text))
    if (r !== null) return setAddError(withReason('一言を登録できませんでした', r))
    setNewText('')
    setNotice('一言を登録しました。投稿に使うときは「毎回」か「今回」にしてください')
  }

  const save = async (p: BotPhrase, text: string) => {
    if (isDuplicate(phrases, text, p.id)) {
      setEditError(DUPLICATE_REASON)
      return
    }
    setEditError(null)
    const r = await run(() => updatePhrase(p.id, { text }))
    if (r !== null) return setEditError(withReason('一言を保存できませんでした', r))
    setEditingId(null)
    setNotice('一言を保存しました')
  }

  const remove = async (p: BotPhrase) => {
    if (confirmingDeleteId !== p.id) {
      clearMessages()
      setConfirmingDeleteId(p.id)
      return
    }
    const r = await run(() => deletePhrase(p.id))
    if (r === null) setNotice('一言を削除しました')
    else setActionError(withReason('一言を削除できませんでした', r))
  }

  const startEdit = (p: BotPhrase) => {
    clearMessages()
    setEditError(null)
    setEditingId(p.id)
  }

  const rowStyle = (inUse: boolean, first: boolean): React.CSSProperties => ({
    padding: '12px',
    borderTop: first ? 'none' : '1px solid var(--c-line)',
    borderLeft: `3px solid ${inUse ? 'var(--c-accent-2)' : 'transparent'}`,
    background: inUse ? 'var(--c-bg-3)' : 'transparent',
  })

  const confirmIndex = phrases.findIndex((p) => p.id === confirmingDeleteId) + 1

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
        {/* 投稿しない理由は、オフのときの押せない理由と重ならないよう、オンのときだけ表示する。空文字は理由が無いときと同じに扱う */}
        {settings.enabled && settings.noPostReason && (
          <p style={warnStyle}>{settings.noPostReason}</p>
        )}
        {error && (
          <p role="alert" style={errorStyle}>
            {error}
          </p>
        )}
      </Card>

      {/* 使い方と間隔は、選択した時点で保存する */}
      <Card label="PHRASES" title="投稿する一言">
        <p style={{ ...noteStyle, marginTop: 0, fontWeight: 600, color: 'var(--c-ink)' }}>
          使う一言 {activeCount} / {MAX_ACTIVE_PHRASES} 件
        </p>
        {hours !== null && (
          <p style={{ ...(hours < QUOTA_WARNING_HOURS ? warnStyle : noteStyle), marginTop: '4px' }}>
            1 時間に {formatCount(postsPerHour(activeIntervals))} 件投稿します。YouTube の API
            の無料枠で、約 {hours} 時間の配信まで足ります (翻訳 bot の分を残した目安)
          </p>
        )}

        <ul aria-label="登録した一言" style={{ listStyle: 'none', padding: 0, margin: '12px 0 0' }}>
          {phrases.map((p, idx) => {
            const n = idx + 1
            const confirming = confirmingDeleteId === p.id
            return (
              <li key={p.id} style={rowStyle(p.usage !== 'off', idx === 0)}>
                {editingId === p.id ? (
                  <PhraseEditor
                    index={n}
                    initial={p.text}
                    busy={busy}
                    error={editError}
                    onSave={(text) => void save(p, text)}
                    onCancel={() => setEditingId(null)}
                  />
                ) : (
                  <div
                    style={{ display: 'flex', gap: '8px', alignItems: 'center', flexWrap: 'wrap' }}
                  >
                    <span
                      style={{
                        flex: '1 1 240px',
                        minWidth: 0,
                        fontSize: '13px',
                        color: 'var(--c-ink)',
                        overflowWrap: 'anywhere',
                      }}
                    >
                      {p.text}
                    </span>
                    <select
                      className={SELECT_CLASS}
                      aria-label={`一言 ${n} の使い方`}
                      value={p.usage}
                      disabled={locked}
                      onChange={(e) => {
                        const usage = USAGES.find((u) => u === e.target.value)
                        if (usage) void changeUsage(p, usage)
                      }}
                    >
                      {USAGES.map((u) => (
                        <option key={u} value={u} disabled={isUsageDisabled(p, u, activeCount)}>
                          {USAGE_LABELS[u]}
                        </option>
                      ))}
                    </select>
                    <select
                      className={SELECT_CLASS}
                      aria-label={`一言 ${n} の間隔`}
                      value={p.intervalMinutes}
                      disabled={locked}
                      onChange={(e) => void changeInterval(p, Number(e.target.value))}
                    >
                      {INTERVALS.map((m) => (
                        <option key={m} value={m}>
                          {m} 分ごと
                        </option>
                      ))}
                    </select>
                    <LoadingButton
                      variant="outline"
                      size="sm"
                      ariaLabel={`一言 ${n} を編集`}
                      disabled={locked}
                      style={subtleButtonStyle}
                      onClick={() => startEdit(p)}
                    >
                      編集
                    </LoadingButton>
                    <LoadingButton
                      variant="outline"
                      size="sm"
                      ariaLabel={confirming ? `一言 ${n} を本当に削除` : `一言 ${n} を削除`}
                      disabled={locked}
                      style={confirming ? dangerButtonStyle : subtleButtonStyle}
                      onClick={() => remove(p)}
                    >
                      {confirming ? '本当に削除' : '削除'}
                    </LoadingButton>
                  </div>
                )}
              </li>
            )
          })}
        </ul>

        <div
          style={{
            marginTop: '12px',
            display: 'flex',
            gap: '8px',
            alignItems: 'center',
            flexWrap: 'wrap',
          }}
        >
          <input
            type="text"
            className="input-rule"
            aria-label="新しい一言"
            placeholder="例: チャンネル登録よろしくね！"
            value={newText}
            maxLength={MAX_PHRASE_LENGTH}
            disabled={locked || full}
            onChange={(e) => setNewText(e.target.value)}
            style={{ flex: '1 1 240px' }}
          />
          <LoadingButton
            variant="outline"
            ariaLabel="一言を追加"
            disabled={locked || full || newText.trim() === ''}
            style={subtleButtonStyle}
            onClick={() => add()}
          >
            + 追加
          </LoadingButton>
        </div>
        {full && <p style={noteStyle}>一言は {MAX_PHRASES} 件まで登録できます</p>}
        {addError && (
          <p role="alert" style={errorStyle}>
            {addError}
          </p>
        )}

        {/* 2 回押しの確認と操作の結果は、画面の読み上げでも伝わるように status にする */}
        <div role="status">
          {confirmingDeleteId && (
            <p style={warnStyle}>もう一度押すと一言 {confirmIndex} を削除します</p>
          )}
          {notice && <p style={successStyle}>{notice}</p>}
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
