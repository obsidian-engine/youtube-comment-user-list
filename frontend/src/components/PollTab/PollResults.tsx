import { Fragment, useState } from 'react'
import type { VoteCounts, VoteVoters } from '../../utils/countVotes'
import { CommentMessage } from '../common/CommentMessage'

interface PollResultsProps {
  keywords: string[]
  counts: VoteCounts
  voters: VoteVoters
  totalVotes: number
  isLoading: boolean
  /** コピー TSV に含める配信の videoId（ライブ/履歴の識別用、無ければ空欄） */
  videoId?: string
  /** コピー TSV に含める配信日（保存日時。無ければ空欄） */
  savedAt?: string
}

function voterListToTsv(
  savedAt: string,
  videoId: string,
  keyword: string,
  voters: Array<{ displayName: string; channelId: string; handle?: string; message?: string }>,
): string {
  // 配信日 / videoId / keyword を先頭に付けた縦持ち TSV。空 handle でも末尾タブを
  // 残し、スプレッドシートに貼ったとき列がズレないようにする。
  return voters
    .map((v) => `${savedAt}\t${videoId}\t${keyword}\t${v.displayName}\t${v.handle ?? ''}`)
    .join('\n')
}

function handleForCopy(handle?: string): string {
  if (!handle) return ''
  return handle.startsWith('@') ? handle.slice(1) : handle
}

function voterHandlesToText(voters: Array<{ handle?: string }>): string {
  return voters.map((v) => handleForCopy(v.handle)).join('\n')
}

async function copyToClipboard(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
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
}

const voterThStyle: React.CSSProperties = {
  padding: '8px 12px',
  fontFamily: 'var(--f-mono)',
  fontWeight: 700,
  fontSize: '10px',
  letterSpacing: '0.12em',
  textTransform: 'uppercase',
  color: 'var(--c-ink-dim)',
  background: 'var(--c-bg-2)',
  borderBottom: '1px solid var(--c-line)',
  textAlign: 'left',
}

const voterTdStyle: React.CSSProperties = {
  padding: '10px 12px',
  fontSize: '13px',
  verticalAlign: 'top',
  borderBottom: '1px solid var(--c-line)',
}

const copyButtonStyle: React.CSSProperties = {
  fontFamily: 'var(--f-mono)',
  fontSize: '11px',
  letterSpacing: '0.1em',
  padding: '4px 10px',
  background: 'transparent',
  color: 'var(--c-ink)',
  border: '1px solid var(--c-line-strong)',
  cursor: 'pointer',
}

type CopiedKind = 'full' | 'handles'

