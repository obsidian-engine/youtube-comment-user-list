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
// 1 時間の投稿が 20 件以上になる組み合わせでは、API の 1 日の上限に近づく
const QUOTA_WARNING_POSTS_PER_HOUR = 20
const MAX_TEMPLATES = 20
const MAX_TEMPLATE_NAME_LENGTH = 30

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
const dividerStyle: React.CSSProperties = {
  marginTop: '20px',
  paddingTop: '16px',
  borderTop: '1px solid var(--c-line)',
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

type SwitcherProps = {
  templates: BotTemplate[]
  messages: string[]
  intervalMinutes: number
  dirty: boolean
  enabled: boolean
  // 失敗の理由を返す。成功なら null
  onApply: (t: BotTemplate) => Promise<string | null>
  onDelete: (name: string) => Promise<string | null>
  // 投稿の内容は変えずに、テンプレートを一覧の下の入力欄へ読み込む
  onLoad: (t: BotTemplate) => void
}

const withReason = (message: string, reason: string) =>
  reason ? `${message}: ${reason}` : `${message}。もう一度試してください`

// テンプレートを 1 回押すだけで投稿内容を切り替える。押し間違えても、直後の投稿時刻までに押し直せば投稿されない
function TemplateSwitcher({
  templates,
  messages,
  intervalMinutes,
  dirty,
  enabled,
  onApply,
  onDelete,
  onLoad,
}: SwitcherProps) {
  const [notice, setNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  // 2 回押しの確認中のテンプレート名。書きかけの破棄の確認と、削除の確認で使う
  const [confirmApply, setConfirmApply] = useState<string | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null)
  const [confirmLoad, setConfirmLoad] = useState<string | null>(null)
  // 通信中は全部のボタンを無効にし、続けて押した操作の応答の順序が入れ替わらないようにする
  const [busy, setBusy] = useState(false)
  // 書きかけを保存した後は、破棄の確認を表示しない
  const confirmingApply = dirty ? confirmApply : null
  const confirmingLoad = dirty ? confirmLoad : null

  const load = (t: BotTemplate) => {
    if (dirty && confirmingLoad !== t.name) {
      setConfirmLoad(t.name)
      setConfirmApply(null)
      setConfirmDelete(null)
      return
    }
    setConfirmLoad(null)
    setConfirmApply(null)
    setConfirmDelete(null)
    setNotice(null)
    setActionError(null)
    onLoad(t)
  }
  const active = templates.some((t) => sameContent(t, messages, intervalMinutes))

  const apply = async (t: BotTemplate) => {
    if (dirty && confirmingApply !== t.name) {
      setConfirmApply(t.name)
      setConfirmDelete(null)
      setConfirmLoad(null)
      return
    }
    setConfirmApply(null)
    setConfirmDelete(null)
    setConfirmLoad(null)
    setNotice(null)
    setActionError(null)
    setBusy(true)
    const reason = await onApply(t)
    setBusy(false)
    if (reason !== null) {
      setActionError(withReason(`「${t.name}」に切り替えできませんでした`, reason))
    } else if (enabled) {
      setNotice(
        `「${t.name}」に切り替えました。次の投稿は ${nextPostTime(t.intervalMinutes, new Date())} です`,
      )
    } else {
      setNotice(`「${t.name}」に切り替えました。bot をオンにした後の回から、この内容で投稿します`)
    }
  }

  const remove = async (t: BotTemplate) => {
    if (confirmDelete !== t.name) {
      setConfirmDelete(t.name)
      setConfirmApply(null)
      setConfirmLoad(null)
      return
    }
    setConfirmDelete(null)
    setNotice(null)
    setActionError(null)
    setBusy(true)
    const reason = await onDelete(t.name)
    setBusy(false)
    if (reason === null) setNotice(`「${t.name}」を削除しました`)
    else setActionError(withReason(`「${t.name}」を削除できませんでした`, reason))
  }

  return (
    <section aria-label="テンプレート">
      <h3 style={subTitleStyle}>テンプレート</h3>
      {templates.length === 0 ? (
        <p style={noteStyle}>
          登録したテンプレートはありません。下の入力欄に文言を入力して登録できます
        </p>
      ) : (
        <ul style={{ listStyle: 'none', padding: 0, margin: 0 }}>
          {templates.map((t, idx) => {
            const inUse = sameContent(t, messages, intervalMinutes)
            return (
              <li
                key={t.name}
                style={{
                  display: 'flex',
                  gap: '12px',
                  alignItems: 'center',
                  padding: '12px',
                  borderTop: idx === 0 ? 'none' : '1px solid var(--c-line)',
                  borderLeft: `3px solid ${inUse ? 'var(--c-accent-2)' : 'transparent'}`,
                  background: inUse ? 'var(--c-bg-3)' : 'transparent',
                }}
              >
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div
                    style={{
                      display: 'flex',
                      alignItems: 'baseline',
                      gap: '8px',
                      flexWrap: 'wrap',
                    }}
                  >
                    <span style={{ fontSize: '15px', fontWeight: 700, color: 'var(--c-ink)' }}>
                      {t.name}
                    </span>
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
                    aria-label={`テンプレート ${t.name} の文言`}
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
                {!inUse && (
                  <LoadingButton
                    ariaLabel={
                      confirmingApply === t.name
                        ? `書きかけを破棄してテンプレート ${t.name} を使う`
                        : `テンプレート ${t.name} を使う`
                    }
                    disabled={busy}
                    onClick={() => apply(t)}
                  >
                    {confirmingApply === t.name ? '書きかけを破棄して使う' : '使う'}
                  </LoadingButton>
                )}
                <LoadingButton
                  variant="outline"
                  size="sm"
                  ariaLabel={
                    confirmingLoad === t.name
                      ? `書きかけを破棄してテンプレート ${t.name} を編集`
                      : `テンプレート ${t.name} を編集`
                  }
                  disabled={busy}
                  style={subtleButtonStyle}
                  onClick={() => load(t)}
                >
                  {confirmingLoad === t.name ? '書きかけを破棄して編集' : '編集'}
                </LoadingButton>
                <LoadingButton
                  variant="outline"
                  size="sm"
                  ariaLabel={
                    confirmDelete === t.name
                      ? `テンプレート ${t.name} を本当に削除`
                      : `テンプレート ${t.name} を削除`
                  }
                  disabled={busy}
                  style={confirmDelete === t.name ? dangerButtonStyle : subtleButtonStyle}
                  onClick={() => remove(t)}
                >
                  {confirmDelete === t.name ? '本当に削除' : '削除'}
                </LoadingButton>
              </li>
            )
          })}
        </ul>
      )}
      {templates.length > 0 && !active && (
        <p style={noteStyle}>今はテンプレートに無い内容で投稿しています</p>
      )}
      {/* 2 回押しの確認と操作の結果は、画面の読み上げでも伝わるように status にする */}
      <div role="status">
        {confirmingApply && (
          <p style={warnStyle}>
            入力欄に保存していない変更があります。もう一度押すと、変更を破棄して切り替えます
          </p>
        )}
        {confirmingLoad && (
          <p style={warnStyle}>
            入力欄に保存していない変更があります。もう一度押すと、変更を破棄して読み込みます
          </p>
        )}
        {confirmDelete && <p style={warnStyle}>もう一度押すと「{confirmDelete}」を削除します</p>}
        {notice && !actionError && <p style={successStyle}>{notice}</p>}
      </div>
      {actionError && (
        <p role="alert" style={errorStyle}>
          {actionError}
        </p>
      )}
    </section>
  )
}

type EditorProps = {
  messages: string[]
  intervalMinutes: number
  configError: string | null
  saved: boolean
  onSave: (messages: string[], intervalMinutes: number) => Promise<void>
  onEdit: () => void
  templates: BotTemplate[]
  templateError: string | null
  onSaveTemplate: (template: BotTemplate) => Promise<boolean>
  // 「編集」で読み込んだテンプレート。入力欄の初期値にし、名前も登録欄に入力しておく
  loaded: BotTemplate | null
  onCancelLoad: () => void
}

// 間隔と文言は一緒に保存するので、1 つの枠にまとめる。テンプレートへの登録も、この入力欄の内容を使う
function ConfigEditor({
  messages,
  intervalMinutes,
  configError,
  saved,
  onSave,
  onEdit,
  templates,
  templateError,
  onSaveTemplate,
  loaded,
  onCancelLoad,
}: EditorProps) {
  const [drafts, setDrafts] = useState(loaded?.messages ?? messages)
  const [interval, setInterval] = useState(loaded?.intervalMinutes ?? intervalMinutes)
  const [templateName, setTemplateName] = useState(loaded?.name ?? '')
  const [templateNotice, setTemplateNotice] = useState<string | null>(null)

  const filled = drafts.every((m) => m.trim() !== '')
  const quota = postsPerHour(drafts.length, interval) >= QUOTA_WARNING_POSTS_PER_HOUR
  const edit = (next: string[]) => {
    onEdit()
    setTemplateNotice(null)
    setDrafts(next)
  }

  return (
    <div style={dividerStyle}>
      {loaded && (
        <div
          style={{
            display: 'flex',
            gap: '12px',
            alignItems: 'center',
            flexWrap: 'wrap',
            marginBottom: '14px',
            padding: '10px 12px',
            borderLeft: '3px solid var(--c-accent-2)',
            background: 'var(--c-bg-3)',
          }}
        >
          <p style={{ flex: 1, fontSize: '13px', color: 'var(--c-ink)' }}>
            <strong>「{loaded.name}」を編集中です。</strong>
            「今の内容を登録」で上書きします。「保存」を押すまで、投稿の内容は変わりません
          </p>
          <LoadingButton
            variant="outline"
            size="sm"
            ariaLabel="編集をやめる"
            style={subtleButtonStyle}
            onClick={onCancelLoad}
          >
            編集をやめる
          </LoadingButton>
        </div>
      )}
      <h3 style={subTitleStyle}>投稿する時刻</h3>
      <label style={{ fontSize: '13px', color: 'var(--c-ink)' }}>
        間隔{' '}
        <select
          className={SELECT_CLASS}
          value={interval}
          onChange={(e) => {
            onEdit()
            setTemplateNotice(null)
            setInterval(Number(e.target.value))
          }}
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

      <h3 style={{ ...subTitleStyle, marginTop: '16px' }}>投稿する文言</h3>
      <ol style={{ paddingLeft: '20px', fontSize: '13px', display: 'grid', gap: '6px' }}>
        {drafts.map((m, i) => (
          <li key={i}>
            <input
              type="text"
              className="input-rule"
              aria-label={`文言 ${i + 1}`}
              value={m}
              maxLength={MAX_MESSAGE_LENGTH}
              onChange={(e) => edit(drafts.map((d, j) => (j === i ? e.target.value : d)))}
              style={{ width: 'calc(100% - 88px)' }}
            />{' '}
            <LoadingButton
              variant="outline"
              size="sm"
              ariaLabel={`文言 ${i + 1} を削除`}
              disabled={drafts.length <= 1}
              style={subtleButtonStyle}
              onClick={() => edit(drafts.filter((_, j) => j !== i))}
            >
              削除
            </LoadingButton>
          </li>
        ))}
      </ol>
      <div
        style={{
          marginTop: '10px',
          display: 'flex',
          gap: '8px',
          alignItems: 'center',
          flexWrap: 'wrap',
        }}
      >
        <LoadingButton
          variant="outline"
          ariaLabel="文言を追加"
          disabled={drafts.length >= MAX_MESSAGES}
          style={subtleButtonStyle}
          onClick={() => edit([...drafts, ''])}
        >
          文言を追加
        </LoadingButton>
        <LoadingButton
          ariaLabel="保存"
          disabled={!filled}
          onClick={() =>
            onSave(
              drafts.map((d) => d.trim()),
              interval,
            )
          }
        >
          保存
        </LoadingButton>
        {saved && (
          <span style={{ ...successStyle, marginTop: 0 }}>
            保存しました。この後の回から、この内容で投稿します
          </span>
        )}
      </div>
      {!filled && <p style={warnStyle}>空の文言は保存できません</p>}
      {quota && (
        <p style={warnStyle}>
          この間隔と件数だと 1 時間に {postsPerHour(drafts.length, interval)}{' '}
          件投稿します。長時間の配信では、YouTube の API の 1 日の上限を超えることがあります
        </p>
      )}
      {configError && (
        <p role="alert" style={errorStyle}>
          {configError}
        </p>
      )}

      <div style={dividerStyle}>
        <h3 style={subTitleStyle}>テンプレートに登録</h3>
        <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
          <input
            type="text"
            className="input-rule"
            aria-label="テンプレートの名前"
            placeholder="名前 (例: 麻雀配信用)。同じ名前なら上書きします"
            value={templateName}
            maxLength={MAX_TEMPLATE_NAME_LENGTH}
            onChange={(e) => setTemplateName(e.target.value)}
            style={{ flex: 1 }}
          />
          <LoadingButton
            variant="outline"
            ariaLabel="今の内容をテンプレートに登録"
            style={subtleButtonStyle}
            disabled={
              !filled ||
              templateName.trim() === '' ||
              (templates.length >= MAX_TEMPLATES &&
                !templates.some((t) => t.name === templateName.trim()))
            }
            onClick={async () => {
              const name = templateName.trim()
              const entry = {
                name,
                messages: drafts.map((d) => d.trim()),
                intervalMinutes: interval,
              }
              const exists = templates.some((t) => t.name === name)
              if (await onSaveTemplate(entry)) {
                setTemplateName('')
                setTemplateNotice(
                  exists ? `「${name}」を今の内容で上書きしました` : `「${name}」を登録しました`,
                )
              }
            }}
          >
            今の内容を登録
          </LoadingButton>
        </div>
        {templateNotice && !templateError && <p style={successStyle}>{templateNotice}</p>}
        {templateError && (
          <p role="alert" style={errorStyle}>
            {templateError}
          </p>
        )}
      </div>
    </div>
  )
}

type Props = {
  status?: string
  videoId?: string
}

export function BotSettingsTab({ status, videoId }: Props) {
  const {
    settings,
    error,
    configError,
    templateError,
    toggle,
    saveConfig,
    saveTemplate,
    applyTemplate,
    deleteTemplate,
  } = useBotSettings(`${status ?? ''}|${videoId ?? ''}`)
  // 保存すると入力欄が作り直されるので、「保存しました」の表示の状態は親のこの component で管理する
  const [saved, setSaved] = useState(false)
  // 入力欄に保存していない変更があるか。保存や切り替えで入力欄が作り直されたら false にする
  const [dirty, setDirty] = useState(false)
  // 「編集」で入力欄へ読み込んだテンプレート。seq は同じテンプレートを読み込み直したときにも入力欄を作り直すために使う
  const [loaded, setLoaded] = useState<{ template: BotTemplate; seq: number } | null>(null)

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

  // オンのときは、配信が終わっていてもオフにできるようにする
  const disabled = !settings.enabled && (!settings.live || !settings.available)
  // 使えない理由があるときは理由だけを表示し、使えるときだけ投稿の条件を表示する
  const reason = !settings.available
    ? 'bot アカウントが設定されていないので使えません'
    : !settings.live && !settings.enabled
      ? '配信中だけオンにできます'
      : null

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
          <p style={noteStyle}>画面を開いていて、名前読み上げの自動更新がオンの間に投稿します</p>
        )}
        {error && (
          <p role="alert" style={errorStyle}>
            {error}
          </p>
        )}
      </Card>

      {/* テンプレートの一覧と入力欄は「編集」と「登録」で行き来するので、1 つの枠にまとめる */}
      <Card label="POSTS" title="投稿の内容">
        <TemplateSwitcher
          templates={settings.templates ?? []}
          messages={settings.messages}
          intervalMinutes={settings.intervalMinutes}
          dirty={dirty}
          enabled={settings.enabled && settings.live}
          onApply={async (t) => {
            const reason = await applyTemplate(t)
            if (reason === null) {
              setDirty(false)
              setSaved(false)
              setLoaded(null)
            }
            return reason
          }}
          onDelete={deleteTemplate}
          onLoad={(t) => {
            setLoaded((prev) => ({ template: t, seq: (prev?.seq ?? 0) + 1 }))
            setSaved(false)
            // 投稿中の内容と違うものを読み込んだら、保存していない書きかけとして扱う
            setDirty(!sameContent(t, settings.messages, settings.intervalMinutes))
          }}
        />

        <ConfigEditor
          key={`${settings.intervalMinutes}|${JSON.stringify(settings.messages)}|${loaded?.seq ?? 0}`}
          messages={settings.messages}
          intervalMinutes={settings.intervalMinutes}
          configError={configError}
          saved={saved}
          onSave={async (m, i) => {
            const ok = await saveConfig(m, i)
            setSaved(ok)
            if (ok) {
              setDirty(false)
              setLoaded(null)
            }
          }}
          onEdit={() => {
            setSaved(false)
            setDirty(true)
          }}
          templates={settings.templates ?? []}
          templateError={templateError}
          onSaveTemplate={saveTemplate}
          loaded={loaded?.template ?? null}
          onCancelLoad={() => {
            setLoaded(null)
            setDirty(false)
          }}
        />
      </Card>
    </div>
  )
}
