import { http, HttpResponse } from 'msw'
import type { BotPhrase, PhraseUsage } from '../domain/types'

type User = {
  channelId: string
  displayName: string
  joinedAt: string
  commentCount?: number
  firstCommentedAt?: string
}

// 簡易なメモリ状態（各テストで server.use で上書き可）
let state: 'WAITING' | 'ACTIVE' | 'RESERVED' = 'WAITING'
let users: User[] = []
let videoId: string | undefined
let botEnabled = false
let botLive = false
let botReserved = false
const DEFAULT_MESSAGES = [
  '段位戦配信につき、コメント前に概要欄をご一読ください👍',
  '裏で先生に見ていただいてるので、打牌に関するアドバイスや批判等は不要です',
]
let botPhrases: BotPhrase[] = defaultPhrases()
let nextPhraseId = 1

export const resetMockState = () => {
  state = 'WAITING'
  users = []
  videoId = undefined
  botEnabled = false
  botLive = false
  botReserved = false
  botPhrases = defaultPhrases()
  nextPhraseId = 1
}

export const handlers = [
  // 状態
  http.get('*/status', () => {
    return HttpResponse.json({ status: state, count: users.length, videoId })
  }),

  // ユーザー一覧
  http.get('*/users.json', () => {
    return HttpResponse.json(users)
  }),

  // 切替
  http.post('*/switch-video', async ({ request }) => {
    // videoId バリデーションっぽいもの
    try {
      const body = (await request.json()) as { videoId?: string }
      if (!body?.videoId) return new HttpResponse('bad request', { status: 400 })
      videoId = body.videoId
    } catch {
      return new HttpResponse('bad request', { status: 400 })
    }
    state = 'ACTIVE'
    users = []
    return new HttpResponse(null, { status: 200 })
  }),

  // 今すぐ取得
  http.post('*/pull', () => {
    const now = new Date().toISOString()
    users.push({
      channelId: `UC${users.length + 1}`,
      displayName: `User-${users.length + 1}`,
      joinedAt: now,
      firstCommentedAt: now, // 初回コメント日時を設定
    })
    return new HttpResponse(null, { status: 200 })
  }),

  // リセット
  http.post('*/reset', () => {
    state = 'WAITING'
    users = []
    videoId = undefined
    return new HttpResponse(null, { status: 200 })
  }),

  // 自動返信のフラグ
  http.get('*/reply-targets', () => {
    return HttpResponse.json({ targets: [] })
  }),
  http.put('*/reply-targets/:channelId', async ({ request }) => {
    const body = (await request.json()) as { enabled: boolean }
    return HttpResponse.json({ enabled: body.enabled })
  }),

  // 配信中の一覧
  http.get('*/live-now', () => {
    return HttpResponse.json({ streams: [], unconfirmedCount: 0 })
  }),

  // 定期投稿 bot の設定
  http.get('*/bot-settings', () => {
    return HttpResponse.json(botView())
  }),
  http.put('*/bot-settings', async ({ request }) => {
    const body = (await request.json()) as { enabled: boolean }
    if (body.enabled && !botLive && !botReserved) {
      return HttpResponse.json(
        { error: 'not live', message: '配信中ではありません' },
        { status: 409 },
      )
    }
    if (body.enabled && activeCount() === 0) {
      return HttpResponse.json(
        {
          error: 'conflict',
          message: '使う一言が 0 件なので、定期投稿をオンにできません',
          code: 'conflict',
        },
        { status: 409 },
      )
    }
    botEnabled = body.enabled
    return HttpResponse.json(botView())
  }),
  // 一言の操作。文・件数・使い方は backend と同じ順で確かめ、満たさなければ 400 と backend と同じ理由を返す。
  // 間隔と使い方の値は画面の選択肢から選ぶので確かめない
  http.post('*/bot-settings/phrases', async ({ request }) => {
    const { text } = (await request.json()) as { text: string }
    const err =
      checkText(text.trim()) ??
      (botPhrases.length >= MAX_PHRASES
        ? `一言は ${MAX_PHRASES} 件まで登録できます。不要な一言を削除してください`
        : null) ??
      checkSameText(text.trim(), null)
    if (err) return invalid(err)
    botPhrases = [
      ...botPhrases,
      { id: `p${nextPhraseId++}`, text: text.trim(), intervalMinutes: 20, usage: 'off' },
    ]
    return HttpResponse.json(botView())
  }),
  http.put('*/bot-settings/phrases', async ({ request }) => {
    const body = (await request.json()) as {
      id: string
      text?: string
      intervalMinutes?: number
      usage?: PhraseUsage
    }
    const textErr = body.text === undefined ? null : checkText(body.text.trim())
    if (textErr) return invalid(textErr)
    const cur = botPhrases.find((p) => p.id === body.id)
    if (!cur) return invalid('指定した一言が見つかりません。画面を開き直してください')
    const sameErr = body.text === undefined ? null : checkSameText(body.text.trim(), cur.id)
    if (sameErr) return invalid(sameErr)
    if (body.usage === 'once' && cur.usage === 'always') {
      return invalid('毎回使う一言は今回だけにできません。使わないにしてから今回を指定してください')
    }
    if (body.usage && body.usage !== 'off' && cur.usage === 'off' && activeCount() >= MAX_ACTIVE) {
      return invalid(
        `使う一言は ${MAX_ACTIVE} 件までです。ほかの一言を使わないにしてから指定してください`,
      )
    }
    const next: BotPhrase = {
      ...cur,
      ...(body.text !== undefined && { text: body.text.trim() }),
      ...(body.intervalMinutes !== undefined && { intervalMinutes: body.intervalMinutes }),
      ...(body.usage !== undefined && { usage: body.usage }),
    }
    botPhrases = botPhrases.map((p) => (p.id === cur.id ? next : p))
    return HttpResponse.json(botView())
  }),
  http.post('*/bot-settings/phrases/delete', async ({ request }) => {
    const { id } = (await request.json()) as { id: string }
    botPhrases = botPhrases.filter((p) => p.id !== id)
    return HttpResponse.json(botView())
  }),
]

