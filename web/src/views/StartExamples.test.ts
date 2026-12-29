import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })

const examples = ['Birinci örnek brief', 'İkinci örnek brief']
const warning = 'Yazdığınız metin silinecek; değiştirmek için yeniden tıklayın.'
const old = 'Eski <b>brief</b>\n ikinci satır'

function stub(more: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = {
    'GET /api/people/count': json({ count: 5000 }),
    'GET /api/llm': json({ mock: true, examples }),
    'GET /api/campaigns': json({ campaigns: [] }),
    'GET /api/campaigns/7': json({
      id: 7, brief: old, state: 'rewrite', state_text: 'Brief yeniden yazılmalı', message: '', can_retry: false,
    }),
    ...more,
  }
  const fetch = vi.fn(async (url: string, init?: RequestInit) => {
    const answer = all[`${init?.method ?? 'GET'} ${url}`]
    return answer ? answer() : Response.json({ error: 'Böyle bir kampanya yok.' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  const posts = () => fetch.mock.calls.filter(([, init]) => init?.method === 'POST')
  return { fetch, posts }
}

let mounted: VueWrapper | undefined

// open mounts the page in the document, where a button of a form would submit it.
async function open(path = '/') {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push(path)
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] }, attachTo: document.body })
  mounted = app
  await flushPromises()
  return app
}

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

const field = (app: VueWrapper) => (app.get('textarea').element as HTMLTextAreaElement).value
const buttons = (app: VueWrapper) => app.findAll('[data-test="example"]')

async function click(app: VueWrapper, example: number) {
  expect(buttons(app)).toHaveLength(examples.length)
  ;(buttons(app)[example]!.element as HTMLElement).click()
  await flushPromises()
}

// Row 26.
describe('the example briefs', () => {
  it.each([true, false])('are buttons when mock is %s', async (mock) => {
    stub({ 'GET /api/llm': json({ mock, examples }) })
    const app = await open()
    expect(buttons(app).map((b) => b.text())).toEqual(examples)
    for (const b of buttons(app)) expect(b.element.tagName).toBe('BUTTON')
    expect(app.text().includes('Mock LLM')).toBe(mock)
  })

  it('are put into the empty field by a click, and nothing is sent', async () => {
    const { posts } = stub()
    const app = await open()
    await click(app, 1)
    expect(field(app)).toBe(examples[1])
    expect(app.text()).not.toContain(warning)
    expect(posts()).toEqual([])
  })

  it('replace one another at once', async () => {
    const { posts } = stub()
    const app = await open()
    await click(app, 0)
    await click(app, 1)
    expect(field(app)).toBe(examples[1])
    expect(app.text()).not.toContain(warning)
    expect(posts()).toEqual([])
  })

  it.each(['kendi metnim', `${examples[0]} ve İzmir`])('replace the typed text %j only at the second click', async (text) => {
    const { posts } = stub()
    const app = await open()
    await app.get('textarea').setValue(text)
    await click(app, 0)
    expect(field(app)).toBe(text)
    expect(app.text()).toContain(warning)
    await click(app, 0)
    expect(field(app)).toBe(examples[0])
    expect(app.text()).not.toContain(warning)
    expect(posts()).toEqual([])
  })

  it('ask again for an example that was changed', async () => {
    stub()
    const app = await open()
    await click(app, 0)
    await app.get('textarea').setValue(`${examples[0]}, yalnız SMS`)
    await click(app, 1)
    expect(field(app)).toBe(`${examples[0]}, yalnız SMS`)
    expect(app.text()).toContain(warning)
  })
})

// Row 26.
describe('the start page opened with the brief of a campaign', () => {
  it('puts the brief into the field and sends nothing', async () => {
    const { fetch, posts } = stub()
    const app = await open('/?from=7')
    expect(fetch.mock.calls.map(([url]) => url)).toContain('/api/campaigns/7')
    expect(field(app)).toBe(old)
    expect(app.find('b').exists()).toBe(false)
    expect(posts()).toEqual([])
  })

  it.each<[string, Answer]>([
    ['there is no such campaign', json({ error: 'Böyle bir kampanya yok.' }, 404)],
    ['the server fails', json({ error: 'Kampanya alınamadı.' }, 500)],
    ['the network fails', () => Promise.reject(new TypeError('offline'))],
  ])('says so and stays usable when %s', async (_, failing) => {
    const { posts } = stub({ 'GET /api/campaigns/7': failing, 'POST /api/campaigns': () => new Promise<Response>(() => {}) })
    const app = await open('/?from=7')
    expect(app.findAll('[role="alert"]')).toHaveLength(1)
    expect(field(app)).toBe('')
    await app.get('textarea').setValue('yeni brief')
    await app.get('form').trigger('submit')
    expect(posts()).toHaveLength(1)
    expect(JSON.parse(posts()[0]![1]!.body as string)).toEqual({ brief: 'yeni brief' })
  })

  it('does not overwrite what was typed before the brief arrived', async () => {
    let arrive: (r: Response) => void = () => {}
    const { fetch } = stub({ 'GET /api/campaigns/7': () => new Promise<Response>((resolve) => (arrive = resolve)) })
    const app = await open('/?from=7')
    expect(fetch.mock.calls.map(([url]) => url)).toContain('/api/campaigns/7')
    await app.get('textarea').setValue('yazmaya başladım')
    arrive(Response.json({ id: 7, brief: old, state: 'rewrite', state_text: 'x', message: '', can_retry: false }))
    await flushPromises()
    expect(field(app)).toBe('yazmaya başladım')
  })
})
