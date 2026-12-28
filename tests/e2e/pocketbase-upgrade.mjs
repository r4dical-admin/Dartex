// Run with the lab fixtures up and DARTEX_LEGACY_IMAGE set to a pre-migration
// console image. The scenario uses a fresh volume and never mounts lab data.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'

const legacyImage = process.env.DARTEX_LEGACY_IMAGE
if (!legacyImage) throw new Error('Set DARTEX_LEGACY_IMAGE to a pre-migration console image.')
const runtime = process.env.DARTEX_RUNTIME || 'podman'
const run = (...args) => execFileSync(runtime, args, { encoding: 'utf8' }).trim()
const name = 'dartex-upgrade-' + process.pid
const data = name + '-data'
const base = 'http://127.0.0.1:8746'
const login = { Name: 'legacy-owner', Password: 'old-fixture-password' }
const query = 'environment=lab&page=overview'
let cookie = ''
let active = false

function start(image) {
  run('run', '-d', '--name', name, '--network', 'dartex-beta', '-p', '127.0.0.1:8746:8740',
    '-e', 'DARTEX_LOCAL_PORT=8746', '-e', 'DARTEX_MODE=lab', '-v', data + ':/data',
    '-v', 'dartex-awsc:/aws:ro', '-v', 'dartex-kubec:/kube:ro', '-v', 'dartex-ssh:/ssh:ro',
    '-v', 'dartex-edge-ssh:/edge-ssh:ro', image)
  active = true
}

function stop() {
  run('stop', '-t', '2', name)
  run('rm', name)
  active = false
}

async function api(path, body) {
  const headers = { 'X-Dartex': 'lab', Cookie: cookie }
  const args = { headers }
  if (body) {
    headers['Content-Type'] = 'application/json'
    args.method = 'POST'
    args.body = JSON.stringify(body)
  }
  return fetch(base + '/api/' + path, args)
}

async function json(path, body) {
  const res = await api(path, body)
  assert.equal(res.status, 200, res.ok ? undefined : await res.text())
  const token = res.headers.get('set-cookie')
  if (token) cookie = token.split(';')[0]
  return res.json()
}

async function text(path) {
  const res = await api(path)
  assert.equal(res.status, 200)
  return res.text()
}

async function ready() {
  for (let i = 0; i < 150; i++) {
    const health = await api('health').catch(() => null)
    if (health?.ok && !(await health.json()).Running) return
    await delay(200)
  }
  throw new Error('Console did not become ready')
}

run('volume', 'create', data)
try {
  start(legacyImage)
  await ready()
  const initial = await json('state')
  const raw = await text('wiki?' + query)
  const edit = raw + '\n\n## Legacy operator note\n\nKeep this note across migration.\n'
  const { Revision: oldHead } = await json('wiki', {
    Environment: 'lab', Page: 'overview', Revision: initial.Revision, Markdown: edit
  })
  assert.equal(await text('wiki?' + query), edit)
  const history = await text('history?environment=lab')
  await json('users', { Action: 'add', Role: 'admin', ...login })
  await json('collection', { Action: 'schedule', Environment: 'lab', Minutes: 3600, Instances: ['nginx'] })
  const before = await json('state')
  stop()

  start('localhost/dartex:beta')
  await ready()
  assert.equal((await api('state')).status, 401, 'legacy session should require PocketBase sign-in')
  await json('login', login)
  const after = await json('state')
  assert.equal(after.Revision, oldHead)
  assert.deepEqual(after.Sources, before.Sources)
  assert.deepEqual(after.Plugins, before.Plugins)
  assert.equal(after.Schedules.lab.Minutes, before.Schedules.lab.Minutes)
  assert.equal(Date.parse(after.Schedules.lab.Next), Date.parse(before.Schedules.lab.Next))
  assert.deepEqual(after.Schedules.lab.Instances, before.Schedules.lab.Instances)
  assert.equal(await text('history?environment=lab'), history)
  assert.equal(await text('wiki?' + query + '&rev=' + initial.Revision), raw)
  assert.equal(await text('wiki?' + query), edit)

  const latest = edit + '\nPocketBase revision after import.\n'
  const { Revision: newHead } = await json('wiki', {
    Environment: 'lab', Page: 'overview', Revision: oldHead, Markdown: latest
  })
  assert.notEqual(newHead, oldHead)
  assert.equal(await text('wiki?' + query), latest)
  assert.equal(await text('wiki?' + query + '&rev=' + oldHead), edit)
  assert.equal(run('exec', name, 'git', '-C', '/data/wiki', 'rev-parse', 'HEAD'), oldHead)
  run('exec', name, 'test', '-d', '/data/pb_data/storage')

  run('restart', '-t', '2', name)
  await ready()
  assert.equal((await json('state')).Revision, newHead)
  assert.equal(await text('wiki?' + query), latest)
  console.log('PASS PocketBase upgrade preserves legacy sign-in, sources, schedules, Markdown, revision IDs and history')
} catch (error) {
  if (active) console.error(run('logs', '--tail', '20', name))
  throw error
} finally {
  if (active) stop()
  run('volume', 'rm', data)
}
