export interface PeopleCount {
  count: number
}

export async function fetchPeopleCount(): Promise<number> {
  const response = await fetch('/api/people/count')
  if (!response.ok) {
    throw new Error(`HTTP ${response.status}`)
  }
  const body = (await response.json()) as Partial<PeopleCount>
  if (typeof body.count !== 'number') {
    throw new Error('unexpected response')
  }
  return body.count
}

// ApiError carries the text the screen shows.
export class ApiError extends Error {
  // The server said no (a 4xx). Otherwise what became of the request is unknown.
  readonly refused: boolean

  constructor(message: string, status = 0) {
    super(message)
    this.refused = status >= 400 && status < 500
  }
}

// request returns the JSON of the answer. general is shown when the server says
// nothing that can be shown. The change may have been stored all the same, so it
// never says that it was not.
async function request<T>(general: string, url: string, init?: RequestInit): Promise<T> {
  let response: Response | undefined
  let body: unknown
  try {
    response = await (init ? fetch(url, init) : fetch(url))
    body = await response.json()
  } catch {
    throw new ApiError(general, response?.status)
  }
  if (!response.ok) {
    const error = (body as { error?: unknown } | null)?.error
    throw new ApiError(typeof error === 'string' ? error : general, response.status)
  }
  return body as T
}

export interface CampaignSummary {
  id: number
  brief: string
  state: string
  state_text: string
  // Not every message is final.
  sending?: boolean
}

export interface LLMInfo {
  mock: boolean
  examples: string[] | null
}

export async function fetchCampaigns(): Promise<CampaignSummary[]> {
  const general = 'Kampanyalar alınamadı.'
  const body = await request<{ campaigns?: CampaignSummary[] }>(general, '/api/campaigns')
  if (!Array.isArray(body.campaigns)) throw new ApiError(general)
  return body.campaigns
}

export function fetchLLM(): Promise<LLMInfo> {
  return request<LLMInfo>('Model bilgisi alınamadı.', '/api/llm')
}

// key stands for one wish of one brief: the server keeps one campaign for it.
export async function createCampaign(brief: string, key: string): Promise<number> {
  const general = 'Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.'
  const body = await request<{ id?: number }>(general, '/api/campaigns', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Idempotency-Key': key },
    body: JSON.stringify({ brief }),
  })
  if (typeof body.id !== 'number') throw new ApiError(general)
  return body.id
}

export interface Condition {
  text: string
  children?: Condition[]
}

export interface Channels {
  sms: boolean
  email: boolean
}

export interface Texts {
  sms: string
  subject: string
  body: string
}

export interface Content extends Texts {
  state: 'none' | 'running' | 'interrupted' | 'failed' | 'ready'
  problem: string
  warnings: string[]
  // Typed by hand, not written by the LLM.
  typed?: boolean
  // The LLM that wrote it: "mock", the name of a model, or empty.
  by?: string
}

// Receipt is what an approval did.
export interface Receipt {
  approved_at: string
  sms: number
  email: number
}

// Progress is where the messages of an approved campaign stand.
export interface Progress {
  queued: number
  sending: number
  sent: number
  failed: number
  skipped: number
  uncertain: number
  completed: boolean
  // Left out while there is no stop.
  cancelled?: number
  stopped?: boolean
  // Of uncertain, those still being tried. Left out while there is none.
  uncertain_open?: number
}

export interface ChannelProgress {
  queued: number
  sending: number
  sent: number
  failed: number
  skipped: number
  uncertain: number
  cancelled: number
  per_second: number
}

export interface ByChannel {
  sms: ChannelProgress
  email: ChannelProgress
}

// Summary is all that changes while a campaign is sent.
export interface Summary {
  state_text: string
  progress: Progress
  by_channel: ByChannel
}

// The questions that wait for an answer.
export interface Questions {
  round: number
  items: { text: string; options: string[] }[]
}

export interface Answered {
  question: string
  answer: string
  typed: boolean
}

// An option is counted from 1.
export type Answer = { option: number } | { text: string }

export interface Setting {
  name: string
  value: string
  default: boolean
}

export interface Campaign extends Omit<CampaignSummary, 'sending'> {
  message: string
  can_retry: boolean
  conditions?: Condition
  // Only while a round is open.
  questions?: Questions
  answered?: Answered[]
  settings?: Setting[]
  // Of a campaign with a ready segment.
  version?: number
  // The LLM that made the conditions, as in Content.
  segment_by?: string
  // Where the brief and the conditions may not agree.
  differences?: string[]
  channels?: Channels
  content?: Content
  approved?: Receipt
  progress?: Progress
  by_channel?: ByChannel
}

export interface ChannelCounts {
  sms: number
  email: number
  total: number
}

export interface Recipients {
  selected: ChannelCounts
  reachable: ChannelCounts
  everyone: boolean
}

