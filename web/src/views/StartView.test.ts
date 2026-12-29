import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })

const llm = { mock: true, examples: ['Birinci örnek brief', 'İkinci örnek brief'] }

// stub answers each "METHOD path" with its answer, a new response every time.
function stub(answers: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = {
    'GET /api/people/count': json({ count: 5000 }),
    'GET /api/llm': json(llm),
    'GET /api/campaigns': json({ campaigns: [] }),
    'GET /api/campaigns/7': json({
      id: 7, brief: 'yeni brief', state: 'preparing', state_text: 'Hazırlanıyor', message: '', can_retry: false,
    }),
    ...answers,
  }
  const fetch = vi.fn(async (url: string, init?: RequestInit) => {
    const answer = all[`${init?.method ?? 'GET'} ${url}`]
    return answer ? answer() : Response.json({ error: 'yok' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}

async function start() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await flushPromises()
  return { app, router }
}

afterEach(() => vi.unstubAllGlobals())

// Test 35.
describe('start page', () => {
  it('lists the campaigns with their states and links', async () => {
    stub({
      'GET /api/campaigns': json({
        campaigns: [
          { id: 2, brief: 'İkinci <b>brief</b>', state: 'ready', state_text: 'Hazır' },
          { id: 1, brief: 'Birinci brief', state: 'interrupted', state_text: 'Yarıda kaldı' },
        ],
      }),
    })
    const { app } = await start()
    const rows = app.findAll('[data-test="campaign"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.text()).toContain('İkinci <b>brief</b>')
    expect(rows[0]!.find('b').exists()).toBe(false)
    expect(rows[0]!.text()).toContain('Hazır')
    expect(rows[0]!.get('a').attributes('href')).toBe('/campaigns/2')
    expect(rows[1]!.text()).toContain('Yarıda kaldı')
    expect(rows[1]!.get('a').attributes('href')).toBe('/campaigns/1')
  })

  it('says that there is no campaign yet, and still shows the number of people', async () => {
    stub()
    const { app } = await start()
    expect(app.text()).toContain('Henüz kampanya yok.')
    expect(app.text()).toContain('Sistemdeki kişi sayısı')
    expect(app.text()).toContain('5.000')
  })

  it('says that the mock LLM is in use and shows its examples', async () => {
    stub()
    const { app } = await start()
    expect(app.text()).toContain('Mock LLM kullanılıyor')
    for (const example of llm.examples) expect(app.text()).toContain(example)
  })

  it('does not speak of a mock with a real LLM', async () => {
    stub({ 'GET /api/llm': json({ mock: false, examples: null }) })
    const { app } = await start()
    expect(app.text()).not.toContain('Mock LLM')
    expect(app.find('textarea').exists()).toBe(true)
  })

  it('shows an error when the list cannot be read', async () => {
    stub({ 'GET /api/campaigns': json({ error: 'Kampanyalar okunamadı.' }, 500) })
    const { app } = await start()
    expect(app.get('[role="alert"]').text()).toContain('Kampanyalar okunamadı.')
    expect(app.text()).not.toContain('Henüz kampanya yok.')
  })

  it('sends the brief and opens the page of the campaign', async () => {
    let answer: (r: Response) => void = () => {}
    const fetch = stub({ 'POST /api/campaigns': () => new Promise<Response>((resolve) => (answer = resolve)) })
    const { app, router } = await start()
    expect(app.get('label').text()).toContain('Brief')
    await app.get('textarea').setValue('yeni brief')
    await app.get('form').trigger('submit')

    const post = fetch.mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(post[0]).toBe('/api/campaigns')
    expect(JSON.parse(post[1]!.body as string)).toEqual({ brief: 'yeni brief' })
    expect(app.get('form button').attributes('disabled')).toBeDefined()

    answer(Response.json({ id: 7 }, { status: 201 }))
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/campaigns/7')
    app.unmount()
  })

  it.each([
    ['an empty brief', 400, 'Brief boş olamaz.'],
    ['a long brief', 400, 'Brief en fazla 2.000 karakter olabilir.'],
    ['a NUL', 400, 'Brief geçersiz bir karakter içeriyor.'],
    ['a large body', 413, 'İstek çok büyük.'],
    ['an unreadable body', 400, 'İstek okunamadı.'],
    ['another website', 403, 'Bu istek başka bir siteden geldiği için reddedildi.'],
    ['a failing server', 500, 'Kampanya kaydedilemedi.'],
  ])('shows the error of %s and keeps the text', async (_, status, message) => {
    stub({ 'POST /api/campaigns': json({ error: message }, status) })
    const { app, router } = await start()
    await app.get('textarea').setValue('brief metni')
    await app.get('form').trigger('submit')
    await flushPromises()
    expect(app.get('[role="alert"]').text()).toContain(message)
    expect((app.get('textarea').element as HTMLTextAreaElement).value).toBe('brief metni')
    expect(app.get('form button').attributes('disabled')).toBeUndefined()
    expect(router.currentRoute.value.path).toBe('/')
  })

  it.each([
    ['the network fails', () => Promise.reject(new TypeError('offline'))],
    ['the error is no JSON', () => new Response('<html>', { status: 502 })],
    ['the answer has no id', json({}, 201)],
  ])('shows a general error when %s', async (_, answer) => {
    stub({ 'POST /api/campaigns': answer })
    const { app, router } = await start()
    await app.get('textarea').setValue('brief metni')
    await app.get('form').trigger('submit')
    await flushPromises()
    expect(app.get('[role="alert"]').text()).toContain('Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.')
    expect((app.get('textarea').element as HTMLTextAreaElement).value).toBe('brief metni')
    expect(router.currentRoute.value.path).toBe('/')
  })
})

// Row 46: the key of a brief, so that a repeated request makes no second campaign.
describe('the key of a brief', () => {
  const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
  const lost: Answer = () => Promise.reject(new TypeError('offline'))

  const sent = (fetch: ReturnType<typeof stub>) =>
    fetch.mock.calls
      .filter(([, init]) => init?.method === 'POST')
      .map(([, init]) => new Headers(init!.headers).get('Idempotency-Key')!)

  async function send(app: Awaited<ReturnType<typeof start>>['app'], brief?: string) {
    if (brief !== undefined) await app.get('textarea').setValue(brief)
    await app.get('form').trigger('submit')
    await flushPromises()
  }

  it.each([
    ['the answer is lost', lost],
    ['the server fails', json({ error: 'Kampanya kaydedilemedi.' }, 500)],
    ['the answer is no JSON', () => new Response('<html>', { status: 502 })],
    ['the answer has no id', json({}, 201)],
  ])('stays for the same text when %s', async (_, answer) => {
    const fetch = stub({ 'POST /api/campaigns': answer })
    const { app } = await start()
    await send(app, 'bir brief')
    await send(app)
    await send(app)
    const keys = sent(fetch)
    expect(keys).toHaveLength(3)
    expect(keys[0]).toMatch(uuid)
    expect(new Set(keys).size).toBe(1)
  })

  it('stays when the text is changed and changed back without being sent', async () => {
    const fetch = stub({ 'POST /api/campaigns': lost })
    const { app } = await start()
    await send(app, 'bir brief')
    await app.get('textarea').setValue('başka bir brief')
    await send(app, 'bir brief')
    const keys = sent(fetch)
    expect(keys[1]).toBe(keys[0])
  })

  it.each(['başka bir brief', 'bir brief ', 'Bir brief'])('is new for the changed text %j', async (changed) => {
    const fetch = stub({ 'POST /api/campaigns': lost })
    const { app } = await start()
    await send(app, 'bir brief')
    await send(app, changed)
    await send(app)
    const keys = sent(fetch)
    expect(keys[1]).toMatch(uuid)
    expect(keys[1]).not.toBe(keys[0])
    expect(keys[2]).toBe(keys[1])
  })

  it.each([
    ['a new campaign', 201],
    ['the campaign stored before', 200],
  ])('ends with a success, which gave %s', async (_, status) => {
    let fail = true
    const fetch = stub({
      'POST /api/campaigns': () => (fail ? lost() : Response.json({ id: 7 }, { status })),
    })
    const { app, router } = await start()
    await send(app, 'bir brief')
    fail = false
    await send(app)
    expect(router.currentRoute.value.path).toBe('/campaigns/7')

    await router.push('/')
    await flushPromises()
    await send(app, 'bir brief') // the same text, wished again
    const keys = sent(fetch)
    expect(keys[1]).toBe(keys[0])
    expect(keys[2]).toMatch(uuid)
    expect(keys[2]).not.toBe(keys[0])
  })

  it('shows the refusal of a key and keeps the text', async () => {
    const message = 'Bu istek anahtarı başka bir brief için kullanılmış.'
    stub({ 'POST /api/campaigns': json({ error: message }, 409) })
    const { app } = await start()
    await send(app, 'bir brief')
    expect(app.get('[role="alert"]').text()).toContain(message)
    expect((app.get('textarea').element as HTMLTextAreaElement).value).toBe('bir brief')
  })
})

// Row 51: a brief may be stored although its answer was lost, so the list is
// read again when sending fails.
describe('the list of campaigns after a failed send', () => {
  const lost: Answer = () => Promise.reject(new TypeError('offline'))
  const campaign = (id: number, brief: string) => ({ id, brief, state: 'preparing', state_text: 'Hazırlanıyor' })
  const list = (...campaigns: ReturnType<typeof campaign>[]) => json({ campaigns })
  const reads = (fetch: ReturnType<typeof stub>) =>
    fetch.mock.calls.filter(([url, init]) => url === '/api/campaigns' && !init?.method).length

  // answering gives each call the next of answers, the last one again and again.
  const answering = (...answers: Answer[]) => {
    let next = 0
    return () => answers[Math.min(next++, answers.length - 1)]!()
  }

  type App = Awaited<ReturnType<typeof start>>['app']
  const rows = (app: App) => app.findAll('[data-test="campaign"]').map((r) => r.text())
  const alerts = (app: App) => app.findAll('[role="alert"]').map((a) => a.text())
  const textarea = (app: App) => (app.get('textarea').element as HTMLTextAreaElement).value

  async function send(app: App, brief = 'bir brief') {
    await app.get('textarea').setValue(brief)
    await app.get('form').trigger('submit')
    await flushPromises()
  }

  it.each([
    ['the answer is lost', lost, 'Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.'],
    ['the brief is refused', json({ error: 'Brief boş olamaz.' }, 400), 'Brief boş olamaz.'],
    ['the key is refused', json({ error: 'Anahtar kullanılmış.' }, 409), 'Anahtar kullanılmış.'],
    ['the server fails', json({ error: 'Kampanya kaydedilemedi.' }, 500), 'Kampanya kaydedilemedi.'],
  ])('is read again when %s', async (_, answer, message) => {
    const fetch = stub({
      'GET /api/campaigns': answering(list(), list(campaign(9, 'bir brief'))),
      'POST /api/campaigns': answer,
    })
    const { app, router } = await start()
    await send(app)
    expect(reads(fetch)).toBe(2)
    expect(rows(app)).toHaveLength(1)
    expect(rows(app)[0]).toContain('Kampanya 9')
    expect(rows(app)[0]).toContain('bir brief')
    expect(alerts(app)).toEqual([message])
    expect(textarea(app)).toBe('bir brief')
    expect(router.currentRoute.value.path).toBe('/')
  })

  it.each([
    ['the network fails', lost],
    ['the server fails', json({ error: 'Kampanyalar okunamadı.' }, 500)],
    ['the answer holds no list', json({})],
  ])('keeps the list shown and the error of sending when %s', async (_, failing) => {
    const fetch = stub({
      'GET /api/campaigns': answering(list(campaign(4, 'eski brief')), failing),
      'POST /api/campaigns': json({ error: 'Kampanya kaydedilemedi.' }, 500),
    })
    const { app } = await start()
    await send(app)
    expect(reads(fetch)).toBe(2)
    expect(rows(app)).toHaveLength(1)
    expect(rows(app)[0]).toContain('eski brief')
    expect(alerts(app)).toEqual(['Kampanya kaydedilemedi.'])
  })

  it('loses the error of a first read that failed once it is read', async () => {
    stub({
      'GET /api/campaigns': answering(
        json({ error: 'Kampanyalar okunamadı.' }, 500),
        list(campaign(9, 'bir brief')),
      ),
      'POST /api/campaigns': lost,
    })
    const { app } = await start()
    expect(alerts(app)).toEqual(['Kampanyalar okunamadı.'])
    await send(app)
    expect(rows(app)).toHaveLength(1)
    expect(alerts(app)).toEqual(['Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.'])
  })

  it.each([
    ['holds less', (answer: (r: Response) => void) => answer(Response.json({ campaigns: [] }))],
    ['fails', (answer: (r: Response) => void) => answer(Response.json({ error: 'Kampanyalar okunamadı.' }, { status: 500 }))],
  ])('is not replaced by an older read that arrives later and %s', async (_, arrive) => {
    let older: (r: Response) => void = () => {}
    stub({
      'GET /api/campaigns': answering(
        () => new Promise<Response>((resolve) => (older = resolve)),
        list(campaign(9, 'bir brief')),
      ),
      'POST /api/campaigns': lost,
    })
    const { app } = await start()
    await send(app)
    expect(rows(app)).toHaveLength(1)
    arrive(older)
    await flushPromises()
    expect(rows(app)).toHaveLength(1)
    expect(alerts(app)).toEqual(['Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.'])
  })

  it('is not read again after a success', async () => {
    const fetch = stub({ 'POST /api/campaigns': json({ id: 7 }, 201) })
    const { app, router } = await start()
    await send(app)
    expect(router.currentRoute.value.path).toBe('/campaigns/7')
    expect(reads(fetch)).toBe(1)
  })

  it('keeps the key when the page cannot be changed after a success', async () => {
    const fetch = stub({ 'POST /api/campaigns': json({ id: 7 }, 201) })
    const { app, router } = await start()
    const change = vi.spyOn(router, 'push').mockRejectedValueOnce(new Error('the page is not loaded'))
    await send(app)
    expect(textarea(app)).toBe('bir brief')
    await send(app)
    expect(change).toHaveBeenCalledTimes(2)
    const keys = fetch.mock.calls
      .filter(([, init]) => init?.method === 'POST')
      .map(([, init]) => new Headers(init!.headers).get('Idempotency-Key'))
    expect(keys).toHaveLength(2)
    expect(keys[0]).toBeTruthy()
    expect(keys[1]).toBe(keys[0])
  })
})

// Row 52: the first read of the list is slow, the one after a failed send fails.
describe('an older read of the list that succeeds after a newer one failed', () => {
  it('is shown and takes the error of the list away', async () => {
    let older: (r: Response) => void = () => {}
    let reads = 0
    stub({
      'GET /api/campaigns': () =>
        reads++ === 0
          ? new Promise<Response>((resolve) => (older = resolve))
          : Response.json({ error: 'Kampanyalar okunamadı.' }, { status: 500 }),
      'POST /api/campaigns': () => Promise.reject(new TypeError('offline')),
    })
    const { app } = await start()
    const alerts = () => app.findAll('[role="alert"]').map((a) => a.text())
    await app.get('textarea').setValue('bir brief')
    await app.get('form').trigger('submit')
    await flushPromises()
    expect(alerts()).toEqual(['Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.', 'Kampanyalar okunamadı.'])

    older(Response.json({ campaigns: [{ id: 4, brief: 'eski brief', state: 'ready', state_text: 'Hazır' }] }))
    await flushPromises()
    expect(app.findAll('[data-test="campaign"]').map((r) => r.text())).toHaveLength(1)
    expect(app.get('[data-test="campaign"]').text()).toContain('eski brief')
    expect(alerts()).toEqual(['Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.'])
  })
})

// Row 53: sent twice before the first answer.
describe('the form sent twice before the first answer', () => {
  // open mounts the page in the document, where a click on the button submits.
  async function open() {
    const fetch = stub({ 'POST /api/campaigns': () => new Promise<Response>(() => {}) })
    const router = createRouter({ history: createMemoryHistory(), routes })
    router.push('/')
    await router.isReady()
    const app = mount(App, { global: { plugins: [router] }, attachTo: document.body })
    await flushPromises()
    await app.get('textarea').setValue('bir brief')
    const keys = () =>
      fetch.mock.calls
        .filter(([, init]) => init?.method === 'POST')
        .map(([, init]) => new Headers(init!.headers).get('Idempotency-Key'))
    return { app, keys }
  }

  function twiceWithTheSameKey(keys: (string | null)[]) {
    expect(keys).toHaveLength(2)
    expect(keys[0]).toBeTruthy()
    expect(keys[1]).toBe(keys[0])
  }

  it('gives both requests of two clicks the same key', async () => {
    const { app, keys } = await open()
    const button = app.get('form button').element as HTMLButtonElement
    button.click()
    button.click()
    await flushPromises()
    twiceWithTheSameKey(keys())
    app.unmount()
  })

  // What a browser does for Enter on the button, twice.
  it('gives both requests of two submits the same key', async () => {
    const { app, keys } = await open()
    const form = app.get('form').element
    form.dispatchEvent(new Event('submit', { cancelable: true }))
    form.dispatchEvent(new Event('submit', { cancelable: true }))
    await flushPromises()
    twiceWithTheSameKey(keys())
    app.unmount()
  })

  it('sends once when the second click finds the button disabled', async () => {
    const { app, keys } = await open()
    await app.get('form button').trigger('click')
    await app.get('form button').trigger('click')
    await flushPromises()
    expect(keys()).toHaveLength(1)
    app.unmount()
  })

  it('sends nothing for Enter in the text', async () => {
    const { app, keys } = await open()
    await app.get('textarea').trigger('keydown', { key: 'Enter' })
    await app.get('textarea').trigger('keydown', { key: 'Enter' })
    await app.get('textarea').trigger('keyup', { key: 'Enter' })
    await flushPromises()
    expect(keys()).toHaveLength(0)
    app.unmount()
  })
})
