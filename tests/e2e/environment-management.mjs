// Uses a disposable health endpoint, database listener and model fixture.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium } from 'playwright-core'

const runtime = process.env.DARTEX_RUNTIME || 'podman'
const run = (...args) => execFileSync(runtime, args, { encoding: 'utf8' }).trim()
const name = 'dartex-env-e2e-' + process.pid
const base = 'http://127.0.0.1:8747'
const model = 'http://service:8080/v1/chat/completions'
const targets = [
  { ID: 'web', Name: 'Example-Web', Kind: 'http', Address: 'http://service:8080/health', Section: 'services' },
  { ID: 'db', Name: 'Example-DB', Kind: 'tcp', Address: 'service:8080', Section: 'datastores' },
]
const service = `
const http = require('node:http')
http.createServer(async (request, response) => {
  if (request.url === '/health' && request.method === 'GET') {
    response.end('OK')
    return
  }
  if (request.url !== '/v1/chat/completions' || request.headers['cf-aig-gateway-id'] !== 'example-gateway') {
    response.writeHead(404).end()
    return
  }
  let body = ''
  for await (const chunk of request) body += chunk
  const changes = JSON.parse(JSON.parse(body).messages[1].content)
  const content = JSON.stringify({summary: 'Service checks completed.', source: changes[0].ID, follow_up: ''})
  response.end(JSON.stringify({choices: [{message: {content}}]}))
}).listen(8080)
`
const containers = []
const browser = await chromium.launch({ channel: 'chrome', headless: true })
const page = await browser.newPage({ viewport: { width: 1360, height: 940 } })
const errors = []
page.on('pageerror', error => errors.push(error.message))
page.setDefaultTimeout(10000)
const headers = { 'X-Dartex': 'lab' }

function start(suffix, ...args) {
  const container = name + suffix
  run('run', '-d', '--name', container, '--network', name, ...args)
  containers.push(container)
}
async function waitFor(predicate, timeout = 30000) {
  const until = Date.now() + timeout
  while (Date.now() < until) {
    if (await predicate()) return
    await delay(250)
  }
  throw new Error('Timed out waiting for ' + predicate)
}
async function state() {
  const response = await page.request.get(base + '/api/state')
  assert.ok(response.ok(), await response.text())
  return response.json()
}
async function send(path, data) {
  return page.request.post(base + '/api/' + path, { data, headers })
}
async function post(path, data) {
  const response = await send(path, data)
  assert.ok(response.ok(), await response.text())
  return response.json()
}
const button = name => page.getByRole('button', { name, exact: true })
const link = name => page.getByRole('link', { name, exact: true })
const action = (Action, values = {}) => ({ Action, Environment: 'example', ...values })

async function remove() {
  page.once('dialog', dialog => dialog.accept())
  await button('Remove environment').click()
}

