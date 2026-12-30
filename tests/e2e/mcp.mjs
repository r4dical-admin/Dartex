import assert from 'node:assert/strict'
import {execFileSync} from 'node:child_process'
import {mkdtempSync, rmSync, writeFileSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join} from 'node:path'
import {setTimeout as delay} from 'node:timers/promises'

const runtime = process.env.DARTEX_RUNTIME || 'podman'
const image = process.env.DARTEX_MCP_TEST_IMAGE || 'localhost/dartex:beta'
const name = 'dartex-mcp-e2e-' + process.pid
const base = 'http://127.0.0.1:8749'
const resource = base + '/mcp'
const issuer = 'https://issuer:8443'
const model = 'http://issuer:8080/v1/chat/completions'
const secret = 'fixture-introspection-secret'
const folder = mkdtempSync(join(tmpdir(), 'dartex-mcp-'))
const containers = []
let hasNetwork = false
let cookie = ''
let rpcID = 0

const fixture = `
const fs = require('node:fs')
const { createServer } = require('node:http')
const scopes = 'wiki.read collection.read collection.run'
const identities = {
  operator: {sub: 'ci-operator'},
  viewer: {sub: 'ci-viewer'},
  outsider: {sub: 'lab-viewer'},
  readonly: {sub: 'ci-operator', scope: 'wiki.read collection.read'},
  expired: {sub: 'ci-operator', exp: 1},
  wrongAudience: {sub: 'ci-operator', aud: ['https://other.example/mcp']},
  wrongIssuer: {sub: 'ci-operator', iss: 'https://other.example'},
  refresh: {sub: 'ci-operator', token_type: 'refresh_token'},
  unbound: {sub: 'unknown-user'},
}
require('node:https').createServer({
  key: fs.readFileSync('/fixtures/key.pem'),
  cert: fs.readFileSync('/fixtures/cert.pem'),
}, async (req, res) => {
  const auth = 'Basic ' + Buffer.from('dartex-fixture:' + ${JSON.stringify(secret)}).toString('base64')
  if (req.method !== 'POST' || req.url !== '/introspect' || req.headers.authorization !== auth) {
    res.writeHead(401).end()
    return
  }
  let body = ''
  for await (const chunk of req) body += chunk
  const form = new URLSearchParams(body)
  const identity = identities[form.get('token')]
  const result = identity && form.get('token_type_hint') === 'access_token'
    ? {active: true, iss: ${JSON.stringify(issuer)}, aud: [${JSON.stringify(resource)}],
       scope: scopes, exp: Math.floor(Date.now() / 1000) + 180, token_type: 'Bearer', ...identity}
    : {active: false}
  res.writeHead(200, {'Content-Type': 'application/json'}).end(JSON.stringify(result))
}).listen(8443)
createServer(async (req, res) => {
  if (req.url === '/health' && req.method === 'GET') return res.end('OK')
  if (req.url !== '/v1/chat/completions') return res.writeHead(404).end()
  let body = ''
  for await (const chunk of req) body += chunk
  const changes = JSON.parse(JSON.parse(body).messages[1].content)
  const content = JSON.stringify({summary: 'CI health reviewed.', source: changes[0].ID, follow_up: ''})
  res.end(JSON.stringify({choices: [{message: {content}}]}))
}).listen(8080)
`

const run = (...args) => execFileSync(runtime, args, {encoding: 'utf8'}).trim()
function start(suffix, ...args) {
  const container = name + suffix
  run('run', '-d', '--name', container, '--network', name, ...args)
  containers.push(container)
}
async function waitFor(check, label) {
  const until = Date.now() + 35000
  while (Date.now() < until) {
    const val = await check()
    if (val) return val
    await delay(200)
  }
  throw new Error('Timed out waiting for ' + label)
}
async function api(path, data) {
  const res = await fetch(base + '/api/' + path, {
    ...(data && {method: 'POST', body: JSON.stringify(data)}),
    headers: {'X-Dartex': 'lab', 'Content-Type': 'application/json', Cookie: cookie},
  })
  if (res.headers.has('set-cookie')) cookie = res.headers.get('set-cookie').split(';')[0]
  assert.ok(res.ok, await res.clone().text())
  return res.json()
}
function rpc(method, params, token, extraHeaders = {}) {
  return fetch(resource, {
    method: 'POST',
    headers: {'Content-Type': 'application/json', Accept: 'application/json, text/event-stream',
      'MCP-Protocol-Version': '2025-11-25', ...(token && {Authorization: 'Bearer ' + token}), ...extraHeaders},
    body: JSON.stringify({jsonrpc: '2.0', id: ++rpcID, method, params}),
  })
}
async function tool(name, args, token = 'operator', error) {
  const response = await rpc('tools/call', {name: 'dartex_' + name, arguments: args}, token)
  assert.ok(response.ok, await response.clone().text())
  const {result, error: protocolError} = await response.json()
  assert.equal(protocolError, undefined, JSON.stringify(protocolError))
  if (error) {
    assert.equal(result.isError, true, JSON.stringify(result))
    assert.match(result.content[0].text, error)
    return
  }
  assert.ok(!result.isError, JSON.stringify(result))
  assert.ok(result.structuredContent, JSON.stringify(result))
  return result.structuredContent
}

