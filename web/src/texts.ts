import type { Texts } from './api'

export const limits: Record<keyof Texts, number> = { sms: 160, subject: 80, body: 2000 }

// llmName is what the screen calls the LLM that made something.
export const llmName = (by: string) => (by === 'mock' ? 'mock LLM' : by)

// counted counts characters as the server does; length counts an emoji twice.
export const counted = (text: string, limit: number) =>
  `${Array.from(text).length.toLocaleString('tr-TR')} / ${limit.toLocaleString('tr-TR')} karakter`
