// Rows 21 and 25: the text under "Belirsiz" and the question before a stop.

import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Numbers = Record<string, number | boolean>

function progress(more: Numbers = {}) {
  return { queued: 0, sending: 0, sent: 0, failed: 0, skipped: 0, uncertain: 0, completed: false, ...more }
}

function channel(more: Numbers = {}) {
  return { queued: 0, sending: 0, sent: 0, failed: 0, skipped: 0, uncertain: 0, cancelled: 0, per_second: 0, ...more }
}

function campaign(p: Numbers) {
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
    approved: { approved_at: '2026-03-15T12:34:00+03:00', sms: 1234, email: 987 },
    progress: progress(p),
    by_channel: { sms: channel({ uncertain: p.uncertain ?? 0 }), email: channel() },
  }
}

// Source stands in for the EventSource of the browser, which jsdom does not have.
class Source {
  static all: Source[] = []
  closed = false
  private listeners: Record<string, ((e: { data: string }) => void)[]> = {}
  constructor(readonly url: string) {
    Source.all.push(this)
  }
  addEventListener(kind: string, listener: (e: { data: string }) => void) {
    ;(this.listeners[kind] ??= []).push(listener)
  }
  set onerror(listener: () => void) {
    this.addEventListener('error', listener)
  }
  close() {
    this.closed = true
  }
  tell(kind: string, data: unknown) {
    for (const listener of this.listeners[kind] ?? []) listener({ data: JSON.stringify(data) })
  }
}

async function page(p: Numbers) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) =>
      url === '/api/campaigns/3'
        ? Response.json(campaign(p))
        : Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 }),
    ),
  )
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await flushPromises()
  const said = (name: string) => app.get(`[data-test="${name}"]`).text().replace(/\s+/g, ' ')
  const ask = async () => {
    await app.get('[data-test="stop"]').trigger('click')
    await flushPromises()
    return app.get('[data-test="stop-question"] p').text().replace(/\s+/g, ' ')
  }
  return { app, said, ask }
}

const question = (n: string) =>
  `Gönderim durdurulsun mu? Henüz sonuçlanmamış ${n} mesaj var; en çok bu kadarı iptal edilir. ` +
  'Sağlayıcının kabul ettiği mesajlar geri alınamaz; kesin yanıt alınamayanlar belirsiz kalır. ' +
  'Durdurulan gönderim yeniden başlatılamaz.'

beforeEach(() => {
  Source.all = []
  vi.stubGlobal('EventSource', Source)
})
afterEach(() => {
  vi.unstubAllGlobals()
})

describe('an uncertain message on the page', () => {
  it('is explained in the approved words', async () => {
    const { said } = await page({ uncertain: 5, uncertain_open: 2 })
    expect(said('means-uncertain')).toBe(
      'Belirsiz: Mesaj sağlayıcıya ulaşmış olabilir ama kesin yanıt alınamadı. ' +
        'Kampanya sürerken sonucu netleştirmeye devam ederiz; kişi aynı mesajı iki kez almaz.',
    )
  })
})

describe('the question before a stop', () => {
  it.each<[string, Numbers, string]>([
    ['waiting', { queued: 3 }, '3'],
    ['on their way', { sending: 2 }, '2'],
    ['uncertain and still tried', { uncertain: 5, uncertain_open: 5 }, '5'],
    ['uncertain for good left out', { queued: 1, uncertain: 5 }, '1'],
    ['some of the uncertain open', { uncertain: 5, uncertain_open: 2 }, '2'],
    ['final ones left out', { queued: 1, sent: 7, failed: 6, skipped: 5, cancelled: 4 }, '1'],
    ['all of them, in Turkish', { queued: 1000, sending: 200, uncertain: 40, uncertain_open: 34, sent: 9 }, '1.234'],
  ])('counts every message that is not final: %s', async (_, p, n) => {
    const { ask } = await page(p)
    expect(await ask()).toBe(question(n))
  })

  it('follows the numbers while it is open', async () => {
    const { ask, said } = await page({ queued: 1000, sending: 200, uncertain: 40, uncertain_open: 34 })
    await ask()
    Source.all[0]!.tell('progress', {
      state_text: 'Gönderiliyor',
      progress: progress({ queued: 500, sending: 100, sent: 700, uncertain: 40, uncertain_open: 7 }),
      by_channel: { sms: channel(), email: channel() },
    })
    await flushPromises()
    expect(said('stop-question')).toContain(question('607'))
  })

  it('leaves the sentence of the progress its own numbers', async () => {
    const { said, ask } = await page({ queued: 1000, sending: 200, uncertain: 40, uncertain_open: 34 })
    await ask()
    expect(said('progress')).toContain('1.200 bekliyor')
    expect(said('progress')).toContain('40 belirsiz')
  })
})