try {
  writeFileSync(join(folder, 'openssl.cnf'), '[req]\ndistinguished_name = dn\nprompt = no\nx509_extensions = cert\n[dn]\nCN = issuer\n[cert]\nsubjectAltName = DNS:issuer\nbasicConstraints = critical, CA:TRUE\n')
  execFileSync('openssl', ['req', '-new', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1', '-config',
    join(folder, 'openssl.cnf'), '-keyout', join(folder, 'key.pem'), '-out', join(folder, 'cert.pem')], {stdio: 'ignore'})
  writeFileSync(join(folder, 'issuer.cjs'), fixture)
  writeFileSync(join(folder, 'secret'), secret, {mode: 0o600})
  run('network', 'create', name)
  hasNetwork = true
  start('-issuer', '--network-alias', 'issuer', '-v', folder + ':/fixtures:ro',
    'docker.io/library/node:22-alpine', 'node', '/fixtures/issuer.cjs')
  start('-console', '-p', '127.0.0.1:8749:8740', '-e', 'DARTEX_LOCAL_PORT=8749', '-e', 'DARTEX_MODE=lab',
    '-e', 'DARTEX_MCP_URL=' + resource, '-e', 'DARTEX_MCP_ISSUER=' + issuer,
    '-e', 'DARTEX_MCP_INTROSPECTION_URL=' + issuer + '/introspect', '-e', 'DARTEX_MCP_CLIENT_ID=dartex-fixture',
    '-e', 'DARTEX_MCP_CLIENT_SECRET_FILE=/run/mcp-secret', '-e', 'SSL_CERT_FILE=/run/issuer.pem',
    '-v', join(folder, 'secret') + ':/run/mcp-secret:ro', '-v', join(folder, 'cert.pem') + ':/run/issuer.pem:ro',
    '-e', 'DARTEX_INFERENCE_URL=' + model,
    '-e', 'DARTEX_HEALTH_TARGETS=' + JSON.stringify([{ID: 'jenkins', Name: 'Jenkins', Kind: 'http',
      Address: 'http://issuer:8080/health', Section: 'services'}]), image)
  const ready = () => waitFor(() => fetch(base + '/api/health').then(r => r.json())
    .then(v => !v.Running).catch(() => false), 'Dartex console')
  await ready()

  const challenge = await rpc('tools/list', {})
  assert.equal(challenge.status, 401)
  const metadataURL = base + '/.well-known/oauth-protected-resource/mcp'
  assert.ok(challenge.headers.get('www-authenticate').includes(metadataURL))
  const metadata = await (await fetch(metadataURL)).json()
  assert.equal(metadata.resource, resource)
  assert.deepEqual(metadata.authorization_servers, [issuer])
  assert.equal((await rpc('tools/list', {}, 'unbound')).status, 401)

  await api('users', {Action: 'add', Name: 'owner', Password: 'fixture-owner-pass', Role: 'admin'})
  await api('environments', {Action: 'create', ID: 'ci', Name: 'CI'})
  for (const [name, role, environment] of [['ci-operator', 'operator', 'ci'], ['ci-viewer', 'viewer', 'ci'], ['lab-viewer', 'viewer', 'lab']]) {
    await api('users', {Action: 'add', Name: name, Password: 'fixture-account-pass', Role: role, Environment: environment})
    await api('users', {Action: 'bind-mcp', Name: name, Subject: name})
  }
  for (const token of ['expired', 'wrongAudience', 'wrongIssuer', 'refresh', 'unbound', 'noSuchToken']) {
    assert.equal((await rpc('tools/list', {}, token)).status, 401, token)
  }
  assert.equal((await rpc('tools/list', {}, 'operator', {Origin: 'https://different.example'})).status, 403)

  const init = await rpc('initialize', {protocolVersion: '2025-11-25', capabilities: {},
    clientInfo: {name: 'Dartex E2E', version: '1.0.0'}}, 'operator')
  assert.equal((await init.json()).result.serverInfo.name, 'dartex')
  const listed = await (await rpc('tools/list', {}, 'operator')).json()
  assert.equal(listed.result.tools.length, 7)
  assert.deepEqual((await tool('list_environments', {})).environments.map(env => env.id), ['ci'])

  const {ID: source} = await api('collection', {Action: 'register', Environment: 'ci', Method: 'health', Probe: 'jenkins'})
  await tool('get_asset', {environment: 'lab', asset: 'overview'}, 'operator', /not found/)
  await tool('list_collectors', {environment: 'ci'}, 'outsider', /not found/)
  const before = (await api('state')).Sources[source].Calls
  assert.equal((await tool('list_collectors', {environment: 'ci'})).collectors[0].id, source)
  const input = {environment: 'ci', collector_ids: [source], idempotency_key: 'test-refresh-01'}
  await tool('request_collection', input, 'viewer', /permission|scope/)
  await tool('request_collection', input, 'readonly', /permission|scope/)
  await tool('request_collection', {...input, collector_ids: ['nginx']}, 'operator', /not found/)
  await api('control', {Action: 'stop', Value: true})
  await tool('request_collection', input, 'operator', /paused/)
  await api('control', {Action: 'stop', Value: false})
  const queued = await tool('request_collection', input)
  assert.equal(queued.outcome, 'Running')
  assert.equal((await tool('request_collection', input)).run_id, queued.run_id)
  await tool('request_collection', {...input, asset: 'overview'}, 'operator', /idempotency key/)
  const runInput = {run_id: queued.run_id}
  const finished = await waitFor(async () => {
    const run = await tool('get_collection_run', runInput, 'viewer')
    return run.outcome !== 'Running' && run
  }, 'collection receipt')
  assert.equal(finished.outcome, 'Completed')
  assert.equal(finished.publication, 'pending')
  assert.deepEqual(finished.changed_source_ids, [source])
  assert.equal((await api('state')).Sources[source].Calls, before + 1)
  const coverage = await tool('get_coverage', {environment: 'ci'}, 'viewer')
  assert.deepEqual(coverage.pending_source_ids, [source])
  assert.ok(coverage.collectors[0].last_success)
  await tool('get_collection_run', runInput, 'outsider', /not found/)

  await api('collection', {Action: 'endpoint', Environment: 'ci', Endpoint: {URL: model, Model: 'fixture', Timeout: 5}})
  const published = await waitFor(async () => {
    const run = await tool('get_collection_run', runInput)
    return run.publication === 'published' && run
  }, 'wiki publication')
  const found = await tool('search', {query: 'Jenkins'}, 'viewer')
  assert.ok(found.matches.some(match => match.title === 'Jenkins' && match.revision === published.wiki_revision))
  assert.equal((await tool('search', {query: 'Jenkins'}, 'outsider')).total, 0)
  const asset = await tool('get_asset', {environment: 'ci', asset: 'services/' + source, revision: published.wiki_revision}, 'viewer')
  assert.equal(asset.page.Title, 'Jenkins')
  assert.ok(asset.sources[0].Observed)

  run('restart', '-t', '2', name + '-console')
  await ready()
  assert.equal((await tool('request_collection', input)).run_id, queued.run_id)
  assert.equal((await api('state')).Sources[source].Calls, before + 1)
  await api('users', {Action: 'bind-mcp', Name: 'ci-operator', Subject: ''})
  assert.equal((await rpc('tools/list', {}, 'operator')).status, 401)
  console.log('PASS MCP discovery, OAuth access, scoped wiki and collector tools, idempotent refresh, publication and restart')
} catch (error) {
  if (containers.includes(name + '-console')) console.error(run('logs', '--tail', '12', name + '-console'))
  throw error
} finally {
  for (const container of containers.reverse()) run('rm', '-f', container)
  if (hasNetwork) run('network', 'rm', name)
  rmSync(folder, {recursive: true, force: true})
}
