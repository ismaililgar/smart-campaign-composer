import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

const receipt = { approved_at: '2026-03-15T12:34:00+03:00', sms: 1234, email: 987 }

// The people of today, who are not those of the approval.
const today = {
  selected: { sms: 4321, email: 3210, total: 4400 },
  reachable: { sms: 4555, email: 4111, total: 4777 },
  everyone: false,
}
const todays = ['4.321', '3.210', '4.400', '4.555', '4.111', '4.777']

function campaign(state: string, more: Record<string, unknown> = {}) {
  return {
    id: 3,
    brief: 'bir brief',
    state: 'ready',
    state_text: 'Hazır',
    message: '',
    can_retry: false,
    conditions: { text: 'Herkes' },
    version: 5,
    channels: { sms: true, email: true },
    content: {
      state,
      problem: state === 'failed' ? 'Son üretimde bir sorun var.' : '',
      warnings: [],
      sms: 'SMS metni',
      subject: 'Konu metni',
      body: 'Gövde metni',
    },
    ...more,
  }
}

function stub(state: string, approved: boolean) {
  let done = approved
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      switch (`${init?.method ?? 'GET'} ${url}`) {
        case 'GET /api/campaigns/3':
          return Response.json(campaign(state, done ? { approved: receipt } : {}))
        case 'GET /api/campaigns/3/recipients':
          return Response.json(today)
        case 'GET /api/campaigns/3/approval':
          return done
            ? Response.json({ error: 'Kampanya onaylandı.' }, { status: 409 })
            : Response.json({ ...today, list: 'abc', too_long: {}, repeats: [] })
        case 'POST /api/campaigns/3/approval':
          done = true
          return Response.json(receipt)
        default:
          return Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
      }
    }),
  )
}

async function page() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await flushPromises()
  return app
}

type Page = Awaited<ReturnType<typeof page>>

function asItWasApproved(app: Page) {
  const shown = app.get('[data-test="receipt"]').text()
  expect(shown).toContain('1.234')
  expect(shown).toContain('987')
  for (const number of todays) expect(app.text()).not.toContain(number)
  expect(app.text()).not.toContain('Seçilen kişi')
  expect(app.text()).not.toContain('Ulaşılabilir kişi')
  expect(app.text()).toContain('Gövde metni')
  expect(app.text()).not.toContain('Önceki metin')
  expect(app.text()).not.toContain('Son üretimde bir sorun var.')
  expect(app.find('[data-test="content-problem"]').exists()).toBe(false)
}

afterEach(() => {
  vi.unstubAllGlobals()
})

// Row 60.
describe('an approved campaign is shown as it was approved', () => {
  it.each(['ready', 'failed', 'interrupted'])('when opened, the last production %s', async (state) => {
    stub(state, true)
    asItWasApproved(await page())
  })

  it.each(['ready', 'failed', 'interrupted'])(
    'right after the approval, the last production %s',
    async (state) => {
      stub(state, false)
      const app = await page()
      await app.get('button[data-test="approve"]').trigger('click')
      await flushPromises()
      asItWasApproved(app)
    },
  )
})
