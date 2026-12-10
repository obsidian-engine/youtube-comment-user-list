import { http, HttpResponse } from 'msw'
import type { BotTemplate } from '../utils/api'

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
let botConfig: { intervalMinutes: number; messages: string[] } | null = null
// null は一度も登録も削除もしていない状態で、backend と同じく「麻雀配信用」を返す
let botTemplates: BotTemplate[] | null = null

export const resetMockState = () => {
  state = 'WAITING'
  users = []
  videoId = undefined
  botEnabled = false
  botLive = false
  botReserved = false
  botConfig = null
  botTemplates = null
}

export const handlers = [
  http.put('*/bot-settings/config', async ({ request }) => {
    const body = (await request.json()) as { messages: string[]; intervalMinutes: number }
    if (body.messages.length < 1 || body.messages.some((m) => m.trim() === '')) {
      return HttpResponse.json({ error: 'invalid_argument', message: '文言が空です', code: 'invalid_argument' }, { status: 400 })
    }
    botConfig = { intervalMinutes: body.intervalMinutes, messages: body.messages }
    return HttpResponse.json(botView())
  }),
  http.put('*/bot-settings/templates', async ({ request }) => {
    const t = (await request.json()) as BotTemplate
    const cur = botTemplates ?? defaultTemplates()
    const i = cur.findIndex((x) => x.name === t.name)
    botTemplates = i >= 0 ? cur.map((x, j) => (j === i ? t : x)) : [...cur, t]
    return HttpResponse.json(botView())
  }),
  http.post('*/bot-settings/templates/delete', async ({ request }) => {
    const { name } = (await request.json()) as { name: string }
    botTemplates = (botTemplates ?? defaultTemplates()).filter((x) => x.name !== name)
    return HttpResponse.json(botView())
  }),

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
      return HttpResponse.json({ error: 'not live', message: '配信中ではありません' }, { status: 409 })
    }
    botEnabled = body.enabled
    return HttpResponse.json(botView())
  }),
]

const DEFAULT_MESSAGES = ['段位戦配信につき、コメント前に概要欄をご一読ください👍', '裏で先生に見ていただいてるので、打牌に関するアドバイスや批判等は不要です']

function defaultTemplates(): BotTemplate[] {
  return [{ name: '麻雀配信用', messages: DEFAULT_MESSAGES, intervalMinutes: 20 }]
}

function botView() {
  return {
    enabled: botEnabled,
    live: botLive,
    reserved: botReserved,
    available: true,
    intervalMinutes: botConfig?.intervalMinutes ?? 20,
    templates: botTemplates ?? defaultTemplates(),
    messages: botConfig?.messages ?? DEFAULT_MESSAGES,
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
}
