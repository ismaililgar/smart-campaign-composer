import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import HomeView from './HomeView.vue'

function stubFetch(response: () => Promise<Response>) {
  const fetch = vi.fn<typeof globalThis.fetch>(response)
  vi.stubGlobal('fetch', fetch)
  return fetch
}

afterEach(() => vi.unstubAllGlobals())

describe('HomeView', () => {
  it('shows that it is loading', () => {
    stubFetch(() => new Promise(() => {}))
    expect(mount(HomeView).text()).toContain('Yükleniyor')
  })

  it('shows the number of people', async () => {
    const fetch = stubFetch(async () => Response.json({ count: 5000 }))
    const view = mount(HomeView)
    await flushPromises()
    expect(fetch).toHaveBeenCalledWith('/api/people/count')
    expect(view.text()).toContain('Sistemdeki kişi sayısı')
    expect(view.text()).toContain('5.000')
    expect(view.text()).not.toContain('Yükleniyor')
  })

  it.each([
    ['the server fails', async () => Response.json({ error: 'x' }, { status: 500 })],
    ['the network fails', async () => Promise.reject(new TypeError('offline'))],
    ['the answer is not a count', async () => Response.json({})],
  ])('shows an error when %s and can try again', async (_, response) => {
    stubFetch(response)
    const view = mount(HomeView)
    await flushPromises()
    expect(view.get('[role="alert"]').text()).toContain('Kişi sayısı alınamadı')

    stubFetch(async () => Response.json({ count: 5000 }))
    await view.get('button').trigger('click')
    await flushPromises()
    expect(view.find('[role="alert"]').exists()).toBe(false)
    expect(view.text()).toContain('5.000')
  })
})
