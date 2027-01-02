import assert from 'node:assert/strict'
import {execFileSync} from 'node:child_process'
import {setTimeout as delay} from 'node:timers/promises'
import {chromium} from 'playwright-core'

const runtime = process.env.DARTEX_RUNTIME || 'podman'
const image = process.env.DARTEX_ALERTING_TEST_IMAGE || 'localhost/dartex:beta'
const name = 'dartex-alerting-e2e-' + process.pid
const base = 'http://127.0.0.1:8753'
const model = 'http://service:8080/v1/chat/completions'
const containers = []
let network = false, volume = false, browser

const fixture = `
const http = require('node:http')
let alertRequests = 0
http.createServer(async (request, response) => {
  if (request.url === '/health') return response.end('OK')
  if (request.url === '/stats') return response.end(JSON.stringify({alertRequests}))
  if (request.url !== '/v1/chat/completions') return response.writeHead(404).end()
  let raw = ''
  for await (const chunk of request) raw += chunk
  const message = JSON.parse(raw).messages[1].content
  const data = JSON.parse(message)
  let review = {summary:'Collection reviewed.',source:data[0].ID,follow_up:''}
  if (data[0].id) {
    alertRequests++
    if (data.length > 6 || raw.includes('BEGIN OPENSSH PRIVATE KEY')) return response.writeHead(400).end()
    review = {pages:data.map(page => {
      const facts = page.evidence
      const fact = facts.find(f => f.Page === page.id && f.Field === 'logs') ||
        facts.find(f => f.Page === page.id) || facts[0]
      const title = page.id === 'hosts/edge-01' && fact.Field === 'logs' ? 'Unexpected SSH inventory activity'
        : page.id === 'overview' ? 'Review environment access activity' : 'Check local evidence changes'
      const alert = {title,signal:fact.Field === 'logs' ? 'SSH inventory activity summaries' : 'Approved collector observations',
        condition:'Review changes involving the recorded identity or service.',rationale:'The cited observation identifies the local scope.',
        severity:'medium',evidence:[fact.ID]}
      return {id:page.id,coverage_gap:'Confirm which response telemetry is available.',recommendations:page.id.startsWith('services/')
        ? [alert,{...alert,title:'Fabricated alert',evidence:['missing-fact']}] : [alert]}
    })}
  }
  response.end(JSON.stringify({choices:[{message:{content:JSON.stringify(review)}}]}))
}).listen(8080)
`

const run = (...args) => execFileSync(runtime, args, {encoding:'utf8'}).trim()
function start(suffix, ...args) {
  const container = name + suffix
  run('run', '-d', '--name', container, '--network', name, ...args)
  containers.push(container)
  return container
}
async function waitFor(check, label) {
  const until = Date.now() + 35000
  while (Date.now() < until) {
    const result = await check()
    if (result) return result
    await delay(200)
  }
  throw Error('Timed out waiting for ' + label)
}

