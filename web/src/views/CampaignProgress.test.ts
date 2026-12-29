import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

const receipt = { approved_at: '2026-03-15T12:34:00+03:00', sms: 1234, email: 987 }

function progress(more: Record<string, number | boolean> = {}) {
  return { queued: 0, sending: 0, sent: 0, failed: 0, skipped: 0, uncertain: 0, completed: false, ...more }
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
    version: 5,
    channels: { sms: true, email: true },
    content: { state: 'ready', problem: '', warnings: [], sms: 'SMS metni', subject: 'Konu', body: 'Gövde' },
    ...more,
  }
}

const approved = (p: unknown) => () => Response.json(campaign({ approved: receipt, progress: p }))
const lost = () => Promise.reject(new TypeError('offline'))
const refused = () => Response.json({ error: 'Kampanya okunamadı.' }, { status: 500 })

type Answer = () => Promise<Response> | Response

// The campaign is answered by now.answer, which a test changes between reads.
function stub(answer: Answer) {
  const now = { answer, reads: 0 }
  let done = false
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      switch (`${init?.method ?? 'GET'} ${url}`) {
        case 'GET /api/campaigns/3':
          now.reads++
          return now.answer()
        case 'GET /api/campaigns/3/approval':
          return done
            ? Response.json({ error: 'Kampanya onaylandı.' }, { status: 409 })
            : Response.json({ ...counts, list: 'abc', too_long: {}, repeats: [] })
        case 'GET /api/campaigns/3/recipients':
          return Response.json(counts)
        case 'POST /api/campaigns/3/approval':
          done = true
          now.answer = approved(progress({ queued: 5 }))
          return Response.json(receipt)
        case 'GET /api/campaigns':
          return Response.json({ campaigns: [] })
        default:
          return Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
      }
    }),
  )
  return now
}

const counts = {
  selected: { sms: 4321, email: 3210, total: 4400 },
  reachable: { sms: 4555, email: 4111, total: 4777 },
  everyone: false,
}

const pass = (millis: number) => vi.advanceTimersByTimeAsync(millis)

async function page() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await pass(0)
  await flushPromises()
  return { app, router }
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

// Row 23.
describe('the progress of an approved campaign', () => {
  async function shown(p: ReturnType<typeof progress>) {
    stub(approved(p))
    const { app } = await page()
    const text = app.get('[data-test="progress"]').text()
    app.unmount()
    return text
  }

  it('says that nothing is sent yet', async () => {
    const text = await shown(progress({ queued: 5 }))
    expect(text).toContain('Gönderim sürüyor')
    expect(text).toContain('0 gönderildi')
    expect(text).toContain('5 bekliyor')
    expect(text).not.toContain('tamamlandı')
    for (const word of ['gönderilemedi', 'atlandı', 'belirsiz', 'ulaş']) expect(text).not.toContain(word)
  })

  it('gives each state its number', async () => {
    const text = await shown(
      progress({ queued: 2, sending: 3, sent: 1204, failed: 6, skipped: 7, uncertain: 8 }),
    )
    expect(text).toContain('Gönderim sürüyor')
    expect(text).toContain('5 bekliyor')
    expect(text).toContain('1.204 gönderildi')
    expect(text).toContain('6 gönderilemedi')
    expect(text).toContain('7 izin olmadığı için atlandı')
    expect(text).toContain('8 belirsiz')
    // Short words on what uncertain means: not known whether it arrived.
    expect(text).toMatch(/ulaş/)
    expect(text).toMatch(/bilinm/)
  })

  it('says that all but one is not the end', async () => {
    const text = await shown(progress({ sending: 1, sent: 4 }))
    expect(text).toContain('Gönderim sürüyor')
    expect(text).toContain('1 bekliyor')
    expect(text).not.toContain('tamamlandı')
  })

  it.each([
    [{ sent: 2221 }, '2.221 gönderildi'],
    [{ skipped: 3 }, '3 izin olmadığı için atlandı'],
    [{ failed: 3 }, '3 gönderilemedi'],
    [{ uncertain: 3 }, '3 belirsiz'],
  ])('says that %o is the end', async (states, words) => {
    const text = await shown(progress({ ...states, completed: true }))
    expect(text).toContain('Gönderim tamamlandı')
    expect(text).toContain('gönderildi')
    expect(text).toContain(words)
    expect(text).not.toContain('sürüyor')
    expect(text).not.toContain('bekliyor')
  })

  it('is absent without an approval', async () => {
    stub(() => Response.json(campaign()))
    const { app } = await page()
    expect(app.find('[data-test="progress"]').exists()).toBe(false)
  })

  it('does not break the page when the answer has none', async () => {
    stub(approved(undefined))
    const { app } = await page()
    expect(app.get('[data-test="receipt"]').text()).toContain('1.234')
    expect(app.find('[data-test="progress"]').exists()).toBe(false)
    expect(app.text()).not.toContain('Gönderim tamamlandı')
  })
})

