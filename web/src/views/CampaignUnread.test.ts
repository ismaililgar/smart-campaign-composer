import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })
const never: Answer = () => new Promise<Response>(() => {})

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
    content: { state: 'ready', problem: '', warnings: [], sms: 'SMS', subject: 'Konu', body: 'Gövde' },
    ...more,
  }
}

const reachable = { sms: 3300, email: 2900, total: 4418 }
const url = '/api/campaigns/3/approval'

function stub() {
  const answers: Record<string, Answer> = {
    'GET /api/campaigns/3': json(campaign()),
    // Other numbers than the approval's, so that the two cannot be mistaken.
    'GET /api/campaigns/3/recipients': json({
      selected: { sms: 11, email: 22, total: 33 },
      reachable,
      everyone: false,
    }),
    [`GET ${url}`]: json({
      selected: { sms: 1234, email: 987, total: 1500 },
      reachable,
      everyone: false,
      list: 'abc123',
      too_long: {},
      repeats: [],
    }),
  }
  const fetch = vi.fn(async (u: string, init?: RequestInit) => {
    const answer = answers[`${init?.method ?? 'GET'} ${u}`]
    return answer ? answer() : Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  const sent = () => fetch.mock.calls.filter(([, init]) => init?.method).map(([u]) => u)
  return { answers, sent }
}

async function page() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { attachTo: document.body, global: { plugins: [router] } })
  await flushPromises()
  return app
}

type Page = Awaited<ReturnType<typeof page>>

const element = (app: Page, name: string) => app.get(`[data-test="${name}"]`).element as HTMLElement

afterEach(() => {
  vi.unstubAllGlobals()
})

// Rows 52, 54 and 58: the second click comes before the page is drawn again,
// so a disabled attribute does not stop it.
describe('a second click at once', () => {
  it.each([
    ['produce', 'POST /api/campaigns/3/content'],
    ['approve', `POST ${url}`],
    ['channel-sms', 'PUT /api/campaigns/3/channels'],
    ['channel-email', 'PUT /api/campaigns/3/channels'],
  ])('on %s sends one request', async (name, request) => {
    const { answers, sent } = stub()
    answers[request] = never
    const app = await page()
    const target = element(app, name)
    target.click()
    target.click()
    await flushPromises()
    expect(sent()).toEqual([request.split(' ')[1]])
    app.unmount()
  })
})

// Rows 52, 54 and 56.
describe('an approval that cannot be read after a change', () => {
  const failures: [string, Answer, string][] = [
    ['an error', json({ error: 'Sunucu hatası.' }, 500), 'Sunucu hatası.'],
    ['no answer', () => Promise.reject(new TypeError('offline')), ''],
  ]
  const changes: [string, string, Record<string, unknown>][] = [
    ['produce', 'POST /api/campaigns/3/content', { version: 4 }],
    ['channel-sms', 'PUT /api/campaigns/3/channels', { version: 4, channels: { sms: false, email: true } }],
  ]

  describe.each(changes)('by %s', (name, request, changed) => {
    it.each(failures)('with %s shows no earlier numbers', async (_, failure, message) => {
      const { answers } = stub()
      answers[request] = () => {
        answers['GET /api/campaigns/3'] = json(campaign(changed))
        answers[`GET ${url}`] = failure
        return Response.json(campaign(changed), { status: request.startsWith('POST') ? 202 : 200 })
      }
      const app = await page()
      expect(app.get('button[data-test="approve"]').text()).toBe('Onayla: 1.234 SMS, 987 e-posta')
      element(app, name).click()
      await flushPromises()

      expect(app.find('button[data-test="approve"]').exists()).toBe(false)
      expect(app.text()).not.toContain('1.234')
      expect(app.text()).not.toContain('987')
      const alerts = app.findAll('[role="alert"]').map((a) => a.text())
      expect(alerts.length).toBeGreaterThan(0)
      expect(alerts.join(' ')).toContain(message)
      app.unmount()
    })
  })
})
