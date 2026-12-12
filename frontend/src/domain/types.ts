export type User = {
  channelId: string
  displayName: string
  joinedAt: string
  firstCommentedAt?: string
  commentCount?: number
  latestCommentedAt?: string
}

export type Comment = {
  id: string
  channelId: string
  displayName: string
  handle?: string
  message: string
  publishedAt: string
}

export interface HistorySummary {
  videoId: string
  savedAt: string
  userCount: number
  commentCount: number
  videoTitle?: string
  channelTitle?: string
}

export interface HistorySnapshot {
  videoId: string
  liveChatId?: string
  savedAt: string
  videoTitle?: string
  channelTitle?: string
  users: User[]
  comments: Comment[]
  processedMsgs?: string[]
  state?: { status?: string; startedAt?: string; endedAt?: string }
}

export type ReplyTarget = {
  channelId: string
  setAt: string
}

export type LiveStream = {
  channelId: string
  channelName: string
  title: string
  url: string
  startedAt: string
  // 人数が非公開の配信と 0 人の配信では、サーバが項目を省く
  concurrentViewers?: number
}

export type BotSettings = {
  enabled: boolean
  live: boolean
  // 配信の予約中か。予約中もオンにでき、配信が始まると投稿を始める。古い backend の応答には無い
  reserved?: boolean
  // bot アカウントが設定され、投稿できるか
  available: boolean
  // 登録した一言の一覧。並び順は登録した順で、同じ時刻の回ではこの順に投稿する
  phrases: BotPhrase[]
  // オンでも投稿しない理由 (使う一言が 0 件など)。投稿できる状態なら空。古い backend の応答には無い
  noPostReason?: string
}

// 一言の使い方。off は使わない、once は今の配信 (配信していないときは次に始まる配信) だけ使う、always は毎回使う
export type PhraseUsage = 'off' | 'once' | 'always'

export type BotPhrase = {
  id: string
  text: string
  intervalMinutes: number
  usage: PhraseUsage
}

export type BotPhraseChange = {
  text?: string
  intervalMinutes?: number
  usage?: PhraseUsage
}
