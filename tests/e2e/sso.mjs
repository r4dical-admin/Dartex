import assert from 'node:assert/strict'
import {execFileSync} from 'node:child_process'
import {createHash, X509Certificate} from 'node:crypto'
import {mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join} from 'node:path'
import {setTimeout as delay} from 'node:timers/promises'
import {chromium} from 'playwright-core'

const runtime = process.env.DARTEX_RUNTIME || 'podman'
const image = process.env.DARTEX_SSO_TEST_IMAGE || 'localhost/dartex:beta'
const name = 'dartex-sso-e2e-' + process.pid
const base = 'http://127.0.0.1:8750'
const issuerHost = 'sso-fixture.test'
const issuer = 'https://' + issuerHost + ':8751'
const secret = 'fixture-console-client-secret'
const folder = mkdtempSync(join(tmpdir(), 'dartex-sso-'))
const containers = []
let network = false
let browser

const provider = `
const fs = require('node:fs')
const https = require('node:https')
const crypto = require('node:crypto')
const key = fs.readFileSync('/fixture/key.pem')
const cert = fs.readFileSync('/fixture/cert.pem')
const jwk = {...crypto.createPublicKey(key).export({format:'jwk'}), kid:'fixture', alg:'RS256', use:'sig'}
const client = 'dartex-console'
const issuer = ${JSON.stringify(issuer)}
const redirect = ${JSON.stringify(base + '/auth/sso/callback')}
const auth = 'Basic ' + Buffer.from(client + ':' + ${JSON.stringify(secret)}).toString('base64')
const codes = new Map()
const json = (res, status, data) => res.writeHead(status, {'Content-Type':'application/json'}).end(JSON.stringify(data))
const b64 = value => Buffer.from(JSON.stringify(value)).toString('base64url')
https.createServer({key, cert}, async (req,res) => {
  const url = new URL(req.url, issuer)
  if(url.pathname === '/.well-known/openid-configuration'){
    return json(res, 200, {issuer, authorization_endpoint:issuer+'/authorize', token_endpoint:issuer+'/token',
      jwks_uri:issuer+'/keys', response_types_supported:['code'], subject_types_supported:['public'],
      id_token_signing_alg_values_supported:['RS256'], code_challenge_methods_supported:['S256']})
  }
  if(url.pathname === '/keys')return json(res, 200, {keys:[jwk]})
  if(url.pathname === '/authorize'){
    const params = url.searchParams
    if(params.get('client_id')!==client || params.get('redirect_uri')!==redirect || params.get('scope')!=='openid' ||
       params.get('response_type')!=='code' || params.get('code_challenge_method')!=='S256' ||
       !params.get('code_challenge') || !params.get('nonce') || !params.get('state')){
      return json(res, 400, {error:'invalid_request'})
    }
    const code = crypto.randomUUID()
    const mode = (req.headers.cookie||'').match(/(?:^|; )fixture_mode=([a-z-]+)/)?.[1]
    codes.set(code, {nonce:params.get('nonce'), challenge:params.get('code_challenge'), mode})
    const callback = new URL(redirect)
    callback.searchParams.set('state', params.get('state'))
    callback.searchParams.set('code', code)
    return res.writeHead(302,{Location:callback.href}).end()
  }
  if(url.pathname !== '/token' || req.method !== 'POST')return json(res, 404, {error:'not_found'})
  if(req.headers.authorization!==auth)return json(res, 401, {error:'invalid_client'})
  let raw=''
  for await(const chunk of req)raw+=chunk
  const params = new URLSearchParams(raw)
  const code = params.get('code')
  const attempt = codes.get(code)
  if(!attempt || params.get('redirect_uri')!==redirect || params.get('grant_type')!=='authorization_code' ||
     crypto.createHash('sha256').update(params.get('code_verifier')||'').digest('base64url')!==attempt.challenge){
    return json(res, 400, {error:'invalid_grant'})
  }
  codes.delete(code)
  const now = Math.floor(Date.now()/1000)
  const subject = attempt.mode==='unassigned'?'unassigned-user':attempt.mode==='owner'?'sso-owner':'sso-ci-viewer'
  const claims = {iss:issuer, sub:subject, aud:attempt.mode==='wrong-audience'?'other-client':client,
    nonce:attempt.mode==='wrong-nonce'?'wrong':attempt.nonce, iat:now, exp:now+120, email:'owner@example.test'}
  const value = b64({alg:'RS256', kid:'fixture'}) + '.' + b64(claims)
  const token = value + '.' + crypto.sign('sha256', Buffer.from(value), key).toString('base64url')
  return json(res, 200, {access_token:'fixture-access-token', token_type:'Bearer', expires_in:120, id_token:token})
}).listen(8751)
`