export async function fetchCampaign(id: string): Promise<Campaign> {
  const general = 'Kampanya alınamadı.'
  const body = await request<Partial<Campaign>>(general, `/api/campaigns/${encodeURIComponent(id)}`)
  if (typeof body.state !== 'string') throw new ApiError(general)
  return body as Campaign
}

export async function fetchRecipients(id: string): Promise<Recipients> {
  const general = 'Kişi sayısı alınamadı.'
  const url = `/api/campaigns/${encodeURIComponent(id)}/recipients`
  const body = await request<Partial<Recipients>>(general, url)
  if (!body.selected || !body.reachable) throw new ApiError(general)
  return body as Recipients
}

export async function retryCampaign(id: string): Promise<void> {
  await request('Yeni denemenin başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.', `/api/campaigns/${encodeURIComponent(id)}/segment`, {
    method: 'POST',
  })
}

export async function answerQuestions(id: string, round: number, answers: Answer[]): Promise<void> {
  const url = `/api/campaigns/${encodeURIComponent(id)}/answers`
  await request('Cevapların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.', url, send('POST', { round, answers }))
}

// Approval is what is about to be approved.
export interface Preview extends Recipients {
  list: string
  too_long: Partial<Record<'sms' | 'subject' | 'body', number>>
  repeats: { id: number; approved_at: string; same_brief: boolean; same_rule: boolean }[]
  // Real recipients; a text one does not get is empty.
  samples?: ({ name: string } & Texts)[]
}

const campaignURL = (id: string, part: string) => `/api/campaigns/${encodeURIComponent(id)}/${part}`

function send(method: string, body: unknown): RequestInit {
  return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }
}

export async function fetchPreview(id: string): Promise<Preview> {
  const general = 'Onay bilgisi alınamadı.'
  const body = await request<Partial<Preview>>(general, campaignURL(id, 'approval'))
  if (!body.selected || typeof body.list !== 'string' || !body.too_long || !body.repeats) {
    throw new ApiError(general)
  }
  return body as Preview
}

export async function produceContent(id: string, version: number): Promise<void> {
  await request('Yeni metnin hazırlanmaya başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.', campaignURL(id, 'content'), send('POST', { version }))
}

export async function saveChannels(id: string, version: number, channels: Channels): Promise<void> {
  const body = { version, ...channels }
  await request('Kanalların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.', campaignURL(id, 'channels'), send('PUT', body))
}

// saveTexts sends the texts of the channels that are on, with the version they
// were typed on.
export async function saveTexts(id: string, version: number, texts: Partial<Texts>): Promise<void> {
  await request('Metinlerin kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.', campaignURL(id, 'texts'), send('PUT', { version, ...texts }))
}

// followTexts shows the texts while they are written, until ended is called or
// the function it returns. Each event has all that is written so far.
export function followTexts(id: string, show: (texts: Texts) => void, ended: () => void): () => void {
  // Without it the page still asks for the finished text.
  if (typeof EventSource === 'undefined') return () => {}
  const source = new EventSource(campaignURL(id, 'content'))
  const end = () => {
    source.close()
    ended()
  }
  source.addEventListener('text', (e) => show(JSON.parse((e as MessageEvent<string>).data) as Texts))
  source.addEventListener('end', end)
  // The browser would connect again by itself, and go on after the end.
  source.onerror = end
  return () => source.close()
}

// watchSending shows a summary of the sending every second. It calls ended after
// the last one, or cut if the connection is lost; the caller then closes the
// stream with the function it returned. Without EventSource there is no stream.
export function watchSending(
  id: string,
  show: (summary: Summary) => void,
  ended: () => void,
  cut: () => void,
): (() => void) | undefined {
  if (typeof EventSource === 'undefined') return undefined
  const source = new EventSource(campaignURL(id, 'progress'))
  source.addEventListener('progress', (e) => show(JSON.parse((e as MessageEvent<string>).data) as Summary))
  source.addEventListener('end', ended)
  // Unless it is closed, the browser connects again by itself and does not say so.
  source.onerror = cut
  return () => source.close()
}

// approveCampaign sends what the marketer saw.
export async function approveCampaign(
  id: string,
  version: number,
  list: string,
  repeats: number[],
): Promise<void> {
  const url = campaignURL(id, 'approval')
  await request('Kampanyanın onaylanıp onaylanmadığı bilinmiyor; kampanyanın durumuna bakın.', url, send('POST', { version, list, repeats }))
}

// stopCampaign stops the sending for good and answers where the messages stand.
export async function stopCampaign(id: string): Promise<Progress> {
  const general = 'Gönderimin durup durmadığı bilinmiyor; kampanyanın durumuna bakın.'
  const body = await request<Partial<Progress>>(general, campaignURL(id, 'stop'), { method: 'POST' })
  if (typeof body.completed !== 'boolean') throw new ApiError(general)
  return body as Progress
}
