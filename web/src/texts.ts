import type { Texts } from './api'

export const limits: Record<keyof Texts, number> = { sms: 160, subject: 80, body: 2000 }

// counted counts characters as the server does; length counts an emoji twice.
export const counted = (text: string, limit: number) =>
  `${Array.from(text).length.toLocaleString('tr-TR')} / ${limit.toLocaleString('tr-TR')} karakter`
