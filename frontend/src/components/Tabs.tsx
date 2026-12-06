import { useRef } from 'react'

export type TabType = 'users' | 'bot' | 'live' | 'comments' | 'votes' | 'logs' | 'history' | 'help'

interface TabsProps {
  activeTab: TabType
  onTabChange: (tab: TabType) => void
}

interface TabGroup {
  label: string
  main?: boolean
  tabs: { id: TabType; label: string }[]
}

// 配信の間に開く順に左から並べる。「配信中」タブは配信の最後に開くので、配信のグループの右端に並べる
const TAB_GROUPS: TabGroup[] = [
  {
    label: '配信で使う',
    main: true,
    tabs: [
      { id: 'users', label: '名前読み上げ' },
      { id: 'votes', label: '投票' },
      { id: 'comments', label: 'コメント検索' },
      { id: 'live', label: '配信中' },
    ],
  },
  { label: '振り返り', tabs: [{ id: 'history', label: '履歴' }] },
  {
    label: '設定と管理',
    tabs: [
      { id: 'bot', label: 'Bot 設定' },
      { id: 'logs', label: 'ログ' },
      { id: 'help', label: 'ヘルプ' },
    ],
  },
]

// 矢印キーで移る順を表示の順から作り、並びを変えたときに両者がずれないようにする
const TABS: TabType[] = TAB_GROUPS.flatMap((g) => g.tabs.map((t) => t.id))

export function Tabs({ activeTab, onTabChange }: TabsProps) {
  const buttonRefs = useRef<(HTMLButtonElement | null)[]>([])

  const handleKeyDown = (e: React.KeyboardEvent, index: number) => {
    let nextIndex = index
    if (e.key === 'ArrowRight') nextIndex = (index + 1) % TABS.length
    else if (e.key === 'ArrowLeft') nextIndex = (index - 1 + TABS.length) % TABS.length
    else if (e.key === 'Home') nextIndex = 0
    else if (e.key === 'End') nextIndex = TABS.length - 1
    else return
    e.preventDefault()
    onTabChange(TABS[nextIndex])
    buttonRefs.current[nextIndex]?.focus()
  }

  return (
    <div role="tablist" className="tabbar">
      {TAB_GROUPS.map((group) => (
        <div
          key={group.label}
          className={group.main ? 'tabbar__group tabbar__group--main' : 'tabbar__group'}
        >
          <span className="tabbar__label" aria-hidden="true">
            {group.label}
          </span>
          <div className="tabbar__tabs">
            {group.tabs.map((t) => {
              const index = TABS.indexOf(t.id)
              const selected = activeTab === t.id
              return (
                <button
                  key={t.id}
                  ref={(el) => {
                    buttonRefs.current[index] = el
                  }}
                  type="button"
                  role="tab"
                  className="tabbar__tab"
                  aria-selected={selected}
                  tabIndex={selected ? 0 : -1}
                  onClick={() => onTabChange(t.id)}
                  onKeyDown={(e) => handleKeyDown(e, index)}
                >
                  {t.label}
                </button>
              )
            })}
          </div>
        </div>
      ))}
    </div>
  )
}
