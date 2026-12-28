import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })
const lost: Answer = () => Promise.reject(new TypeError('offline'))

const receipt = { approved_at: '2026-03-15T12:34:00+03:00', sms: 1234, email: 987 }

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
    content: {
      state: 'ready',
      problem: '',
      warnings: [],
      sms: 'SMS metni',
      subject: 'Konu metni',
      body: 'Gövde metni',
    },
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
    ...more,
  }
}

const numbers = (sms: number, email: number, everyone = false) => ({
  selected: { sms, email, total: Math.max(sms, email) },
  reachable: { sms: 3300, email: 2900, total: 4418 },
  everyone,
})

function stub(answers: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = {
    'GET /api/campaigns/3': json(campaign()),
    'GET /api/campaigns/3/recipients': json(numbers(1234, 987)),
    'GET /api/campaigns/3/approval': json(preview()),
    ...answers,
  }
  const fetch = vi.fn(async (url: string, init?: RequestInit) => {
    const answer = all[`${init?.method ?? 'GET'} ${url}`]
    return answer ? answer() : Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  const posts = () =>
    fetch.mock.calls
      .filter(([, init]) => init?.method === 'POST')
      .map(([url, init]) => ({ url, body: JSON.parse(String(init?.body)) }))
  return { fetch, answers: all, posts }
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

const find = (app: Page, name: string) => app.find(`[data-test="${name}"]`)
const approve = (app: Page) => app.find('button[data-test="approve"]')
const closed = (app: Page) =>
  !approve(app).exists() || (approve(app).element as HTMLButtonElement).disabled
const confirmBox = (app: Page) =>
  app.get('input[type="checkbox"][data-test="confirm-repeats"]')
const url = '/api/campaigns/3/approval'
const shown = { url, body: { version: 3, list: 'abc123', repeats: [] } }
const everyoneWarning = 'Dikkat: bu segment izni olan herkesi kapsıyor.'

afterEach(() => {
  vi.unstubAllGlobals()
})

// Row 56.
describe('what the button says', () => {
  it.each([
    [{ sms: true, email: true }, 'Onayla: 1.234 SMS, 987 e-posta'],
    [{ sms: true, email: false }, 'Onayla: 1.234 SMS'],
    [{ sms: false, email: true }, 'Onayla: 987 e-posta'],
  ])('names what will be sent with %o', async (channels, label) => {
    stub({ 'GET /api/campaigns/3': json(campaign({ channels })) })
    const app = await page()
    expect(approve(app).text()).toBe(label)
    expect(closed(app)).toBe(false)
    expect(find(app, 'approval-closed').exists()).toBe(false)
  })

  it.each([
    ['a text is too long', preview({ too_long: { sms: 3 } }), { sms: true, email: true }],
    ['the subject is too long', preview({ too_long: { subject: 1 } }), { sms: true, email: true }],
    ['the body is too long', preview({ too_long: { body: 1 } }), { sms: true, email: true }],
    ['nobody is reached', preview({ selected: { sms: 0, email: 0, total: 0 } }), { sms: true, email: true }],
    [
      'nobody is reached by the channel that is on',
      preview({ selected: { sms: 0, email: 5, total: 5 } }),
      { sms: true, email: false },
    ],
  ])('is closed with the reason when %s', async (_, approval, channels) => {
    const { posts } = stub({
      'GET /api/campaigns/3': json(campaign({ channels })),
      'GET /api/campaigns/3/approval': json(approval),
    })
    const app = await page()
    expect(closed(app)).toBe(true)
    const reason = app.get('[data-test="approval-closed"]').text()
    expect(reason.length).toBeGreaterThan(10)
    if (approve(app).exists()) await approve(app).trigger('click')
    expect(posts()).toEqual([])
  })

  it('tells too long apart from nobody', async () => {
    const reasons: string[] = []
    for (const approval of [
      preview({ too_long: { sms: 3 } }),
      preview({ selected: { sms: 0, email: 0, total: 0 } }),
    ]) {
      stub({ [`GET ${url}`]: json(approval) })
      const app = await page()
      reasons.push(app.get('[data-test="approval-closed"]').text())
      app.unmount()
    }
    expect(reasons[0]).not.toBe(reasons[1])
  })

  it('keeps the warning that everyone is covered', async () => {
    stub({
      'GET /api/campaigns/3/recipients': json(numbers(1234, 987, true)),
      'GET /api/campaigns/3/approval': json(preview({ everyone: true })),
    })
    const app = await page()
    expect(app.text()).toContain(everyoneWarning)
    expect(closed(app)).toBe(false)
  })
})

const repeat = (id: number, day: number) => ({
  id,
  approved_at: `2025-03-0${day}T10:00:00+03:00`,
  same_brief: true,
  same_rule: true,
})

// Row 57.
describe('a repeat', () => {
  it('names the other campaign and its time and asks for a confirmation', async () => {
    const { posts } = stub({
      [`GET ${url}`]: json(preview({ repeats: [repeat(27, 1)] })),
      [`POST ${url}`]: json(receipt),
    })
    const app = await page()
    const box = app.get('[data-test="repeats"]')
    expect(box.text()).toContain('27')
    expect(box.text()).toContain('2025')
    expect((confirmBox(app).element as HTMLInputElement).checked).toBe(false)
    expect(closed(app)).toBe(true)
    if (approve(app).exists()) await approve(app).trigger('click')
    expect(posts()).toEqual([])

    await confirmBox(app).setValue(true)
    expect(closed(app)).toBe(false)
    await approve(app).trigger('click')
    await flushPromises()
    expect(posts()).toEqual([{ url, body: { version: 3, list: 'abc123', repeats: [27] } }])
  })

  it('takes the confirmation back when there is a new repeat', async () => {
    const { answers, posts } = stub({ [`GET ${url}`]: json(preview({ repeats: [repeat(27, 1)] })) })
    answers[`POST ${url}`] = () => {
      answers[`GET ${url}`] = json(preview({ repeats: [repeat(27, 1), repeat(41, 2)] }))
      return Response.json({ error: 'Yeni bir tekrar var.' }, { status: 409 })
    }
    const app = await page()
    await confirmBox(app).setValue(true)
    await approve(app).trigger('click')
    await flushPromises()
    expect(app.get('[data-test="repeats"]').text()).toContain('41')
    expect((confirmBox(app).element as HTMLInputElement).checked).toBe(false)
    expect(closed(app)).toBe(true)
    expect(posts()).toHaveLength(1)

    await confirmBox(app).setValue(true)
    answers[`POST ${url}`] = json(receipt)
    await approve(app).trigger('click')
    await flushPromises()
    expect(posts()[1]?.body.repeats).toEqual([27, 41])
  })

  it('shows nothing of repeats when there is none', async () => {
    stub()
    const app = await page()
    expect(find(app, 'repeats').exists()).toBe(false)
    expect(find(app, 'confirm-repeats').exists()).toBe(false)
  })
})

// Row 58.
describe('approving', () => {
  it('sends the version and list that were shown, once on a double click', async () => {
    const { answers, posts } = stub()
    let release!: () => void
    answers[`POST ${url}`] = () =>
      new Promise((resolve) => {
        release = () => resolve(Response.json(receipt))
      })
    const app = await page()
    await approve(app).trigger('click')
    await approve(app).trigger('click')
    expect(posts()).toEqual([shown])
    answers['GET /api/campaigns/3'] = json(campaign({ approved: receipt }))
    release()
    await flushPromises()
    expect(posts()).toHaveLength(1)
    expect(find(app, 'receipt').exists()).toBe(true)
  })

  it('shows the new numbers when refused and approves nothing by itself', async () => {
    const { answers, posts } = stub()
    answers[`POST ${url}`] = () => {
      answers[`GET ${url}`] = json(
        preview({ selected: { sms: 1100, email: 900, total: 1300 }, list: 'other' }),
      )
      answers['GET /api/campaigns/3/recipients'] = json(numbers(1100, 900))
      return Response.json({ error: 'Alıcı listesi değişti.' }, { status: 409 })
    }
    const app = await page()
    await approve(app).trigger('click')
    await flushPromises()
    expect(app.findAll('[role="alert"]').map((a) => a.text()).join()).toContain('Alıcı listesi değişti.')
    expect(approve(app).text()).toBe('Onayla: 1.100 SMS, 900 e-posta')
    expect(closed(app)).toBe(false)
    expect(find(app, 'receipt').exists()).toBe(false)
    expect(posts()).toEqual([shown])

    answers[`POST ${url}`] = json(receipt)
    await approve(app).trigger('click')
    await flushPromises()
    expect(posts()[1]).toEqual({ url, body: { version: 3, list: 'other', repeats: [] } })
  })
})

// Row 59.
describe('an approval whose answer is lost', () => {
  it('shows the campaign as approved when it was', async () => {
    const { answers, posts } = stub()
    answers[`POST ${url}`] = () => {
      answers['GET /api/campaigns/3'] = json(campaign({ approved: receipt }))
      return lost()
    }
    const app = await page()
    await approve(app).trigger('click')
    await flushPromises()
    expect(find(app, 'receipt').text()).toContain('1.234')
    expect(approve(app).exists()).toBe(false)
    expect(posts()).toHaveLength(1)
  })

  it('can be approved again when it was not', async () => {
    const { answers, posts } = stub({ [`POST ${url}`]: lost })
    const app = await page()
    await approve(app).trigger('click')
    await flushPromises()
    expect(app.find('[role="alert"]').exists()).toBe(true)
    expect(find(app, 'receipt').exists()).toBe(false)
    expect(closed(app)).toBe(false)
    expect(posts()).toHaveLength(1)

    answers[`POST ${url}`] = json(receipt)
    answers['GET /api/campaigns/3'] = json(campaign({ approved: receipt }))
    await approve(app).trigger('click')
    await flushPromises()
    expect(posts()).toEqual([shown, shown])
    expect(find(app, 'receipt').exists()).toBe(true)
  })
})

// Row 60: the page as opened, also after a refresh.
describe('an approved campaign', () => {
  it.each([
    [{ sms: true, email: true }, receipt, ['1.234', '987']],
    [{ sms: false, email: true }, { ...receipt, sms: 0, email: 2345 }, ['2.345']],
  ])('shows the time and the numbers and takes no change, with %o', async (channels, approved, counts) => {
    stub({
      'GET /api/campaigns/3': json(campaign({ channels, approved })),
      [`GET ${url}`]: json({ error: 'Kampanya onaylandı.' }, 409),
    })
    const app = await page()
    const text = app.get('[data-test="receipt"]').text()
    for (const count of counts) expect(text).toContain(count)
    expect(text).toContain('2026')
    expect(app.text()).toContain('Gövde metni')
    for (const name of ['channel-sms', 'channel-email', 'produce', 'approve', 'confirm-repeats', 'approval-closed']) {
      expect(find(app, name).exists(), name).toBe(false)
    }
    expect(app.find('[role="alert"]').exists()).toBe(false)
  })
})

// Row 51: the earlier text can be approved after a failed or cut off production.
describe('approving the earlier text', () => {
  it.each(['failed', 'interrupted'])('is open when the content is %s', async (state) => {
    const content = { ...campaign().content, state, problem: state === 'failed' ? 'Bir sorun var.' : '' }
    const { posts } = stub({
      'GET /api/campaigns/3': json(campaign({ version: 5, content })),
      [`POST ${url}`]: json(receipt),
    })
    const app = await page()
    expect(app.text()).toContain('Önceki metin')
    expect(closed(app)).toBe(false)
    await approve(app).trigger('click')
    await flushPromises()
    expect(posts()).toEqual([{ url, body: { version: 5, list: 'abc123', repeats: [] } }])
  })
})
