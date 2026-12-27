// Run against the single reporting lab with all collectors enabled.
// This scenario adds an independent website fixture and removes it on exit.
import { chromium } from 'playwright-core'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'

const base='http://127.0.0.1:8740'
const root=fileURLToPath(new URL('../../',import.meta.url))
const lab=(...args)=>execFileSync(root+'scripts/lab',args,{cwd:root,stdio:'pipe'})
const state=async()=> (await fetch(base+'/api/state')).json()
const api=(action,id,value)=>fetch(base+'/api/control',{method:'POST',headers:{'X-Dartex':'lab'},body:JSON.stringify({action,id,value})})
const browser=await chromium.launch({channel:'chrome',headless:true})
const page=await browser.newPage({viewport:{width:1400,height:1050}})
page.setDefaultTimeout(9000)
const errors=[]
page.on('pageerror',e=>errors.push(e.message))
const link=name=>page.getByRole('link',{name,exact:true}).click()
const text=value=>page.getByText(value,{exact:true}).first().waitFor()
const toggle=name=>page.getByRole('switch',{name,exact:true})
const group=id=>page.locator('[data-group="'+id+'"]').click()
async function flip(name,on){
 const element=toggle(name)
 assert.equal(await element.getAttribute('aria-checked'),String(!on),name)
 await element.click()
 await page.locator('[role=switch][aria-label="'+name+'"][aria-checked="'+on+'"]').waitFor()
}
async function run(){
 const before=await state()
 await page.getByRole('button',{name:'Run mapping',exact:true}).click()
 for(let i=0;i<160;i++){
  const after=await state()
  if(!after.Running && after.LastRun!==before.LastRun){
   await page.getByRole('button',{name:'Run mapping',exact:true}).waitFor()
   for(const source of Object.values(before.Sources)){
    const dispatched=before.Enabled && !before.Stopped && before.Plugins[source.PluginID] && source.Enabled
    assert.equal(after.Sources[source.ID].Calls,source.Calls+Number(dispatched),'dispatch count for '+source.ID)
   }
   return after
  }
  await delay(100)
 }
 throw Error('Mapping did not finish')
}
const ssh='Linux / SSH · Reporting lab / edge-01'
const web='NGINX · Website preview / edge-01'
let added=false,nginxStopped=false,started=false
try {
 const initial=await state()
 assert.equal(initial.Environments.length,1,'Start with just the reporting lab')
 assert.ok(initial.Enabled && !initial.Stopped && Object.values(initial.Plugins).every(Boolean))
 assert.ok(Object.values(initial.Sources).every(o=>o.Enabled))
 started=true
 await page.goto(base)
 await text('Environment wiki')
 await link('Environments')
 await text('Data flow')
 assert.equal(await page.locator('.environment-row').count(),0)
 const first=await run()
 await text('9 of 9 current')
 assert.equal(first.Access,'Verified')
 assert.equal(await page.locator('[data-host]').count(),4)
 const edge=page.locator('[data-host="edge-01"]')
 assert.equal(await edge.locator('.instance-tag').count(),2)
 await edge.getByRole('button',{name:'Linux / SSH'}).click()
 await page.getByRole('dialog').getByText(/confirmed the Linux host edge-01/).waitFor()
 await page.getByRole('button',{name:'Close'}).click()
 for(const width of [768,390,320]){
  await page.setViewportSize({width,height:844})
  assert.ok(await page.evaluate(()=>document.body.scrollWidth<=innerWidth),'Environment overflow at '+width)
 }
 await page.setViewportSize({width:1400,height:1050})
 await link('Collection')
 await link('Plugins')
 await group('linux')
 await flip(ssh,false)
 const withoutEdge=await run()
 assert.equal(withoutEdge.Access,'Verified')
 assert.equal(withoutEdge.Sources['linux-edge'].NeedsRefresh,true)
 assert.equal(withoutEdge.Sources.linux.NeedsRefresh,false)
 assert.equal(withoutEdge.Sources.nginx.NeedsRefresh,false)
 await flip('Linux / SSH',false)
 assert.equal((await run()).Access,'Unknown')
 await flip('Linux / SSH',true)
 assert.equal(await toggle(ssh).getAttribute('aria-checked'),'false')
 await flip('All plugins',false)
 lab('stop','console')
 lab('start','console')
 await page.reload()
 await group('linux')
 assert.equal(await toggle(ssh).getAttribute('aria-checked'),'false')
 await flip('All plugins',true)
 assert.equal((await run()).Access,'Verified')
 await flip(ssh,true)
 await text('Needs refresh')
 assert.equal((await run()).Sources['linux-edge'].NeedsRefresh,false)
 assert.equal((await api('instance','missing-target',true)).status,404)
 assert.equal((await api('instance','preview-nginx',true)).status,404)
 console.log('PASS: one environment, shared host, sibling dispatch, saved instance switches and fresh evidence')

 lab('stop','nginx');nginxStopped=true
 const partial=await run()
 assert.ok(partial.Sources['linux-edge'].Failure && partial.Sources.nginx.Failure)
 assert.equal(partial.Sources.linux.Failure,'')
 assert.equal(partial.Access,'Verified')
 assert.equal(partial.Sources.apache.Failure,'')
 await link('Environments')
 await page.getByText(/One proxy route reached Reports/).waitFor()
 lab('start','nginx');nginxStopped=false
 await delay(700)
 const restored=await run()
 assert.equal(restored.Sources['linux-edge'].Failure,'')
 assert.equal(restored.Sources.nginx.Failure,'')
 console.log('PASS: proxy outage is isolated and both checks recover')

 added=true
 lab('start','preview')
 await page.goto(base)
 await link('Environments')
 await text('Environments')
 await page.locator('a[href="#environments/preview"]').waitFor()
 assert.equal(await page.locator('.environment-row').count(),2)
 const both=await run()
 assert.equal(both.Environments.length,2)
 assert.equal(both.Sources.nginx.Target,both.Sources['preview-nginx'].Target)
 assert.equal(both.Sources['preview-nginx'].Failure,'')
 assert.equal(both.Revisions.lab,restored.Revisions.lab)
 assert.ok(both.Revisions.preview && both.Revisions.lab!==both.Revisions.preview)
 await page.screenshot({path:'/tmp/dartex-environment-list.png'})
 await page.locator('a[href="#environments/preview"]').click()
 await text('Static delivery')
 assert.equal(await page.locator('[data-host="edge-01"] .instance-tag').count(),1)
 assert.doesNotMatch(await page.locator('#content').innerText(),/report-reader|orders-pg|app-01/)
 await link('Wiki')
 await page.getByRole('heading',{name:'Website preview',exact:true}).waitFor()
 await page.locator('.dw-page').getByRole('link',{name:'edge-01',exact:true}).click()
 await page.getByRole('heading',{name:'edge-01',exact:true}).waitFor()
 assert.doesNotMatch(await page.locator('.dw-page').innerText(),/report-reader|orders-pg|app-01/)
 assert.equal((await fetch(base+'/api/wiki?environment=preview&rev='+both.Revisions.lab)).status,404)
 assert.equal((await fetch(base+'/api/wiki-tree?environment=preview&rev='+both.Revisions.lab)).status,404)
 assert.equal((await fetch(base+'/api/history?environment=missing')).status,404)
 await page.goto(base+'/#wiki/lab/hosts/edge-01')
 await page.getByRole('heading',{name:'edge-01',exact:true}).waitFor()
 await page.locator('.dw-page').getByText(/inventory appeared in the SSH inventory command activity log/).waitFor()
 await page.locator('.dw-page').getByText(/Accepted inventory public-key fingerprint SHA256:/).waitFor()
 await page.goto(base+'/#wiki/lab/hosts/kube-01')
 await page.getByRole('heading',{name:'kube-01',exact:true}).waitFor()
 const inherited=page.locator('.dw-block').filter({has:page.getByRole('heading',{name:'Inherited context'})})
 await inherited.getByRole('link',{name:'Reporting lab',exact:true}).waitFor()
 await inherited.getByRole('link',{name:'Reporting Kubernetes',exact:true}).waitFor()
 await inherited.getByText(/Alex belongs to the Reporting group/).waitFor()
 assert.doesNotMatch(await page.locator('.dw-fields').innerText(),/Alex|bearer token/)
 await inherited.getByRole('link',{name:'Reporting Kubernetes',exact:true}).click()
 await page.locator('.dw-page').getByText(/reports-refresh is scheduled.*runs as reports/).waitFor()
 await page.locator('.dw-page').getByRole('link',{name:'kube-01',exact:true}).click()
 await page.getByRole('heading',{name:'kube-01',exact:true}).waitFor()
 await page.goBack()
 await page.getByRole('heading',{name:'Reporting Kubernetes',exact:true}).waitFor()
 await link('Collection')
 await link('Plugins')
 await group('nginx')
 await flip(web,false)
 const paused=await run()
 assert.equal(paused.Sources.nginx.NeedsRefresh,false)
 assert.equal(paused.Sources['preview-nginx'].NeedsRefresh,true)
 assert.equal(paused.Revisions.lab,both.Revisions.lab)
 await flip(web,true)
 await flip('NGINX',false)
 const noProxies=await run()
 assert.ok(noProxies.Sources.nginx.NeedsRefresh && noProxies.Sources['preview-nginx'].NeedsRefresh)
 await flip('NGINX',true)
 const refreshed=await run()
 assert.ok(!refreshed.Sources.nginx.NeedsRefresh && !refreshed.Sources['preview-nginx'].NeedsRefresh)
 await page.setViewportSize({width:390,height:844})
 assert.ok(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
 await link('Environments')
 await page.locator('.environment-row').first().waitFor()
 assert.ok(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
 await page.locator('a[href="#environments/lab"]').click()
 await text('Data flow')
 assert.equal(await page.locator('[data-host="edge-01"] .instance-tag').count(),2)
 assert.deepEqual(errors,[])
 console.log('PASS: two environments, same-named hosts, grouped NGINX controls, isolated wiki revisions and mobile layouts')
} finally {
 try{
  if(nginxStopped)lab('start','nginx')
  if(started){
   const current=await state()
   if(!current.Enabled)await api('global','',true)
   if(!Object.values(current.Plugins).every(Boolean)||Object.values(current.Sources).some(o=>!o.Enabled))await api('all','',true)
  }
 }finally{
  if(added)lab('stop','preview')
  await browser.close()
 }
}
