import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const states = ['queued', 'sending', 'sent', 'failed', 'skipped', 'uncertain', 'cancelled'] as const
type Counts = Partial<Record<(typeof states)[number] | 'per_second', number>>

const channel = (more: Counts = {}) => ({
  queued: 0, sending: 0, sent: 0, failed: 0, skipped: 0, uncertain: 0, cancelled: 0, per_second: 0, ...more,
})

// summary is what the server says of the sending, as an event and in the campaign.
function summary(sms: Counts, email: Counts, more: { state_text?: string; stopped?: boolean } = {}) {
  const by = { sms: channel(sms), email: channel(email) }
  const total = Object.fromEntries(states.map((s) => [s, by.sms[s] + by.email[s]])) as Record<string, number>
  const completed = total.queued! + total.sending! === 0
  return {
    state_text: more.state_text ?? (completed ? 'Tamamlandı' : 'Gönderiliyor'),
    progress: { ...total, completed, stopped: more.stopped ?? false },
    by_channel: by,
  }
}

const campaign = (more: Record<string, unknown> = {}) => ({
  id: 3,
  brief: 'bir brief',
  state: 'ready',
  state_text: 'Hazır',
  message: '',
  can_retry: false,
  conditions: { text: 'Herkes' },
  version: 3,
  channels: { sms: true, email: true },
  content: { state: 'ready', problem: '', warnings: [], sms: 'SMS metni', subject: 'Konu', body: 'Gövde' },
  approved: { approved_at: '2026-03-15T12:34:00+03:00', sms: 1300, email: 40 },
  ...more,
})

const lost: Answer = () => Promise.reject(new TypeError('offline'))

function stub(answer: Record<string, unknown>) {
  const now = { answer: (() => Response.json(campaign(answer))) as Answer, stop: lost, reads: 0 }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      switch (`${init?.method ?? 'GET'} ${url}`) {
        case 'GET /api/campaigns/3':
          now.reads++
          return now.answer()
        case 'POST /api/campaigns/3/stop':
          return now.stop()
        case 'GET /api/campaigns':
          return Response.json({ campaigns: [] })
      }
      return Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
    }),
  )
  return now
}

const pass = async (millis: number) => {
  await vi.advanceTimersByTimeAsync(millis)
  await flushPromises()
}

async function page() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await pass(0)
  return app
}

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
    await flushPromises()
  }
}
const open = () => Source.all.filter((s) => !s.closed)

let hidden = false
async function hide(now: boolean) {
  hidden = now
  document.dispatchEvent(new Event('visibilitychange'))
  await pass(0)
}

beforeEach(() => {
  Source.all = []
  hidden = false
  vi.useFakeTimers()
  vi.setSystemTime(new Date(2026, 2, 15, 14, 32, 5))
  vi.stubGlobal('EventSource', Source)
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden })
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  Reflect.deleteProperty(document, 'hidden')
})

type Page = Awaited<ReturnType<typeof page>>
const row = (app: Page, name: string) =>
  Object.fromEntries(
    app.findAll(`[data-test="numbers-${name}"] [data-of]`).map((cell) => [cell.attributes('data-of'), cell.text()]),
  )
const going = summary({ queued: 1200, sent: 100 }, { queued: 40 })
const stale = '[data-test="stale"]'

// Rows 2, 3, 6.
describe('the numbers of a campaign by channel', () => {
  it('show every state, the speed and the size of the list', async () => {
    stub(
      summary(
        { queued: 1000, sending: 10, sent: 200, failed: 30, skipped: 20, uncertain: 40, per_second: 61.4 },
        { queued: 1, sending: 2, sent: 3, failed: 4, skipped: 5, uncertain: 6, cancelled: 7 },
      ),
    )
    const app = await page()
    expect(row(app, 'sms')).toEqual({
      sent: '200', waiting: '1.010', failed: '30', uncertain: '40', skipped: '20', cancelled: '0', total: '1.300', speed: '61,4 / sn',
    })
    expect(row(app, 'email')).toEqual({
      sent: '3', waiting: '3', failed: '4', uncertain: '6', skipped: '5', cancelled: '7', total: '28', speed: '0 / sn',
    })
    app.unmount()
  })

  it('leave out a channel that is off, and the speed at the end', async () => {
    stub({ ...summary({ sent: 1300, per_second: 12 }, {}), channels: { sms: true, email: false } })
    const app = await page()
    expect(row(app, 'sms').sent).toBe('1.300')
    expect(row(app, 'sms')).not.toHaveProperty('speed')
    expect(app.find('[data-test="numbers-email"]').exists()).toBe(false)
    expect(app.text()).not.toContain('/ sn')
    app.unmount()
  })

  it('say what failed and uncertain mean, each only where there is one, and offer no retry', async () => {
    const said = async (sms: Counts) => {
      stub(summary(sms, {}))
      const app = await page()
      const found = ['failed', 'uncertain'].map((name) => {
        const note = app.find(`[data-test="means-${name}"]`)
        return note.exists() ? note.text() : ''
      })
      expect(app.findAll('button').map((b) => b.text()).join(' ')).not.toMatch(/dene|yeniden|tekrar/i)
      app.unmount()
      return found
    }
    expect(await said({ sent: 5 })).toEqual(['', ''])
    const [failed, none] = await said({ failed: 5 })
    expect(failed).toMatch(/kabul etmedi/)
    expect(none).toBe('')
    const [nothing, uncertain] = await said({ uncertain: 5 })
    expect(nothing).toBe('')
    expect(uncertain).toMatch(/kesin yanıt alınamadı/)
    expect(uncertain).toMatch(/iki kez almaz/)
  })
})