const MAX_PHRASES = 30
const MAX_ACTIVE = 3
const MAX_TEXT_RUNES = 200

// 一言を登録する前の bot の初期の状態。backend がテンプレートの文言を一言の一覧へ移すときと同じく、
// 最初から用意している文言 2 件を、毎回使う 20 分の一言にする
function defaultPhrases(): BotPhrase[] {
  return DEFAULT_MESSAGES.map((text, i) => ({
    id: `d${i + 1}`,
    text,
    intervalMinutes: 20,
    usage: 'always',
  }))
}

function activeCount() {
  return botPhrases.filter((p) => p.usage !== 'off').length
}

function checkText(text: string): string | null {
  if (text === '') return '一言が空です'
  if ([...text].length > MAX_TEXT_RUNES) return `一言は ${MAX_TEXT_RUNES} 文字以内にしてください`
  return null
}

// 登録した一言は前後の空白を除いて保存しているので、そのまま比べる
function checkSameText(text: string, selfId: string | null): string | null {
  if (botPhrases.some((p) => p.id !== selfId && p.text === text))
    return '同じ一言がすでに登録されています'
  return null
}

function invalid(message: string) {
  return HttpResponse.json(
    { error: 'invalid_argument', message, code: 'invalid_argument' },
    { status: 400 },
  )
}

function botView() {
  return {
    enabled: botEnabled,
    live: botLive,
    reserved: botReserved,
    available: true,
    phrases: botPhrases,
    noPostReason:
      activeCount() === 0
        ? '使う一言が 0 件なので投稿しません。一言を毎回か今回にしてください'
        : '',
  }
}

export const __mock = {
  get state() {
    return state
  },
  set state(v: 'WAITING' | 'ACTIVE' | 'RESERVED') {
    state = v
  },
  get users() {
    return users
  },
  set users(v: User[]) {
    users = v
  },
  set botEnabled(v: boolean) {
    botEnabled = v
  },
  set botLive(v: boolean) {
    botLive = v
  },
  set botReserved(v: boolean) {
    botReserved = v
  },
  get botPhrases() {
    return botPhrases
  },
  set botPhrases(v: BotPhrase[]) {
    botPhrases = v
  },
}