const run = (...args) => execFileSync(runtime, args, {encoding: 'utf8'}).trim()
function start(suffix, ...args) {
  const container = name + suffix
  run('run', '-d', '--name', container, '--network', name, ...args)
  containers.push(container)
}
async function waitForConsole() {
  const until = Date.now() + 35000
  while (Date.now() < until) {
    const ready = await fetch(base + '/api/health').then(res => res.json()).then(v => !v.Running).catch(() => false)
    if (ready) return
    await delay(200)
  }
  throw new Error('Dartex console did not start')
}
async function browserSignIn(context, mode) {
  await context.addCookies([{name:'fixture_mode',value:mode,url:issuer,secure:true,sameSite:'Lax'}])
  const page = await context.newPage()
  page.setDefaultTimeout(12000)
  let callback
  const navigations = []
  page.on('request', req => {
    if(req.url().startsWith(base+'/auth/sso/callback?'))callback=req.url()
  })
  page.on('response', res => {
    if(res.request().isNavigationRequest()) {
      const url = new URL(res.url())
      navigations.push(res.status()+' '+url.origin+url.pathname)
    }
  })
  await page.goto(base+'/#wiki')
  await page.getByRole('link', {name:'Sign in with SSO', exact:true}).click()
  return {page, navigations, callback:() => callback}
}

