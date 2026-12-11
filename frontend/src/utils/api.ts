// backend へは Vercel の関数 (api/proxy.ts) を経由して接続する。
// backend の API key は関数側の環境変数にだけ置き、bundle に含めない。
export const BASE = '/api/b'

export class HttpError extends Error {
  constructor(
    public readonly status: number,
    message?: string,
  ) {
    super(message ?? `HTTP ${status}`)
    this.name = 'HttpError'
  }
}

export type LogDetail = {
  level: string
  source: string
  message: string
  timestamp?: string
}

export type ErrorResponse = {
  error: string
  code?: string
  message?: string
  httpCode: number
  logs?: LogDetail[]
}

export class BackendError extends Error {
  code?: string
  httpCode: number
  logs: LogDetail[]

  constructor(msg: string, opts: { code?: string; httpCode: number; logs?: LogDetail[] }) {
    super(msg)
    this.name = 'BackendError'
    this.code = opts.code
    this.httpCode = opts.httpCode
    this.logs = opts.logs ?? []
  }
}

async function parseErrorResponse(res: Response): Promise<never> {
  let errResp: ErrorResponse | null = null
  try {
    errResp = (await res.json()) as ErrorResponse
  } catch {
    // JSON parse 失敗時は fallback
  }
  if (errResp) {
    throw new BackendError(errResp.message ?? errResp.error ?? `HTTP ${res.status}`, {
      code: errResp.code,
      httpCode: errResp.httpCode ?? res.status,
      logs: errResp.logs,
    })
  }
  throw new HttpError(res.status)
}

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) return parseErrorResponse(res)
  return res.json() as Promise<T>
}

async function throwIfError(res: Response): Promise<void> {
  if (!res.ok) return parseErrorResponse(res)
}

export type StatusResponse = {
  status?: 'WAITING' | 'ACTIVE' | 'RESERVED'
  count?: number
  videoId?: string
  startedAt?: string
  endedAt?: string
  reservedAt?: string
  scheduledStartTime?: string
  autonomousMonitoring?: boolean
  snapshotSavedAt?: string
}

export async function getStatus(signal?: AbortSignal): Promise<StatusResponse> {
  const res = await fetch(`${BASE}/status`, { signal })
  return json<StatusResponse>(res)
}

export type User = {
  channelId: string
  displayName: string
  joinedAt: string
  firstCommentedAt?: string
  commentCount?: number
  latestCommentedAt?: string
}

export async function getUsers(signal?: AbortSignal): Promise<User[] | null> {
  const res = await fetch(`${BASE}/users.json`, { signal })
  return json<User[] | null>(res)
}

export type SwitchVideoResponse = {
  status: 'WAITING' | 'ACTIVE' | 'RESERVED'
  videoId?: string
  liveChatId?: string
  startedAt?: string
  scheduledStartTime?: string
  reservedAt?: string
  logs?: LogDetail[]
}

export async function postSwitchVideo(
  videoId: string,
  signal?: AbortSignal,
): Promise<SwitchVideoResponse> {
  const res = await fetch(`${BASE}/switch-video`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ videoId }),
    signal,
  })
  return json<SwitchVideoResponse>(res)
}

export type BackendLog = {
  level: 'info' | 'warn' | 'error'
  source: string
  message: string
}

export type PullResponse = {
  addedCount: number
  skippedCount: number
  autoReset: boolean
  pollingIntervalMillis: number
  logs: BackendLog[]
}

export async function postPull(signal?: AbortSignal): Promise<PullResponse> {
  const res = await fetch(`${BASE}/pull`, { method: 'POST', signal })
  return json<PullResponse>(res)
}

export async function postReset(signal?: AbortSignal): Promise<void> {
  const res = await fetch(`${BASE}/reset`, { method: 'POST', signal })
  await throwIfError(res)
}

export type Comment = {
  id: string
  channelId: string
  displayName: string
  handle?: string
  message: string
  publishedAt: string
}

