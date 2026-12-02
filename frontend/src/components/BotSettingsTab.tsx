import { useBotSettings } from '../hooks/useBotSettings'

// 定期投稿 bot が投稿する文言。backend の設定と同じ内容を表示用に並べる
const POST_MESSAGES = [
  '段位戦配信につき、コメント前に概要欄をご一読ください👍',
  '裏で先生に見ていただいてるので、打牌に関するアドバイスや批判等は不要です',
]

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

export function BotSettingsTab() {
  const { settings, error, toggle } = useBotSettings()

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

  const disabled = !settings.live && !settings.enabled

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
        {!settings.live && (
          <p style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
            配信中だけオンにできます
          </p>
        )}
        {error && (
          <p role="alert" style={{ marginTop: '8px', fontSize: '12px', color: 'var(--c-danger, #c0392b)' }}>
            {error}
          </p>
        )}
      </section>

      <section style={sectionStyle}>
        <h3 style={headingStyle}>投稿する時刻</h3>
        <p style={{ fontSize: '13px' }}>毎時 00 分・20 分・40 分 (日本時間)</p>
      </section>

      <section style={sectionStyle}>
        <h3 style={headingStyle}>投稿する文言</h3>
        <ul style={{ paddingLeft: '20px', fontSize: '13px', lineHeight: 1.8 }}>
          {POST_MESSAGES.map((m) => (
            <li key={m}>{m}</li>
          ))}
        </ul>
      </section>
    </div>
  )
}