// Row 24.
describe('the page while a campaign is sent', () => {
  it('reads again every second until it is completed', async () => {
    const now = stub(approved(progress({ queued: 2 })))
    const { app } = await page()
    expect(now.reads).toBe(1)
    await pass(999)
    expect(now.reads).toBe(1)

    now.answer = approved(progress({ queued: 1, sent: 1 }))
    await pass(1)
    expect(now.reads).toBe(2)
    expect(app.get('[data-test="progress"]').text()).toContain('1 gönderildi')
    expect(app.get('[data-test="receipt"]').text()).toContain('1.234')
    expect(app.get('[data-test="receipt"]').text()).toContain('987')

    now.answer = approved(progress({ sent: 2, completed: true }))
    await pass(1000)
    expect(app.get('[data-test="progress"]').text()).toContain('Gönderim tamamlandı')
    await pass(10_000)
    expect(now.reads).toBe(3)
  })

  it('does not read a completed campaign again', async () => {
    const now = stub(approved(progress({ sent: 2, completed: true })))
    await page()
    await pass(10_000)
    expect(now.reads).toBe(1)
  })

  it.each([
    ['a lost answer', lost, 'Kampanya alınamadı.'],
    ['an error', refused, 'Kampanya okunamadı.'],
  ])('keeps the last numbers after %s and goes on', async (_, failure, message) => {
    const now = stub(approved(progress({ queued: 1, sent: 4 })))
    const { app } = await page()
    now.answer = failure
    await pass(1000)
    expect(app.get('[role="alert"]').text()).toContain(message)
    const text = app.get('[data-test="progress"]').text()
    expect(text).toContain('Gönderim sürüyor')
    expect(text).toContain('4 gönderildi')
    expect(text).toContain('1 bekliyor')

    await pass(1000)
    expect(now.reads).toBe(3)
    now.answer = approved(progress({ sent: 5, completed: true }))
    await pass(1000)
    expect(app.get('[data-test="progress"]').text()).toContain('5 gönderildi')
    expect(app.find('[role="alert"]').exists()).toBe(false)
  })

  it('starts by itself after the approval', async () => {
    const now = stub(() => Response.json(campaign()))
    const { app } = await page()
    await app.get('button[data-test="approve"]').trigger('click')
    await pass(0)
    await flushPromises()
    expect(app.get('[data-test="progress"]').text()).toContain('5 bekliyor')
    const before = now.reads
    now.answer = approved(progress({ sent: 5, completed: true }))
    await pass(1000)
    expect(now.reads).toBe(before + 1)
    expect(app.get('[data-test="progress"]').text()).toContain('Gönderim tamamlandı')
  })

  it('reads nothing more once the page is left', async () => {
    const now = stub(approved(progress({ queued: 2 })))
    const { router } = await page()
    await pass(1000)
    expect(now.reads).toBe(2)
    await router.push('/')
    await pass(10_000)
    expect(now.reads).toBe(2)
  })

  it('has one read at a time, and none after a page left during one', async () => {
    const now = stub(approved(progress({ queued: 2 })))
    const { router } = await page()
    let answer: (r: Response) => void = () => {}
    now.answer = () => new Promise<Response>((resolve) => (answer = resolve))
    await pass(5000)
    expect(now.reads).toBe(2)
    await router.push('/')
    answer(approved(progress({ queued: 2 }))())
    await pass(10_000)
    expect(now.reads).toBe(2)
  })
})

// Row 24: what became of an approval cannot be read at once.
describe('the page after an approval whose outcome it could not read', () => {
  // As stub, but the approval is answered by post, if given, and the campaign
  // by read from the approval on.
  async function approve(read: Answer, post?: Answer) {
    const now = stub(() => Response.json(campaign()))
    const server = fetch
    vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
      const answer = await server(url, init)
      if (init?.method !== 'POST') return answer
      now.answer = read
      return post ? post() : answer
    })
    const { app } = await page()
    await app.get('button[data-test="approve"]').trigger('click')
    await pass(0)
    await flushPromises()
    return { app, now }
  }

  const offered = 'button[data-test="approve"]:not([disabled])'

  it.each([
    ['the read is lost', lost, undefined],
    ['the read is answered 500', refused, undefined],
    ['the answer of the approval and the read are lost', lost, lost],
  ])('reads until it can when %s', async (_, read, post) => {
    const { app, now } = await approve(read, post)
    const first = now.reads
    for (const seconds of [0, 1, 2]) {
      if (seconds) await pass(1000)
      expect(now.reads).toBe(first + seconds)
      expect(app.find('[role="alert"]').exists()).toBe(true)
      expect(app.find(offered).exists()).toBe(false)
    }

    now.answer = approved(progress({ queued: 5 }))
    await pass(1000)
    expect(app.get('[data-test="receipt"]').text()).toContain('1.234')
    expect(app.get('[data-test="progress"]').text()).toContain('5 bekliyor')
    expect(app.find('[role="alert"]').exists()).toBe(false)
    expect(app.find(offered).exists()).toBe(false)
  })

  it('keeps a refusal and reads nothing more once the campaign is read', async () => {
    const refusal = () => Response.json({ error: 'Kampanya değişti.' }, { status: 409 })
    const { app, now } = await approve(() => Response.json(campaign()), refusal)
    const first = now.reads
    await pass(10_000)
    expect(now.reads).toBe(first)
    expect(app.text()).toContain('Kampanya değişti.')
  })
})

