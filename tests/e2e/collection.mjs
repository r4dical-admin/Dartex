// Uses the lab network and read-only fixture volumes. No shared console state.
import {chromium} from 'playwright-core'
import assert from 'node:assert/strict'
import {execFileSync} from 'node:child_process'
import {fileURLToPath} from 'node:url'
import {setTimeout as delay} from 'node:timers/promises'
import {readFile} from 'node:fs/promises'
const runtime=process.env.DARTEX_RUNTIME||'podman'
const run=(...args)=>execFileSync(runtime,args,{encoding:'utf8'}).trim()
const name='dartex-ci-'+process.pid,model=name+'-review'
const base='http://127.0.0.1:8745'
const url='http://'+model+':8080/v1/chat/completions'
const headers={'X-Dartex':'lab'}
const errors=[]
const browser=await chromium.launch({channel:'chrome',headless:true})
const page=await browser.newPage({viewport:{width:1400,height:980}})
page.setDefaultTimeout(9000)
page.on('pageerror',e=>errors.push(e.message))
const get=async()=>{const res=await page.request.get(base+'/api/state');assert.ok(res.ok());return res.json()}
const wait=async(fn,timeout=20000)=>{
 const until=Date.now()+timeout
 while(Date.now()<until){
  const v=await get()
  if(fn(v))return v
  await delay(200)
 }
 const v=await get()
 throw Error('Timed out '+fn+' '+JSON.stringify([v.Runs.slice(0,3),v.Analysis.lab,errors]))
}
const link=name=>page.getByRole('link',{name,exact:true}).click()
const button=name=>page.getByRole('button',{name,exact:true}).click()
const field=name=>page.getByLabel(name,{exact:true})
const login=async()=>{
 await field('Username').fill('lab-owner')
 await field('Password').fill('only-for-test-2026')
 await button('Sign in')
 await page.locator('#nav a').first().waitFor()
}
const containers=[]
const start=(n,...args)=>{run('run','-d','--name',n,'--network','dartex-beta',...args);containers.push(n)}
try{
 start(model,'-v',fileURLToPath(new URL('../fixtures/review.mjs',import.meta.url))+':/review.mjs:ro','docker.io/library/node:22-alpine','node','/review.mjs')
 start(name,'-p','127.0.0.1:8745:8740','-e','DARTEX_LOCAL_PORT=8745','-e','DARTEX_PREVIEW=1','-e','DARTEX_MODE=lab','-e','DARTEX_INFERENCE_URL='+url,'-e','DARTEX_INFERENCE_KEY=test-key','-v','dartex-awsc:/aws:ro','-v','dartex-kubec:/kube:ro','-v','dartex-ssh:/ssh:ro','-v','dartex-edge-ssh:/edge-ssh:ro','localhost/dartex:beta')
 for(let i=0;i<100;i++){
  if(await fetch(base+'/api/health').then(r=>r.ok).catch(()=>false))break
  await delay(200)
 }
 const initial=await wait(s=>!s.Running&&s.Revision)
 await page.goto(base+'/#settings/users')
 await field('Username').fill('lab-owner')
 await field('Password').fill('only-for-test-2026')
 await button('Create administrator')
 await page.getByText('lab-owner',{exact:true}).waitFor()
 assert.equal((await fetch(base+'/api/state')).status,401)
 await field('Username').fill('guest')
 await field('Password').fill('test-guest-password')
 await page.locator('[name=Role]').selectOption('viewer')
 await button('Add user')
 await page.getByText('guest',{exact:true}).waitFor()
 const other=await browser.newContext()
 const send=(path,data,ctx=page)=>ctx.request.post(base+'/api/'+path,{data,headers})
 assert.ok((await send('login',{Name:'guest',Password:'test-guest-password'},other)).ok())
 assert.equal((await send('control',{Action:'map'},other)).status(),403)
 assert.equal((await send('collection',{Action:'run',Environment:'lab'},other)).status(),403)
 assert.equal((await other.request.get(base+'/api/wiki?environment=preview')).status(),404)
 assert.equal((await (await other.request.get(base+'/api/state')).json()).Environments.length,1)
 assert.ok((await send('users',{Action:'remove',Name:'guest'})).ok())
 assert.equal((await other.request.get(base+'/api/state')).status(),401)
 assert.equal((await send('users',{Action:'remove',Name:'lab-owner'})).status(),400)
 assert.equal((await send('collection',{Environment:'lab',Action:'register',Target:'aws-test',Method:'aws',RoleARN:'arn:aws:iam::123456789012:role/inventory',Region:'us-east-1'})).status(),400)
 await link('Collection')
 await link('Scheduled collections')
 await field('Interval in minutes').fill('1')
 await page.locator('input[value=nginx]').check()
 await button('Enable schedule')
 await button('Run once')
 const unchanged=await wait(s=>s.Runs[0].Trigger==='Run once'&&!s.Running)
 assert.equal(unchanged.Runs[0].Outcome,'Unchanged')
 assert.equal(unchanged.Revision,initial.Revision)
 assert.equal(unchanged.Sources.nginx.Calls,initial.Sources.nginx.Calls+1)
 assert.equal(unchanged.Sources.linux.Calls,initial.Sources.linux.Calls)
 await button('Pause')
 await wait(s=>!s.Schedules.lab.Enabled)
 await button('Resume')
 await wait(s=>s.Schedules.lab.Enabled)
 await link('Sources')
 await button('Add source')
 await field('Host or source name').fill('report-node')
 await button('Register source')
 await page.getByText('report-node',{exact:true}).waitFor()
 // Use the isolated VM's clock for timestamps. A suspended Podman VM can
 // diverge from the laptop clock. Keep production freshness checks strict.
 let tick=Date.parse((await fetch(base+'/api/health')).headers.get('date'))-10000
 const nextTime=()=>new Date(tick+=1000).toISOString()
 const source=Object.keys((await get()).Registered)[0]
 const download=async label=>{
  const [file]=await Promise.all([page.waitForEvent('download'),link(label)])
  const script=await readFile(await file.path(),'utf8')
  assert.ok(!script.includes('test-key'))
  if(label==='Download script')execFileSync('python3',[fileURLToPath(new URL('../fixtures/host-install.py',import.meta.url)),await file.path()])
  const result=JSON.parse(execFileSync('python3',[await file.path()],{encoding:'utf8'}))
  assert.ok(Number.isFinite(Date.parse(result.At)))
  return {...result,At:nextTime()}
 }
 const result=await download('Download script')
 assert.equal(result.ID,source)
 await field('Report for report-node').setInputFiles({name:'report.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(result))})
 await button('Upload result')
 await wait(s=>s.Analysis.lab.Pending?.includes(source))
 await button('Issue token')
 const token=await page.locator('#issued-token').textContent()
 assert.equal(token.length,64)
 await button('Close')
 const report=(data,key=token)=>fetch(base+'/api/report',{method:'POST',headers:{Authorization:'Bearer '+key},body:JSON.stringify(data)})
 assert.equal((await report(result)).status,400)
 assert.equal((await report({...result,At:nextTime(),Additional:'secret'})).status,400)
 assert.equal((await report(result,'wrong')).status,403)
 assert.equal((await report({...result,At:'2001-01-01T00:00:00Z'})).status,400)
 assert.equal((await report({...result,At:nextTime(),Memory:'ok'})).status,400)
 assert.equal((await send('collection',{Action:'upload',Environment:'preview',ID:source,Report:result})).status(),400)
 const fresh=()=>({...result,At:nextTime()})
 assert.equal((await report(fresh())).status,200)
 assert.ok((await send('collection',{Environment:'lab',Action:'run'})).ok())
 const pending=await wait(s=>!s.Running&&s.Runs[0].Trigger==='Run once')
 assert.equal(pending.Runs[0].Outcome,'Unchanged')
 assert.equal(pending.Revision,initial.Revision)
 assert.deepEqual(pending.Analysis.lab.Pending,[source])
 assert.ok(!JSON.stringify(pending).match(/test-key|only-for-test-2026|\$2a\$/)&&!JSON.stringify(pending).includes(token))
 await link('Settings')
 await field('Endpoint URL').fill(url)
 await field('Model ID').fill('review-test')
 await page.locator('[name=UseKey]').check()
 await button('Test connection')
 await page.getByText(/Connection verified/).waitFor()
 await button('Save endpoint')
 const failed=await wait(s=>s.Analysis.lab.Attempts===1)
 assert.equal(failed.Revision,initial.Revision)
 assert.match(failed.Analysis.lab.Status,/503/)
 await page.reload()
 await button('Retry analysis')
 const published=await wait(s=>s.Revision!==initial.Revision)
 assert.equal(published.Analysis.lab.FollowUp,source)
 assert.equal(published.Analysis.lab.Summary,'Reviewed capacity report 2.')
 const tree=await (await page.request.get(base+'/api/wiki-tree?environment=lab')).json()
 assert.equal(tree.Pages['hosts/'+source].Title,'report-node')
 await page.goto(base+'/#wiki/lab')
 await page.getByText(/Reviewed capacity report 2/).first().waitFor()
 await link('Collection')
 await link('Scripts and results')
 const extra=await download('Download memory follow-up')
 assert.ok(extra.Memory)
 await field('Report for report-node').setInputFiles({name:'report.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(extra))})
 await button('Upload result')
 const reviewed=await wait(s=>s.Revision!==published.Revision)
 assert.equal(reviewed.Analysis.lab.FollowUp,'')
 assert.equal((await report(fresh())).status,200)
 assert.equal((await get()).Revision,reviewed.Revision)
 page.once('dialog',d=>d.accept())
 await button('Revoke token')
 await wait(s=>s.Registered[source].Revoked)
 assert.equal((await report(fresh())).status,403)
 await link('Scheduled collections')
 await page.screenshot({path:'/tmp/dartex-collection.png',fullPage:true})
 await page.setViewportSize({width:390,height:844})
 assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
 run('restart','-t','1',name)
 for(let i=0;i<100;i++){if(await fetch(base+'/api/health').then(r=>r.ok).catch(()=>false))break;await delay(150)}
 await page.reload()
 await page.getByRole('heading',{name:'Scheduled collections'}).waitFor()
 const restored=await wait(s=>s.Schedules.lab.Enabled)
 assert.equal(restored.Revision,reviewed.Revision)
 const scheduled=await wait(s=>s.Runs.some(r=>r.Trigger==='Scheduled'),130000)
 assert.ok(scheduled.Schedules.lab.Last)
 const history=await page.request.get(base+'/api/history?environment=lab')
 assert.ok((await history.text()).includes(initial.Revision))
 assert.ok((await page.request.get(base+'/api/wiki?environment=lab&rev='+initial.Revision)).ok())
 const sameAccount=await browser.newContext({storageState:await page.context().storageState()})
 await link('Settings')
 await button('Sign out')
 assert.equal((await sameAccount.request.get(base+'/api/state')).status(),401)
 await login()
 await sameAccount.close()
 assert.deepEqual(errors,[])
 console.log('PASS authenticated collection, scope, cron package, upload, direct, comparison, outage, retry, wiki, follow-up, revocation, restart and timer')
}catch(error){
 console.error(errors,await page.locator('body').innerText({timeout:1200}).catch(()=>'' ).then(t=>t.replace(/[0-9a-f]{64}/g,'[redacted]').slice(-900)))
 throw error
}finally{
 await browser.close()
 for(const c of containers.reverse())run('rm','-f',c)
}
