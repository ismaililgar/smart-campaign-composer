import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

// Row 18: the server has no place for more work and answers 429. The marketer
// sees its text, loses nothing and can ask again with the same button.
const message = 'Şu anda çok sayıda kampanya hazırlanıyor. Biraz sonra yeniden deneyin.'
const full = () => Response.json({ error: message }, { status: 429 })

const texts = { sms: 'kayıtlı SMS', subject: 'kayıtlı konu', body: 'kayıtlı gövde' }
const campaign = (state: string, more: Record<string, unknown> = {}) => ({
  id: 3, brief: 'Herkese indirim', state, state_text: `Durum: ${state}`, message: '', can_retry: false, version: 4, ...more,
})

let mounted: VueWrapper | undefined
afterEach(() => {
  mounted?.unmount()
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

async function open(path: string, shown?: unknown) {
  const posts: { url: string; body: string }[] = []
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (init?.method === 'POST') {
      posts.push({ url, body: (init.body as string | undefined) ?? '' })
      return full()
    }
    if (url === '/api/campaigns/3' && shown) return Response.json(shown)
    if (url === '/api/campaigns') return Response.json({ campaigns: [] })
    return Response.json({ error: 'yok' }, { status: 404 })
  })
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push(path)
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] }, attachTo: document.body })
  mounted = app
  await flushPromises()
  const button = (name: string) => app.findAll('button').find((b) => b.text() === name)!
  // press clicks and expects the refusal, and the button ready for another try.
  const press = async (name: string) => {
    ;(button(name).element as HTMLButtonElement).click()
    await flushPromises()
    expect(app.findAll('[role="alert"]').map((a) => a.text())).toContain(message)
    expect((button(name).element as HTMLButtonElement).disabled).toBe(false)
  }
  return { app, router, posts, press }
}

describe('when no place is free', () => {
  it('keeps the brief, and sending it again is the same wish', async () => {
    const { app, router, posts, press } = await open('/')
    await app.get('#brief').setValue('Uzun uzun yazılmış brief')
    await press('Gönder')
    expect((app.get('#brief').element as HTMLTextAreaElement).value).toBe('Uzun uzun yazılmış brief')
    expect(router.currentRoute.value.path).toBe('/')
    await press('Gönder')
    expect(posts).toHaveLength(2)
    expect(posts[1]).toEqual(posts[0])
  })

  it('keeps the answers', async () => {
    const questions = { round: 1, items: [{ text: 'Kimlere?', options: ['Herkese', 'Yenilere'] }] }
    const { app, posts, press } = await open('/campaigns/3', campaign('question', { questions }))
    await app.get('[data-test="typed"]').setValue('yalnızca İzmirlilere')
    await press('Cevapla')
    expect((app.get('[data-test="typed"]').element as HTMLTextAreaElement).value).toBe('yalnızca İzmirlilere')
    await press('Cevapla')
    expect(posts[1]).toEqual(posts[0])
  })

  it('says so at "Tekrar dene"', async () => {
    const { posts, press } = await open('/campaigns/3', campaign('failed', { can_retry: true }))
    await press('Tekrar dene')
    await press('Tekrar dene')
    expect(posts.map((p) => p.url)).toEqual(Array(2).fill('/api/campaigns/3/segment'))
  })

  it('says so at "Yeniden üret" and leaves the texts', async () => {
    const content = { state: 'ready', problem: '', warnings: [], ...texts }
    const { app, posts, press } = await open('/campaigns/3', campaign('ready', { conditions: { text: 'Herkes' }, channels: { sms: true, email: true }, content }))
    await press('Yeniden üret')
    const all = app.text() + app.findAll('textarea, input').map((f) => (f.element as HTMLInputElement).value).join(' ')
    for (const text of Object.values(texts)) expect(all).toContain(text)
    expect(posts.map((p) => p.url)).toEqual(['/api/campaigns/3/content'])
  })
})
