import { useState } from 'react'
import { useBotSettings } from '../hooks/useBotSettings'
import { LoadingButton } from './LoadingButton'
import { SELECT_CLASS } from '../utils/styles'

// 投稿する分を intervalMinutes から組み立てる (例: 20 なら「毎時 00 分・20 分・40 分」)
export function formatPostTimes(intervalMinutes: number): string {
  if (intervalMinutes <= 0) return ''
  const minutes: string[] = []
  for (let m = 0; m < 60; m += intervalMinutes) minutes.push(`${String(m).padStart(2, '0')} 分`)
  return `毎時 ${minutes.join('・')} (日本時間)`
}

const sectionStyle: React.CSSProperties = {
  padding: '16px',
  borderBottom: '1px solid var(--c-line-strong)',
}

const headingStyle: React.CSSProperties = {
  fontFamily: 'var(--f-mono)',
  fontSize: '11px',
  letterSpacing: '0.12em',
  color: 'var(--c-ink-dim)',
  marginBottom: '8px',
}

const INTERVALS = [10, 15, 20, 30, 60]
const MAX_MESSAGES = 5
const MAX_MESSAGE_LENGTH = 200
// 1 時間の投稿が 20 件以上になる組み合わせでは、API の 1 日の上限に近づく
const QUOTA_WARNING_POSTS_PER_HOUR = 20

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
}

function ConfigEditor({ messages, intervalMinutes, configError, saved, onSave, onEdit }: EditorProps) {
  const [drafts, setDrafts] = useState(messages)
  const [interval, setInterval] = useState(intervalMinutes)

  const filled = drafts.every((m) => m.trim() !== '')
  const quota = postsPerHour(drafts.length, interval) >= QUOTA_WARNING_POSTS_PER_HOUR
  const edit = (next: string[]) => {
    onEdit()
    setDrafts(next)
  }

  return (
    <>
      <section style={sectionStyle}>
        <h3 style={headingStyle}>投稿する時刻</h3>
        <label style={{ fontSize: '13px' }}>
          間隔{' '}
          <select
            className={SELECT_CLASS}
            value={interval}
            onChange={(e) => {
              onEdit()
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
      </section>

      <section style={sectionStyle}>
        <h3 style={headingStyle}>投稿する文言</h3>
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
      </section>
    </>
  )
}

type Props = {
  status?: string
  videoId?: string
}

export function BotSettingsTab({ status, videoId }: Props) {
  const { settings, error, configError, toggle, saveConfig } = useBotSettings(`${status ?? ''}|${videoId ?? ''}`)
  // 保存すると表示中の内容が作り直されるので、「保存しました」の表示はここで持つ
  const [saved, setSaved] = useState(false)

  if (!settings) {
    return (
      <div style={sectionStyle}>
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
    <div>
      <section style={sectionStyle}>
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
      </section>

      <ConfigEditor
        key={`${settings.intervalMinutes}|${JSON.stringify(settings.messages)}`}
        messages={settings.messages}
        intervalMinutes={settings.intervalMinutes}
        configError={configError}
        saved={saved}
        onSave={async (m, i) => setSaved(await saveConfig(m, i))}
        onEdit={() => setSaved(false)}
      />
    </div>
  )
}
