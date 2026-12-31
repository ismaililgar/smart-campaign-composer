import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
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
const produce = (app: Page) => app.find('button[data-test="produce"]')
const approve = (app: Page) => app.find('button[data-test="approve"]')
const box = (app: Page, channel: string) =>
  app.get(`input[type="checkbox"][data-test="channel-${channel}"]`)
const checked = (app: Page, channel: string) => (box(app, channel).element as HTMLInputElement).checked
const disabled = (w: ReturnType<typeof produce>) => (w.element as HTMLButtonElement).disabled
const closed = (app: Page) => !approve(app).exists() || disabled(approve(app))
const alerts = (app: Page) =>
  app
    .findAll('[role="alert"]')
    .map((a) => a.text())
    .join(' | ')

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function expectTexts(app: Page, shown: typeof texts) {
  expect(get(app, 'sms').text()).toContain(shown.sms)
  expect(get(app, 'subject').text()).toContain(shown.subject)
  expect(get(app, 'body').text()).toContain(shown.body)
}

const noTexts = (app: Page) => {
  for (const text of Object.values(texts)) expect(app.text()).not.toContain(text)
}

// Row 51.
describe('every state of the content', () => {
  const problem = 'Metinde brief’te olmayan bir sayı var: %90.'

  it.each([
    ['none', none, 'İçerik üret', ''],
    ['ready', texts, 'Yeniden üret', ''],
    ['failed without a text', none, 'Yeniden üret', ''],
    ['failed with an earlier text', texts, 'Yeniden üret', 'Önceki metin'],
    ['interrupted without a text', none, 'İçerik üret', ''],
    ['interrupted with an earlier text', texts, 'Yeniden üret', 'Önceki metin'],
  ])('%s', async (name, shown, button, earlier) => {
    const state = name.split(' ')[0]!
    const failed = state === 'failed'
    stub({
      'GET /api/campaigns/3': json(
        campaign({ content: content(state, { ...shown, problem: failed ? problem : '' }) }),
      ),
    })
    const app = await page()
    if (shown === texts) expectTexts(app, texts)
    else noTexts(app)
    expect(produce(app).text()).toBe(button)
    expect(disabled(produce(app))).toBe(false)
    expect(app.text().includes('Önceki metin')).toBe(earlier !== '')
    expect(app.text()).not.toContain('etin hazırlanıyor')
    if (failed) {
      const alert = get(app, 'content-problem')
      expect(alert.attributes('role')).toBe('alert')
      expect(alert.text()).toContain(problem)
    } else {
      expect(find(app, 'content-problem').exists()).toBe(false)
    }
  })

  it.each([
    ['running without a text', none, 'Metin hazırlanıyor…'],
    ['running with an earlier text', texts, 'Yeni metin hazırlanıyor…'],
  ])('%s', async (_, shown, said) => {
    vi.useFakeTimers()
    const { answers, reads } = stub({
      'GET /api/campaigns/3': json(campaign({ content: content('running', shown) })),
    })
    const app = await page()
    expect(app.text()).toContain(said)
    expect(app.text().includes('Önceki metin')).toBe(shown === texts)
    if (shown === texts) expectTexts(app, texts)
    else expect(app.text()).not.toContain('Yeni metin hazırlanıyor')
    expect(disabled(produce(app))).toBe(true)
    expect(closed(app)).toBe(true)
    expect(reads('/api/campaigns/3/approval')).toBe(0)

    // It goes on asking until the text is there.
    const newer = { sms: 'yeni SMS', subject: 'yeni konu', body: 'yeni gövde' }
    answers['GET /api/campaigns/3'] = json(campaign({ version: 4, content: content('ready', newer) }))
    await vi.advanceTimersByTimeAsync(2500)
    expectTexts(app, newer)
    expect(app.text()).not.toContain('etin hazırlanıyor')
    expect(app.text()).not.toContain('Önceki metin')
    expect(disabled(produce(app))).toBe(false)
    expect(closed(app)).toBe(false)
    const after = reads()
    await vi.advanceTimersByTimeAsync(10_000)
    expect(reads()).toBe(after)
    app.unmount()
  })
})

