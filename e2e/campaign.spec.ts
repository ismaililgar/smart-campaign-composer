import { expect, test, type Page } from '@playwright/test'

// The whole flow in a real browser, against the real processes and the mock LLM.
// Every wait is for something the page shows or the server answers.

const at = (page: Page, name: string) => page.getByTestId(name)

// send sends the example brief that begins with text and waits for its page.
async function send(page: Page, text: string) {
  await page.goto('/')
  await page.getByTestId('example').filter({ hasText: text }).click()
  await page.getByRole('button', { name: 'Gönder', exact: true }).click()
  await page.waitForURL(/\/campaigns\/\d+$/)
  return page.url().split('/').pop()!
}

// numbers of "Onayla: 203 SMS, 183 e-posta" or of the receipt.
const numbers = (text: string) => {
  const [, sms, email] = text.match(/([\d.]+) SMS, ([\d.]+) e-posta/) ?? []
  return { sms, email }
}

const body = 'Merhaba {{first_name}},\n\n%30 indirim sizi bekliyor.\nİyi alışverişler\n\nSevgiler'

test('from the example brief to the last message on the dashboard', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(String(error)))

  await send(page, 'sepetine ürün ekleyip')
  await at(page, 'question').getByRole('radio', { name: /30 günde hiç/ }).check()
  await at(page, 'answer').click()

  // The text is seen while it is written.
  await expect(at(page, 'live')).toContainText('Yazılıyor, henüz denetlenmedi')
  await expect(at(page, 'body')).toBeVisible()
  await expect(at(page, 'live')).toBeHidden()
  await expect(at(page, 'conditions')).toContainText('İstanbul')

  await at(page, 'edit').click()
  await at(page, 'edit-body').fill(body)
  // The page reads what an approval would do again after the save.
  const read = page.waitForResponse((r) => r.request().method() === 'GET' && r.url().endsWith('/approval'))
  await at(page, 'save').click()
  await read
  await expect(at(page, 'edit-body')).toBeHidden()

  // As a person sees them: the lines of the email stay lines, after a reload too.
  for (const again of [false, true]) {
    if (again) await page.reload()
    await expect(at(page, 'approve')).toBeEnabled()
    expect(await at(page, 'body').innerText()).toBe(body)
    const sample = at(page, 'sample').first().locator('.text').last()
    expect((await sample.innerText()).split('\n').slice(1)).toEqual(body.split('\n').slice(1))
  }

  const promised = numbers(await at(page, 'approve').innerText())
  expect(Number(promised.sms)).toBeGreaterThan(0)
  await at(page, 'approve').click()
  await expect(at(page, 'receipt')).toBeVisible()
  expect(numbers(await at(page, 'receipt').innerText())).toEqual(promised)

  // While it is sent the table has one column more, the speed, and still fits.
  await expect(at(page, 'numbers-sms').locator('[data-of="speed"]')).toBeVisible()
  const hidden = await page.getByRole('table').evaluate((t) => t.scrollWidth - t.parentElement!.clientWidth)
  expect(hidden).toBeLessThanOrEqual(0)

  // The dashboard counts to the end by itself.
  for (const channel of ['sms', 'email'] as const) {
    const cell = (name: string) => at(page, `numbers-${channel}`).locator(`[data-of="${name}"]`)
    await expect(cell('total')).toHaveText(promised[channel]!)
    await expect(cell('sent')).toHaveText(promised[channel]!, { timeout: 30_000 })
  }
  const state = page.getByText('Durum: Tamamlandı')
  await expect(state).toBeVisible()
  await page.reload()
  await expect(state).toBeVisible()
  expect(numbers(await at(page, 'receipt').innerText())).toEqual(promised)
  expect(errors).toEqual([])
})

test('a second campaign for the same people is approved only after the separate confirmation', async ({ page }) => {
  await page.goto('/')
  const first = page.getByTestId('campaign').first()
  await expect(first).toContainText('Tamamlandı')
  const name = await first.getByRole('link').innerText() // "Kampanya 1"

  await send(page, 'sepetine ürün ekleyen')
  const approve = at(page, 'approve')
  for (const again of [false, true]) {
    if (again) await page.reload()
    await expect(at(page, 'repeats')).toContainText(name)
    await expect(at(page, 'repeats')).toContainText('aynı segment')
    await expect(approve).toBeDisabled()
  }
  const promised = numbers(await approve.innerText())
  await at(page, 'confirm-repeats').check()
  await approve.click()
  await expect(at(page, 'receipt')).toBeVisible()
  expect(numbers(await at(page, 'receipt').innerText())).toEqual(promised)
  await page.reload()
  expect(numbers(await at(page, 'receipt').innerText())).toEqual(promised)
})

// Row 18: the button is far below the top of the page, where the refusal stands.
test('a new text refused for want of a place is seen at the button', async ({ page }) => {
  const message = 'Şu anda çok sayıda kampanya hazırlanıyor.'
  await send(page, 'sepetine ürün ekleyip')
  await at(page, 'question').getByRole('radio', { name: /30 günde hiç/ }).check()
  await at(page, 'answer').click()
  await expect(at(page, 'produce')).toBeEnabled()
  const text = await at(page, 'body').innerText()

  await page.route('**/content', (route) =>
    route.request().method() === 'POST' ? route.fulfill({ status: 429, json: { error: message } }) : route.continue(),
  )
  await at(page, 'produce').click()
  await expect(page.getByRole('alert').filter({ hasText: message })).toBeInViewport({ ratio: 1 })
  await expect(at(page, 'produce')).toBeInViewport()
  await expect(at(page, 'produce')).toBeEnabled()
  expect(await at(page, 'body').innerText()).toBe(text)
})

// Row 18: the refusal of a new try is seen where the button is.
test('a new try refused for want of a place is seen at the button', async ({ page }) => {
  const message = 'Şu anda çok sayıda kampanya hazırlanıyor.'
  await page.goto('/')
  await page.locator('#brief').fill('merhaba')
  await page.getByRole('button', { name: 'Gönder', exact: true }).click()
  const retry = page.getByRole('button', { name: 'Tekrar dene' })
  await expect(retry).toBeEnabled()
  await page.route('**/segment', (route) => route.fulfill({ status: 429, json: { error: message } }))
  await retry.click()
  await expect(page.getByRole('alert').filter({ hasText: message })).toBeInViewport({ ratio: 1 })
  await expect(retry).toBeInViewport()
  await expect(retry).toBeEnabled()
})
