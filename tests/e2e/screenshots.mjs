// Capture the running synthetic environment and the matching static website.
import { chromium } from 'playwright-core'
import { mkdir } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import assert from 'node:assert/strict'

const output = new URL('../../docs/screenshots/', import.meta.url)
await mkdir(output, {recursive: true})
const browser = await chromium.launch({channel: 'chrome', headless: true})
try {
  const page = await browser.newPage({viewport: {width: 1400, height: 1240}, timezoneId: 'UTC'})
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  const capture = async (name, target = page) => {
    await target.screenshot({path: fileURLToPath(new URL(name + '.png', output))})
  }

  await page.goto('http://127.0.0.1:8740/')
  await page.locator('.environment-row, .flow').first().waitFor()
  if (await page.locator('a[href="#environments/lab"]').count()) await page.locator('a[href="#environments/lab"]').click()
  await page.getByText('9 of 9 current', {exact: true}).waitFor()
  await capture('environments')
  await page.setViewportSize({width:1400,height:1220})
  await page.getByRole('link', {name:'Impact map', exact:true}).click()
  await page.getByText('9 of 9', {exact: true}).waitFor()
  await page.locator('.explain').getByText('Verified', {exact: true}).waitFor()
  await capture('console')
  await page.getByRole('link', {name:'Plugins', exact:true}).click()
  await page.getByRole('switch', {name:'All plugins'}).waitFor()
  await page.locator('[data-group="linux"]').click()
  await page.mouse.move(0,0)
  await page.setViewportSize({width: 1400, height: 1180})
  await capture('plugins')

  await page.setViewportSize({width: 1000, height: 640})
  await page.goto('http://127.0.0.1:8741/')
  await page.getByText(/Saved locally/).waitFor()
  await capture('report')

  await page.setViewportSize({width: 1440, height: 900})
  await page.goto(new URL('../../website/index.html', import.meta.url).href)
  await page.locator('#finding').getByText('Read access verified').waitFor()
  await page.waitForFunction(() => document.getElementById('field').width >= 1440)
  await capture('website', page.locator('.hero'))
  for (const [choice, finding] of [['Revoked','Grant revoked'],['Missing evidence','Evidence needed'],['Granted','Read access verified']]) {
    await page.getByRole('button',{name:choice,exact:true}).click()
    assert.equal(await page.locator('#finding').innerText(), finding)
  }
  assert.deepEqual(errors, [])
  console.log('PASS: environment, console, plugin instances, saved local report and website scenarios')
} finally {
  await browser.close()
}
