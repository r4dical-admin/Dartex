// Run with the isolated lab up and all sources selected.
import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
import {execFileSync,spawnSync} from 'node:child_process'
import {fileURLToPath} from 'node:url'
import {setTimeout as delay} from 'node:timers/promises'
const base='http://127.0.0.1:8740'
const root=fileURLToPath(new URL('../../',import.meta.url))
const lab=(...args)=>execFileSync(root+'scripts/lab',args,{cwd:root,stdio:'pipe'})
const state=async()=> (await fetch(base+'/api/state')).json()
const browser=await chromium.launch({channel:'chrome',headless:true})
const page=await browser.newPage({viewport:{width:1400,height:920}})
const errors=[]
page.on('pageerror',e=>errors.push(e.message))
page.setDefaultTimeout(8000)
const button=name=>page.getByRole('button',{name,exact:true})
const toggle=name=>page.getByRole('switch',{name,exact:true})
const nav=name=>page.getByRole('link',{name,exact:true}).click()
const run=async()=>{
 const before=await state()
 await button('Run mapping').click()
 for(let i=0;i<140;i++){
  const latest=await state()
  if(!latest.Running&&latest.LastRun!==before.LastRun){
   await button('Run mapping').waitFor()
   return latest
  }
  await delay(100)
 }
 throw Error('Mapping timed out')
}
async function setSwitch(name,value){
 const sw=toggle(name)
 if((await sw.getAttribute('aria-checked'))!==String(value))await sw.click()
 await page.locator('[role="switch"][aria-label="'+name+'"][aria-checked="'+value+'"]').waitFor()
}
let revoked=false,awsDown=false,editedWiki=false
try{
 await page.goto(base)
 await nav('Impact map')
 await page.getByRole('heading',{name:'Impact map'}).waitFor()
 const start=await run()
 assert.equal(start.Access,'Verified')
 assert.equal(Object.keys(start.Plugins).length,8)
 assert.equal(Object.values(start.Sources).filter(o=>o.Environment==='lab').length,9)
 for(const o of Object.values(start.Sources)){assert.ok(o.Observed && !o.Failure && o.Result.Proof,o.Name+' failed')}
 assert.match(start.Sources.aws.Result.Summary,/0 buckets/)
 await page.screenshot({path:'/tmp/dartex-console.png'})
 const subject=page.getByLabel('Start from')
 for(const id of ['account','linux','dbhost','db','apache','nginx','user']){
  await subject.selectOption(id)
  await page.locator('.explain').getByText('Second step',{exact:true}).waitFor()
  assert.equal(await page.locator('.map .node').count(),3)
 }
 await page.locator('.map').getByText('Unverified').waitFor()
 assert.match(await page.locator('.explain').innerText(),/no evidence of a personal database grant/)
 await subject.selectOption('app')
 await button('Access review').click()
 await page.getByText('Readable by',{exact:true}).waitFor()
 await button('Inspect evidence').click()
 await page.getByRole('dialog').getByText(/SELECT grant/).waitFor()
 await button('Close').click()
 await nav('Collection')
 await nav('Plugins')
 for(const pluginID of Object.keys(start.Plugins)){
  const o=Object.values(start.Sources).find(source=>source.PluginID===pluginID)
  await setSwitch(o.Name,false)
  const before=await state()
  const after=await run()
  for(const other of Object.values(before.Sources)){
   assert.equal(after.Sources[other.ID].Calls,other.Calls+Number(other.PluginID!==pluginID))
  }
  await setSwitch(o.Name,true)
  if(['linux','postgresql'].includes(pluginID))assert.equal((await state()).Access,'Unknown')
 }
 await setSwitch('PostgreSQL',false)
 await setSwitch('All plugins',false)
 const snapshot=await state()
 assert.equal((await fetch(base+'/api/control',{method:'POST',headers:{'X-Dartex':'lab'},body:'{"action":"map"}'})).status,409)
 lab('stop','console');lab('start','console')
 await page.reload()
 await toggle('PostgreSQL').waitFor()
 assert.equal((await state()).Enabled,false)
 assert.deepEqual((await state()).Plugins,snapshot.Plugins)
 assert.deepEqual((await state()).Sources,snapshot.Sources)
 await setSwitch('All plugins',true)
 assert.equal(await toggle('PostgreSQL').getAttribute('aria-checked'),'false')
 await button('Select all').click()
 await page.locator('[aria-label="PostgreSQL"][aria-checked="true"]').waitFor()
 await button('Emergency stop').click()
 await button('Resume dispatch').waitFor()
 assert.ok(await button('Run mapping').isDisabled())
 await button('Resume dispatch').click()
 await button('Emergency stop').waitFor()
 console.log('PASS: 8 plugin types, type and global pause, persistence and emergency stop')
 lab('stop','aws');awsDown=true
 const runtime=process.env.DARTEX_RUNTIME||(spawnSync('podman',['--version']).status===0?'podman':'docker')
 const reportFile=(...cmd)=>execFileSync(runtime,['exec','dartex-sample',...cmd,'/reports/daily.txt'],{encoding:'utf8'})
 for(const port of [8741,8742]){
   const previous=reportFile('stat','-c','%i')
   const report=await fetch('http://127.0.0.1:'+port)
   assert.equal(report.status,200)
   assert.match(await report.text(),/Saved locally/)
   assert.notEqual(reportFile('stat','-c','%i'),previous)
 }
 assert.match(reportFile('cat'),/126 orders/)
 const offline=await run()
 assert.ok(offline.Sources.aws.Failure)
 assert.equal(offline.Access,'Verified')
 lab('start','aws');awsDown=false
 await nav('Impact map')
 lab('revoke');revoked=true
 assert.equal((await fetch('http://127.0.0.1:8741/')).status,403)
 const revokedState=await run()
 assert.equal(revokedState.Access,'Denied')
 assert.match(reportFile('cat'),/126 orders/)
 assert.notEqual(start.Revision,revokedState.Revision)
 assert.match(await (await fetch(base+'/api/wiki?rev='+start.Revision)).text(),/SELECT daily_totals · Verified/)
 await nav('Wiki')
 await page.getByRole('heading',{name:'Environment wiki',exact:true}).waitFor()
 await page.getByRole('link',{name:/Reporting lab/}).click()
 await page.getByRole('navigation',{name:'Wiki sections'}).getByRole('link',{name:'Users',exact:true}).click()
 await page.locator('.dw-page').getByRole('link',{name:'report-reader',exact:true}).click()
 await page.getByRole('heading',{name:'report-reader',exact:true}).waitFor()
 await page.locator('.dw-facts').getByText(/no SELECT grant on daily_totals/).waitFor()
 await page.getByRole('heading',{name:'Mitigation options',exact:true}).waitFor()
 await page.getByLabel('Wiki revision').selectOption(start.Revision)
 await page.locator('.dw-facts').getByText(/report-reader can read daily_totals/).waitFor()
 const raw = await (await fetch(base+'/api/wiki?environment=lab&page=users%2Freport-reader&rev='+revokedState.Revision)).text()
 assert.match(raw,/# report-reader/)
 assert.match(raw,/no SELECT grant/)
 assert.equal((await fetch(base+'/api/wiki?page=..%2Findex')).status,404)
 assert.equal((await fetch(base+'/api/wiki?rev=HEAD')).status,404)
 assert.equal(await button('Edit Markdown').count(),0,'Historical revisions are read-only')
 await page.goto(base+'/#wiki/lab/users/report-reader')
 await button('Edit Markdown').click()
 const editor = page.getByLabel('Raw Markdown',{exact:true})
 await editor.waitFor()
 const originalMarkdown = await editor.inputValue()
 assert.match(originalMarkdown,/# report-reader/)
 const note = '\n## Responder handoff\n\n**Confirm impact** with the reporting owner.\n'
 const change = originalMarkdown + note +
  '\n[Orders](../datastores/orders.md)\n\n<img src="/unexpected" alt="Raw HTML marker">\n'
 await editor.fill(change)
 await button('Read page').click()
 await page.locator('.dw-page').getByRole('heading',{name:'report-reader',exact:true}).waitFor()
 await button('Edit Markdown').click()
 await editor.waitFor()
 assert.equal(await editor.inputValue(),change)
 await button('Save Markdown').click()
 editedWiki=true
 await page.locator('.wiki-markdown strong').filter({hasText:'Confirm impact'}).waitFor()
 assert.equal(await page.locator('.wiki-markdown img').count(),0)
 assert.equal(await page.locator('.wiki-markdown').getByRole('link',{name:'Orders',exact:true}).getAttribute('href'),'#wiki/lab/datastores/orders')
 const editRevision=(await state()).Revision
 assert.notEqual(editRevision,revokedState.Revision)
 const rawURL=base+'/api/wiki?environment=lab&page=users%2Freport-reader'
 assert.equal(await (await fetch(rawURL)).text(),change)
 const stale=await fetch(base+'/api/wiki',{method:'POST',headers:{'X-Dartex':'lab'},body:JSON.stringify({
  Environment:'lab',Page:'users/report-reader',Revision:revokedState.Revision,Markdown:'Outdated edit',
 })})
 assert.equal(stale.status,409)
 await page.reload()
 await page.getByRole('heading',{name:'Responder handoff'}).waitFor()
 lab('grant');revoked=false
 assert.equal((await fetch('http://127.0.0.1:8742/')).status,200)
 const refreshed=await run()
 assert.equal(refreshed.Access,'Verified')
 assert.notEqual(refreshed.Revision,editRevision)
 await page.getByRole('heading',{name:'Responder handoff'}).waitFor()
 await page.getByText('Collected wiki evidence',{exact:true}).click()
 await page.locator('.wiki-collected .dw-facts').getByText(/report-reader can read daily_totals/).waitFor()
 await button('Edit Markdown').click()
 await button('Load collected Markdown').click()
 await page.getByText('Collected Markdown loaded as a draft.',{exact:true}).waitFor()
 await button('Save Markdown').click()
 await page.locator('.dw-page .dw-facts').getByText(/report-reader can read daily_totals/).waitFor()
 editedWiki=false
 const final=await state()
 assert.equal(final.Sources.aws.Failure,'')
 assert.match(final.Sources.aws.Result.Summary,/0 buckets/)
 assert.equal((await run()).Revision,final.Revision)
 console.log('PASS: raw Markdown toggle, versioned wiki edits, conflict rejection, remapping and restore')
 await nav('Incidents')
 await page.locator('article [data-act="incident"]').waitFor()
 if(await button('Replay alert').count())await button('Replay alert').click()
 else if(await button('Reopen incident').count())await button('Reopen incident').click()
 if((await state()).Incident!=='Investigating')await button('Investigate').click()
 await button('Resolve exercise').click()
 await button('Reopen incident').waitFor()
 await nav('Activity')
 await page.locator('.event').filter({hasText:'Synthetic INC-82 · Resolved'}).first().waitFor()
 await nav('Impact map')
 await page.locator('.map').waitFor()
 await button('Potential impact').click()
 for(const width of [768,390,320]){
  await page.setViewportSize({width,height:844})
  if(width===390)await page.screenshot({path:'/tmp/dartex-mobile.png'})
  assert.ok(await page.evaluate(()=>document.body.scrollWidth<=innerWidth),'Page overflow at '+width)
  await subject.selectOption('user')
  await page.locator('.map').getByText('Unverified').waitFor()
  await subject.selectOption('app')
 }
 assert.deepEqual(errors,[])
 console.log('PASS: local file with AWS offline, grant removal and restoration, wiki history, incident exercise and mobile layout')
}finally{
 if(editedWiki){
  const latest=await state()
  const rawURL=base+'/api/wiki?environment=lab&page=users%2Freport-reader'
  const markdown=await (await fetch(rawURL+'&view=collected')).text()
  await fetch(base+'/api/wiki',{method:'POST',headers:{'X-Dartex':'lab'},body:JSON.stringify({
   Environment:'lab',Page:'users/report-reader',Revision:latest.Revision,Markdown:markdown,
  })})
 }
 if(revoked)lab('grant')
 if(awsDown)lab('start','aws')
 await browser.close()
}
