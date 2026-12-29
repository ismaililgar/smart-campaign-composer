import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

const receipt = { approved_at: '2026-03-15T12:34:00+03:00', sms: 1234, email: 987 }

// cancelled and stopped are left out by the api while there is no stop.
function progress(more: Record<string, number | boolean> = {}) {
  return { queued: 0, sending: 0, sent: 0, failed: 0, skipped: 0, uncertain: 0, completed: false, ...more }
}

function campaign(p?: unknown) {
  return Response.json({
    id: 3,
    brief: 'bir brief',
    state: 'ready',
    state_text: 'Hazır',
    message: '',
    can_retry: false,
    conditions: { text: 'Herkes' },
    version: 5,
    channels: { sms: true, email: true },
    content: { state: 'ready', problem: '', warnings: [], sms: 'SMS metni', subject: 'Konu', body: 'Gövde' },
    ...(p ? { approved: receipt, progress: p } : {}),
  })
}

const counts = { sms: 1, email: 1, total: 1 }
const running = progress({ queued: 4000, sending: 20, sent: 1204 })
const stopping = progress({ sending: 20, sent: 1204, cancelled: 4000, stopped: true })
const over = progress({ sent: 1210, cancelled: 4014, stopped: true, completed: true })

type Answer = () => Promise<Response> | Response
const lost = () => Promise.reject(new TypeError('offline'))
const broken = () => Response.json({ error: 'Beklenmeyen bir hata oldu.' }, { status: 500 })
const conflict = () => Response.json({ error: 'Kampanya onaylanmadı.' }, { status: 409 })

// The server: what a read answers, what a stop answers and how many came.
function stub(p?: unknown) {
  const server = {
    read: (() => campaign(p)) as Answer,
    stop: (() => {
      server.read = () => campaign(stopping)
      return Response.json(stopping)
    }) as Answer,
    stops: 0,
  }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      switch (`${init?.method ?? 'GET'} ${url}`) {
        case 'GET /api/campaigns/3':
          return server.read()
        case 'GET /api/campaigns/3/approval':
          return Response.json({ selected: counts, reachable: counts, everyone: false, list: 'abc', too_long: {}, repeats: [] })
        case 'GET /api/campaigns/3/recipients':
          return Response.json({ selected: counts, reachable: counts, everyone: false })
        case 'POST /api/campaigns/3/stop':
          server.stops++
          return server.stop()
        default:
          return Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
      }
    }),
  )
  return server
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
  const has = (name: string) => app.find(`[data-test="${name}"]`).exists()
  // A button that is absent fails here, on an assertion.
  const click = async (name: string) => {
    expect(has(name), `there is ${name}`).toBe(true)
    await app.get(`[data-test="${name}"]`).trigger('click')
    await pass(0)
  }
  const alerts = () => app.findAll('[role="alert"]').map((alert) => alert.text()).join(' ')
  const text = () => app.get('[data-test="progress"]').text()
  return { app, has, click, alerts, text }
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

// Row 21.
describe('the button that stops a campaign', () => {
  it.each([
    ['queued', progress({ queued: 1 }), true],
    ['only on their way', progress({ sending: 1, sent: 4 }), true],
    ['completed', progress({ sent: 5, completed: true }), false],
    ['being stopped', stopping, false],
    ['stopped', over, false],
    ['not approved', undefined, false],
  ])('is there only while something can be stopped: %s', async (_, p, offered) => {
    stub(p)
    expect((await page()).has('stop')).toBe(offered)
  })

  it('asks first, and does nothing on a no', async () => {
    const server = stub(running)
    const { app, has, click, text } = await page()
    expect(has('stop-question')).toBe(false)
    await click('stop')
    expect(server.stops).toBe(0)
    const question = app.get('[data-test="stop-question"]').text()
    expect(question).toMatch(/geri alınamaz/)
    expect(question).toMatch(/yeniden başlat/)

    // The question outlasts the reads of the next seconds.
    await pass(3000)
    expect(has('stop-question')).toBe(true)
    await click('stop-no')
    expect(has('stop-question')).toBe(false)
    expect(has('stop')).toBe(true)
    await pass(3000)
    expect(server.stops).toBe(0)
    expect(text()).toContain('Gönderim sürüyor')
  })

  it('stops on a yes, once', async () => {
    const server = stub(running)
    let answer: (r: Response) => void = () => {}
    server.stop = () => new Promise<Response>((resolve) => (answer = resolve))
    const { app, has, click, text } = await page()
    await click('stop')
    await click('stop-yes')
    if (has('stop-yes')) await app.get('[data-test="stop-yes"]').trigger('click')
    await pass(0)
    expect(server.stops).toBe(1)

    server.read = () => campaign(stopping)
    answer(Response.json(stopping))
    await pass(0)
    expect(text()).toContain('Gönderim durduruluyor')
    expect(has('stop-question')).toBe(false)
    expect(has('stop')).toBe(false)
    server.read = () => campaign(over)
    await pass(1000)
    expect(text()).toContain('Gönderim durduruldu')
  })

  it('takes the question back when there is nothing left to stop', async () => {
    const server = stub(running)
    const { has, click, text } = await page()
    await click('stop')
    server.read = () => campaign(progress({ sent: 5224, completed: true }))
    await pass(1000)
    expect(text()).toContain('Gönderim tamamlandı')
    expect(has('stop-question')).toBe(false)
    expect(has('stop-yes')).toBe(false)
  })
})

