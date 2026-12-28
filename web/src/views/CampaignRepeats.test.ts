import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })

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
    content: { state: 'ready', problem: '', warnings: [], sms: 'SMS', subject: 'Konu', body: 'Gövde' },
    ...more,
  }
}

const repeat = (id: number) => ({
  id,
  approved_at: '2025-03-01T10:00:00+03:00',
  same_brief: true,
  same_rule: true,
})

const preview = (list: string, ids: number[]) => ({
  selected: { sms: 12, email: 9, total: 15 },
  reachable: { sms: 33, email: 29, total: 44 },
  everyone: false,
  list,
  too_long: {},
  repeats: ids.map(repeat),
})

afterEach(() => {
  vi.unstubAllGlobals()
})

// Row 57: the approval is also read again without a refused approval.
describe('a repeat that appears when the approval is read again', () => {
  it('takes the confirmation back', async () => {
    const url = '/api/campaigns/3/approval'
    const changed = campaign({ version: 4, channels: { sms: false, email: true } })
    const answers: Record<string, Answer> = {
      'GET /api/campaigns/3': json(campaign()),
      'GET /api/campaigns/3/recipients': json(preview('', [])),
      [`GET ${url}`]: json(preview('abc', [27])),
      [`POST ${url}`]: json({ approved_at: '2026-03-15T12:00:00+03:00', sms: 0, email: 9 }),
    }
    answers['PUT /api/campaigns/3/channels'] = () => {
      answers['GET /api/campaigns/3'] = json(changed)
      answers[`GET ${url}`] = json(preview('def', [27, 41]))
      return Response.json(changed)
    }
    const fetch = vi.fn(async (u: string, init?: RequestInit) => {
      const answer = answers[`${init?.method ?? 'GET'} ${u}`]
      return answer ? answer() : Response.json({ error: 'Böyle bir uç nokta yok.' }, { status: 404 })
    })
    vi.stubGlobal('fetch', fetch)
    const posts = () => fetch.mock.calls.filter(([, init]) => init?.method === 'POST')

    const router = createRouter({ history: createMemoryHistory(), routes })
    router.push('/campaigns/3')
    await router.isReady()
    const app = mount(App, { global: { plugins: [router] } })
    await flushPromises()
    const box = () => app.get('input[type="checkbox"][data-test="confirm-repeats"]')
    const button = () => app.get('button[data-test="approve"]')

    await box().setValue(true)
    expect((button().element as HTMLButtonElement).disabled).toBe(false)
    await app.get('input[data-test="channel-sms"]').setValue(false)
    await flushPromises()

    expect(app.get('[data-test="repeats"]').text()).toContain('41')
    expect((box().element as HTMLInputElement).checked).toBe(false)
    expect((button().element as HTMLButtonElement).disabled).toBe(true)
    await button().trigger('click')
    expect(posts()).toEqual([])

    await box().setValue(true)
    await button().trigger('click')
    await flushPromises()
    expect(posts()).toHaveLength(1)
    expect(JSON.parse(String(posts()[0]![1]?.body))).toEqual({ version: 4, list: 'def', repeats: [27, 41] })
  })
})
