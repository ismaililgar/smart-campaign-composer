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
