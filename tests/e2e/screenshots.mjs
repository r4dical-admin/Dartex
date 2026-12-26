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

  const websiteOnly = process.argv.includes('--website-only')
  async function captureLab() {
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
  }

  if (!websiteOnly) await captureLab()
  await page.setViewportSize({width: 1440, height: 900})
  await page.goto(new URL('../../website/index.html', import.meta.url).href)
  await page.getByRole('heading',{name:'Respond at machine speed.',level:1}).waitFor()
  await page.getByText('Prepare for ARTEX-style AI attacks',{exact:true}).waitFor()
  await page.locator('#finding').getByText('Read access verified').waitFor()
  await page.waitForFunction(() => document.getElementById('field').width >= 1440)
  await capture('website', page.locator('.hero'))
  await page.getByRole('link',{name:'Try the incident demo'}).click()
  await page.waitForURL(/#demo$/)
  for (const [choice, finding, next] of [
    ['Revoked','Grant revoked',/time of the login/],
    ['Missing evidence','Evidence needed',/Refresh the PostgreSQL check/],
    ['Granted','Read access verified',/Review database activity/]
  ]) {
    await page.getByRole('button',{name:choice,exact:true}).click()
    assert.equal(await page.locator('#finding').innerText(), finding)
    assert.match(await page.locator('#next').innerText(), next)
  }
  for (const width of [1024,768,390,320]) {
    await page.setViewportSize({width,height:844})
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'Page overflow at '+width)
    assert.ok(await page.locator('h1 em').evaluate(el=>el.getBoundingClientRect().right<=innerWidth),'Clipped headline at '+width)
    if (width===390 || width===768) await page.locator('.hero').screenshot({path:'/tmp/dartex-hero-'+width+'.png'})
  }
  assert.deepEqual(errors, [])
  if (!websiteOnly) console.log('PASS: environment, console, plugin instances and saved local report')
  console.log('PASS: site headline, incident demo, next checks and responsive layouts')
} finally {
  await browser.close()
}
