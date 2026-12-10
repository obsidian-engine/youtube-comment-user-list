import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import proxy from '../../api/proxy'

describe('api proxy', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    vi.stubEnv('BACKEND_URL', 'https://backend.example.com/')
    vi.stubEnv('API_KEY', 'backend-key')
    fetchMock.mockResolvedValue(new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllEnvs()
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('fails closed when the backend key is not configured', async () => {
    vi.stubEnv('API_KEY', '')
    const res = await proxy.fetch(new Request('https://app.example.com/api/proxy?path=status'))
    expect(res.status).toBe(500)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('rejects paths outside the allow-list', async () => {
    const res = await proxy.fetch(new Request('https://app.example.com/api/proxy?path=../admin'))
    expect(res.status).toBe(404)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('forwards the live-now path', async () => {
    const res = await proxy.fetch(new Request('https://app.example.com/api/proxy?path=live-now'))
    expect(res.status).toBe(200)
    expect(fetchMock.mock.calls[0][0]).toBe('https://backend.example.com/live-now')
  })

  it('forwards the bot phrases path', async () => {
    const res = await proxy.fetch(
      new Request('https://app.example.com/api/proxy?path=bot-settings/phrases', { method: 'POST', body: '{"text":"a"}' }),
    )
    expect(res.status).toBe(200)
    expect(fetchMock.mock.calls[0][0]).toBe('https://backend.example.com/bot-settings/phrases')
  })

  it('forwards the bot phrase delete path', async () => {
    const res = await proxy.fetch(
      new Request('https://app.example.com/api/proxy?path=bot-settings/phrases/delete', { method: 'POST', body: '{"id":"a"}' }),
    )
    expect(res.status).toBe(200)
    expect(fetchMock.mock.calls[0][0]).toBe('https://backend.example.com/bot-settings/phrases/delete')
  })

  it.each(['bot-settings/config', 'bot-settings/templates', 'bot-settings/templates/delete'])(
    'rejects the removed path %s',
    async (path) => {
      const res = await proxy.fetch(new Request(`https://app.example.com/api/proxy?path=${path}`, { method: 'POST', body: '{}' }))
      expect(res.status).toBe(404)
      expect(fetchMock).not.toHaveBeenCalled()
    },
  )

  it('forwards the bot settings path', async () => {
    const res = await proxy.fetch(
      new Request('https://app.example.com/api/proxy?path=bot-settings', { method: 'PUT', body: '{"enabled":true}' }),
    )
    expect(res.status).toBe(200)
    expect(fetchMock.mock.calls[0][0]).toBe('https://backend.example.com/bot-settings')
  })

  it('forwards the query and adds the backend key', async () => {
    const res = await proxy.fetch(
      new Request('https://app.example.com/api/proxy?path=comments&keywords=a%2Cb'),
    )
    expect(res.status).toBe(200)
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('https://backend.example.com/comments?keywords=a%2Cb')
    expect(init.headers['X-API-Key']).toBe('backend-key')
  })
})
