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
export class ApiError extends Error {}

// request returns the JSON of the answer. general is shown when the server says
// nothing that can be shown.
async function request<T>(general: string, url: string, init?: RequestInit): Promise<T> {
  let response: Response
  let body: unknown
  try {
    response = await (init ? fetch(url, init) : fetch(url))
    body = await response.json()
  } catch {
    throw new ApiError(general)
  }
  if (!response.ok) {
    const error = (body as { error?: unknown } | null)?.error
    throw new ApiError(typeof error === 'string' ? error : general)
  }
  return body as T
}

export interface CampaignSummary {
  id: number
  brief: string
  state: string
  state_text: string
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
  const general = 'Kampanya gönderilemedi.'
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

export interface Campaign extends CampaignSummary {
  message: string
  can_retry: boolean
  conditions?: Condition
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
  await request('Kampanya yeniden denenemedi.', `/api/campaigns/${encodeURIComponent(id)}/segment`, {
    method: 'POST',
  })
}
