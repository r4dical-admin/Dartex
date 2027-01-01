import assert from 'node:assert/strict'
import {execFileSync} from 'node:child_process'
import {mkdtempSync, rmSync, writeFileSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join} from 'node:path'
import {setTimeout as delay} from 'node:timers/promises'
import {chromium} from 'playwright-core'
import {fixtureCertificate} from './fixture-certificate.mjs'

const runtime = process.env.DARTEX_RUNTIME || 'podman'
const image = process.env.DARTEX_PQC_TEST_IMAGE || 'localhost/dartex:beta'
const name = 'dartex-pqc-e2e-' + process.pid
const base = 'http://127.0.0.1:8752'
const model = 'http://service:8080/v1/chat/completions'
const folder = mkdtempSync(join(tmpdir(), 'dartex-pqc-'))
const containers = []
let browser, network = false

const fixture = `
const fs = require('node:fs')
require('node:https').createServer({key:fs.readFileSync('/fixture/key.pem'),cert:fs.readFileSync('/fixture/cert.pem'),ecdhCurve:'X25519'},
  (_request,response)=>response.end('OK')).listen(8443)
require('node:http').createServer(async (request,response)=>{
  if(request.url!=='/v1/chat/completions')return response.writeHead(404).end()
  let body=''
  for await(const chunk of request)body+=chunk
  const [change]=JSON.parse(JSON.parse(body).messages[1].content)
  const content=JSON.stringify({summary:'Transport inventory checked.',source:change.ID,follow_up:''})
  response.end(JSON.stringify({choices:[{message:{content}}]}))
}).listen(8080)
`

const run = (...args) => execFileSync(runtime, args, {encoding:'utf8'}).trim()
function start(suffix, ...args) {
  const container = name + suffix
  run('run', '-d', '--name', container, '--network', name, ...args)
  containers.push(container)
}
async function waitFor(check) {
  const until = Date.now() + 35000
  while (Date.now() < until) {
    const result = await check()
    if (result) return result
    await delay(200)
  }
  throw Error('Timed out waiting for collection')
}

