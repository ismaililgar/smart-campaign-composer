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
const button = (app: Page, name: string) => app.get(`button[data-test="${name}"]`)
const off = (app: Page, name: string) => (get(app, name).element as HTMLButtonElement).disabled
const value = (app: Page, name: string) => (get(app, name).element as HTMLInputElement).value
const url = '/api/campaigns/3/texts'
const alerts = (app: Page) =>
  app
    .findAll('[role="alert"]')
    .map((a) => a.text())
    .join(' | ')

async function editing(app: Page, sms = 'elle') {
  await button(app, 'edit').trigger('click')
  await get(app, 'edit-sms').setValue(sms)
}
async function save(app: Page) {
  await button(app, 'save').trigger('click')
  await settle()
}

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

// Row 17.
describe('editing the texts', () => {
  it('starts from the stored texts and saves them with the version', async () => {
    const { answers, sent } = stub()
    const app = await page()
    await button(app, 'edit').trigger('click')
    expect([value(app, 'edit-sms'), value(app, 'edit-subject'), value(app, 'edit-body')]).toEqual(Object.values(texts))
    const typed = { sms: 'elle SMS', subject: 'elle konu', body: 'elle\nmetin' }
    for (const [name, text] of Object.entries(typed)) await get(app, `edit-${name}`).setValue(text)
    answers[`PUT ${url}`] = () => {
      answers['GET /api/campaigns/3'] = json(campaign({ version: 4, content: content('ready', { ...typed, typed: true }) }))
      return Response.json({})
    }
    await save(app)
    expect(sent('PUT')).toEqual([{ url, body: { version: 3, ...typed } }])
    expect(find(app, 'edit-sms').exists()).toBe(false)
    expect(get(app, 'sms').text()).toBe('elle SMS')
    expect(off(app, 'approve')).toBe(false)
  })

  it('has only the texts of the channels that are on', async () => {
    const only = campaign({ channels: { sms: false, email: true } })
    const { sent } = stub({ 'GET /api/campaigns/3': json(only), [`PUT ${url}`]: json(only) })
    const app = await page()
    await button(app, 'edit').trigger('click')
    expect(find(app, 'edit-sms').exists()).toBe(false)
    await get(app, 'edit-subject').setValue('elle')
    await save(app)
    expect(sent('PUT')[0]!.body).toEqual({ version: 3, subject: 'elle', body: 'Gövde metni' })
  })

  it('is possible after a production that failed, not while one runs or after the approval', async () => {
    const at = async (more: Record<string, unknown>) => {
      stub({ 'GET /api/campaigns/3': json(campaign(more)) })
      const app = await page()
      const there = find(app, 'edit').exists() && !off(app, 'edit')
      app.unmount()
      return there
    }
    expect(await at({ content: content('failed', { ...none, problem: 'Bir sorun var.' }) })).toBe(true)
    expect(await at({ content: content('running') })).toBe(false)
    expect(await at({ approved: { approved_at: '2026-12-29T10:00:00Z', sms: 1, email: 1 } })).toBe(false)
  })

  it('closes the approval, the channels and the production until it is saved or given up', async () => {
    const { sent } = stub()
    const app = await page()
    const all = ['approve', 'produce', 'channel-sms', 'channel-email']
    await editing(app)
    expect(all.map((name) => off(app, name))).toEqual([true, true, true, true])
    expect(get(app, 'unsaved').text()).toContain('onaylanamaz')
    for (const name of all) (get(app, name).element as HTMLElement).click()
    await settle()
    await button(app, 'give-up').trigger('click')
    expect(all.map((name) => off(app, name))).toEqual([false, false, false, false])
    expect(find(app, 'unsaved').exists()).toBe(false)
    expect(get(app, 'sms').text()).toBe('SMS metni')
    expect([...sent('PUT'), ...sent('POST')]).toEqual([])
    await button(app, 'edit').trigger('click')
    expect(value(app, 'edit-sms')).toBe('SMS metni')
  })

  it('sends one save on a double click', async () => {
    const { sent, answers } = stub()
    answers[`PUT ${url}`] = () => new Promise(() => {})
    const app = await page()
    await editing(app)
    const target = button(app, 'save').element as HTMLElement
    target.click()
    target.click()
    await settle()
    expect(sent('PUT')).toHaveLength(1)
  })

  it('never saves over the text of another tab, and keeps what was typed', async () => {
    const { answers, sent } = stub({ [`PUT ${url}`]: json({ error: 'Kampanya bu arada değişti.' }, 409) })
    const app = await page()
    await editing(app, 'benim')
    const other = content('ready', { ...texts, sms: 'başkasının' })
    answers['GET /api/campaigns/3'] = json(campaign({ version: 5, content: other }))
    await save(app)
    expect(alerts(app)).toContain('Kampanya bu arada değişti.')
    expect(value(app, 'edit-sms')).toBe('benim')
    expect(get(app, 'sms').text()).toBe('başkasının')
    expect(get(app, 'conflict').text()).toContain('kaydedilemez')
    expect(off(app, 'save')).toBe(true)
    expect(off(app, 'approve')).toBe(true)
    ;(get(app, 'save').element as HTMLElement).click()
    await settle()
    expect(sent('PUT').map((put) => put.body.version)).toEqual([3])
    // Only a new start takes the new version.
    await button(app, 'give-up').trigger('click')
    await button(app, 'edit').trigger('click')
    expect(value(app, 'edit-sms')).toBe('başkasının')
    expect(find(app, 'conflict').exists()).toBe(false)
    await get(app, 'edit-sms').setValue('ikimizin')
    await save(app)
    expect(sent('PUT')[1]!.body).toEqual({ version: 5, ...texts, sms: 'ikimizin' })
  })

  it('keeps what was typed when the text is refused', async () => {
    const { sent } = stub({ [`PUT ${url}`]: json({ error: 'SMS: Metin boş.' }, 400) })
    const app = await page()
    await editing(app, ' ')
    await save(app)
    expect(alerts(app)).toContain('SMS: Metin boş.')
    expect(find(app, 'conflict').exists()).toBe(false)
    expect(off(app, 'save')).toBe(false)
    await get(app, 'edit-sms').setValue('dolu')
    await save(app)
    expect(sent('PUT')[1]!.body).toMatchObject({ version: 3, sms: 'dolu' })
  })

  it('ends when the answer was lost but the text is stored', async () => {
    const { answers } = stub()
    answers[`PUT ${url}`] = () => {
      answers['GET /api/campaigns/3'] = json(campaign({ version: 4, content: content('ready', { ...texts, sms: 'elle', typed: true }) }))
      return lost()
    }
    const app = await page()
    await editing(app)
    await save(app)
    expect(find(app, 'edit-sms').exists()).toBe(false)
    expect(get(app, 'sms').text()).toBe('elle')
    expect(alerts(app)).toBe('')
    expect(off(app, 'approve')).toBe(false)
  })

  it('sends the same again when nothing is known of the first save', async () => {
    const { answers, sent } = stub({ [`PUT ${url}`]: lost })
    const app = await page()
    const read = answers['GET /api/campaigns/3']!
    answers['GET /api/campaigns/3'] = lost
    await editing(app)
    await save(app)
    expect(value(app, 'edit-sms')).toBe('elle')
    expect(alerts(app)).not.toBe('')
    answers['GET /api/campaigns/3'] = read
    await save(app)
    expect(sent('PUT').map((put) => put.body)).toEqual(Array(2).fill({ version: 3, ...texts, sms: 'elle' }))
  })
})

