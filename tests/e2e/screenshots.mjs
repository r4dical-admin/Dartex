// Capture the running synthetic environment and the matching static website.
import { chromium } from 'playwright-core'
import { mkdir, readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { once } from 'node:events'
import { fileURLToPath } from 'node:url'
import assert from 'node:assert/strict'

const output = new URL('../../docs/screenshots/', import.meta.url)
await mkdir(output, {recursive: true})
const types = {html:'text/html',js:'application/javascript',css:'text/css',json:'application/json'}
const web = createServer(async (req, res) => {
  const name = new URL(req.url,'http://127.0.0.1').pathname.slice(1) || 'index.html'
  if (!/^[a-z][a-z0-9-]*\.(html|js|css|json)$/.test(name)) {
    res.writeHead(404).end()
    return
  }
  try {
    const body = await readFile(new URL('../../website/'+name,import.meta.url))
    res.writeHead(200,{'Content-Type':types[name.split('.').at(-1)]}).end(body)
  } catch {
    res.writeHead(404).end()
  }
})
web.listen(0,'127.0.0.1')
await once(web,'listening')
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
    await page.goto('http://127.0.0.1:8740/#environments')
    await page.locator('.environment-row, .flow').first().waitFor()
    if (await page.locator('a[href="#environments/lab"]').count()) await page.locator('a[href="#environments/lab"]').click()
    await page.getByText('9 of 9 current', {exact: true}).waitFor()
    await capture('environments')
    await page.setViewportSize({width:1400,height:1220})
    await page.getByRole('link', {name:'Impact map', exact:true}).click()
    await page.getByText('9 of 9', {exact: true}).waitFor()
    await page.locator('.explain').getByText('Verified', {exact: true}).waitFor()
    await capture('console')
    await page.getByRole('link', {name:'Collection', exact:true}).click()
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
  const home = 'http://127.0.0.1:'+web.address().port+'/index.html'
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
  assert.equal(await page.locator('#demo, #finding, pre').count(), 0)
  assert.equal(await link('Contact us').getAttribute('href'), 'mailto:support@r4dical.cloud')
  await page.waitForFunction(() => document.getElementById('field').width >= 1440)
  await capture('website', page.locator('.hero'))
  await link('How mapping works').click()
  await page.waitForURL(/#mapping$/)
  const loop = page.locator('#mapping li')
  assert.equal(await loop.count(),4)
  for (const [i, term] of [/orchestrator/i,/subagent/i,/ad hoc script/i,/wiki/i].entries()) {
    assert.match(await loop.nth(i).innerText(), term)
  }
  await link('Modules').click()
  await page.waitForURL(/#modules$/)
  assert.deepEqual(await page.locator('.modules h3').allTextContents(),
    ['Environments','Collection','Environment wiki','Impact map','Incidents','Activity'])
  await page.locator('.sources summary').click()
  await page.getByRole('link', {name:'Collection and inference setup'}).waitFor()
  const sources = await page.locator('.sources').innerText()
  assert.match(sources, /Cloudflare through MCP and Okta/)
  assert.match(sources, /MariaDB server metadata and schema counts/)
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
  await page.waitForURL(wiki+'#wiki/lab/users/report-reader?section=mitigations')
  const heading = name => page.getByRole('heading',{name,exact:true,level:1}).waitFor()
  const article = page.locator('.dw-page')
  await heading('report-reader')
  await article.getByRole('heading',{name:'Mitigation options',exact:true}).waitFor()
  assert.match(await article.innerText(),/Both routes return HTTP 403/)
  await page.setViewportSize({width:1440,height:1250})
  await page.mouse.move(0,0)
  await page.evaluate(async()=>{window.scrollTo(0,0);await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))})
  await capture('website-wiki')
  await link('Back to response planning').click()
  await page.waitForURL(home+'#response')
  await link('Read a lab alert recommendation').click()
  await page.waitForURL(wiki+'#wiki/lab/users/report-reader?section=alerting')
  const alerting = article.locator('#wiki-alerting')
  await alerting.getByRole('heading',{name:'Watch for unexpected report-reader logins'}).waitFor()
  await alerting.getByText('Synthetic example from the reporting lab wiki.',{exact:true}).waitFor()
  await alerting.getByText('Supporting evidence',{exact:true}).click()
  await alerting.getByText(/SELECT on daily_totals is granted/).waitFor()
  await link('Back to response planning').click()
  await page.waitForURL(home+'#response')
  await link('Explore the lab wiki').click()
  await heading('Environment wiki')
  await page.getByRole('searchbox', {name: 'Search all wiki pages'}).fill('daily_totals granted')
  await page.getByRole('button', {name: 'Search', exact: true}).click()
  await heading('Wiki search results')
  await page.locator('.dw-matches').getByRole('link', {name: 'report-reader', exact: true}).click()
  await heading('report-reader')
  await link('Environments').first().click()
  await heading('Environment wiki')
  await page.locator('.dw-environments').getByRole('link',{name:/Reporting lab/}).click()
  await heading('Reporting lab')
  const nav=page.getByRole('navigation',{name:'Wiki sections'})
  for(const category of ['Clusters','Hosts','Users','Datastores','Services and systems','Network and environment services']){
    await nav.getByRole('link',{name:category,exact:true}).click()
    await heading(category)
  }
  await nav.getByRole('link',{name:'Clusters',exact:true}).click()
  await article.getByRole('link',{name:'Reporting Kubernetes',exact:true}).click()
  await heading('Reporting Kubernetes')
  await article.locator('.dw-fields').getByText(/reports-refresh.*runs as reports/).waitFor()
  await article.getByRole('link',{name:'kube-01',exact:true}).click()
  await heading('kube-01')
  await article.getByRole('heading',{name:'Inherited context'}).waitFor()
  assert.doesNotMatch(await article.locator('.dw-fields').innerText(),/Reporting group|bearer tokens/)
  assert.match(await article.innerText(),/Reporting group contains Alex/)
  await page.reload()
  await heading('kube-01')
  for (const width of widths) await checkWidth(width)
  await page.goto(wiki+'#wiki/preview/hosts/edge-01')
  await heading('edge-01')
  assert.doesNotMatch(await article.innerText(),/Reporting group|report-reader/)
  await page.getByRole('searchbox').fill('daily_totals')
  await page.getByRole('button', {name: 'Search', exact: true}).click()
  await page.locator('.dw-matches').getByRole('link', {name: 'report-reader', exact: true}).waitFor()
  await page.goto(home+'#demo')
  await heading('Environment wiki')

  const fixture = JSON.parse(await readFile(new URL('../../website/wiki-demo.json', import.meta.url), 'utf8'))
  for (let i = 1; i <= 36; i++) {
    const env = i <= 18 ? 'lab' : 'preview'
    const id = 'services/fixture-' + i
    fixture.Snapshots[env].Pages[id] = {
      ID: id, Title: 'Fixture service ' + i, Purpose: 'Built by Jenkins.', Parent: 'overview', Mitigations: [],
    }
  }
  fixture.Snapshots.preview.Sources['preview-nginx'].Summary = 'Jenkins publishes the preview.'
  await page.route('**/wiki-demo.json', request => request.fulfill({json: fixture}))
  await page.reload()
  await page.getByRole('searchbox').fill('JENKINS')
  await page.getByRole('button', {name: 'Search', exact: true}).click()
  await page.getByText('37 matching pages', {exact: true}).waitFor()
  assert.equal(await page.locator('.dw-matches li').count(), 37)
  await page.locator('.dw-matches').getByText('Jenkins publishes the preview.', {exact: true}).waitFor()
  assert.deepEqual(errors, [])
  if (!websiteOnly) console.log('PASS: environment, console, plugin instances and saved local report')
  console.log('PASS: mapping loop, modules, response planning, wiki navigation, deep links and responsive layouts')
} finally {
  await browser.close()
  web.close()
}
