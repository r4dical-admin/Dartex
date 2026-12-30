// Disposable database, model fixture, and Dartex console. Uses no lab data.
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium } from 'playwright-core'

const runtime = process.env.DARTEX_RUNTIME || 'podman'
const run = (...args) => execFileSync(runtime, args, { encoding: 'utf8' }).trim()
const prefix = 'dartex-maria-e2e-' + process.pid
const base = 'http://127.0.0.1:8748'
const fixture = 'docker.io/library/mariadb:10.11'
const modelURL = 'http://model:8080/v1/chat/completions'
const containers = []

function start(suffix, ...args) {
  const name = prefix + suffix
  run('run', '-d', '--name', name, '--network', prefix, ...args)
  containers.push(name)
  return name
}
async function waitFor(predicate) {
  const deadline = Date.now() + 30000
  while (Date.now() < deadline) {
    if (await predicate()) return
    await delay(250)
  }
  throw new Error('Timed out waiting for ' + predicate)
}
const browser = await chromium.launch({ channel: 'chrome', headless: true })
const page = await browser.newPage()
const headers = { 'X-Dartex': 'lab' }
const button = name => page.getByRole('button', { name, exact: true })
const action = (Action, values = {}) => ({ Action, Environment: 'test-db', ...values })

async function get(path) {
  const response = await page.request.get(base + '/api/' + path)
  assert.ok(response.ok(), await response.text())
  return response.json()
}
async function post(path, data) {
  const response = await page.request.post(base + '/api/' + path, { data, headers })
  assert.ok(response.ok(), await response.text())
  return response.json()
}

try {
  run('network', 'create', prefix)
  const db = start('-db', '--network-alias', 'database', '-e', 'MARIADB_ROOT_PASSWORD=fixture-root',
    '-e', 'MARIADB_DATABASE=ctfd', '--health-cmd', 'healthcheck.sh --connect --innodb_initialized',
    '--health-interval', '2s', fixture)
  start('-model', '--network-alias', 'model', 'docker.io/library/node:22-alpine', 'node', '-e', `
    require('node:http').createServer(async (req, res) => {
      let raw='';
      for await (const chunk of req) raw+=chunk;
      if (raw.includes('private fixture row')) return res.writeHead(400).end();
      const [change]=JSON.parse(JSON.parse(raw).messages[1].content);
      const content=JSON.stringify({summary:'Database metadata reviewed.',source:change.ID,follow_up:''});
      res.end(JSON.stringify({choices:[{message:{content}}]}));
    }).listen(8080);
  `)
  await waitFor(() => run('inspect', '--format', '{{.State.Health.Status}}', db) === 'healthy')
  const setup = `
    CREATE TABLE ctfd.events (id integer, note varchar(80));
    INSERT INTO ctfd.events VALUES (1, 'private fixture row');
    CREATE VIEW ctfd.event_ids AS SELECT id FROM ctfd.events;
    ${readFileSync(new URL('../../deploy/mariadb-ctfd-inventory.sql', import.meta.url), 'utf8')}
    CREATE USER 'dartex_reader'@'%' IDENTIFIED BY 'fixture-reader';
    GRANT SELECT ON dartex_inventory.schema_counts TO 'dartex_reader'@'%';
  `
  execFileSync(runtime, ['exec', '-i', '-e', 'MYSQL_PWD=fixture-root', db, 'mariadb', '--user=root'], { input: setup })

  const denied = spawnSync(runtime, ['exec', '-e', 'MYSQL_PWD=fixture-reader', db, 'mariadb', '--protocol=tcp',
    '--host=127.0.0.1', '--user=dartex_reader', '--execute=SELECT note FROM ctfd.events'], { encoding: 'utf8' })
  assert.notEqual(denied.status, 0)
  assert.match(denied.stderr, /SELECT command denied/)

  const dbTargets = [{
    ID: 'db', Name: 'Fixture-MariaDB', Address: 'database:3306', Schema: 'ctfd', Username: 'dartex_reader',
    PasswordEnv: 'DARTEX_MARIADB_TEST_PASSWORD', PrivateNetwork: true, MetadataView: true,
  }]
  const healthTargets = [{ ID: 'db', Name: 'Fixture-MariaDB', Address: 'database:3306', Kind: 'tcp', Section: 'datastores' }]
  start('-dartex', '-p', '127.0.0.1:8748:8740', '-e', 'DARTEX_MODE=lab', '-e', 'DARTEX_LOCAL_PORT=8748',
    '-e', 'DARTEX_MARIADB_TARGETS=' + JSON.stringify(dbTargets), '-e', 'DARTEX_MARIADB_TEST_PASSWORD=fixture-reader',
    '-e', 'DARTEX_HEALTH_TARGETS=' + JSON.stringify(healthTargets),
    '-e', 'DARTEX_INFERENCE_URL=' + modelURL, 'localhost/dartex:beta')
  await waitFor(() => fetch(base + '/api/health').then(res => res.json()).then(health => !health.Running).catch(() => false))
  await post('users', { Action: 'add', Name: 'test-admin', Password: 'fixture-owner-password', Role: 'admin' })
  await post('environments', { Action: 'create', ID: 'test-db', Name: 'Test database' })
  const { ID: tcp } = await post('collection', action('register', { Method: 'health', Probe: 'db' }))

  await page.goto(base + '/#collection/sources/test-db')
  await button('Add source').click()
  await page.getByLabel('Collection method').selectOption('mariadb')
  await page.locator('[name=Probe]').selectOption('db')
  await button('Register source').click()
  await page.getByText('Read-only SQL metadata', { exact: false }).waitFor()
  const before = await get('state')
  const maria = Object.values(before.Sources).find(source => source.PluginID === 'mariadb').ID
  await post('collection', action('endpoint', { Endpoint: { URL: modelURL, Model: 'fixture', Timeout: 10 } }))
  await post('collection', action('collect'))
  await waitFor(async () => !!(await get('state')).Revisions['test-db'])

  const state = await get('state')
  assert.match(state.Sources[maria].Result.Summary, /base tables 1 · views 1/)
  assert.equal(state.Sources[maria].Result.Proof, true)
  assert.doesNotMatch(JSON.stringify(state), /fixture-reader|private fixture row/)
  const tree = await get('wiki-tree?environment=test-db')
  const datastores = Object.keys(tree.Pages).filter(key => key.startsWith('datastores/'))
  assert.deepEqual(datastores, ['datastores/' + tcp])
  const facts = tree.Pages[datastores[0]].Facts
  assert.ok(facts.some(fact => fact.Source === tcp && fact.Text.includes('TCP connection')))
  assert.ok(facts.some(fact => fact.Source === maria && fact.Text.includes('Metadata view reports')))
  console.log('PASS MariaDB read-only role, UI enrollment, SQL metadata, and combined datastore publication')
} finally {
  await browser.close()
  for (const container of containers.reverse()) run('rm', '-f', container)
  run('network', 'rm', prefix)
}