try {
  writeFileSync(join(folder, 'openssl.cnf'), `[req]\ndistinguished_name = dn\nprompt = no\nx509_extensions = cert\n[dn]\nCN = ${issuerHost}\n[cert]\nsubjectAltName = DNS:${issuerHost}\nbasicConstraints = critical, CA:TRUE\n`)
  execFileSync('openssl', ['req', '-new', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1', '-config',
    join(folder, 'openssl.cnf'), '-keyout', join(folder, 'key.pem'), '-out', join(folder, 'cert.pem')], {stdio:'ignore'})
  writeFileSync(join(folder, 'provider.cjs'), provider)
  writeFileSync(join(folder, 'secret'), secret, {mode:0o600})
  run('network', 'create', name)
  network = true
  start('-issuer', '--network-alias', issuerHost, '-p', '127.0.0.1:8751:8751', '-v', folder+':/fixture:ro',
    'docker.io/library/node:22-alpine', 'node', '/fixture/provider.cjs')
  start('-console', '-p', '127.0.0.1:8750:8740', '-e', 'DARTEX_LOCAL_PORT=8750', '-e', 'DARTEX_MODE=lab',
    '-e', 'DARTEX_SSO_ISSUER='+issuer, '-e', 'DARTEX_SSO_CONSOLE_URL='+base, '-e', 'DARTEX_SSO_CLIENT_ID=dartex-console',
    '-e', 'DARTEX_SSO_CLIENT_SECRET_FILE=/run/sso-secret', '-e', 'SSL_CERT_FILE=/run/issuer.pem',
    '-v', join(folder, 'secret')+':/run/sso-secret:ro', '-v', join(folder, 'cert.pem')+':/run/issuer.pem:ro', image)
  await waitForConsole()
  assert.equal((await fetch(base+'/auth/sso/start', {redirect:'manual'})).status, 403)
  // Resolve the fixture name on the host and trust only this test certificate's key.
  const publicKey = new X509Certificate(readFileSync(join(folder, 'cert.pem'))).publicKey.export({type:'spki',format:'der'})
  const pin = createHash('sha256').update(publicKey).digest('base64')
  browser = await chromium.launch({channel:'chrome', headless:true,
    args:['--host-resolver-rules=MAP '+issuerHost+' 127.0.0.1','--ignore-certificate-errors-spki-list='+pin]})
  const admin = await browser.newPage()
  await admin.goto(base+'/#settings/users')
  await admin.getByLabel('Username').fill('owner')
  await admin.getByLabel('Password').fill('fixture-owner-pass')
  await admin.getByRole('button', {name:'Create administrator'}).click()
  await admin.locator('.c-row').getByText('owner', {exact:true}).waitFor()
  const api = (path, data) => admin.request.post(base+'/api/'+path, {data, headers:{'X-Dartex':'lab'}})
  const created = await api('environments', {Action:'create', ID:'ci', Name:'CI'})
  assert.ok(created.ok(), await created.text())
  await admin.reload()
  await admin.getByLabel('Username').fill('developer')
  await admin.getByText('Require SSO for this account', {exact:true}).click()
  await admin.getByLabel('SSO subject', {exact:true}).fill('sso-ci-viewer')
  await admin.getByLabel(/Environment \(administrators/).selectOption('ci')
  await admin.getByRole('button', {name:'Add user'}).click()
  await admin.getByText('SSO only', {exact:true}).waitFor()
  const duplicate = await api('users', {Action:'add', Name:'duplicate', Role:'viewer', Environment:'ci',
    SSOOnly:true, Subject:'sso-ci-viewer'})
  assert.equal(duplicate.status(), 409)
  await admin.getByLabel('Dartex account').selectOption('owner')
  await admin.getByLabel('Issuer subject').fill('sso-owner')
  await admin.getByRole('button', {name:'Save SSO identity'}).click()
  // Linking the current administrator revokes the previous local session.
  await admin.getByRole('heading', {name:'Sign in to Dartex'}).waitFor()
  await admin.getByLabel('Username').fill('owner')
  await admin.getByLabel('Password').fill('fixture-owner-pass')
  await admin.getByRole('button', {name:'Sign in', exact:true}).click()
  await admin.getByText('SSO linked', {exact:true}).waitFor()

  for(const mode of ['wrong-nonce','wrong-audience','unassigned']){
    const rejected = await browser.newContext()
    const {page, navigations} = await browserSignIn(rejected, mode)
    try {
      await page.getByRole('alert').filter({hasText:'SSO sign-in failed'}).waitFor()
    } catch(error) {
      throw new Error('Expected rejected '+mode+' sign-in. '+navigations.join(' → ')+' '+await page.locator('body').innerText(), {cause:error})
    }
    assert.equal((await page.request.get(base+'/api/state')).status(), 401, mode)
    await rejected.close()
  }

  const viewer = await browser.newContext()
  const {page, callback} = await browserSignIn(viewer, 'viewer')
  await page.getByRole('heading', {name:'Environment wiki'}).waitFor()
  assert.ok(page.url().endsWith('/#wiki'))
  const state = await (await page.request.get(base+'/api/state')).json()
  assert.equal(state.Actor.Name, 'developer')
  assert.equal(state.Actor.Role, 'viewer')
  assert.deepEqual(state.Environments.map(env=>env.ID), ['ci'])
  assert.equal((await page.request.post(base+'/api/collection', {data:{Action:'collect',Environment:'ci'},headers:{'X-Dartex':'lab'}})).status(), 403)

  const original = new URL(callback())
  const transaction = original.searchParams.get('state')
  const replay = await fetch(original, {redirect:'manual', headers:{Cookie:'dartex_sso_state='+transaction}})
  assert.equal(replay.headers.get('location'), '/?sso_error=1')
  const fresh = await fetch(base+'/auth/sso/start', {redirect:'manual'})
  const cookie = fresh.headers.getSetCookie()[0].split(';')[0]
  const mismatched = await fetch(base+'/auth/sso/callback?state=mismatch&code=bogus', {redirect:'manual', headers:{Cookie:cookie}})
  assert.equal(mismatched.headers.get('location'), '/?sso_error=1')

  run('restart', '-t', '2', name+'-console')
  await waitForConsole()
  assert.equal((await page.request.get(base+'/api/state')).status(), 200)
  assert.ok((await api('users', {Action:'bind-sso', Name:'developer', Subject:''})).ok())
  assert.equal((await page.request.get(base+'/api/state')).status(), 401)
  run('stop', '-t', '2', name+'-issuer')
  assert.ok((await api('logout', {})).ok())
  assert.ok((await api('login', {Name:'owner', Password:'fixture-owner-pass'})).ok())
  console.log('PASS browser SSO, PKCE and token claims, account binding, environment roles, replay, session revocation and password recovery')
} catch(error) {
  if(containers.includes(name+'-console'))console.error(run('logs', '--tail', '10', name+'-console'))
  throw error
} finally {
  if(browser)await browser.close()
  for(const container of containers.reverse())run('rm', '-f', container)
  if(network)run('network', 'rm', name)
  rmSync(folder, {recursive:true, force:true})
}
