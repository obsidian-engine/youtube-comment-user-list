import { useEffect, useId, useRef, useState } from 'react'

interface Tool {
  name: string
  desc: string
  mark: string
  color: string
  url: string
}

const TOOLS: Tool[] = [
  {
    name: 'Discord立ち絵CSS生成',
    desc: '発話で跳ね・光る立ち絵の CSS を作る',
    mark: 'D',
    color: '#7a5bd0',
    url: 'https://obsidian-engine.github.io/vtube-tools/discord-css/',
  },
  {
    name: '配信用くじびき',
    desc: '視聴者参加型のくじびき',
    mark: 'く',
    color: '#b8741f',
    url: 'https://obsidian-engine.github.io/live-kujibiki/',
  },
  {
    name: 'コメント用CSS',
    desc: 'OBS のコメント欄のスタイル',
    mark: 'C',
    color: '#3d8a6a',
    url: 'https://obsidian-engine.github.io/vtube-tools/comment-css/',
  },
  {
    name: '週間予定表の作成',
    desc: '1920×1080 の予定表を PNG で書き出す',
    mark: '予',
    color: '#2f6fa8',
    url: 'https://live-schedule-creater.vercel.app/',
  },
]

export function ToolLauncher() {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const menuId = useId()

  useEffect(() => {
    if (!open) return
    const onPointerDown = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false)
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      buttonRef.current?.focus()
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [open])

  return (
    <header className="apphead">
      <span className="apphead__brand">OBSIDIAN ENGINE</span>
      <div className="launcher" ref={rootRef}>
        <button
          ref={buttonRef}
          type="button"
          className="launcher__btn"
          aria-expanded={open}
          aria-controls={menuId}
          onClick={() => setOpen((v) => !v)}
        >
          <span className="launcher__dots" aria-hidden="true" />
          ツール
        </button>
        {open && (
          <nav id={menuId} className="launcher__menu" aria-label="ほかのツール">
            <p className="launcher__head">ほかのツール</p>
            <ul>
              {TOOLS.map((t) => (
                <li key={t.url}>
                  {/* 配信中に名前読み上げの画面を閉じないよう、別のタブで開く */}
                  <a
                    className="launcher__item"
                    href={t.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    onClick={() => setOpen(false)}
                  >
                    <span
                      className="launcher__mark"
                      style={{ background: t.color }}
                      aria-hidden="true"
                    >
                      {t.mark}
                    </span>
                    <span className="launcher__text">
                      <span className="launcher__name">{t.name}</span>
                      <span className="launcher__desc">{t.desc}</span>
                    </span>
                  </a>
                </li>
              ))}
            </ul>
          </nav>
        )}
      </div>
    </header>
  )
}
