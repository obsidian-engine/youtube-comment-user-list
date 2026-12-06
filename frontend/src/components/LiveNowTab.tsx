import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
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

type SortOrder = 'newest' | 'oldest'

interface LiveChannel {
  channelId: string
  channelName: string
  streamCount: number
}

// 1 人が 2 本配信していても、配信者のボタンは 1 つにする
function listChannels(streams: LiveStream[]): LiveChannel[] {
  const channels = new Map<string, LiveChannel>()
  for (const s of streams) {
    const c = channels.get(s.channelId)
    if (c) {
      c.streamCount += 1
    } else {
      channels.set(s.channelId, {
        channelId: s.channelId,
        channelName: s.channelName,
        streamCount: 1,
      })
    }
  }
  return [...channels.values()]
}

function sortStreams(streams: LiveStream[], order: SortOrder): LiveStream[] {
  const sign = order === 'newest' ? -1 : 1
  return [...streams].sort((a, b) => sign * (Date.parse(a.startedAt) - Date.parse(b.startedAt)))
}

function HighlightedTitle({ title, query }: { title: string; query: string }) {
  if (query === '') return <>{title}</>

  const lowerTitle = title.toLowerCase()
  const lowerQuery = query.toLowerCase()
  const parts: ReactNode[] = []
  let from = 0
  let at = lowerTitle.indexOf(lowerQuery)
  while (at !== -1) {
    parts.push(title.slice(from, at))
    parts.push(<mark key={at}>{title.slice(at, at + query.length)}</mark>)
    from = at + query.length
    at = lowerTitle.indexOf(lowerQuery, from)
  }
  parts.push(title.slice(from))
  return <>{parts}</>
}

const chipStyle = (pressed: boolean): React.CSSProperties => ({
  fontSize: '13px',
  padding: '4px 12px',
  borderRadius: '999px',
  border: '1px solid var(--c-line-strong)',
  cursor: 'pointer',
  background: pressed ? 'var(--c-ink)' : 'transparent',
  color: pressed ? '#fff' : 'var(--c-ink)',
  transition: 'background 0.15s, color 0.15s',
})

function ChannelFilter({
  channels,
  selectedChannelId,
  onSelect,
}: {
  channels: LiveChannel[]
  selectedChannelId: string | null
  onSelect: (channelId: string | null) => void
}) {
  return (
    <div
      role="group"
      aria-label="配信者で絞り込む"
      style={{ display: 'flex', flexWrap: 'wrap', gap: '8px', alignItems: 'center' }}
    >
      <span style={{ fontFamily: 'var(--f-mono)', fontSize: '12px', color: 'var(--c-ink-dim)' }}>
        配信中 {channels.length} 人
      </span>
      <button
        type="button"
        aria-pressed={selectedChannelId === null}
        onClick={() => onSelect(null)}
        style={chipStyle(selectedChannelId === null)}
      >
        全員
      </button>
      {channels.map((c) => {
        const pressed = c.channelId === selectedChannelId
        return (
          <button
            key={c.channelId}
            type="button"
            aria-pressed={pressed}
            onClick={() => onSelect(pressed ? null : c.channelId)}
            style={chipStyle(pressed)}
          >
            {c.channelName}
            {c.streamCount > 1 && (
              <span style={{ fontFamily: 'var(--f-mono)', fontSize: '11px' }}>
                {' '}
                {c.streamCount} 枠
              </span>
            )}
          </button>
        )
      })}
    </div>
  )
}

function LiveStreamRow({ stream, query }: { stream: LiveStream; query: string }) {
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
          <HighlightedTitle title={stream.title} query={query} />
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
  const [order, setOrder] = useState<SortOrder>('newest')
  const [query, setQuery] = useState('')
  const [selectedChannelId, setSelectedChannelId] = useState<string | null>(null)

  useEffect(() => {
    void load()
  }, [load])

  const channels = useMemo(() => listChannels(live.streams), [live.streams])
  // 選んだ人が更新で一覧から消えたら選択を解除する。値を残すと、その人が次の更新で配信中に戻ったときに、操作していないのにその人だけの表示に切り替わってしまう
  if (selectedChannelId !== null && !channels.some((c) => c.channelId === selectedChannelId)) {
    setSelectedChannelId(null)
  }
  const trimmedQuery = query.trim()
  const shownStreams = useMemo(() => {
    const lowerQuery = trimmedQuery.toLowerCase()
    const matched = live.streams.filter(
      (s) =>
        (selectedChannelId === null || s.channelId === selectedChannelId) &&
        s.title.toLowerCase().includes(lowerQuery),
    )
    return sortStreams(matched, order)
  }, [live.streams, selectedChannelId, trimmedQuery, order])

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
        <>
          <input
            type="text"
            className="input-rule"
            aria-label="タイトルで検索"
            placeholder="タイトルで検索 (例: 麻雀)"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            style={{ maxWidth: '360px' }}
          />
          <ChannelFilter
            channels={channels}
            selectedChannelId={selectedChannelId}
            onSelect={setSelectedChannelId}
          />
          {shownStreams.length === 0 ? (
            <p style={noticeStyle}>条件に合う配信はありません</p>
          ) : (
            <table style={{ width: '100%', borderCollapse: 'collapse' }}>
              <thead>
                <tr>
                  <th style={thStyle}>チャンネル</th>
                  <th style={thStyle}>タイトル</th>
                  <th style={thStyle} aria-sort={order === 'newest' ? 'descending' : 'ascending'}>
                    <button
                      type="button"
                      onClick={() => setOrder(order === 'newest' ? 'oldest' : 'newest')}
                      style={{
                        // 見出しの文字の見た目を引き継ぐ。outline は打ち消さず、キーボードで移動したときの枠を表示する
                        font: 'inherit',
                        color: 'inherit',
                        letterSpacing: 'inherit',
                        textTransform: 'inherit',
                        background: 'none',
                        border: 0,
                        padding: 0,
                        cursor: 'pointer',
                      }}
                    >
                      開始 {order === 'newest' ? '▼ 新しい順' : '▲ 古い順'}
                    </button>
                  </th>
                  <th style={{ ...thStyle, textAlign: 'right' }}>人数</th>
                  <th style={thStyle} aria-label="URL のコピー" />
                </tr>
              </thead>
              <tbody>
                {shownStreams.map((s) => (
                  <LiveStreamRow key={s.url} stream={s} query={trimmedQuery} />
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
    </section>
  )
}
