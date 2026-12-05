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

const headingStyle: React.CSSProperties = {
  fontFamily: 'var(--f-mono)',
  fontSize: '11px',
  letterSpacing: '0.2em',
  textTransform: 'uppercase',
  color: 'var(--c-ink-dim)',
  marginBottom: '8px',
}

// 他の画面と同じ、英字のラベル付きの枠 (例: 投票タブの TALLY)
function Card({ label, title, children }: { label: string; title: string; children: React.ReactNode }) {
  return (
    <section className="card-editorial">
      <div className="eyebrow">
        {label}
        <div className="eyebrow__rule" />
      </div>
      <div style={{ padding: '16px 20px 20px' }}>
        <h2 style={headingStyle}>{title}</h2>
        {children}
      </div>
    </section>
  )
}

const INTERVALS = [10, 15, 20, 30, 60]
const MAX_MESSAGES = 5
const MAX_MESSAGE_LENGTH = 200
// 1 時間の投稿が 20 件以上になる組み合わせでは、API の 1 日の上限に近づく
const QUOTA_WARNING_POSTS_PER_HOUR = 20
const MAX_TEMPLATES = 20
const MAX_TEMPLATE_NAME_LENGTH = 30

export function postsPerHour(messageCount: number, intervalMinutes: number): number {
  return (messageCount * 60) / intervalMinutes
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
}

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
}: EditorProps) {
  const [drafts, setDrafts] = useState(messages)
  const [interval, setInterval] = useState(intervalMinutes)
  const [templateName, setTemplateName] = useState('')
  const [templateNotice, setTemplateNotice] = useState<string | null>(null)

  const filled = drafts.every((m) => m.trim() !== '')
  const quota = postsPerHour(drafts.length, interval) >= QUOTA_WARNING_POSTS_PER_HOUR
  const edit = (next: string[]) => {
    onEdit()
    setTemplateNotice(null)
    setDrafts(next)
  }

  return (
    <>
      <Card label="SCHEDULE" title="投稿する時刻">
        <label style={{ fontSize: '13px' }}>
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
        <p style={{ marginTop: '8px', fontSize: '13px' }}>{formatPostTimes(interval)}</p>
      </Card>

      <Card label="MESSAGES" title="投稿する文言">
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
                onClick={() => edit(drafts.filter((_, j) => j !== i))}
              >
                削除
              </LoadingButton>
            </li>
          ))}
        </ol>
        <div style={{ marginTop: '8px', display: 'flex', gap: '8px', alignItems: 'center' }}>
          <LoadingButton
            variant="outline"
            ariaLabel="文言を追加"
            disabled={drafts.length >= MAX_MESSAGES}
            onClick={() => edit([...drafts, ''])}
          >
            文言を追加
          </LoadingButton>
          <LoadingButton
            ariaLabel="保存"
            disabled={!filled}
            onClick={() => onSave(drafts.map((d) => d.trim()), interval)}
          >
            保存
          </LoadingButton>
          {saved && <span style={{ fontSize: '12px', color: 'var(--c-ink-dim)' }}>保存しました</span>}
        </div>
        {!filled && (
          <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
            空の文言は保存できません
          </p>
        )}
        {quota && (
          <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
            この間隔と件数だと 1 時間に {postsPerHour(drafts.length, interval)} 件投稿します。長時間の配信では、YouTube の API の 1 日の上限を超えることがあります
          </p>
        )}
        {configError && (
          <p role="alert" style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-danger, #c0392b)' }}>
            {configError}
          </p>
        )}
        <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
          保存した後の最初の回から、新しい内容で投稿します
        </p>
      </Card>

      <Card label="TEMPLATE · SAVE" title="テンプレートに登録">
        <div style={{ marginTop: '8px', display: 'flex', gap: '8px', alignItems: 'center' }}>
          <input
            type="text"
            className="input-rule"
            aria-label="テンプレートの名前"
            placeholder="名前 (例: 麻雀配信用)"
            value={templateName}
            maxLength={MAX_TEMPLATE_NAME_LENGTH}
            onChange={(e) => setTemplateName(e.target.value)}
            style={{ flex: 1 }}
          />
          <LoadingButton
            variant="outline"
            ariaLabel="今の内容をテンプレートに登録"
            disabled={
              !filled ||
              templateName.trim() === '' ||
              (templates.length >= MAX_TEMPLATES && !templates.some((t) => t.name === templateName.trim()))
            }
            onClick={async () => {
              const name = templateName.trim()
              const entry = { name, messages: drafts.map((d) => d.trim()), intervalMinutes: interval }
              const exists = templates.some((t) => t.name === name)
              if (await onSaveTemplate(entry)) {
                setTemplateName('')
                setTemplateNotice(exists ? `「${name}」を今の内容で上書きしました` : `「${name}」を登録しました`)
              }
            }}
          >
            今の内容を登録
          </LoadingButton>
        </div>
        <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
          入力欄の文言と間隔を登録します。同じ名前で登録すると上書きします
        </p>
        {templateNotice && !templateError && (
          <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>{templateNotice}</p>
        )}
        {templateError && (
          <p role="alert" style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-danger, #c0392b)' }}>
            {templateError}
          </p>
        )}
      </Card>
    </>
  )
}