// Row 22 and path 12.
describe('a stop whose outcome is not what was asked for', () => {
  async function stopped(answer: Answer, read: Answer) {
    const server = stub(running)
    server.stop = () => {
      server.read = read
      return answer()
    }
    const shown = await page()
    await shown.click('stop')
    await shown.click('stop-yes')
    return { server, ...shown }
  }

  it.each([
    ['lost', lost],
    ['a 500', broken],
  ])('shows the stop if it was taken, without a message: answer %s', async (_, answer) => {
    const { alerts, text, has } = await stopped(answer, () => campaign(stopping))
    await pass(1000)
    expect(text()).toContain('Gönderim durduruluyor')
    expect(alerts()).toBe('')
    expect(has('stop')).toBe(false)
  })

  it.each([
    ['lost', lost],
    ['a 500', broken],
    ['a 409', conflict],
  ])('says so and offers it again if it was not taken: answer %s', async (_, answer) => {
    const { server, alerts, text, has, click } = await stopped(answer, () => campaign(running))
    // Not only until the next read: nobody would see it.
    for (const millis of [0, 1000, 4000]) {
      await pass(millis)
      expect(alerts()).not.toBe('')
      expect(text()).toContain('Gönderim sürüyor')
      expect(has('stop')).toBe(true)
    }
    server.stop = () => {
      server.read = () => campaign(stopping)
      return Response.json(stopping)
    }
    await click('stop')
    await click('stop-yes')
    expect(server.stops).toBe(2)
    expect(alerts()).toBe('')
    expect(text()).toContain('Gönderim durduruluyor')
  })

  it('drops the message once another tab has stopped it', async () => {
    const { server, alerts, text } = await stopped(lost, () => campaign(running))
    expect(alerts()).not.toBe('')
    server.read = () => campaign(stopping)
    await pass(1000)
    expect(alerts()).toBe('')
    expect(text()).toContain('Gönderim durduruluyor')
  })

  it('goes on reading when the read after it is lost too', async () => {
    const { server, alerts, text } = await stopped(lost, lost)
    expect(alerts()).not.toBe('')
    server.read = () => campaign(stopping)
    await pass(1000)
    expect(text()).toContain('Gönderim durduruluyor')
    expect(alerts()).toBe('')
  })

  it('says completed if it was over before the stop came', async () => {
    const done = progress({ sent: 5224, completed: true })
    const { alerts, text, has } = await stopped(() => Response.json(done), () => campaign(done))
    expect(text()).toContain('Gönderim tamamlandı')
    expect(text()).not.toContain('durdur')
    expect(alerts()).toBe('')
    expect(has('stop')).toBe(false)
  })

  it('is not undone by a read that was asked for before it', async () => {
    const server = stub(running)
    const { click, has, text } = await page()
    await click('stop')
    let old: (r: Response) => void = () => {}
    server.read = () => new Promise<Response>((resolve) => (old = resolve))
    await pass(1000)
    await click('stop-yes')
    old(campaign(running))
    await pass(0)
    expect(text()).toContain('Gönderim durduruluyor')
    expect(has('stop')).toBe(false)
  })

  it('shows a stop from another tab a second later', async () => {
    const server = stub(running)
    const { click, has, text } = await page()
    await click('stop')
    server.read = () => campaign(stopping)
    await pass(1000)
    expect(text()).toContain('Gönderim durduruluyor')
    expect(has('stop-question')).toBe(false)
    expect(server.stops).toBe(0)
  })
})

// Row 23.
describe('the progress of a stopped campaign', () => {
  const every = { sent: 1204, failed: 6, skipped: 7, uncertain: 8, cancelled: 3017, stopped: true }
  const words = ['1.204 gönderildi', '6 gönderilemedi', '7 izin olmadığı için atlandı', '8 belirsiz', '3.017 iptal edildi']

  it.each([
    ['being stopped', progress({ ...every, sending: 20 }), 'Gönderim durduruluyor', ['20 ', ...words]],
    ['stopped', progress({ ...every, completed: true }), 'Gönderim durduruldu', words],
    // The stop came as the last ones were answered: everybody was served.
    ['stopped too late', progress({ sent: 5, stopped: true, completed: true }), 'Gönderim tamamlandı', ['5 gönderildi']],
    ['stopped at once', progress({ cancelled: 5, stopped: true, completed: true }), 'Gönderim durduruldu', ['0 gönderildi', '5 iptal edildi']],
  ])('says what became of every message: %s', async (_, p, state, numbers) => {
    stub(p)
    const { text } = await page()
    expect(text()).toContain(state)
    for (const other of ['sürüyor', 'durduruluyor', 'durduruldu', 'tamamlandı']) {
      if (!state.includes(other)) expect(text()).not.toContain(other)
    }
    for (const n of numbers) expect(text()).toContain(n)
    if (p.completed) expect(text()).not.toContain('bekl')
  })

  it('is read until the last message is closed, and no longer', async () => {
    const server = stub(stopping)
    const { text } = await page()
    server.read = () => campaign(over)
    await pass(1000)
    expect(text()).toContain('Gönderim durduruldu')
    const reads = vi.mocked(fetch).mock.calls.length
    await pass(10_000)
    expect(vi.mocked(fetch).mock.calls.length).toBe(reads)
  })
})
