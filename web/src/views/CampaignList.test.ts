import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

const sending = { id: 1, brief: 'b', state: 'ready', state_text: 'Gönderiliyor', sending: true }
const completed = { id: 1, brief: 'b', state: 'ready', state_text: 'Tamamlandı' }
const preparing = { id: 1, brief: 'b', state: 'preparing', state_text: 'Hazırlanıyor' }
const ready = { id: 1, brief: 'b', state: 'ready', state_text: 'Hazır' }

let hidden = false
let app: VueWrapper | undefined
// What the server says of the list now; undefined: it cannot be reached.
let list: object[] | undefined
let reads = 0

function show(now: boolean) {
  hidden = !now
  document.dispatchEvent(new Event('visibilitychange'))
}

async function pass(ms: number) {
  await vi.advanceTimersByTimeAsync(ms)
  await flushPromises()
}

async function open(first: object[]) {
  list = first
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/')
  await router.isReady()
  app = mount(App, { global: { plugins: [router] } })
  await flushPromises()
  return app
}

const row = () => app!.get('[data-test="campaign"]').text()

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] })
  hidden = false
  reads = 0
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden })
  vi.stubGlobal('fetch', async (url: string) => {
    if (url !== '/api/campaigns') return Response.json({ count: 1, mock: true, examples: [] })
    reads++
    if (!list) throw new TypeError('no connection')
    return Response.json({ campaigns: list })
  })
})

afterEach(() => {
  app?.unmount()
  app = undefined
  Reflect.deleteProperty(document, 'hidden')
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

// Row 14.
describe('the list of campaigns', () => {
  it.each([
    ['sent', sending, completed],
    ['prepared', preparing, ready],
  ])('follows a campaign that is being %s, until it is done', async (_, before, after) => {
    await open([before])
    expect(row()).toContain(before.state_text)
    await pass(5000)
    expect(reads).toBe(2)
    list = [after]
    await pass(5000)
    expect(row()).toContain(after.state_text)
    await pass(60_000)
    expect(reads).toBe(3)
  })

  it('is read once when nothing changes', async () => {
    await open([ready, { ...completed, id: 2 }])
    await pass(60_000)
    expect(reads).toBe(1)
  })

  it('goes on after a read that failed', async () => {
    await open([sending])
    list = undefined
    await pass(5000)
    expect(row()).toContain('Gönderiliyor')
    list = [completed]
    await pass(5000)
    expect(row()).toContain('Tamamlandı')
  })

  it('is not read in a hidden tab, and at once when it is shown', async () => {
    await open([sending])
    show(false)
    await pass(60_000)
    expect(reads).toBe(1)
    list = [completed]
    show(true)
    await flushPromises()
    expect(row()).toContain('Tamamlandı')
    show(false)
    show(true)
    await pass(60_000)
    expect(reads).toBe(2)
  })

  it('opened in a hidden tab is read once until it is shown', async () => {
    hidden = true
    await open([sending])
    await pass(60_000)
    expect(reads).toBe(1)
    list = [completed]
    show(true)
    await flushPromises()
    expect(row()).toContain('Tamamlandı')
  })

  it('is not read any more once the page is left', async () => {
    await open([sending])
    app!.unmount()
    app = undefined
    show(false)
    show(true)
    await pass(60_000)
    expect(reads).toBe(1)
  })
})
