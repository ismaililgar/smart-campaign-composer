import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })

const examples = ['Birinci örnek brief', 'İkinci örnek brief']
const advice = "Brief'i değiştirip yeni bir kampanya oluşturun."

function campaign(state: string, more: Record<string, unknown> = {}) {
  return {
    id: 3,
    brief: 'İzmir <img src=x> brief',
    state,
    state_text: `Durum: ${state}`,
    message: '',
    can_retry: state !== 'preparing' && state !== 'ready',
    ...more,
  }
}

const conditions = {
  text: 'Tümü sağlanmalı',
  children: [
    { text: 'Şehir: İzmir' },
    { text: 'En az biri sağlanmalı', children: [{ text: 'Son 30 günde alışveriş yaptı' }] },
  ],
}

function counts(selected: number, reachable: number, everyone = false) {
  return {
    selected: { sms: Math.min(selected, 3000), email: Math.min(selected, 2500), total: selected },
    reachable: { sms: 3300, email: 2900, total: reachable },
    everyone,
  }
}

function stub(answers: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = {
    'GET /api/llm': json({ mock: true, examples }),
    'GET /api/campaigns/3': json(campaign('ready', { conditions })),
    'GET /api/campaigns/3/recipients': json(counts(1087, 4418)),
    ...answers,
  }
  const fetch = vi.fn(async (url: string, init?: RequestInit) => {
    const answer = all[`${init?.method ?? 'GET'} ${url}`]
    return answer ? answer() : Response.json({ error: 'Böyle bir kampanya yok.' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  return { fetch, answers: all }
}

async function page(path = '/campaigns/3') {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push(path)
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await settle()
  return app
}

// settle lets the answers arrive, with real or fake timers.
async function settle() {
  if (vi.isFakeTimers()) await vi.advanceTimersByTimeAsync(0)
  else await flushPromises()
}

type Page = Awaited<ReturnType<typeof page>>

const retryButton = (app: Page) => app.findAll('button').find((b) => b.text() === 'Tekrar dene')

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

// Test 36.
describe('campaign page', () => {
  it('shows the brief as text and the state', async () => {
    stub()
    const app = await page()
    expect(app.text()).toContain('İzmir <img src=x> brief')
    expect(app.find('img').exists()).toBe(false)
    expect(app.text()).toContain('Durum: ready')
    expect(app.find('a[href="/"]').exists()).toBe(true)
  })

  it('shows the conditions, nested, with the selected and reachable numbers', async () => {
    stub()
    const app = await page()
    const tree = app.get('[data-test="conditions"]')
    expect(tree.text()).toContain('Tümü sağlanmalı')
    expect(tree.get('ul ul').text()).toContain('Şehir: İzmir')
    expect(tree.get('ul ul ul').text()).toContain('Son 30 günde alışveriş yaptı')
    const rows = app.findAll('table tr').map((r) => r.findAll('th, td').map((c) => c.text()))
    expect(rows).toContainEqual(['', 'SMS', 'E-posta', 'Farklı kişi'])
    expect(rows).toContainEqual(['Seçilen kişi', '1.087', '1.087', '1.087'])
    expect(rows).toContainEqual(['Ulaşılabilir kişi', '3.300', '2.900', '4.418'])
    expect(app.text()).toContain('İki kanaldan da mesaj alacak kişi bir kez sayılır.')
    expect(retryButton(app)).toBeUndefined()
  })

  it('keeps the conditions when the people cannot be counted', async () => {
    stub({ 'GET /api/campaigns/3/recipients': json({ error: 'Kişi sayısı hesaplanamadı.' }, 500) })
    const app = await page()
    expect(app.get('[role="alert"]').text()).toContain('Kişi sayısı hesaplanamadı.')
    expect(app.get('[data-test="conditions"]').text()).toContain('Şehir: İzmir')
    expect(app.find('table').exists()).toBe(false)
    expect(app.text()).not.toContain('0 kişi')
  })

  it.each([
    ['question', 'Alışveriş yapmayan ile hangisini kastediyorsunuz?', true, false],
    ['unsupported', 'Cinsiyet desteklenmiyor.', true, false],
    ['not_recognized', "Mock LLM bu brief'i anlayamadı.", true, true],
    ['failed', 'Segment hazırlanamadı.', false, false],
    ['interrupted', 'Hazırlık yarıda kaldı.', false, false],
  ])('shows what %s means and offers to try again', async (state, message, advises, shows) => {
    const { fetch } = stub({ 'GET /api/campaigns/3': json(campaign(state, { message })) })
    const app = await page()
    expect(app.text()).toContain(`Durum: ${state}`)
    expect(app.text()).toContain(message)
    expect(app.text().includes(advice)).toBe(advises)
    for (const example of examples) expect(app.text().includes(example)).toBe(shows)
    expect(retryButton(app)).toBeDefined()
    expect(app.find('[data-test="conditions"]').exists()).toBe(false)
    expect(fetch.mock.calls.map(([url]) => url)).not.toContain('/api/campaigns/3/recipients')
  })

  it('shows that it is preparing, without offering to try again', async () => {
    stub({ 'GET /api/campaigns/3': json(campaign('preparing')) })
    const app = await page()
    expect(app.text()).toContain('Segment hazırlanıyor')
    expect(retryButton(app)).toBeUndefined()
    app.unmount()
  })

  it('tries again and shows the new result', async () => {
    const { fetch, answers } = stub({ 'GET /api/campaigns/3': json(campaign('failed')) })
    answers['POST /api/campaigns/3/segment'] = () => {
      answers['GET /api/campaigns/3'] = json(campaign('ready', { conditions }))
      return Response.json({ id: 3 }, { status: 202 })
    }
    const app = await page()
    expect(retryButton(app)).toBeDefined()
    await retryButton(app)!.trigger('click')
    await flushPromises()
    expect(fetch.mock.calls.filter(([, init]) => init?.method === 'POST')).toHaveLength(1)
    expect(app.get('[data-test="conditions"]').text()).toContain('Şehir: İzmir')
    expect(app.text()).toContain('1.087')
    expect(retryButton(app)).toBeUndefined()
  })

  it('shows why it cannot try again', async () => {
    stub({
      'GET /api/campaigns/3': json(campaign('failed')),
      'POST /api/campaigns/3/segment': json({ error: 'Bu kampanya şu anda yeniden denenemez.' }, 409),
    })
    const app = await page()
    expect(retryButton(app)).toBeDefined()
    await retryButton(app)!.trigger('click')
    await flushPromises()
    expect(app.get('[role="alert"]').text()).toContain('Bu kampanya şu anda yeniden denenemez.')
  })

  it.each([
    ['there is no such campaign', 404, 'Böyle bir kampanya yok.'],
    ['its rule is damaged', 500, 'Kampanyanın kayıtlı segmenti okunamadı.'],
  ])('says so when %s', async (_, status, message) => {
    stub({ 'GET /api/campaigns/3': json({ error: message }, status) })
    const app = await page()
    expect(app.get('[role="alert"]').text()).toContain(message)
    expect(app.find('table').exists()).toBe(false)
  })
})

// Test 37.
describe('who the segment covers', () => {
  const everyoneWarning = 'Dikkat: bu segment izni olan herkesi kapsıyor.'
  const nobody = 'Bu segmente uyan 0 kişi var.'

  it.each([
    ['by its mark', { text: 'Herkes' }, counts(4418, 4418, true)],
    ['by its result', conditions, counts(4418, 4418, true)],
  ])('warns prominently of everyone %s', async (_, shown, numbers) => {
    stub({
      'GET /api/campaigns/3': json(campaign('ready', { conditions: shown })),
      'GET /api/campaigns/3/recipients': json(numbers),
    })
    const app = await page()
    expect(app.get('[role="alert"]').text()).toContain(everyoneWarning)
    expect(app.text()).toContain('Seçilen kişi')
    expect(app.text()).toContain('Ulaşılabilir kişi')
    expect(app.text()).not.toContain(nobody)
  })

  it('does not warn when almost everyone is covered', async () => {
    stub({ 'GET /api/campaigns/3/recipients': json(counts(4417, 4418)) })
    const app = await page()
    expect(app.find('[role="alert"]').exists()).toBe(false)
    expect(app.text()).not.toContain(everyoneWarning)
    expect(app.text()).toContain('4.417')
    expect(app.text()).toContain('4.418')
  })

  it('says clearly that nobody is covered and what to do', async () => {
    stub({ 'GET /api/campaigns/3/recipients': json(counts(0, 4418)) })
    const app = await page()
    expect(app.text()).toContain(nobody)
    expect(app.text()).toContain(advice)
    expect(app.text()).not.toContain(everyoneWarning)
  })
})

// Test 38.
describe('a campaign opened while it is prepared', () => {
  const reads = (fetch: ReturnType<typeof stub>['fetch']) =>
    fetch.mock.calls.filter(([url]) => url === '/api/campaigns/3').length

  it('refreshes itself until there is a result', async () => {
    vi.useFakeTimers()
    const { fetch, answers } = stub({ 'GET /api/campaigns/3': json(campaign('preparing')) })
    const app = await page()
    await vi.advanceTimersByTimeAsync(3000)
    expect(reads(fetch)).toBeGreaterThanOrEqual(3)
    expect(app.text()).toContain('Segment hazırlanıyor')

    // One answer is lost on the way; the page goes on asking.
    answers['GET /api/campaigns/3'] = () => Promise.reject(new TypeError('offline'))
    await vi.advanceTimersByTimeAsync(2000)
    expect(app.get('[role="alert"]').text()).toContain('Kampanya alınamadı.')

    answers['GET /api/campaigns/3'] = json(campaign('ready', { conditions }))
    await vi.advanceTimersByTimeAsync(2000)
    expect(app.get('[data-test="conditions"]').text()).toContain('Şehir: İzmir')
    expect(app.text()).toContain('1.087')
    expect(app.find('[role="alert"]').exists()).toBe(false)

    const after = reads(fetch)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(reads(fetch)).toBe(after)
  })

  it('stops asking when the page is left', async () => {
    vi.useFakeTimers()
    const { fetch } = stub({ 'GET /api/campaigns/3': json(campaign('preparing')) })
    const app = await page()
    await vi.advanceTimersByTimeAsync(2000)
    app.unmount()
    const after = reads(fetch)
    expect(after).toBeGreaterThanOrEqual(2)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(reads(fetch)).toBe(after)
  })
})

// Test 36: the router goes from one campaign to another, as with the history of
// the browser.
describe('going from one campaign page to another', () => {
  const other = campaign('ready', {
    id: 4,
    brief: 'Ankara brief',
    conditions: { text: 'Tümü sağlanmalı', children: [{ text: 'Şehir: Ankara' }] },
  })
  const answers = {
    'GET /api/campaigns/4': json(other),
    'GET /api/campaigns/4/recipients': json(counts(269, 4418)),
  }

  async function open() {
    const router = createRouter({ history: createMemoryHistory(), routes })
    router.push('/campaigns/3')
    await router.isReady()
    const app = mount(App, { global: { plugins: [router] } })
    await settle()
    return { app, router }
  }

  it('shows the other campaign and nothing of the first', async () => {
    stub(answers)
    const { app, router } = await open()
    expect(app.text()).toContain('1.087')

    await router.push('/campaigns/4')
    await settle()
    expect(app.text()).toContain('Ankara brief')
    expect(app.get('[data-test="conditions"]').text()).toContain('Şehir: Ankara')
    expect(app.text()).toContain('269')
    expect(app.text()).not.toContain('İzmir')
    expect(app.text()).not.toContain('1.087')
  })

  it('stops asking for the first, which was still being prepared', async () => {
    vi.useFakeTimers()
    const { fetch } = stub({ ...answers, 'GET /api/campaigns/3': json(campaign('preparing')) })
    const { app, router } = await open()
    const reads = () => fetch.mock.calls.filter(([url]) => url === '/api/campaigns/3').length

    await router.push('/campaigns/4')
    await settle()
    const after = reads()
    await vi.advanceTimersByTimeAsync(10_000)
    expect(reads()).toBe(after)
    expect(app.text()).toContain('Ankara brief')
    app.unmount()
  })
})

// Row 43: what comes from the LLM or the rule is text, never markup.
describe('HTML in what the campaign page is given', () => {
  const html = '<img src=x onerror="alert(1)"><b>kalın</b><script>alert(2)</script><a href="javascript:alert(3)">tıkla</a>'
  const noElement = (app: Page) => {
    for (const element of ['img', 'b', 'script', 'a[href^="javascript"]']) {
      expect(app.find(element).exists(), element).toBe(false)
    }
  }

  it.each([
    ['a question', 'question'],
    ['a reason', 'unsupported'],
  ])('shows %s as text', async (_, state) => {
    stub({ 'GET /api/campaigns/3': json(campaign(state, { message: html })) })
    const app = await page()
    expect(app.text()).toContain(html)
    noElement(app)
  })

  it('shows the text of a group and of a condition as text', async () => {
    const tree = {
      text: `grup ${html}`,
      children: [{ text: `koşul ${html}` }, { text: 'İç grup', children: [{ text: `iç koşul ${html}` }] }],
    }
    stub({ 'GET /api/campaigns/3': json(campaign('ready', { conditions: tree })) })
    const app = await page()
    const shown = app.get('[data-test="conditions"]').text()
    for (const text of [`grup ${html}`, `koşul ${html}`, `iç koşul ${html}`]) expect(shown).toContain(text)
    noElement(app)
  })
})