// Row 52.
describe('producing the content again', () => {
  it('sends one request with the version on a double click', async () => {
    const { sent, answers } = stub()
    let release!: () => void
    answers['POST /api/campaigns/3/content'] = () =>
      new Promise((resolve) => {
        release = () => resolve(Response.json({ id: 3 }, { status: 202 }))
      })
    const app = await page()
    await produce(app).trigger('click')
    await produce(app).trigger('click')
    expect(sent('POST')).toEqual([{ url: '/api/campaigns/3/content', body: { version: 3 } }])
    answers['GET /api/campaigns/3'] = json(campaign({ version: 4, content: content('running') }))
    vi.useFakeTimers()
    release()
    await settle()
    expect(app.text()).toContain('Yeni metin hazırlanıyor…')
    expect(sent('POST')).toHaveLength(1)
    app.unmount()
  })

  it.each([
    ['the answer is lost', lost, ''],
    ['it is refused', json({ error: 'Kampanya değişti.' }, 409), 'Kampanya değişti.'],
  ])('shows what is stored when %s', async (_, answer, message) => {
    const { sent, answers, reads } = stub({ 'POST /api/campaigns/3/content': answer })
    const app = await page()
    const stored = { sms: 'kayıtlı SMS', subject: 'kayıtlı konu', body: 'kayıtlı gövde' }
    answers['GET /api/campaigns/3'] = json(campaign({ version: 5, content: content('ready', stored) }))
    const before = reads()
    await produce(app).trigger('click')
    await settle()
    expect(reads()).toBeGreaterThan(before)
    expectTexts(app, stored)
    expect(app.find('[role="alert"]').exists()).toBe(true)
    expect(alerts(app)).toContain(message)
    expect(sent('POST')).toHaveLength(1)
    expect(disabled(produce(app))).toBe(false)
  })
})

// Row 53.
describe('HTML and line breaks in the texts', () => {
  const html = '<img src=x onerror="alert(1)"><b>kalın</b><script>alert(2)</script>'

  it('shows them as text', async () => {
    const shown = { sms: `sms ${html}`, subject: `konu ${html}`, body: `${html}\nikinci satır\n\nüçüncü` }
    stub({ 'GET /api/campaigns/3': json(campaign({ content: content('ready', shown) })) })
    const app = await page()
    expectTexts(app, { sms: shown.sms, subject: shown.subject, body: html })
    expect(get(app, 'body').element.textContent).toContain('\nikinci satır\n\nüçüncü')
    for (const element of ['img', 'b', 'script']) expect(app.find(element).exists(), element).toBe(false)
  })
})

// Row 54.
describe('the channel switches', () => {
  const smsOff = campaign({ version: 4, channels: { sms: false, email: true } })

  it('are as stored, also after a refresh', async () => {
    for (const [sms, email] of [
      [true, true],
      [false, true],
      [true, false],
    ]) {
      stub({ 'GET /api/campaigns/3': json(campaign({ channels: { sms, email } })) })
      const app = await page()
      expect([checked(app, 'sms'), checked(app, 'email')]).toEqual([sms, email])
      app.unmount()
    }
  })

  it('save the choice and keep approval closed while saving', async () => {
    const { answers, sent } = stub()
    let release!: () => void
    answers['PUT /api/campaigns/3/channels'] = () =>
      new Promise((resolve) => {
        release = () => resolve(Response.json(smsOff))
      })
    const app = await page()
    expect(closed(app)).toBe(false)
    await box(app, 'sms').setValue(false)
    expect(sent('PUT')).toEqual([
      { url: '/api/campaigns/3/channels', body: { version: 3, sms: false, email: true } },
    ])
    expect(closed(app)).toBe(true)
    answers['GET /api/campaigns/3'] = json(smsOff)
    answers['GET /api/campaigns/3/approval'] = json(preview({ list: 'email only' }))
    release()
    await settle()
    expect([checked(app, 'sms'), checked(app, 'email')]).toEqual([false, true])
    expect(approve(app).text()).toBe('Onayla: 987 e-posta')
    expect(closed(app)).toBe(false)
  })

  it.each([
    ['refused', json({ error: 'Kampanya değişti.' }, 409)],
    ['lost', lost],
  ])('show what is stored when the save is %s', async (_, answer) => {
    const { reads } = stub({ 'PUT /api/campaigns/3/channels': answer })
    const app = await page()
    const before = reads()
    await box(app, 'sms').setValue(false)
    await settle()
    expect(reads()).toBeGreaterThan(before)
    expect([checked(app, 'sms'), checked(app, 'email')]).toEqual([true, true])
    expect(app.find('[role="alert"]').exists()).toBe(true)
  })

  it('show what is stored when both are turned off', async () => {
    const only = campaign({ version: 4, channels: { sms: false, email: true } })
    const { sent } = stub({
      'GET /api/campaigns/3': json(only),
      'PUT /api/campaigns/3/channels': json({ error: 'En az bir kanal açık olmalı.' }, 409),
    })
    const app = await page()
    await box(app, 'email').setValue(false)
    await settle()
    // The page may refuse by itself; if it asks, the server refuses.
    for (const put of sent('PUT')) expect(put.body).toEqual({ version: 4, sms: false, email: false })
    expect([checked(app, 'sms'), checked(app, 'email')]).toEqual([false, true])
  })
})