const MAX_RETRIES = 3
const INITIAL_DELAY = 1000

async function fetchWithRetry<T>(
  url: string,
  options: RequestInit = {},
  retries = MAX_RETRIES,
): Promise<T> {
  let lastError: Error | null = null

  for (let i = 0; i < retries; i++) {
    try {
      const res = await fetch(url, options)
      if (!res.ok) {
        return parseErrorResponse(res)
      }
      return (await res.json()) as T
    } catch (e) {
      lastError = e instanceof Error ? e : new Error(String(e))

      // AbortErrorはリトライしない
      if (lastError.name === 'AbortError') {
        throw lastError
      }

      // 最後のリトライでなければ待機
      if (i < retries - 1) {
        const delay = INITIAL_DELAY * Math.pow(2, i)
        await new Promise((resolve) => setTimeout(resolve, delay))
      }
    }
  }

  throw lastError
}

export async function searchComments(
  keywords: string[],
  signal?: AbortSignal,
): Promise<Comment[] | null> {
  const params = new URLSearchParams({ keywords: keywords.join(',') })
  return fetchWithRetry<Comment[] | null>(`${BASE}/comments?${params}`, { signal })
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

export async function getHistorySnapshots(signal?: AbortSignal): Promise<HistorySummary[]> {
  const res = await fetch(`${BASE}/history/snapshots`, { signal })
  if (!res.ok) return parseErrorResponse(res)
  const data = (await res.json()) as { items?: HistorySummary[] }
  return data.items ?? []
}

export async function getHistorySnapshot(
  videoId: string,
  signal?: AbortSignal,
): Promise<HistorySnapshot> {
  const res = await fetch(`${BASE}/history/snapshots/${encodeURIComponent(videoId)}`, {
    signal,
  })
  if (!res.ok) return parseErrorResponse(res)
  return res.json() as Promise<HistorySnapshot>
}

export type ReplyTarget = {
  channelId: string
  setAt: string
}

export async function getReplyTargets(signal?: AbortSignal): Promise<ReplyTarget[]> {
  const res = await fetch(`${BASE}/reply-targets`, { signal })
  const body = await json<{ targets: ReplyTarget[] }>(res)
  return body.targets ?? []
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

export type LiveNowResponse = {
  streams: LiveStream[]
  unconfirmedCount: number
}

export async function getLiveNow(signal?: AbortSignal): Promise<LiveNowResponse> {
  const res = await fetch(`${BASE}/live-now`, { signal })
  return json<LiveNowResponse>(res)
}

export async function putReplyTarget(channelId: string, enabled: boolean): Promise<void> {
  const res = await fetch(`${BASE}/reply-targets/${encodeURIComponent(channelId)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled }),
  })
  await throwIfError(res)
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

export async function getBotSettings(signal?: AbortSignal): Promise<BotSettings> {
  const res = await fetch(`${BASE}/bot-settings`, { signal })
  return json<BotSettings>(res)
}

// 配信中でないのに enabled=true を送ると、backend は 409 を返す
export async function putBotSettings(enabled: boolean): Promise<BotSettings> {
  const res = await fetch(`${BASE}/bot-settings`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled }),
  })
  return json<BotSettings>(res)
}

// 一言を 1 件登録する。間隔と使い方は backend が決める (20 分・使わない)
export async function postBotPhrase(text: string): Promise<BotSettings> {
  const res = await fetch(`${BASE}/bot-settings/phrases`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text }),
  })
  return json<BotSettings>(res)
}

// 一言の文・間隔・使い方のうち、change に含めた項目だけを変える
export async function putBotPhrase(id: string, change: BotPhraseChange): Promise<BotSettings> {
  const res = await fetch(`${BASE}/bot-settings/phrases`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id, ...change }),
  })
  return json<BotSettings>(res)
}

export async function deleteBotPhrase(id: string): Promise<BotSettings> {
  const res = await fetch(`${BASE}/bot-settings/phrases/delete`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id }),
  })
  return json<BotSettings>(res)
}
