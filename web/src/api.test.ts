import { afterEach, describe, expect, it, vi } from 'vitest'
import * as api from './api'

// Row B16: when the answer is lost on its way to the page, the change may have
// been stored. The text says so and names the place to look.
const doors: [string, () => Promise<unknown>, string][] = [
  ['a brief', () => api.createCampaign('bir brief', 'k'), 'Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.'],
  ['"try again"', () => api.retryCampaign('3'), 'Yeni denemenin başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.'],
  ['answers', () => api.answerQuestions('3', 1, []), 'Cevapların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.'],
  ['a new text', () => api.produceContent('3', 1), 'Yeni metnin hazırlanmaya başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.'],
  ['channels', () => api.saveChannels('3', 1, { sms: true, email: true }), 'Kanalların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.'],
  ['texts', () => api.saveTexts('3', 1, {}), 'Metinlerin kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın.'],
  ['an approval', () => api.approveCampaign('3', 1, 'a', []), 'Kampanyanın onaylanıp onaylanmadığı bilinmiyor; kampanyanın durumuna bakın.'],
  ['a stop', () => api.stopCampaign('3'), 'Gönderimin durup durmadığı bilinmiyor; kampanyanın durumuna bakın.'],
]

const losses: [string, () => Promise<Response>][] = [
  ['the connection breaks', () => Promise.reject(new TypeError('offline'))],
  ['a proxy answers', () => Promise.resolve(new Response('<html>', { status: 502 }))],
  ['the answer is cut', () => Promise.resolve(new Response('{"id":', { status: 200 }))],
]

afterEach(() => vi.unstubAllGlobals())

describe.each(doors)('%s whose answer is lost', (_, ask, text) => {
  it.each(losses)('is not called failed: %s', async (_, answer) => {
    vi.stubGlobal('fetch', vi.fn(answer))
    await expect(ask()).rejects.toMatchObject({ message: text, refused: false })
  })
})