// Row 17: S2.
describe('"Yeniden üret" after a text typed by hand', () => {
  const typed = campaign({ content: content('ready', { typed: true }) })

  it('asks first', async () => {
    const { sent } = stub({ 'GET /api/campaigns/3': json(typed), 'POST /api/campaigns/3/content': json({ id: 3 }, 202) })
    const app = await page()
    await button(app, 'produce').trigger('click')
    expect(sent('POST')).toEqual([])
    expect(get(app, 'produce-question').text()).toContain('Elle yazdığınız metin silinecek')
    await button(app, 'produce-no').trigger('click')
    expect(find(app, 'produce-question').exists()).toBe(false)
    expect(sent('POST')).toEqual([])
    await button(app, 'produce').trigger('click')
    await button(app, 'produce-yes').trigger('click')
    await settle()
    expect(sent('POST')).toEqual([{ url: '/api/campaigns/3/content', body: { version: 3 } }])
    expect(find(app, 'produce-question').exists()).toBe(false)
  })
})

// Row 18.
describe('counting characters', () => {
  it.each([
    ['ışğüöçİĞŞ', 9],
    ['🎉🎉 ❤️', 5],
    ['a'.repeat(161), 161],
    ['', 0],
  ])('of %s', async (text, n) => {
    stub()
    const app = await page()
    await editing(app, text)
    expect(get(app, 'count-sms').text()).toContain(`${n} / 160`)
    expect(get(app, 'count-subject').text()).toContain('10 / 80')
    expect(get(app, 'count-body').text()).toContain('11 / 2.000')
  })
})

// Rows 14 and 18.
describe('the preview', () => {
  const samples = [
    { name: 'Şehrazat <b>Gül</b>', sms: 'Merhaba Şehrazat', subject: 'Van için', body: 'Sayın <i>Er</i>,\nmerhaba' },
    { name: 'Ali Er', sms: 'ş'.repeat(161), subject: '', body: '' },
  ]

  it('shows what real recipients get, with the length', async () => {
    stub({ 'GET /api/campaigns/3/approval': json(preview({ samples, too_long: { sms: 1 } })) })
    const app = await page()
    const shown = app.findAll('[data-test="sample"]')
    expect(shown).toHaveLength(2)
    expect(shown[0]!.text()).toContain('Şehrazat <b>Gül</b>')
    expect(shown[0]!.text()).toContain('16 / 160')
    expect(shown[0]!.text()).toContain('8 / 80')
    expect(shown[0]!.element.textContent).toContain('Sayın <i>Er</i>,\nmerhaba')
    expect(shown[1]!.text()).toContain('161 / 160')
    expect(shown[1]!.text()).not.toContain('/ 80')
    expect(app.find('b').exists() || app.find('i').exists()).toBe(false)
    expect(off(app, 'approve')).toBe(true)
    expect(get(app, 'approval-closed').text()).toContain('SMS 1 kişi için sınırı aşıyor')
  })

  it('is not shown beside a text that is being edited', async () => {
    stub({ 'GET /api/campaigns/3/approval': json(preview({ samples })) })
    const app = await page()
    await editing(app)
    expect(find(app, 'sample').exists()).toBe(false)
  })
})

// Row 18.
describe('the segment', () => {
  it('cannot be edited, and the page says what to do instead', async () => {
    stub()
    const app = await page()
    const hint = get(app, 'segment-hint')
    expect(hint.text()).toContain('yeni bir kampanya')
    expect(hint.get('a').attributes('href')).toBe('/?from=3')
    expect(get(app, 'conditions').find('input, textarea, button').exists()).toBe(false)
  })
})