// Rows 1, 7.
describe('a campaign that is being sent', () => {
  it('is watched over one stream instead of being read again', async () => {
    const now = stub(going)
    const app = await page()
    expect(open().map((s) => s.url)).toEqual(['/api/campaigns/3/progress'])
    for (const sent of [200, 300, 400]) {
      await pass(1000)
      await open()[0]!.tell('progress', summary({ queued: 1300 - sent, sent, per_second: 100 }, { queued: 40 }))
      expect(row(app, 'sms').sent).toBe(String(sent))
      expect(app.get('[data-test="progress"]').text()).toContain(`${sent} gönderildi`)
    }
    expect(app.text()).toContain('Durum: Gönderiliyor')
    expect(app.find(stale).exists()).toBe(false)
    expect(now.reads).toBe(1)
    expect(Source.all).toHaveLength(1)

    const source = open()[0]!
    await source.tell('progress', summary({ sent: 1300 }, { sent: 40 }))
    await source.tell('end')
    expect(source.closed).toBe(true)
    expect(app.text()).toContain('Durum: Tamamlandı')
    await pass(20_000)
    expect(now.reads).toBe(1)
    expect(Source.all).toHaveLength(1)
    expect(app.find(stale).exists()).toBe(false)
    app.unmount()
  })

  it('is not watched before the approval or after the end, nor by a page that was left', async () => {
    stub({ approved: undefined })
    ;(await page()).unmount()
    stub(summary({ sent: 1300 }, { sent: 40 }))
    ;(await page()).unmount()
    expect(Source.all).toEqual([])
    const now = stub(going)
    const app = await page()
    app.unmount()
    expect(open()).toEqual([])
    await hide(true)
    await hide(false)
    await pass(20_000)
    expect(open()).toEqual([])
    expect(now.reads).toBe(1)
  })

  it('is not told older numbers after a stop', async () => {
    const now = stub(going)
    const app = await page()
    const before = open()[0]!
    const stopping = summary({ sending: 5, sent: 100, cancelled: 1195 }, { cancelled: 40 }, { state_text: 'Durduruluyor', stopped: true })
    let answer: (r: Response) => void = () => {}
    now.stop = () => new Promise<Response>((resolve) => (answer = resolve))
    await app.get('[data-test="stop"]').trigger('click')
    await app.get('[data-test="stop-yes"]').trigger('click')
    expect(before.closed).toBe(true)
    now.answer = () => Response.json(campaign(stopping))
    answer(Response.json(stopping.progress))
    await pass(0)
    expect(app.text()).toContain('Durum: Durduruluyor')
    expect(open()).toHaveLength(1)
    app.unmount()
  })
})

// Rows 1, 8.
describe('a lost connection', () => {
  it('that is cut is read again after a second and then watched again', async () => {
    const now = stub(going)
    const app = await page()
    await pass(1000)
    await open()[0]!.tell('progress', going)
    now.answer = lost
    await open()[0]!.tell('error')
    expect(open()).toEqual([])
    expect(app.get(stale).text()).toContain('14:32:06')
    await pass(1000)
    expect(now.reads).toBe(2)
    expect(app.get(stale).text()).toContain('14:32:06')
    expect(row(app, 'sms').sent).toBe('100')

    now.answer = () => Response.json(campaign(summary({ queued: 800, sent: 500 }, { queued: 40 })))
    await pass(1000)
    expect(row(app, 'sms').sent).toBe('500')
    expect(app.find(stale).exists()).toBe(false)
    expect(open()).toHaveLength(1)
    app.unmount()
  })

  it('that says nothing for 5 seconds is told with the time of the last summary, and tried again', async () => {
    const now = stub(going)
    const app = await page()
    await pass(1000)
    await open()[0]!.tell('progress', going)
    const silent = open()[0]!
    await pass(4900)
    expect(app.find(stale).exists()).toBe(false)
    await pass(200)
    expect(app.get(stale).text()).toContain('14:32:06')
    expect(silent.closed).toBe(true)
    expect(open()).toHaveLength(1)
    await pass(30_000)
    expect(app.get(stale).text()).toContain('14:32:06')
    expect(open()).toHaveLength(1)

    await open()[0]!.tell('progress', summary({ queued: 100, sent: 1200 }, { queued: 40 }))
    expect(app.find(stale).exists()).toBe(false)
    expect(row(app, 'sms').sent).toBe('1.200')
    expect(now.reads).toBe(1)
    app.unmount()
  })
})

// Row 8: a browser has only six connections for all tabs.
describe('a tab nobody looks at', () => {
  it('holds no connection and is up to date once it is shown', async () => {
    const now = stub(going)
    const app = await page()
    await hide(true)
    expect(open()).toEqual([])
    await pass(60_000)
    expect(open()).toEqual([])
    expect(now.reads).toBe(1)
    await hide(false)
    expect(open()).toHaveLength(1)
    await open()[0]!.tell('progress', summary({ queued: 100, sent: 1200 }, { queued: 40 }))
    expect(row(app, 'sms').sent).toBe('1.200')
    await hide(false)
    expect(open()).toHaveLength(1)
    app.unmount()
  })

  it('that was opened in the background is watched only once it is shown', async () => {
    hidden = true
    stub(going)
    const app = await page()
    await pass(10_000)
    expect(Source.all).toEqual([])
    await hide(false)
    expect(open()).toHaveLength(1)
    app.unmount()
  })

  it('waits for no lost connection', async () => {
    const now = stub(going)
    const app = await page()
    await open()[0]!.tell('error')
    await hide(true)
    await pass(60_000)
    expect(open()).toEqual([])
    expect(now.reads).toBe(1)
    app.unmount()
  })
})
