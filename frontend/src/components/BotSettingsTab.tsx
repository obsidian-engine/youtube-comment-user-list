import { useBotSettings } from '../hooks/useBotSettings'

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

type Props = {
  status?: string
  videoId?: string
}

export function BotSettingsTab({ status, videoId }: Props) {
  const { settings, error, toggle } = useBotSettings(`${status ?? ''}|${videoId ?? ''}`)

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

      <section style={sectionStyle}>
        <h3 style={headingStyle}>投稿する時刻</h3>
        <p style={{ fontSize: '13px' }}>{formatPostTimes(settings.intervalMinutes)}</p>
      </section>

      <section style={sectionStyle}>
        <h3 style={headingStyle}>投稿する文言</h3>
        <ul style={{ paddingLeft: '20px', fontSize: '13px', lineHeight: 1.8 }}>
          {settings.messages.map((m) => (
            <li key={m}>{m}</li>
          ))}
        </ul>
      </section>
    </div>
  )
}