try {
  run('network', 'create', name)
  start('-service', '--network-alias', 'service', 'docker.io/library/node:22-alpine', 'node', '-e', service)
  start('-console', '-p', '127.0.0.1:8747:8740', '-e', 'DARTEX_LOCAL_PORT=8747', '-e', 'DARTEX_MODE=lab',
    '-e', 'DARTEX_INFERENCE_URL=' + model, '-e', 'DARTEX_HEALTH_TARGETS=' + JSON.stringify(targets), 'localhost/dartex:beta')
  const ready = () => fetch(base + '/api/health').then(res => res.json()).then(({Running}) => !Running).catch(() => false)
  await waitFor(ready)

  await page.goto(base + '/#environments')
  await button('Add environment').click()
  await page.getByLabel('Name', { exact: true }).fill('Example')
  await page.getByLabel('Description').fill('Test service environment')
  await button('Create environment').click()
  await page.getByRole('heading', { name: 'Example', exact: true }).waitFor()
  assert.ok((await state()).Environments.some(env => env.ID === 'example'))

  await page.goto(base + '/#settings/users')
  await page.getByLabel('Username').fill('owner')
  await page.getByLabel('Password').fill('fixture-only-password')
  await button('Create administrator').click()
  await page.getByText('owner', { exact: true }).waitFor()

  const { ID: web } = await post('collection', action('register', { Method: 'health', Probe: 'web' }))
  assert.equal((await send('collection', action('register', { Method: 'health', Probe: 'invalid' }))).status(), 400)
  assert.equal((await send('collection', action('register', { Method: 'health', Probe: 'web' }))).status(), 400)
  await page.goto(base + '/#collection/sources/example')
  await button('Add source').click()
  await page.getByLabel('Collection method').selectOption('health')
  await page.locator('[name=Probe]').selectOption('db')
  await button('Register source').click()
  await page.getByRole('button', {name: 'Example-DB Service health'}).waitFor()
  const db = Object.values((await state()).Sources).find(o => o.Target === 'Example-DB').ID

  const { ID: inventory } = await post('collection', action('register', {Method: 'inventory', Target: 'Lab-inventory'}))
  await page.goto(base + '/#collection/scripts/example')
  await button('Refresh').click()
  const report = {
    ID: inventory,
    At: (await page.request.get(base + '/api/health')).headers().date,
    Inventory: {
      Hosts: [{Name: 'fixture-container', Image: 'example/app:1', Status: 'running', Service: 'web'}],
      Users: [{ID: '1', Name: 'Fixture Admin', Role: 'admin', Disabled: false}],
      UserService: 'web',
    },
  }
  report.At = new Date(report.At).toISOString()
  await page.getByLabel('Report for Lab-inventory').setInputFiles({
    name: 'report.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(report)),
  })
  await button('Upload result').click()
  await waitFor(async () => (await state()).Sources[inventory].Result.Proof)

  await page.goto(base + '/#settings/inference')
  await page.getByLabel('Collection environment').selectOption('example')
  await page.getByLabel('Endpoint URL').fill(model)
  await page.getByLabel('Model ID').fill('fixture')
  await page.getByLabel('Custom header name').fill('cf-aig-gateway-id')
  await page.getByLabel('Custom header value').fill('example-gateway')
  await button('Test connection').click()
  await page.getByText(/Connection verified/).waitFor()
  await button('Save endpoint').click()
  await waitFor(async () => (await state()).Endpoints.example?.HeaderValue === 'example-gateway')
  await page.goto(base + '/#environments/example')
  await button('Run collection').click()
  await waitFor(async () => {
    const snapshot = await state()
    return !!snapshot.Revisions.example && !snapshot.Running && !snapshot.Analysis.example.Pending?.length && snapshot.Sources[web].Result.Proof && snapshot.Sources[db].Result.Proof
  })
  const collected = await state()
  assert.ok(collected.Sources[web].Result.Proof && collected.Sources[db].Result.Proof)
  const tree = await (await page.request.get(base + '/api/wiki-tree?environment=example')).json()
  assert.equal(tree.Pages['services/' + web].Title, 'Example-Web')
  assert.equal(tree.Pages['datastores/' + db].Title, 'Example-DB')
  assert.equal(tree.Pages['hosts/' + inventory + '-fixture-container'].Title, 'fixture-container')
  assert.equal(tree.Pages['users/' + inventory + '-1'].Title, 'Fixture Admin')
  assert.ok(tree.Pages['services/' + web].Links.some(link => link.Target === 'hosts/' + inventory + '-fixture-container'))
  assert.ok(tree.Pages['services/' + web].Links.some(link => link.Target === 'users/' + inventory + '-1'))
  assert.equal(collected.Sources[inventory].Calls, 1)
  assert.equal(tree.Pages['hosts/app-01'], undefined)

  const edited = await post('wiki', {
    Environment: 'example', Page: 'services/' + web, Revision: collected.Revisions.example,
    Markdown: '# Example-Web\n\nThe Moonstone team uses Jenkins to build the service.',
  })
  await post('wiki', {
    Environment: 'lab', Page: 'services/reports', Revision: collected.Revisions.lab,
    Markdown: '# Reports\n\nA Jenkins job builds Reports.',
  })
  await page.goto(base + '/#wiki/example')
  await page.getByRole('searchbox', {name: 'Search all wiki pages'}).fill('JENKINS')
  await button('Search').click()
  await page.getByText('2 matching pages', {exact: true}).waitFor()
  await page.locator('.dw-matches').getByRole('link', {name: 'Reports', exact: true}).waitFor()
  await page.locator('.dw-matches').getByRole('link', {name: 'Example-Web', exact: true}).click()
  await page.locator('.wiki-markdown').getByText(/Moonstone team/).waitFor()
  const search = (query, context = page) => context.request.get(base + '/api/wiki-search?' + query)
  const old = await search('environment=example&rev=' + collected.Revisions.example + '&q=moonstone')
  assert.equal(old.status(), 200)
  assert.deepEqual(await old.json(), [])
  await post('users', {Action: 'add', Name: 'lab-viewer', Password: 'fixture-viewer-password', Role: 'viewer', Environment: 'lab'})
  const viewer = await browser.newContext()
  assert.equal((await search('q=moonstone', viewer)).status(), 401)
  assert.ok((await viewer.request.post(base + '/api/login', {
    data: {Name: 'lab-viewer', Password: 'fixture-viewer-password'}, headers,
  })).ok())
  assert.equal((await search('environment=example&q=moonstone', viewer)).status(), 404)
  assert.deepEqual(await (await search('q=moonstone', viewer)).json(), [])
  assert.deepEqual((await (await search('q=jenkins', viewer)).json()).map(match => match.Title), ['Reports'])
  await viewer.close()

  await page.goto(base + '/#environments/example')
  await post('collection', action('schedule', { Minutes: 60, Instances: [web] }))
  await remove()
  await page.getByText('Removed environments', { exact: true }).waitFor()
  assert.ok(!(await state()).Environments.some(environment => environment.ID === 'example'))
  assert.equal((await send('collection', action('collect'))).status(), 404)
  assert.equal((await page.request.get(base + '/api/wiki-tree?environment=example')).status(), 404)
  assert.deepEqual(await (await search('q=moonstone')).json(), [])

  run('restart', '-t', '2', name + '-console')
  await waitFor(ready)
  await page.reload()
  assert.ok((await state()).ArchivedEnvironments.some(env => env.ID === 'example'))
  await page.getByText('Removed environments', { exact: true }).click()
  await button('Restore environment').click()
  await page.getByRole('heading', { name: 'Example', exact: true }).waitFor()
  const restored = await state()
  assert.equal(restored.Revisions.example, edited.Revision)
  assert.equal(restored.Endpoints.example.HeaderName, 'cf-aig-gateway-id')
  assert.equal(restored.Endpoints.example.HeaderValue, 'example-gateway')
  assert.equal(restored.Schedules.example.Enabled, false)
  assert.deepEqual(restored.Schedules.example.Instances, [web])

  await remove()
  await page.goto(base + '/#environments/lab')
  await remove()
  await page.getByText('No active environments.', { exact: true }).waitFor()
  await link('Collection').click()
  await page.getByText('Add an environment before configuring collection.', { exact: true }).waitFor()
  assert.deepEqual(errors, [])
  console.log('PASS environment creation, health registration, publication, removal, restart, restore and empty workspace')
} catch (error) {
  console.error(errors)
  if (containers.length === 2) console.error(run('logs', '--tail', '8', name + '-console'))
  throw error
} finally {
  await browser.close()
  for (const container of containers.reverse()) run('rm', '-f', container)
  run('network', 'rm', name)
}