// Rows 23 and 24: what the page says about an approval once it has read the
// campaign again.
describe('the message about an approval', () => {
  const conflict = () => Response.json({ error: 'Kampanya değişti.' }, { status: 409 })
  const failed = () => Response.json({ error: 'Kampanyanın onaylanıp onaylanmadığı bilinmiyor; kampanyanın durumuna bakın.' }, { status: 500 })
  const sent = approved(progress({ sent: 5, completed: true }))
  const sendingOn = approved(progress({ queued: 5 }))
  const unapproved = () => Response.json(campaign())
  const offered = 'button[data-test="approve"]:not([disabled])'

  // The first approval is answered by post and, if stored, has been taken; the
  // campaign is answered by read from then on. A second approval is as in stub.
  async function approve(post: Answer, read: Answer, stored: boolean) {
    const now = stub(unapproved)
    const server = fetch
    let first = true
    vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
      if (init?.method !== 'POST' || !first) return server(url, init)
      first = false
      if (stored) await server(url, init)
      now.answer = read
      return post()
    })
    const { app } = await page()
    await app.get('button[data-test="approve"]').trigger('click')
    await pass(0)
    await flushPromises()
    const alerts = () => app.findAll('[role="alert"]').map((alert) => alert.text()).join(' ')
    return { app, now, alerts }
  }

  it.each([
    ['lost, still sending', lost, sendingOn, 'Gönderim sürüyor'],
    ['lost, completed', lost, sent, 'Gönderim tamamlandı'],
    ['500, still sending', failed, sendingOn, 'Gönderim sürüyor'],
    ['500, completed', failed, sent, 'Gönderim tamamlandı'],
  ])('is gone when the approval turns out stored: answer %s', async (_, post, read, words) => {
    const { app, alerts } = await approve(post, read, true)
    for (const millis of [0, 3000]) {
      await pass(millis)
      expect(alerts()).not.toContain('onaylanmadığı')
      expect(app.get('[data-test="receipt"]').text()).toContain('1.234')
      expect(app.get('[data-test="progress"]').text()).toContain(words)
    }
  })

  it.each([
    ['lost', lost],
    ['500', failed],
  ])('stays, with approving offered, when nothing is stored: answer %s', async (_, post) => {
    const { app, alerts } = await approve(post, unapproved, false)
    for (const millis of [0, 3000]) {
      await pass(millis)
      expect(alerts()).toContain('Kampanyanın onaylanıp onaylanmadığı bilinmiyor; kampanyanın durumuna bakın.')
      expect(app.find(offered).exists()).toBe(true)
      expect(app.find('[data-test="receipt"]').exists()).toBe(false)
    }
  })

  it('keeps a refusal over the reads of a campaign that is being sent', async () => {
    const { app, now, alerts } = await approve(conflict, sendingOn, true)
    const first = now.reads
    for (const seconds of [0, 1, 2, 3]) {
      if (seconds) await pass(1000)
      expect(now.reads).toBe(first + seconds)
      expect(alerts()).toContain('Kampanya değişti.')
      expect(app.find('[data-test="progress"]').exists()).toBe(true)
    }
  })

  it.each([
    ['being sent', sendingOn, true],
    ['not approved', unapproved, false],
  ])('keeps a refusal whose first read is lost: the campaign is %s', async (_, read, stored) => {
    const { now, alerts } = await approve(conflict, lost, stored)
    now.answer = read
    await pass(3000)
    expect(alerts()).toContain('Kampanya değişti.')
  })

  it('drops a refusal with the next action of the marketer', async () => {
    const { app, alerts } = await approve(conflict, unapproved, false)
    expect(alerts()).toContain('Kampanya değişti.')
    await app.get(offered).trigger('click')
    await pass(0)
    await flushPromises()
    expect(alerts()).not.toContain('Kampanya değişti.')
    expect(app.get('[data-test="progress"]').text()).toContain('5 bekliyor')
  })
})
