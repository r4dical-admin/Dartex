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
  await page.emulateMedia({reducedMotion:'reduce'})
  const home = new URL('../../website/index.html', import.meta.url).href
  const wiki = new URL('wiki.html', home).href
  const link = name => page.getByRole('link',{name,exact:true})
  const widths = [1024,768,390,320]
  const checkWidth = async width => {
    await page.setViewportSize({width,height:844})
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'Page overflow at '+width)
  }
  await page.goto(home)
  await page.getByRole('heading',{name:'Respond at machine speed.',level:1}).waitFor()
  await page.getByText('Prepare for ARTEX-style AI attacks',{exact:true}).waitFor()
  assert.match(await page.locator('.hero p').innerText(), /preparation/i)
  assert.equal(await page.locator('.hero a[href*="wiki"], #demo, #finding, pre').count(), 0)
  await page.waitForFunction(() => document.getElementById('field').width >= 1440)
  await capture('website', page.locator('.hero'))
  await link('How mapping works').click()
  await page.waitForURL(/#mapping$/)
  const loop = page.locator('#mapping li')
  assert.equal(await loop.count(),4)
  for (const [i, term] of [/orchestrator/i,/subagent/i,/ad hoc script/i,/wiki/i].entries()) {
    assert.match(await loop.nth(i).innerText(), term)
  }
  await link('Explore modules').click()
  await page.waitForURL(/#modules$/)
  assert.deepEqual(await page.locator('.modules h3').allTextContents(),
    ['Environments','Plugins','Environment wiki','Impact map','Incidents','Activity'])
  await page.locator('.sources summary').click()
  assert.ok(await page.locator('.sources p').isVisible())
  assert.match(await page.locator('.sources p').innerText(), /Cloudflare through MCP and Okta/)
  await page.locator('.sources summary').click()
  await link('Response').click()
  await page.waitForURL(/#response$/)
  assert.deepEqual(await page.locator('#response h3').allTextContents(),['Before the attack','When the alert arrives'])
  await page.setViewportSize({width:1440,height:1300})
  for (const id of ['mapping','modules','response']) {
    await page.locator('#'+id).screenshot({path:'/tmp/dartex-'+id+'.png'})
  }
  for (const width of widths) {
    await checkWidth(width)
    assert.ok(await page.locator('h1 em').evaluate(el=>el.getBoundingClientRect().right<=innerWidth),'Clipped headline at '+width)
    if (width===390 || width===768) await page.locator('.hero').screenshot({path:'/tmp/dartex-hero-'+width+'.png'})
  }
  await link('Read the lab mitigations').click()
  await page.waitForURL(wiki+'#mitigations')
  const wikiNav = page.getByRole('navigation',{name:'Wiki pages'})
  const checkPage = async name => {
    await page.getByRole('heading',{level:1,name,exact:true}).waitFor()
    assert.equal(await page.locator('.pages article:visible').count(),1)
    assert.equal(await wikiNav.locator('[aria-current="page"]').innerText(),name)
    assert.equal(await page.locator('#page-name').innerText(),name)
  }
  await checkPage('Mitigations')
  const pages = ['Mitigations','Environment','Hosts','Services','Identities','Dependencies','Evidence']
  assert.deepEqual(await wikiNav.getByRole('link').allTextContents(),pages)
  assert.equal(await page.locator('button,input,form').count(),0)
  assert.equal(await page.locator('#mitigations dt').count(),3)
  await page.setViewportSize({width:1440,height:1250})
  await page.mouse.move(0,0)
  await capture('website-wiki')
  for (const name of pages.slice(1)) {
    await wikiNav.getByRole('link',{name,exact:true}).click()
    await checkPage(name)
  }
  await page.goBack()
  await checkPage('Dependencies')
  await page.reload()
  await checkPage('Dependencies')
  await link('response options').click()
  await checkPage('Mitigations')
  await link('last mapping run').click()
  await checkPage('Evidence')
  await link('Back to response planning').click()
  await page.waitForURL(home+'#response')
  await link('Lab wiki').click()
  await checkPage('Mitigations')
  for (const width of widths) {
    await checkWidth(width)
    if (width===390) await page.screenshot({path:'/tmp/dartex-wiki-mobile.png'})
    await wikiNav.getByRole('link',{name:'Services'}).click()
    await checkPage('Services')
    await checkWidth(width)
    await wikiNav.getByRole('link',{name:'Mitigations'}).click()
    await checkPage('Mitigations')
  }
  for (const url of [wiki,wiki+'#unknown',home+'#demo']) {
    await page.goto(url)
    await checkPage('Mitigations')
  }
  assert.deepEqual(errors, [])
  if (!websiteOnly) console.log('PASS: environment, console, plugin instances and saved local report')
  console.log('PASS: mapping loop, modules, response planning, wiki navigation, deep links and responsive layouts')
} finally {
  await browser.close()
}
