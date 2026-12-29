import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

afterEach(() => vi.unstubAllGlobals())

// Row 17: what the marketer reads about who made the conditions and the texts.
async function open(segmentBy: string, content: Record<string, unknown>, more: Record<string, unknown> = {}) {
  const campaign = {
    id: 3, brief: 'bir brief', state: 'ready', state_text: 'Hazır', message: '', can_retry: false, version: 3,
    conditions: { text: 'Herkes' }, channels: { sms: true, email: true }, segment_by: segmentBy,
    content: { state: 'ready', problem: '', warnings: [], sms: 'bir', subject: 'iki', body: 'üç', ...content }, ...more,
  }
  vi.stubGlobal('fetch', async (url: string) =>
    url === '/api/campaigns/3' ? Response.json(campaign) : Response.json({ error: 'yok' }, { status: 404 }))
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await flushPromises()
  const text = (name: string) => {
    const found = app.find(`[data-test="${name}"]`)
    return found.exists() ? found.text() : ''
  }
  const said = { segment: text('segment-by'), texts: text('content-by') }
  app.unmount()
  return said
}

describe('who made a campaign', () => {
  it('names the mock and the model, each at its part', async () => {
    expect(await open('mock', { by: 'claude-sonnet-5-6' })).toEqual({
      segment: 'Koşulları hazırlayan: mock LLM', texts: 'Metinleri yazan: claude-sonnet-5-6',
    })
    expect(await open('claude-sonnet-5-6', { by: 'mock' })).toEqual({
      segment: 'Koşulları hazırlayan: claude-sonnet-5-6', texts: 'Metinleri yazan: mock LLM',
    })
  })

  it('says it of an approved campaign too', async () => {
    const approved = { approved_at: '2026-03-15T12:34:00+03:00', sms: 1, email: 1 }
    expect(await open('mock', { by: 'mock' }, { approved })).toEqual({
      segment: 'Koşulları hazırlayan: mock LLM', texts: 'Metinleri yazan: mock LLM',
    })
  })

  it('says of a text what was done by hand', async () => {
    expect((await open('mock', { by: 'mock', typed: true })).texts).toBe('Metinleri yazan: mock LLM, sonra elle düzenlendi')
    expect((await open('mock', { by: '', typed: true })).texts).toBe('Metinler elle yazıldı')
  })

  it('names nobody without a text or without a name', async () => {
    const none = { by: '', sms: '', subject: '', body: '', state: 'failed', problem: 'İçerik hazırlanamadı.' }
    expect(await open('', none)).toEqual({ segment: '', texts: '' })
  })
})