// Row 55: the sentences come from the server.
describe('warnings and problems', () => {
  it('shows each warning as a sentence', async () => {
    const warnings = [
      'Metindeki 30 sayısı brief’te yalnızca hedef kitle için geçiyor.',
      'Brief’te olmayan bir vaat var: ücretsiz.',
      'Brief’teki shop.com bağlantısı SMS’te yok.',
    ]
    stub({ 'GET /api/campaigns/3': json(campaign({ content: content('ready', { warnings }) })) })
    const app = await page()
    expect(app.findAll('[data-test="warnings"] li').map((li) => li.text())).toEqual(warnings)
  })

  it('shows a problem as it is, as text', async () => {
    const problem = 'Brief’te olmayan bir bağlantı var: <b>evil.xyz</b>.'
    stub({
      'GET /api/campaigns/3': json(campaign({ content: content('failed', { ...none, problem }) })),
    })
    const app = await page()
    expect(get(app, 'content-problem').text()).toContain(problem)
    expect(app.find('b').exists()).toBe(false)
  })

  it('shows nothing of content where the campaign has none', async () => {
    const plain = campaign()
    for (const key of ['version', 'channels', 'content'] as const) delete (plain as Record<string, unknown>)[key]
    const { reads } = stub({ 'GET /api/campaigns/3': json(plain) })
    const app = await page()
    for (const name of ['sms', 'content-problem', 'warnings', 'produce', 'channel-sms', 'approve', 'receipt']) {
      expect(find(app, name).exists(), name).toBe(false)
    }
    expect(reads('/api/campaigns/3/approval')).toBe(0)
  })
})

// The segment is stored a moment before its text begins. A page that reads in
// between has to read again.
describe('a page that reads between the segment and its text', () => {
  const gap = json(campaign({ content: content('none', none) }))

  it('shows the text after the answer to a question', async () => {
    vi.useFakeTimers()
    const s = stub({
      'GET /api/campaigns/3': json(
        campaign({
          state: 'question',
          conditions: undefined,
          content: undefined,
          questions: { round: 1, items: [{ text: 'Hangisi?', options: ['Bir', 'İki'] }] },
        }),
      ),
      'POST /api/campaigns/3/answers': json({ id: 3 }, 202),
    })
    const app = await page()
    s.answers['GET /api/campaigns/3'] = gap
    await app.get('input[type="radio"]').setValue()
    await get(app, 'questions').trigger('submit')
    await settle()
    noTexts(app)

    s.answers['GET /api/campaigns/3'] = json(campaign())
    await vi.advanceTimersByTimeAsync(1000)
    expectTexts(app, texts)
  })

  it('shows the text when it is opened just then', async () => {
    vi.useFakeTimers()
    const s = stub({ 'GET /api/campaigns/3': gap })
    const app = await page()
    noTexts(app)

    s.answers['GET /api/campaigns/3'] = json(campaign())
    await vi.advanceTimersByTimeAsync(1000)
    expectTexts(app, texts)
  })

  it('shows the text though several reads found none', async () => {
    vi.useFakeTimers()
    const s = stub({ 'GET /api/campaigns/3': gap })
    const app = await page()
    await vi.advanceTimersByTimeAsync(5000)
    noTexts(app)

    s.answers['GET /api/campaigns/3'] = json(campaign())
    await vi.advanceTimersByTimeAsync(1000)
    expectTexts(app, texts)
  })

  it('does not go on reading if no text begins', async () => {
    vi.useFakeTimers()
    const s = stub({ 'GET /api/campaigns/3': gap })
    await page()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(s.reads()).toBeLessThanOrEqual(11)
  })
})