// 次に投稿する時刻 (日本時間の HH:MM)。投稿は毎時 0 分から interval 分ごとで、切り替えた後の最初の回から新しい内容になる
export function nextPostTime(intervalMinutes: number, now: Date): string {
  const jst = new Date(now.getTime() + 9 * 60 * 60 * 1000)
  const minutes = jst.getUTCHours() * 60 + jst.getUTCMinutes()
  const next = (Math.floor(minutes / intervalMinutes) + 1) * intervalMinutes
  const h = Math.floor(next / 60) % 24
  return `${String(h).padStart(2, '0')}:${String(next % 60).padStart(2, '0')}`
}

function sameContent(t: BotTemplate, messages: string[], intervalMinutes: number): boolean {
  return t.intervalMinutes === intervalMinutes && t.messages.length === messages.length && t.messages.every((m, i) => m === messages[i])
}

type SwitcherProps = {
  templates: BotTemplate[]
  messages: string[]
  intervalMinutes: number
  dirty: boolean
  onApply: (t: BotTemplate) => Promise<boolean>
  onDelete: (name: string) => Promise<boolean>
}

// テンプレートを 1 回押すだけで投稿内容を切り替える。押し間違えても、次の投稿時刻までに押し直せば投稿されない
function TemplateSwitcher({ templates, messages, intervalMinutes, dirty, onApply, onDelete }: SwitcherProps) {
  const [notice, setNotice] = useState<string | null>(null)
  // 2 回押しの確認中のテンプレート名。書きかけの破棄の確認と、削除の確認で使う
  const [confirmApply, setConfirmApply] = useState<string | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null)
  const [applyError, setApplyError] = useState<string | null>(null)
  const shownError = applyError
  const active = templates.some((t) => sameContent(t, messages, intervalMinutes))

  const apply = async (t: BotTemplate) => {
    if (dirty && confirmApply !== t.name) {
      setConfirmApply(t.name)
      setConfirmDelete(null)
      return
    }
    setConfirmApply(null)
    setNotice(null)
    setApplyError(null)
    if (await onApply(t)) {
      setNotice(`「${t.name}」に切り替えました。次の投稿は ${nextPostTime(t.intervalMinutes, new Date())} です`)
    } else {
      setApplyError(`「${t.name}」に切り替えできませんでした。もう一度試してください`)
    }
  }

  const remove = async (t: BotTemplate) => {
    if (confirmDelete !== t.name) {
      setConfirmDelete(t.name)
      setConfirmApply(null)
      return
    }
    setConfirmDelete(null)
    setNotice(null)
    setApplyError(null)
    if (await onDelete(t.name)) setNotice(`「${t.name}」を削除しました`)
    else setApplyError(`「${t.name}」を削除できませんでした。もう一度試してください`)
  }

  return (
    <Card label="TEMPLATES" title="テンプレート">
      {templates.length === 0 ? (
        <p style={{ fontSize: '12px', color: 'var(--c-ink-dim)' }}>登録したテンプレートはありません</p>
      ) : (
        <ul style={{ listStyle: 'none', padding: 0, fontSize: '13px', display: 'grid', gap: '12px' }}>
          {templates.map((t) => {
            const inUse = sameContent(t, messages, intervalMinutes)
            return (
              <li key={t.name} style={{ display: 'flex', gap: '8px', alignItems: 'flex-start' }}>
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div>
                    {inUse && <span style={{ marginRight: '6px', fontWeight: 600 }}>● 使用中</span>}
                    {t.name}
                    <span style={{ marginLeft: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
                      {t.intervalMinutes} 分ごと
                    </span>
                  </div>
                  <ol
                    aria-label={`テンプレート ${t.name} の文言`}
                    style={{ margin: '4px 0 0', paddingLeft: '20px', fontSize: '12px', color: 'var(--c-ink-dim)', overflowWrap: 'anywhere' }}
                  >
                    {t.messages.map((m, i) => (
                      <li key={i}>{m}</li>
                    ))}
                  </ol>
                </div>
                <LoadingButton
                  size="sm"
                  ariaLabel={`テンプレート ${t.name} を使う`}
                  disabled={inUse}
                  onClick={() => apply(t)}
                >
                  {confirmApply === t.name ? '書きかけを破棄して使う' : inUse ? '使用中' : '使う'}
                </LoadingButton>
                <LoadingButton
                  variant="outline"
                  size="sm"
                  ariaLabel={`テンプレート ${t.name} を削除`}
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
        <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
          今はテンプレートに無い内容で投稿しています
        </p>
      )}
      {confirmApply && (
        <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
          入力欄に保存していない変更があります。もう一度押すと、変更を破棄して切り替えます
        </p>
      )}
      {notice && !shownError && <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>{notice}</p>}
      {shownError && (
        <p role="alert" style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-danger, #c0392b)' }}>
          {shownError}
        </p>
      )}
    </Card>
  )
}

type Props = {
  status?: string
  videoId?: string
}

export function BotSettingsTab({ status, videoId }: Props) {
  const { settings, error, configError, templateError, toggle, saveConfig, saveTemplate, deleteTemplate } = useBotSettings(`${status ?? ''}|${videoId ?? ''}`)
  // 保存すると表示中の内容が作り直されるので、「保存しました」の表示はここで持つ
  const [saved, setSaved] = useState(false)
  // 入力欄に保存していない変更があるか。保存や切り替えで入力欄が作り直されたら false に戻る
  const [dirty, setDirty] = useState(false)

  if (!settings) {
    return (
      <div className="card-editorial" style={{ padding: '16px 20px' }}>
        {error ? (
          <p role="alert" style={{ color: 'var(--c-danger, #c0392b)', fontSize: '12px' }}>
            {error}
          </p>
        ) : (
          <p style={{ fontSize: '12px', color: 'var(--c-ink-dim)' }}>読み込み中…</p>
        )}
      </div>
    )
  }

  // オンのときは、配信が終わっていてもオフに戻せるようにする
  const disabled = !settings.enabled && (!settings.live || !settings.available)

  return (
    <div className="space-y-4">
      <Card label="BOT" title="定期投稿">
        <label
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '8px',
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
        {!settings.available && (
          <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
            bot アカウントが設定されていないので使えません
          </p>
        )}
        {settings.available && !settings.live && (
          <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
            配信中だけオンにできます
          </p>
        )}
        <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
          画面を開いていて、名前読み上げの自動更新がオンの間に投稿します
        </p>
        {error && (
          <p role="alert" style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-danger, #c0392b)' }}>
            {error}
          </p>
        )}
      </Card>

      <TemplateSwitcher
        templates={settings.templates ?? []}
        messages={settings.messages}
        intervalMinutes={settings.intervalMinutes}
        dirty={dirty}
        onApply={async (t) => {
          const ok = await saveConfig(t.messages, t.intervalMinutes)
          if (ok) {
            setDirty(false)
            setSaved(false)
          }
          return ok
        }}
        onDelete={deleteTemplate}
      />

      <ConfigEditor
        key={`${settings.intervalMinutes}|${JSON.stringify(settings.messages)}`}
        messages={settings.messages}
        intervalMinutes={settings.intervalMinutes}
        configError={configError}
        saved={saved}
        onSave={async (m, i) => {
          const ok = await saveConfig(m, i)
          setSaved(ok)
          if (ok) setDirty(false)
        }}
        onEdit={() => {
          setSaved(false)
          setDirty(true)
        }}
        templates={settings.templates ?? []}
        templateError={templateError}
        onSaveTemplate={saveTemplate}
      />
    </div>
  )
}
