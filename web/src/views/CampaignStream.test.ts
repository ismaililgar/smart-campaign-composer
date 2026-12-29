import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })
const lost: Answer = () => Promise.reject(new TypeError('offline'))

const texts = { sms: 'SMS metni', subject: 'Konu metni', body: 'Gövde metni' }
const none = { sms: '', subject: '', body: '' }

function content(state: string, more: Record<string, unknown> = {}) {
  return { state, problem: '', warnings: [], ...texts, ...more }
}

function campaign(more: Record<string, unknown> = {}) {
  return {
    id: 3,
    brief: 'bir brief',
    state: 'ready',
    state_text: 'Hazır',
    message: '',
    can_retry: false,
    conditions: { text: 'Herkes' },
    version: 3,
    channels: { sms: true, email: true },
    content: content('ready'),
    ...more,
  }
}

function preview(more: Record<string, unknown> = {}) {
  return {
    selected: { sms: 1234, email: 987, total: 1500 },
    reachable: { sms: 3300, email: 2900, total: 4418 },
    everyone: false,
    list: 'abc123',
    too_long: {},
    repeats: [],
    samples: [],
    ...more,
  }
}

function stub(answers: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = {
    'GET /api/campaigns/3': json(campaign()),
    'GET /api/campaigns/3/recipients': json({
      selected: { sms: 1234, email: 987, total: 1500 },
      reachable: { sms: 3300, email: 2900, total: 4418 },
      everyone: false,
    }),
    'GET /api/campaigns/3/approval': json(preview()),
    ...answers,
  }
  const fetch = vi.fn(async (url: string, init?: RequestInit) => {
    const answer = all[`${init?.method ?? 'GET'} ${url}`]
    return answer ? answer() : Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  const sent = (method: string) =>
    fetch.mock.calls
      .filter(([, init]) => init?.method === method)
      .map(([url, init]) => ({ url, body: JSON.parse(String(init?.body)) }))
  const reads = (url = '/api/campaigns/3') =>
    fetch.mock.calls.filter(([u, init]) => u === url && !init?.method).length
  return { fetch, answers: all, sent, reads }
}

async function page() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await settle()
  return app
}

async function settle() {
  if (vi.isFakeTimers()) await vi.advanceTimersByTimeAsync(0)
  else await flushPromises()
}

type Page = Awaited<ReturnType<typeof page>>

const find = (app: Page, name: string) => app.find(`[data-test="${name}"]`)
const get = (app: Page, name: string) => app.get(`[data-test="${name}"]`)

// Source stands in for the EventSource of the browser, which jsdom does not have.
class Source {
  static all: Source[] = []
  closed = false
  private listeners: Record<string, ((e: { data: string }) => void)[]> = {}
  constructor(readonly url: string) {
    Source.all.push(this)
  }
  addEventListener(kind: string, listener: (e: { data: string }) => void) {
    ;(this.listeners[kind] ??= []).push(listener)
  }
  set onerror(listener: () => void) {
    this.addEventListener('error', listener)
  }
  close() {
    this.closed = true
  }
  async tell(kind: string, data: unknown = {}) {
    if (this.closed) throw new Error('the stream is closed')
    for (const listener of this.listeners[kind] ?? []) listener({ data: JSON.stringify(data) })
    await settle()
  }
}
const open = () => Source.all.filter((s) => !s.closed)

beforeEach(() => {
  Source.all = []
  vi.useFakeTimers()
  vi.stubGlobal('EventSource', Source)
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const running = (more = {}) => json(campaign({ version: 4, content: content('running', { ...none, ...more }) }))
const label = 'Yazılıyor, henüz denetlenmedi'

// Row 16.
describe('texts that are being written', () => {
  it('appear as they come, under a label, and cannot be approved', async () => {
    const { answers } = stub({ 'GET /api/campaigns/3': running() })
    const app = await page()
    expect(open().map((s) => s.url)).toEqual(['/api/campaigns/3/content'])
    expect(find(app, 'live').exists()).toBe(false)
    const source = open()[0]!
    await source.tell('text', { sms: 'Mer', subject: '', body: '' })
    expect(get(app, 'live').text()).toContain(label)
    expect(get(app, 'live-sms').text()).toBe('Mer')
    await source.tell('text', { sms: 'Merhaba', subject: 'Ko', body: '<b>x</b>\ny' })
    expect(get(app, 'live-sms').text()).toBe('Merhaba')
    expect(get(app, 'live-subject').text()).toBe('Ko')
    expect(get(app, 'live-body').element.textContent).toBe('<b>x</b>\ny')
    expect(app.find('b').exists()).toBe(false)
    expect(app.find('[data-test="approve"]').exists()).toBe(false)
    // A second try starts again.
    await source.tell('text', { sms: 'Yeni', subject: '', body: '' })
    expect(get(app, 'live-sms').text()).toBe('Yeni')
    expect(get(app, 'live').text()).not.toContain('Merhaba')

    await source.tell('end')
    expect(source.closed).toBe(true)
    answers['GET /api/campaigns/3'] = json(campaign({ version: 5 }))
    await vi.advanceTimersByTimeAsync(1000)
    expect(find(app, 'live').exists()).toBe(false)
    expect(app.text()).not.toContain(label)
    expect(get(app, 'sms').text()).toBe('SMS metni')
    expect(open()).toEqual([])
    app.unmount()
  })

  it('stand beside the earlier text', async () => {
    stub({ 'GET /api/campaigns/3': running(texts) })
    const app = await page()
    await open()[0]!.tell('text', { sms: 'Yeni', subject: '', body: '' })
    expect(get(app, 'live-sms').text()).toBe('Yeni')
    expect(app.text()).toContain('Önceki metin')
    expect(get(app, 'sms').text()).toBe('SMS metni')
    app.unmount()
  })

  it('leave out a channel that is off', async () => {
    stub({ 'GET /api/campaigns/3': json(campaign({ channels: { sms: true, email: false }, content: content('running', none) })) })
    const app = await page()
    await open()[0]!.tell('text', { sms: 'Yeni', subject: '', body: '' })
    expect(find(app, 'live-sms').exists()).toBe(true)
    expect(find(app, 'live-subject').exists()).toBe(false)
    expect(find(app, 'live-body').exists()).toBe(false)
    app.unmount()
  })

  it('are read again after a lost stream, with one stream at a time', async () => {
    const { reads } = stub({ 'GET /api/campaigns/3': running() })
    const app = await page()
    await open()[0]!.tell('text', { sms: 'Mer', subject: '', body: '' })
    await vi.advanceTimersByTimeAsync(3000)
    expect(Source.all).toHaveLength(1)
    await open()[0]!.tell('error')
    expect(open()).toEqual([])
    expect(get(app, 'live-sms').text()).toBe('Mer')
    const before = reads()
    await vi.advanceTimersByTimeAsync(1000)
    expect(reads()).toBe(before + 1)
    expect(open()).toHaveLength(1)
    app.unmount()
    expect(open()).toEqual([])
  })

  it('that end at once are asked for only as often as the page asks', async () => {
    stub({ 'GET /api/campaigns/3': running() })
    const app = await page()
    for (let i = 1; i <= 3; i++) {
      await open()[0]!.tell('end')
      expect(Source.all).toHaveLength(i)
      await vi.advanceTimersByTimeAsync(1000)
    }
    expect(Source.all).toHaveLength(4)
    app.unmount()
  })

  it('are taken back when the production fails in the middle', async () => {
    const { answers } = stub({ 'GET /api/campaigns/3': running(texts) })
    const app = await page()
    await open()[0]!.tell('text', { sms: 'Yarım kalan', subject: '', body: '' })
    expect(app.text()).toContain('Yarım kalan')
    const problem = 'İçerik hazırlanamadı.'
    answers['GET /api/campaigns/3'] = json(campaign({ version: 5, content: { ...content('failed', texts), problem } }))
    await open()[0]!.tell('end')
    await vi.advanceTimersByTimeAsync(1000)
    expect(app.text()).not.toContain('Yarım kalan')
    expect(app.text()).toContain(problem)
    expect(app.text()).toContain('Önceki metin')
    app.unmount()
  })

  it('of an earlier production are not shown with a new one', async () => {
    const { answers } = stub({
      'GET /api/campaigns/3': running(),
      'POST /api/campaigns/3/content': json(campaign({ version: 6, content: content('running') }), 202),
    })
    const app = await page()
    await open()[0]!.tell('text', { sms: 'Eski', subject: '', body: '' })
    await open()[0]!.tell('end')
    answers['GET /api/campaigns/3'] = json(campaign({ version: 5 }))
    await vi.advanceTimersByTimeAsync(1000)
    answers['GET /api/campaigns/3'] = running(texts)
    await get(app, 'produce').trigger('click')
    await settle()
    expect(open()).toHaveLength(1)
    expect(find(app, 'live').exists()).toBe(false)
    app.unmount()
  })

  it('are not asked for when nothing is written, and those of a page that was left are not shown', async () => {
    stub()
    const app = await page()
    expect(Source.all).toEqual([])
    app.unmount()
    stub({ 'GET /api/campaigns/3': running() })
    const other = await page()
    const source = open()[0]!
    other.unmount()
    expect(source.closed).toBe(true)
  })
})
