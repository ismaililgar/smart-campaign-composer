import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

afterEach(() => vi.unstubAllGlobals())

const found = ["Brief'te geçen İzmir koşullarda yok.", 'Koşullardaki Van brief\'te geçmiyor.']

async function open(differences: string[] | undefined, more: Record<string, unknown> = {}) {
  const campaign = {
    id: 3, brief: 'bir brief', state: 'ready', state_text: 'Hazır', message: '', can_retry: false, version: 3,
    conditions: { text: 'Şehir: Van' }, channels: { sms: true, email: false }, differences,
    content: { state: 'ready', problem: '', warnings: [], sms: 'bir', subject: '', body: '' }, ...more,
  }
  const counts = { sms: 5, email: 5, total: 5 }
  const numbers = { selected: counts, reachable: counts, everyone: false }
  vi.stubGlobal('fetch', async (url: string) => {
    if (url === '/api/campaigns/3') return Response.json(campaign)
    if (url.endsWith('/recipients')) return Response.json(numbers)
    if (url.endsWith('/approval')) return Response.json({ ...numbers, list: 'x', too_long: {}, repeats: [] })
    return Response.json({ error: 'yok' }, { status: 404 })
  })
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] } })
  await flushPromises()
  return app
}

// Rows 19-21: the marketer sees it where they read the conditions and where they
// approve. It warns and refuses nothing.
describe('what brief and conditions do not share', () => {
  const lists = ['differences', 'approval-differences']

  it('stands beside the conditions and at the approval', async () => {
    const app = await open(found)
    for (const name of lists) {
      expect(app.findAll(`[data-test="${name}"] li`).map((li) => li.text())).toEqual(found)
    }
    // At the approval it comes before the button.
    const html = app.html()
    expect(html.indexOf('data-test="approval-differences"')).toBeLessThan(html.indexOf('data-test="approve"'))
    expect(app.get('[data-test="approve"]').attributes('disabled')).toBeUndefined()
  })

  it('is not there without a difference', async () => {
    for (const none of [[], undefined]) {
      const app = await open(none)
      expect(app.find('[data-test="approve"]').exists()).toBe(true)
      for (const name of lists) expect(app.find(`[data-test="${name}"]`).exists()).toBe(false)
    }
  })

  it('stays beside the conditions of an approved campaign', async () => {
    const app = await open(found, { approved: { approved_at: '2026-03-15T12:34:00+03:00', sms: 5, email: 0 } })
    expect(app.findAll('[data-test="differences"] li')).toHaveLength(2)
    expect(app.find('[data-test="approval-differences"]').exists()).toBe(false)
  })
})