try {
  run('network', 'create', name)
  network = true
  run('volume', 'create', name+'-ssh')
  volume = true
  const edge = start('-edge','--hostname','edge-01','--network-alias','nginx','-v',name+'-ssh:/ssh','localhost/dartex-edge:beta')
  start('-service','--network-alias','service','-p','127.0.0.1:8754:8080',
    'docker.io/library/node:22-alpine','node','-e',fixture)
  await waitFor(() => {
    try {
      run('exec',edge,'sh','-c','test -s /ssh/host.pub && test -s /ssh/pqc-sshd')
      return true
    } catch { return false }
  }, 'SSH fixture')
  start('-console','-p','127.0.0.1:8753:8740','-e','DARTEX_LOCAL_PORT=8753','-e','DARTEX_MODE=lab',
    '-e','DARTEX_INFERENCE_URL='+model,'-v',name+'-ssh:/edge-ssh:ro',
    '-e','DARTEX_HEALTH_TARGETS='+JSON.stringify([{ID:'web',Name:'Alerting-service',Kind:'http',
      Address:'http://service:8080/health',Section:'services'}]),image)
  await waitFor(() => fetch(base+'/api/health').then(r=>r.json()).then(x=>!x.Running).catch(()=>false),'Dartex console')
  browser = await chromium.launch({channel:'chrome',headless:true})
  const page = await browser.newPage({viewport:{width:1360,height:940}})
  page.setDefaultTimeout(15000)
  const button = name => page.getByRole('button',{name,exact:true})
  const api = async (path,data) => {
    const res = data ? await page.request.post(base+'/api/'+path,{data,headers:{'X-Dartex':'lab'}}) : await page.request.get(base+'/api/'+path)
    assert.ok(res.ok(),await res.text())
    return res.json()
  }
  const stats = async () => (await (await fetch('http://127.0.0.1:8754/stats')).json()).alertRequests
  const original = await api('state')
  assert.ok(original.Sources['linux-edge'].Result.Facts.some(fact=>fact.Field==='logs'))
  assert.equal((await api('wiki-tree?environment=lab')).Pages['hosts/edge-01'].Alerting,undefined)
  await api('users',{Action:'add',Name:'owner',Password:'fixture-alerting-password',Role:'admin'})
  const {ID:source} = await api('collection',{Action:'register',Environment:'lab',Method:'health',Probe:'web'})
  await page.goto(base+'/#settings/inference')
  await page.getByLabel('Endpoint URL').fill(model)
  await page.getByLabel('Model ID').fill('fixture')
  const enabled = page.getByLabel('Generate wiki alerting recommendations')
  assert.equal(await enabled.isChecked(),false)
  await enabled.check()
  await button('Save endpoint').click()
  const backfill = await waitFor(async()=>{
    const state = await api('state')
    return state.Revisions.lab !== original.Revisions.lab && !state.Analyzing && state
  }, 'alerting backfill')
  assert.ok(await stats() > 0)
  assert.equal(backfill.Sources['linux-edge'].Calls,original.Sources['linux-edge'].Calls)
  const reviewed = await api('wiki-tree?environment=lab')
  const host = reviewed.Pages['hosts/edge-01'].Alerting.Recommendations[0]
  assert.equal(host.Title,'Unexpected SSH inventory activity')
  assert.equal(host.Evidence[0].Field,'logs')
  assert.equal(host.Evidence[0].Page,'hosts/edge-01')
  assert.ok(reviewed.Pages.overview.Alerting.Recommendations.length)
  assert.equal(reviewed.Pages['clusters/reporting-kubernetes'].Alerting.Status,'Insufficient evidence')

  await api('collection',{Action:'collect',Environment:'lab'})
  const published = await waitFor(async()=>{
    const state = await api('state')
    return state.Revisions.lab !== backfill.Revisions.lab && !state.Analyzing && !state.Running && state
  },'service alert publication')
  const service = (await api('wiki-tree?environment=lab')).Pages['services/'+source].Alerting
  assert.equal(service.Status,'Review unavailable')
  assert.deepEqual(service.Recommendations.map(r=>r.Title),['Check local evidence changes'])
  const raw = await page.request.get(base+'/api/wiki?environment=lab&page=hosts%2Fedge-01')
  assert.match(await raw.text(),/## Alerting recommendations/)
  const edited = await api('wiki',{Environment:'lab',Page:'hosts/edge-01',Revision:published.Revisions.lab,
    Markdown:'# Edge runbook\n\nLocal notes stay visible.'})
  await page.goto(base+'/#wiki/lab/hosts/edge-01?section=alerting')
  await page.getByRole('heading',{name:'Edge runbook'}).waitFor()
  await page.getByRole('heading',{name:'Unexpected SSH inventory activity'}).waitFor()
  await page.getByText('Supporting evidence',{exact:true}).click()
  await page.locator('#wiki-alerting').getByText(/appeared in the SSH inventory command activity log/).waitFor()
  assert.equal((await api('state')).Revisions.lab,edited.Revision)
  const retained = await api('wiki-tree?environment=lab&rev='+original.Revisions.lab)
  assert.equal(retained.Pages['hosts/edge-01'].Alerting,undefined)
  const matches = await api('wiki-search?q=unexpected%20SSH%20inventory%20activity')
  assert.ok(matches.some(match=>match.Page==='hosts/edge-01'))
  const beforeRefresh = await stats()
  const calls = (await api('state')).Sources['linux-edge'].Calls
  await page.goto(base+'/#settings/inference')
  await button('Refresh alerting recommendations').click()
  const refreshed = await waitFor(async()=>{
    const state = await api('state')
    return !state.Analyzing && !state.Analysis.lab.AlertingPending && state.Runs[0].Trigger === 'Alerting' &&
      await stats() > beforeRefresh && state
  }, 'manual alert review')
  assert.equal(refreshed.Sources['linux-edge'].Calls,calls)
  console.log('PASS scoped alert generation, log citations, invalid references, backfill, history, refresh, search and edited page UI')
} catch(error) {
  if(containers.includes(name+'-edge'))console.error(run('logs','--tail','8',name+'-edge'))
  if(containers.includes(name+'-console'))console.error(run('logs','--tail','12',name+'-console'))
  throw error
} finally {
  if(browser)await browser.close()
  for(const container of containers.reverse())run('rm','-f',container)
  if(network)run('network','rm',name)
  if(volume)run('volume','rm',name+'-ssh')
}
