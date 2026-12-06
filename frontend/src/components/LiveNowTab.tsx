import { useCallback, useEffect, useState } from 'react'
import { useLiveNow } from '../hooks/useLiveNow'
import type { LiveNowErrorKind } from '../hooks/useLiveNow'
import type { LiveStream } from '../utils/api'
import { LoadingButton } from './LoadingButton'

// 既存のコピーボタンと同じ時間
const COPIED_LABEL_MS = 1500

const ERROR_MESSAGES: Record<LiveNowErrorKind, string> = {
  quota: '確認できませんでした。YouTube API の 1 日の上限を超えています',
  other: '確認できませんでした。時間をおいて更新してください',
}

const thStyle: React.CSSProperties = {
  padding: '12px 16px',
  fontFamily: 'var(--f-mono)',
  fontWeight: 700,
  fontSize: '11px',
  letterSpacing: '0.18em',
  textTransform: 'uppercase',
  color: '#fff',
  background: 'var(--c-ink)',
  textAlign: 'left',
}

const tdStyle: React.CSSProperties = {
  padding: '10px 16px',
  borderBottom: '1px solid var(--c-line)',
  fontSize: '13px',
  color: 'var(--c-ink)',
}

const noticeStyle: React.CSSProperties = {
  padding: '16px',
  fontFamily: 'var(--f-mono)',
  fontSize: '12px',
  color: 'var(--c-ink-dim)',
}

function formatStartedAt(iso: string): string {
  return new Date(iso).toLocaleTimeString('ja-JP', {
    hour: '2-digit',
    minute: '2-digit',
    timeZone: 'Asia/Tokyo',
  })
}

function formatCheckedAt(d: Date): string {
  return d.toLocaleTimeString('ja-JP', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    timeZone: 'Asia/Tokyo',
  })
}

function CopyUrlButton({ url }: { url: string }) {
  const [copied, setCopied] = useState(false)

  const handleCopy = useCallback(async () => {
    const showCopied = () => {
      setCopied(true)
      setTimeout(() => setCopied(false), COPIED_LABEL_MS)
    }
    try {
      await navigator.clipboard.writeText(url)
      showCopied()
    } catch {
      // HTTP で開いたときや権限を拒否されたときは clipboard の API が使えないため、既存のコピーボタンと同じく選択範囲のコピーで書き込む
      try {
        const textarea = document.createElement('textarea')
        textarea.value = url
        textarea.style.position = 'fixed'
        textarea.style.opacity = '0'
        document.body.appendChild(textarea)
        textarea.select()
        document.execCommand('copy')
        document.body.removeChild(textarea)
        showCopied()
      } catch {
        // 両方とも失敗したときは文言を変えず、もう一度押せる状態のままにする
      }
    }
  }, [url])

  return (
    <LoadingButton variant="outline" size="sm" onClick={handleCopy}>
      {copied ? 'コピーしました' : 'コピー'}
    </LoadingButton>
  )
}

function LiveStreamRow({ stream }: { stream: LiveStream }) {
  return (
    <tr>
      <td style={tdStyle}>{stream.channelName}</td>
      <td style={tdStyle}>
        <a
          href={stream.url}
          target="_blank"
          rel="noopener noreferrer"
          style={{ color: 'var(--c-ink)' }}
        >
          {stream.title}
        </a>
      </td>
      <td style={{ ...tdStyle, fontFamily: 'var(--f-mono)', fontVariantNumeric: 'tabular-nums' }}>
        {formatStartedAt(stream.startedAt)}
      </td>
      <td
        style={{
          ...tdStyle,
          fontFamily: 'var(--f-mono)',
          fontVariantNumeric: 'tabular-nums',
          textAlign: 'right',
        }}
      >
        {stream.concurrentViewers === undefined
          ? '非公開'
          : stream.concurrentViewers.toLocaleString('ja-JP')}
      </td>
      <td style={tdStyle}>
        <CopyUrlButton url={stream.url} />
      </td>
    </tr>
  )
}

export function LiveNowTab() {
  const live = useLiveNow()
  const { load } = live

  useEffect(() => {
    void load()
  }, [load])

  const hasResult = live.checkedAt !== null && live.errorKind === null

  return (
    <section style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: '16px', flexWrap: 'wrap' }}>
        <LoadingButton
          variant="primary"
          isLoading={live.loading}
          loadingText="確認中"
          onClick={live.load}
        >
          更新
        </LoadingButton>
        {live.checkedAt && (
          <span
            style={{ fontFamily: 'var(--f-mono)', fontSize: '12px', color: 'var(--c-ink-dim)' }}
          >
            確認した時刻 {formatCheckedAt(live.checkedAt)}
          </span>
        )}
      </div>

      {live.checkedAt === null && <p style={noticeStyle}>確認しています</p>}

      {live.errorKind && (
        <p role="alert" style={{ ...noticeStyle, color: 'var(--c-accent)' }}>
          {ERROR_MESSAGES[live.errorKind]}
        </p>
      )}

      {hasResult && live.unconfirmedCount > 0 && (
        <p style={noticeStyle}>{live.unconfirmedCount} 人は確認できませんでした</p>
      )}

      {hasResult && live.streams.length === 0 && <p style={noticeStyle}>配信中の人はいません</p>}

      {hasResult && live.streams.length > 0 && (
        <table style={{ width: '100%', borderCollapse: 'collapse' }}>
          <thead>
            <tr>
              <th style={thStyle}>チャンネル</th>
              <th style={thStyle}>タイトル</th>
              <th style={thStyle}>開始</th>
              <th style={{ ...thStyle, textAlign: 'right' }}>人数</th>
              <th style={thStyle} aria-label="URL のコピー" />
            </tr>
          </thead>
          <tbody>
            {live.streams.map((s) => (
              <LiveStreamRow key={s.url} stream={s} />
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
