import { flushPromises, mount, type DOMWrapper, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '../App.vue'
import { routes } from '../routes'

type Answer = () => Promise<Response> | Response

const json = (body: unknown, status = 200) => () => Response.json(body, { status })
const lost: Answer = () => Promise.reject(new TypeError('offline'))

const brief = 'Alışveriş yapmayanlara SMS gönder'

function campaign(state: string, more: Record<string, unknown> = {}) {
  return { id: 3, brief, state, state_text: `Durum: ${state}`, message: '', can_retry: false, ...more }
}

const items = [
  { text: '“alışveriş yapmayan” ile hangisini kastediyorsunuz?', options: ['Son 30 gündür almayan', 'Sepetten sonra almayan'] },
  { text: 'Mesaj kimlere gitsin?', options: ['Herkese', 'Yeni üyelere', 'Eski üyelere', 'İzmirlilere'] },
]

const asking = (round = 1, questions = items, more: Record<string, unknown> = {}) =>
  campaign('question', { questions: { round, items: questions }, ...more })

const answered = [
  { question: items[0]!.text, answer: 'Sepetten sonra almayan', typed: false },
  { question: items[1]!.text, answer: 'yalnızca Ankaralılara', typed: true },
]

const conditions = { text: 'Şehir: İzmir' }
const counts = {
  selected: { sms: 10, email: 10, total: 10 },
  reachable: { sms: 20, email: 20, total: 20 },
  everyone: false,
}

function stub(first: unknown, more: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = {
    'GET /api/llm': json({ mock: true, examples: ['Birinci örnek brief', 'İkinci örnek brief'] }),
    'GET /api/campaigns/3': json(first),
    'GET /api/campaigns/3/recipients': json(counts),
    'POST /api/campaigns/3/answers': json({ id: 3 }, 202),
    ...more,
  }
  const fetch = vi.fn(async (url: string, init?: RequestInit) => {
    const answer = all[`${init?.method ?? 'GET'} ${url}`]
    return answer ? answer() : Response.json({ error: 'Böyle bir kampanya yok.' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  const posts = () =>
    fetch.mock.calls.filter(([, init]) => init?.method === 'POST').map(([url, init]) => ({
      url,
      body: JSON.parse((init!.body as string | undefined) ?? 'null') as unknown,
    }))
  const reads = () => fetch.mock.calls.filter(([url, init]) => url === '/api/campaigns/3' && !init?.method).length
  return { fetch, all, posts, reads }
}

let mounted: VueWrapper | undefined

async function settle() {
  if (vi.isFakeTimers()) await vi.advanceTimersByTimeAsync(0)
  else await flushPromises()
}

// open mounts the page in the document, where a click on a button submits.
async function open() {
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.push('/campaigns/3')
  await router.isReady()
  const app = mount(App, { global: { plugins: [router] }, attachTo: document.body })
  mounted = app
  await settle()
  return { app, router }
}

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.innerHTML = ''
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

type Box = DOMWrapper<Element>

// part is the element with that data-test name, which has to be there.
function part(app: VueWrapper, name: string) {
  const found = app.find(`[data-test="${name}"]`)
  expect(found.exists(), name).toBe(true)
  return found
}
const form = (app: VueWrapper) => part(app, 'questions')
const fieldsets = (app: VueWrapper) => form(app).findAll('fieldset')
const radios = (app: VueWrapper, q: number) => fieldsets(app)[q]!.findAll('input[type="radio"]')
const typed = (app: VueWrapper, q: number) => fieldsets(app)[q]!.get('[data-test="typed"]')
const button = (app: VueWrapper) => form(app).get('[data-test="answer"]').element as HTMLButtonElement
const label = (radio: Box) => [...((radio.element as HTMLInputElement).labels ?? [])].map((l) => l.textContent!.trim()).join(' ')

const choose = (app: VueWrapper, q: number, option: number) => radios(app, q)[option - 1]!.setValue()
const write = (app: VueWrapper, q: number, text: string) => typed(app, q).setValue(text)

async function press(app: VueWrapper) {
  button(app).click()
  await settle()
}

// filled is what the form holds: the checked radio and the typed text of each question.
const filled = (app: VueWrapper) =>
  fieldsets(app).map((_, q) => ({
    checked: radios(app, q).findIndex((r) => (r.element as HTMLInputElement).checked),
    text: (typed(app, q).element as HTMLTextAreaElement).value,
  }))
const empty = items.map(() => ({ checked: -1, text: '' }))

// fill answers the first question with option 2 and the second in words.
async function fill(app: VueWrapper) {
  await choose(app, 0, 2)
  await write(app, 1, 'yalnızca Ankaralılara')
}
const chosen = [
  { checked: 1, text: '' },
  { checked: 4, text: 'yalnızca Ankaralılara' },
]
const sent = (round = 1) => ({
  url: '/api/campaigns/3/answers',
  body: { round, answers: [{ option: 2 }, { text: 'yalnızca Ankaralılara' }] },
})

const alerts = (app: VueWrapper) => app.findAll('[role="alert"]').map((a) => a.text())
const retryButton = (app: VueWrapper) => app.findAll('button').find((b) => b.text() === 'Tekrar dene')
const shownAnswers = (app: VueWrapper) =>
  part(app, 'answered').findAll('li').map((li) => li.text().replace(/\s+/g, ' '))

function expectAnswers(app: VueWrapper) {
  const rows = shownAnswers(app)
  expect(rows).toHaveLength(2)
  for (const [i, entry] of answered.entries()) {
    expect(rows[i]).toContain(entry.question)
    expect(rows[i]).toContain(entry.answer)
    expect(rows[i]).toContain(entry.typed ? '(yazdınız)' : '(seçenek)')
    expect(rows[i]).not.toContain(entry.typed ? '(seçenek)' : '(yazdınız)')
  }
}

// Row 25.
describe('the questions of a campaign', () => {
  it('shows every question at once, with its options and a free text', async () => {
    stub(asking())
    const { app } = await open()
    expect(app.findAll('h2, h3, h4, legend').some((h) => h.text().includes('Soru'))).toBe(true)
    expect(fieldsets(app)).toHaveLength(2)
    for (const [q, item] of items.entries()) {
      expect(fieldsets(app)[q]!.get('legend').text()).toBe(item.text)
      expect(radios(app, q).map(label)).toEqual([...item.options, expect.stringContaining('Başka bir cevap')])
      expect(typed(app, q).element.tagName).toBe('TEXTAREA')
      expect(typed(app, q).attributes('maxlength')).toBeUndefined() // it would cut emoji at 250
    }
    expect(app.text()).toContain('Şifre, anahtar ya da kart numarası gerekmez; yazmayın.')
    expect(app.text()).toContain('Seçenekleri LLM önerdi.')
    expect(form(app).get('[data-test="answer"]').text()).toBe('Cevapla')
    expect(filled(app)).toEqual(empty)
  })

  it('shows a single question', async () => {
    stub(asking(1, [items[0]!]))
    const { app } = await open()
    expect(fieldsets(app)).toHaveLength(1)
    await choose(app, 0, 1)
    expect(button(app).disabled).toBe(false)
  })

  it('does not advise another brief while an answer is awaited', async () => {
    stub(asking())
    const { app } = await open()
    expect(app.text()).not.toContain("Brief'i değiştirip")
  })

  it('cannot be sent until every question has an option or a text', async () => {
    const { posts } = stub(asking())
    const { app } = await open()
    expect(button(app).disabled).toBe(true)
    await choose(app, 0, 1)
    expect(button(app).disabled).toBe(true)
    await press(app)
    await choose(app, 1, 4)
    expect(button(app).disabled).toBe(false)
    expect(filled(app).map((f) => f.checked)).toEqual([0, 3])
    expect(posts()).toEqual([])
  })

  it.each(['', '   ', ' \n\t ', '\u200B', '\u2060\u200B '])('takes %j for no text', async (text) => {
    stub(asking())
    const { app } = await open()
    await choose(app, 0, 1)
    await radios(app, 1)[4]!.setValue()
    await write(app, 1, text)
    expect(button(app).disabled).toBe(true)
    await write(app, 1, 'İzmirlilere')
    expect(button(app).disabled).toBe(false)
  })

  it('selects the free text by typing, and sends the option when one is chosen after it', async () => {
    const { posts } = stub(asking())
    const { app } = await open()
    await choose(app, 0, 1)
    await write(app, 0, 'başka bir şey')
    expect(filled(app)[0]!.checked).toBe(2)
    await choose(app, 0, 2)
    await write(app, 1, 'yalnızca Ankaralılara')
    expect(filled(app)[1]!.checked).toBe(4)
    await press(app)
    expect(posts()).toEqual([sent()])
  })

  it('sends the round and the answers, and follows the preparation', async () => {
    vi.useFakeTimers()
    const { all, posts } = stub(asking())
    all['POST /api/campaigns/3/answers'] = () => {
      all['GET /api/campaigns/3'] = json(campaign('preparing', { answered }))
      return Response.json({ id: 3 }, { status: 202 })
    }
    const { app } = await open()
    await fill(app)
    await press(app)
    expect(posts()).toEqual([sent()])
    expect(app.text()).toContain('Segment hazırlanıyor')
    expect(app.find('[data-test="questions"]').exists()).toBe(false)
    all['GET /api/campaigns/3'] = json(campaign('ready', { conditions, answered }))
    await vi.advanceTimersByTimeAsync(2000)
    expect(app.get('[data-test="conditions"]').text()).toContain('Şehir: İzmir')
    expectAnswers(app)
    expect(alerts(app)).toEqual([])
  })

  it('sends once for a double click', async () => {
    const { posts } = stub(asking(), { 'POST /api/campaigns/3/answers': () => new Promise<Response>(() => {}) })
    const { app } = await open()
    await fill(app)
    button(app).click()
    button(app).click()
    await settle()
    expect(button(app).disabled).toBe(true)
    button(app).click()
    await settle()
    expect(posts()).toHaveLength(1)
  })

  it('shows the refusal of an answer and keeps every choice and text', async () => {
    const message = 'Cevapta API anahtarı olamaz.'
    const { posts } = stub(asking(), { 'POST /api/campaigns/3/answers': json({ error: message }, 400) })
    const { app } = await open()
    await fill(app)
    await press(app)
    expect(alerts(app)).toContain(message)
    expect(filled(app)).toEqual(chosen)
    expect(button(app).disabled).toBe(false)
    await press(app)
    expect(posts()).toEqual([sent(), sent()])
  })

  it.each<[string, Answer, string]>([
    ['the answer is lost', lost, ''],
    ['the server fails', json({ error: 'Cevap kaydedilemedi.' }, 500), 'Cevap kaydedilemedi.'],
    ['the answer is no JSON', () => new Response('<html>', { status: 502 }), ''],
  ])('keeps everything when %s and the question is still open', async (_, failing, message) => {
    const { posts, reads } = stub(asking(), { 'POST /api/campaigns/3/answers': failing })
    const { app } = await open()
    await fill(app)
    const before = reads()
    await press(app)
    expect(reads()).toBeGreaterThan(before)
    expect(alerts(app)).toHaveLength(1)
    expect(alerts(app)[0]).toContain(message)
    expect(filled(app)).toEqual(chosen)
    await press(app)
    expect(posts()).toEqual([sent(), sent()])
  })

  it('keeps everything when neither the answer nor the campaign arrives', async () => {
    const { all } = stub(asking(), { 'POST /api/campaigns/3/answers': lost })
    const { app } = await open()
    await fill(app)
    all['GET /api/campaigns/3'] = lost
    await press(app)
    expect(alerts(app).length).toBeGreaterThan(0)
    expect(filled(app)).toEqual(chosen)
  })

  it.each<[string, unknown]>([
    ['is being prepared', campaign('preparing', { answered })],
    ['is ready', campaign('ready', { conditions, answered })],
  ])('shows no error for a lost answer when the campaign %s', async (_, now) => {
    const { all } = stub(asking())
    all['POST /api/campaigns/3/answers'] = () => {
      all['GET /api/campaigns/3'] = json(now)
      return Promise.reject(new TypeError('offline'))
    }
    const { app } = await open()
    await fill(app)
    await press(app)
    expectAnswers(app)
    expect(app.find('[data-test="questions"]').exists()).toBe(false)
    expect(alerts(app)).toEqual([])
  })

  it.each<[string, Answer]>([
    ['an accepted answer', json({ id: 3 }, 202)],
    ['a lost answer', lost],
  ])('shows an empty form and no error for a new round after %s', async (_, result) => {
    const { all, posts } = stub(asking())
    let first = true
    all['POST /api/campaigns/3/answers'] = () => {
      if (!first) return Response.json({ id: 3 }, { status: 202 })
      first = false
      // The same questions again: only the round tells them apart.
      all['GET /api/campaigns/3'] = json(asking(2, items, { answered }))
      return result()
    }
    const { app } = await open()
    await fill(app)
    await press(app)
    expect(filled(app)).toEqual(empty)
    expect(button(app).disabled).toBe(true)
    expect(alerts(app)).toEqual([])
    expectAnswers(app)
    await fill(app)
    await press(app)
    expect(posts()).toEqual([sent(1), sent(2)])
  })

  it('shows an empty form for a round that comes after the preparation', async () => {
    vi.useFakeTimers()
    const { all } = stub(asking())
    all['POST /api/campaigns/3/answers'] = () => {
      all['GET /api/campaigns/3'] = json(campaign('preparing', { answered }))
      return Response.json({ id: 3 }, { status: 202 })
    }
    const { app } = await open()
    await fill(app)
    await press(app)
    all['GET /api/campaigns/3'] = json(asking(2, items, { answered }))
    await vi.advanceTimersByTimeAsync(2000)
    expect(filled(app)).toEqual(empty)
    expect(button(app).disabled).toBe(true)
  })

  it('keeps the refusal of another tab and shows the stored answers', async () => {
    vi.useFakeTimers()
    const message = 'Bu soru başka cevaplarla yanıtlandı.'
    const { all } = stub(asking())
    all['POST /api/campaigns/3/answers'] = () => {
      all['GET /api/campaigns/3'] = json(campaign('preparing', { answered }))
      return Response.json({ error: message }, { status: 409 })
    }
    const { app } = await open()
    await choose(app, 0, 1)
    await choose(app, 1, 1)
    await press(app)
    expect(alerts(app)).toContain(message)
    expectAnswers(app)
    all['GET /api/campaigns/3'] = json(campaign('ready', { conditions, answered }))
    await vi.advanceTimersByTimeAsync(3000)
    expect(alerts(app)).toContain(message)
    expectAnswers(app)
    expect(app.find('[data-test="questions"]').exists()).toBe(false)
  })

  it('keeps the refusal when another tab has moved to the next round', async () => {
    const message = 'Bu soru artık açık değil.'
    const { all } = stub(asking())
    all['POST /api/campaigns/3/answers'] = () => {
      all['GET /api/campaigns/3'] = json(asking(2, items, { answered }))
      return Response.json({ error: message }, { status: 409 })
    }
    const { app } = await open()
    await fill(app)
    await press(app)
    expect(alerts(app)).toContain(message)
    expect(filled(app)).toEqual(empty)
    expectAnswers(app)
  })

  it('takes no choice and no text to the question of another campaign', async () => {
    const { posts } = stub(asking(), {
      'GET /api/campaigns/4': json({ ...asking(), id: 4, brief: 'başka brief' }),
    })
    const { app, router } = await open()
    await fill(app)
    await router.push('/campaigns/4')
    await settle()
    expect(app.text()).toContain('başka brief')
    expect(filled(app)).toEqual(empty)
    expect(posts()).toEqual([])
  })
})

// Row 25: stored answers stay visible up to the approval.
describe('the answers of a campaign', () => {
  const receipt = { approved_at: '2026-03-15T12:34:00+03:00', sms: 10, email: 10 }

  it.each<[string, Record<string, unknown>]>([
    ['being prepared', campaign('preparing', { answered })],
    ['ready', campaign('ready', { conditions, answered })],
    ['approved', campaign('ready', { conditions, answered, approved: receipt })],
    ['unsupported', campaign('unsupported', { answered })],
    ['to be rewritten', campaign('rewrite', { answered })],
    ['not recognized', campaign('not_recognized', { answered })],
    ['failed', campaign('failed', { answered, can_retry: true })],
    ['interrupted', campaign('interrupted', { answered, can_retry: true })],
  ])('are shown when it is %s', async (_, shown) => {
    stub(shown)
    const { app } = await open()
    expectAnswers(app)
  })

  it('are shown beside the next question', async () => {
    stub(asking(2, items, { answered }))
    const { app } = await open()
    expectAnswers(app)
    expect(fieldsets(app)).toHaveLength(2)
  })
})

// Row 25: what the LLM and the marketer wrote is text, never markup.
describe('HTML in questions and answers', () => {
  const html = '<img src=x onerror="alert(1)"><b>kalın</b><a href="javascript:alert(3)">tıkla</a>'
  const noElement = (app: VueWrapper) => {
    for (const element of ['img', 'b', 'a[href^="javascript"]']) {
      expect(app.find(element).exists(), element).toBe(false)
    }
  }

  it('is shown as text in a question and its options', async () => {
    stub(asking(1, [{ text: `soru ${html}`, options: [`bir ${html}`, `iki ${html}`] }]))
    const { app } = await open()
    expect(fieldsets(app)[0]!.get('legend').text()).toBe(`soru ${html}`)
    expect(radios(app, 0).slice(0, 2).map(label)).toEqual([`bir ${html}`, `iki ${html}`])
    noElement(app)
  })

  it('is shown as text in an answered question', async () => {
    stub(campaign('unsupported', { answered: [{ question: `soru ${html}`, answer: `cevap ${html}`, typed: true }] }))
    const { app } = await open()
    const rows = shownAnswers(app)
    expect(rows[0]).toContain(`soru ${html}`)
    expect(rows[0]).toContain(`cevap ${html}`)
    noElement(app)
  })
})

// Rows 16 to 18: the screen marks the defaults that were used.
describe('the settings of a ready segment', () => {
  const settings = (channel: string, tone: string, byDefault: [boolean, boolean, boolean]) => [
    { name: 'Kanal', value: channel, default: byDefault[0] },
    { name: 'Ton', value: tone, default: byDefault[1] },
    { name: 'Dil', value: 'Türkçe', default: byDefault[2] },
  ]

  it.each([
    [
      settings('SMS ve e-posta', '“Samimi ama kısa”', [true, false, true]),
      ['Kanal: SMS ve e-posta (varsayılan)', 'Ton: “Samimi ama kısa”', 'Dil: Türkçe (varsayılan)'],
    ],
    [
      settings('SMS', 'nötr ve kısa', [false, true, false]),
      ['Kanal: SMS', 'Ton: nötr ve kısa (varsayılan)', 'Dil: Türkçe'],
    ],
    [
      settings('E-posta', 'nötr ve kısa', [false, true, true]),
      ['Kanal: E-posta', 'Ton: nötr ve kısa (varsayılan)', 'Dil: Türkçe (varsayılan)'],
    ],
  ])('are listed with a mark on each default: %j', async (given, shown) => {
    stub(campaign('ready', { conditions, settings: given }))
    const { app } = await open()
    const rows = part(app, 'settings').findAll('li')
    expect(rows.map((li) => li.text().replace(/\s+/g, ' '))).toEqual(shown)
  })
})

// Row 26.
describe('a new campaign from the brief of one that cannot go on', () => {
  const link = (app: VueWrapper) => part(app, 'reuse')

  it.each<[string, Record<string, unknown>, boolean]>([
    ['question', asking(), false],
    ['question without a stored round', campaign('question', { can_retry: true }), true],
    ['unsupported', campaign('unsupported', { can_retry: true }), true],
    ['not_recognized', campaign('not_recognized', { can_retry: true }), true],
    ['rewrite', campaign('rewrite'), false],
    ['failed', campaign('failed', { can_retry: true }), true],
  ])('is offered for %s', async (_, shown, retries) => {
    stub(shown)
    const { app } = await open()
    expect(link(app).text()).toBe("Bu brief'le yeni kampanya")
    expect(link(app).attributes('href')).toBe('/?from=3')
    expect(retryButton(app) !== undefined).toBe(retries)
  })

  it('stands beside what a brief to be rewritten says, with no form', async () => {
    const message = "İki tur sorudan sonra da brief netleşmedi. Brief'i yeniden yazın."
    stub(campaign('rewrite', { state_text: 'Brief yeniden yazılmalı', message }))
    const { app } = await open()
    expect(app.text()).toContain('Brief yeniden yazılmalı')
    expect(app.text()).toContain(message)
    expect(app.find('[data-test="questions"]').exists()).toBe(false)
    expect(link(app).attributes('href')).toBe('/?from=3')
  })

  it('stands beside the examples of a brief that was not recognized', async () => {
    stub(campaign('not_recognized', { message: 'Mock LLM “hariç” sözcüğünü anlayamadı.', can_retry: true }))
    const { app } = await open()
    expect(app.text()).toContain('“hariç”')
    expect(app.text()).toContain('Birinci örnek brief')
    expect(app.text()).toContain('İkinci örnek brief')
    expect(link(app).exists()).toBe(true)
  })

  it('opens the start page with the brief in the field and sends nothing', async () => {
    const { posts } = stub(campaign('rewrite'), {
      'GET /api/people/count': json({ count: 5000 }),
      'GET /api/campaigns': json({ campaigns: [] }),
    })
    const { app, router } = await open()
    await link(app).trigger('click', { button: 0 })
    await settle()
    expect(router.currentRoute.value.fullPath).toBe('/?from=3')
    expect((app.get('textarea').element as HTMLTextAreaElement).value).toBe(brief)
    expect(posts()).toEqual([])
  })
})

// Row 25: from the trial in the browser. The same question came back without a word.
describe('a question that comes again', () => {
  const again = 'Önceki cevabınız anlaşılamadı.'
  it('says that the answer to it was not understood, and only there', async () => {
    stub(asking(2, items, { answered: [{ question: items[1]!.text, answer: 'bilmiyorum', typed: true }] }))
    const { app } = await open()
    expect(fieldsets(app)[1]!.text()).toContain(again)
    expect(fieldsets(app)[0]!.text()).not.toContain(again)
  })

  it('is not claimed in the first round', async () => {
    stub(asking())
    const { app } = await open()
    expect(form(app).text()).not.toContain(again)
  })
})

// From the user, 2026-12-29: counted in characters, as the server does, and
// never cut without a word.
describe('the length of a typed answer', () => {
  const count = (app: VueWrapper) => fieldsets(app)[1]!.get('[data-test="count"]').text()
  it.each([
    ['letters', 'ğ'],
    ['emoji', '🎉'],
  ])('is 500 characters of %s', async (_, character) => {
    const { posts } = stub(asking())
    const { app } = await open()
    await choose(app, 0, 2)
    const text = character.repeat(500)
    await write(app, 1, text)
    expect(count(app)).toBe('500 / 500 karakter')
    expect(button(app).disabled).toBe(false)
    await press(app)
    expect(posts()[0]!.body).toEqual({ round: 1, answers: [{ option: 2 }, { text }] })
  })

  it('says what is too much, keeps the text and does not send it', async () => {
    const { posts } = stub(asking())
    const { app } = await open()
    await choose(app, 0, 2)
    const text = '🎉'.repeat(503)
    await write(app, 1, text)
    expect(count(app)).toBe('503 / 500 karakter. 3 karakter silin.')
    expect(button(app).disabled).toBe(true)
    await press(app)
    expect(posts()).toHaveLength(0)
    expect((typed(app, 1).element as HTMLTextAreaElement).value).toBe(text)
    // An option instead of the text can be sent.
    await choose(app, 1, 1)
    expect(button(app).disabled).toBe(false)
  })

  it('is not shown before something is typed', async () => {
    stub(asking())
    const { app } = await open()
    expect(app.find('[data-test="count"]').exists()).toBe(false)
  })
})