export function PollResults({
  keywords,
  counts,
  voters,
  totalVotes,
  isLoading,
  videoId = '',
  savedAt = '',
}: PollResultsProps) {
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const [copied, setCopied] = useState<{ word: string; kind: CopiedKind } | null>(null)

  if (keywords.length === 0) return null

  const toggleExpand = (word: string) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(word)) next.delete(word)
      else next.add(word)
      return next
    })
  }

  const markCopied = (word: string, kind: CopiedKind) => {
    setCopied({ word, kind })
    setTimeout(
      () => setCopied((cur) => (cur?.word === word && cur.kind === kind ? null : cur)),
      1500,
    )
  }

  const handleCopyFull = async (word: string) => {
    const list = voters[word] ?? []
    if (list.length === 0) return
    const ok = await copyToClipboard(voterListToTsv(savedAt, videoId, word, list))
    if (ok) markCopied(word, 'full')
  }

  const handleCopyHandles = async (word: string) => {
    const list = voters[word] ?? []
    if (list.length === 0) return
    const ok = await copyToClipboard(voterHandlesToText(list))
    if (ok) markCopied(word, 'handles')
  }

  return (
    <section className="card-editorial">
      <div className="eyebrow">
        TALLY · RESULTS
        <div className="eyebrow__rule" />
      </div>

      <table className="w-full" style={{ fontSize: '14px', marginTop: '8px' }}>
        <thead>
          <tr>
            <th style={{ ...thStyle, textAlign: 'left' }}>キーワード</th>
            <th style={{ ...thStyle, textAlign: 'right', width: '120px' }}>票数</th>
          </tr>
        </thead>
        <tbody>
          {keywords.map((word) => {
            const list = voters[word] ?? []
            const isOpen = expanded.has(word)
            return (
              <Fragment key={word}>
                <tr
                  style={{
                    borderBottom: '1px solid var(--c-line)',
                    cursor: 'pointer',
                    transition: 'background 0.15s',
                  }}
                  onClick={() => toggleExpand(word)}
                  onMouseEnter={(e) => {
                    const row = e.currentTarget as HTMLTableRowElement
                    row.style.background = 'rgba(0,95,120,0.06)'
                  }}
                  onMouseLeave={(e) => {
                    const row = e.currentTarget as HTMLTableRowElement
                    row.style.background = ''
                  }}
                >
                  <td style={{ padding: '12px 16px', color: 'var(--c-ink)' }}>
                    <span
                      style={{
                        display: 'inline-block',
                        width: '16px',
                        color: 'var(--c-accent-2)',
                        fontFamily: 'var(--f-mono)',
                      }}
                    >
                      {isOpen ? '▼' : '▶'}
                    </span>
                    {word}
                  </td>
                  <td
                    style={{
                      padding: '12px 16px',
                      textAlign: 'right',
                      fontFamily: 'var(--f-mono)',
                      fontWeight: 700,
                      color: 'var(--c-ink)',
                      fontVariantNumeric: 'tabular-nums',
                    }}
                  >
                    {counts[word] ?? 0}
                  </td>
                </tr>
                {isOpen && (
                  <tr
                    style={{ background: 'var(--c-bg)', borderBottom: '1px solid var(--c-line)' }}
                  >
                    <td colSpan={2} style={{ padding: '12px 16px' }}>
                      {list.length === 0 ? (
                        <div
                          style={{
                            fontFamily: 'var(--f-mono)',
                            fontSize: '12px',
                            color: 'var(--c-ink-mute)',
                          }}
                        >
                          投票したユーザーはいません
                        </div>
                      ) : (
                        <div className="space-y-2">
                          <div
                            style={{
                              display: 'flex',
                              alignItems: 'center',
                              justifyContent: 'space-between',
                            }}
                          >
                            <span
                              style={{
                                fontFamily: 'var(--f-mono)',
                                fontSize: '11px',
                                color: 'var(--c-ink-dim)',
                              }}
                            >
                              投票ユーザー ({list.length}人)
                            </span>
                            <div style={{ display: 'flex', gap: '8px' }}>
                              <button
                                onClick={(e) => {
                                  e.stopPropagation()
                                  void handleCopyFull(word)
                                }}
                                aria-label={
                                  copied?.word === word && copied.kind === 'full'
                                    ? 'コピー済'
                                    : 'クリップボードにコピー'
                                }
                                style={copyButtonStyle}
                              >
                                {copied?.word === word && copied.kind === 'full'
                                  ? 'コピー済'
                                  : '名前+ハンドルをコピー'}
                              </button>
                              <button
                                onClick={(e) => {
                                  e.stopPropagation()
                                  void handleCopyHandles(word)
                                }}
                                aria-label={
                                  copied?.word === word && copied.kind === 'handles'
                                    ? 'コピー済'
                                    : 'ハンドルをクリップボードにコピー'
                                }
                                style={copyButtonStyle}
                              >
                                {copied?.word === word && copied.kind === 'handles'
                                  ? 'コピー済'
                                  : 'ハンドルのみコピー'}
                              </button>
                            </div>
                          </div>
                          <table
                            className="w-full table-fixed"
                            style={{ fontSize: '13px', lineHeight: 1.6 }}
                          >
                            <thead>
                              <tr>
                                <th style={{ ...voterThStyle, width: '150px' }}>名前</th>
                                <th style={{ ...voterThStyle, width: '140px' }}>ハンドル</th>
                                <th style={voterThStyle}>コメント</th>
                              </tr>
                            </thead>
                            <tbody>
                              {list.map((v, i) => (
                                <tr
                                  key={v.channelId}
                                  style={{
                                    background: i % 2 === 0 ? 'var(--c-bg)' : '#fff',
                                  }}
                                >
                                  <td
                                    style={{
                                      ...voterTdStyle,
                                      color: 'var(--c-ink)',
                                      fontWeight: 500,
                                    }}
                                  >
                                    {v.displayName}
                                  </td>
                                  <td
                                    style={{
                                      ...voterTdStyle,
                                      fontFamily: 'var(--f-mono)',
                                      fontSize: '12px',
                                      color: 'var(--c-ink-mute)',
                                    }}
                                  >
                                    {v.handle ?? ''}
                                  </td>
                                  <td
                                    style={{
                                      ...voterTdStyle,
                                      color: 'var(--c-ink-dim)',
                                      wordBreak: 'break-word',
                                    }}
                                  >
                                    <CommentMessage message={v.message} />
                                  </td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                      )}
                    </td>
                  </tr>
                )}
              </Fragment>
            )
          })}
        </tbody>
        <tfoot>
          <tr style={{ background: 'var(--c-bg)', borderTop: '1px solid var(--c-line-strong)' }}>
            <td
              style={{
                padding: '12px 16px',
                fontFamily: 'var(--f-mono)',
                fontSize: '12px',
                letterSpacing: '0.1em',
                textTransform: 'uppercase',
                color: 'var(--c-ink-dim)',
              }}
            >
              合計
            </td>
            <td
              style={{
                padding: '12px 16px',
                textAlign: 'right',
                fontFamily: 'var(--f-mono)',
                fontWeight: 700,
                color: 'var(--c-ink)',
                fontVariantNumeric: 'tabular-nums',
              }}
            >
              {totalVotes}
            </td>
          </tr>
        </tfoot>
      </table>

      {isLoading && (
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            padding: '16px',
          }}
        >
          <div
            data-testid="poll-loading-spinner"
            className="animate-spin"
            style={{
              width: '22px',
              height: '22px',
              border: '2px solid var(--c-line-strong)',
              borderTopColor: 'var(--c-ink)',
              borderRadius: '50%',
              animation: 'spin 0.7s linear infinite',
            }}
          />
        </div>
      )}
    </section>
  )
}