try {
  fixtureCertificate(folder, 'service')
  writeFileSync(join(folder, 'service.cjs'), fixture)
  writeFileSync(join(folder, 'evidence.json'), '[]')
  run('network', 'create', name)
  network = true
  start('-service', '--network-alias', 'service', '-v', folder+':/fixture:ro',
    'docker.io/library/node:22-alpine', 'node', '/fixture/service.cjs')
  start('-console', '-p', '127.0.0.1:8752:8740', '-e', 'DARTEX_LOCAL_PORT=8752', '-e', 'DARTEX_MODE=lab',
    '-e', 'DARTEX_INFERENCE_URL='+model, '-e', 'DARTEX_PQC_EVIDENCE_FILE=/pqc/evidence.json', '-e', 'SSL_CERT_FILE=/run/pqc-ca.pem',
    '-v', join(folder,'evidence.json')+':/pqc/evidence.json:ro', '-v', join(folder,'cert.pem')+':/run/pqc-ca.pem:ro',
    '-e', 'DARTEX_HEALTH_TARGETS='+JSON.stringify([{ID:'tls',Name:'TLS-listener',Kind:'http',Address:'https://service:8443/health',Section:'services'}]), image)
  await waitFor(() => fetch(base+'/api/health').then(r=>r.json()).then(x=>!x.Running).catch(()=>false))

  browser = await chromium.launch({channel:'chrome', headless:true})
  const page = await browser.newPage({viewport:{width:1200,height:950}})
  const call = async (path, data) => {
    const res = data ? await page.request.post(base+'/api/'+path, {data,headers:{'X-Dartex':'lab'}}) : await page.request.get(base+'/api/'+path)
    assert.ok(res.ok(), await res.text())
    return res.json()
  }
  await call('users',{Action:'add',Name:'owner',Password:'pqc-test-password',Role:'admin'})
  await call('environments',{Action:'create',ID:'crypto',Name:'Transport fixture'})
  const {ID} = await call('collection',{Action:'register',Environment:'crypto',Method:'health',Probe:'tls'})
  const surface = (id, configuration) => ({ID:id,Protocol:'TLS',Location:id+'.example.test:443',
    Configuration:{Source:'Synthetic effective listener policy',...configuration}})
  const enforced = {TransportRequired:true,GroupsComplete:true,EnabledGroups:['X25519MLKEM768']}
  const reported = [
    surface('capable',{...enforced, EnabledGroups:['X25519MLKEM768','X25519'],Settings:{ssl_ciphers:'TLS_AES_256_GCM_SHA384'}}),
    surface('enforced',enforced),
    surface('unsupported',{SupportComplete:true,SupportedGroups:['X25519']}),
    surface('compliant',{...enforced,AuthComplete:true,Certificates:[
      {Subject:'CN=synthetic PQ certificate',SHA256:'d'.repeat(64),PublicKeyOID:'2.16.840.1.101.3.4.3.18',SignatureOID:'2.16.840.1.101.3.4.3.18'},
    ]}),
  ]
  writeFileSync(join(folder,'evidence.json'),JSON.stringify([
    {Environment:'crypto',Instance:ID,Surfaces:reported},
    {Environment:'other',Instance:ID,Surfaces:[surface('different-environment',enforced)]},
  ]))
  await call('collection',{Action:'endpoint',Environment:'crypto',Endpoint:{URL:model,Model:'fixture',Timeout:5}})
  await call('collection',{Action:'collect',Environment:'crypto'})
  const state = await waitFor(async()=>{
    const s = await call('state')
    return s.Revisions.crypto && !s.Running && s
  })
  const evidence = state.Sources[ID].Result.PQC
  const bySurface = Object.fromEntries(evidence.map(s=>[s.ID,s]))
  assert.deepEqual(Object.fromEntries(evidence.map(s=>[s.ID,s.Verdict])),{
    capable:'PQC capable', compliant:'PQC compliant', enforced:'PQC enforced', transport:'Unknown', unsupported:'PQC unsupported',
  })
  assert.equal(bySurface.transport.Observed.Certificates[0].Subject, 'CN=service')
  assert.match(bySurface.transport.Observed.Certificates[0].SHA256,/^[a-f0-9]{64}$/)
  assert.match(bySurface.transport.Observed.Cipher,/^TLS_/)
  assert.equal(bySurface.capable.Reported.Settings.ssl_ciphers,'TLS_AES_256_GCM_SHA384')
  const tree = await call('wiki-tree?environment=crypto')
  assert.deepEqual(tree.Sources[ID].PQC,evidence)
  await page.goto(base+'/#collection/plugins')
  await page.locator('[data-group="service-health"]').click()
  const section = page.locator('#instances-service-health .pqc-detail')
  await section.getByText('Post-quantum cryptography (PQC)',{exact:true}).click()
  await section.getByText('PQC enforced',{exact:true}).waitFor()
  const observed = section.locator('.pqc-surface').filter({hasText:'https://service:8443/health'})
  await observed.getByText('Raw evidence',{exact:true}).click()
  assert.match(await observed.locator('pre').innerText(),/CN=service/)
  run('restart','-t','2',name+'-console')
  await waitFor(() => fetch(base+'/api/health').then(r=>r.ok).catch(()=>false))
  assert.deepEqual((await call('state')).Sources[ID].Result.PQC,evidence)
  console.log('PASS per-instance PQC scope, all verdicts, verified TLS evidence, browser subsection, and PocketBase persistence')
} catch(error) {
  if (containers.includes(name+'-console')) console.error(run('logs','--tail','10',name+'-console'))
  throw error
} finally {
  if (browser) await browser.close()
  for (const container of containers.reverse()) run('rm','-f',container)
  if (network) run('network','rm',name)
  rmSync(folder,{recursive:true,force:true})
}
