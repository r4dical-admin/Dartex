const $ = id => document.getElementById(id)
const nav = {environments:'Environments',map:'Impact map',collection:'Collection',wiki:'Wiki',incident:'Incidents',activity:'Activity',settings:'Settings'}
const paths = {
 environments:'M2 7l10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5',
 map:'M5 4h5v5H5z M15 15h5v5h-5z M5 15h5v5H5z M7.5 9v6 M10 6.5h7.5V15',
 settings:'M4 6h16M4 12h16M4 18h16M9 4v4M15 10v4M8 16v4',
 collection:'M8 4v5m8-5v5M5 9h14v2a7 7 0 0 1-14 0zM12 18v3',
 wiki:'M12 6C9 4 5 4 2 5v14c3-1 7-1 10 1 3-2 7-2 10-1V5c-3-1-7-1-10 1v14',
 incident:'M12 3 2 20h20L12 3zm0 6v5m0 2v1',
 activity:'M2 12h5l3-8 4 16 3-8h5',
 db:'M4 6c0-5 16-5 16 0s-16 5-16 0v12c0 5 16 5 16 0V6M4 12c0 5 16 5 16 0',
 user:'M8 7a4 4 0 1 0 8 0 4 4 0 1 0-8 0M4 21v-2c0-7 16-7 16 0v2',
 app:'M3 4h18v16H3zM3 9h18M7 6.5h1m2 0h1',
 route:'M12 2a10 10 0 1 1 0 20 10 10 0 1 1 0-20M2 12h20M12 2c6 5 6 15 0 20-6-5-6-15 0-20',
 refresh:'M20 8a9 9 0 1 0 0 9m0-14v6h-6',
}
function icon(id){return '<svg aria-hidden="true" viewBox="0 0 24 24"><path d="'+paths[id]+'"/></svg>'}
const esc = value => String(value).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')
const date = at => at ? new Date(at).toLocaleString('en-GB',{month:'short',day:'numeric',hour:'2-digit',minute:'2-digit',second:'2-digit',timeZone:'UTC'})+' UTC' : 'Awaiting collection'
let state, tab='impact', focusID='app', sequence=0, pending=false
const route=()=>location.hash.slice(1).split('/')
const current=()=>route()[0]==='plugins'?'collection':Object.hasOwn(nav,route()[0])?route()[0]:'wiki'
const enabled=o=>state.Enabled && !state.Stopped && state.Plugins[o.PluginID] && o.Enabled
const live=o=>enabled(o) && !o.Failure && !o.NeedsRefresh && o.Observed
const environment=id=>state.Environments.find(e=>e.ID===id)
const instances=id=>Object.values(state.Sources).filter(o=>o.Environment===id)
function badge(text,kind=''){return '<span class="badge '+kind+'">'+esc(text)+'</span>'}
function status(o){
 if(!enabled(o))return badge('Paused')
 if(o.Failure)return badge('Check failed','warn')
 if(o.NeedsRefresh)return badge('Needs refresh')
 return o.Observed?badge('Collected','ok'):badge('Pending')
}
function access(){
 if(!live(state.Sources.linux)||!live(state.Sources.postgresql))return 'Unknown'
 return state.Access
}
function notice(message){$('notice').textContent=message}
function show(html){$('detail').innerHTML=html;$('modal').showModal()}
function sourceCard(o){
 return '<div class="source"><div><b>'+esc(o.Name)+'</b> '+status(o)+'</div><p>'+esc(o.Failure||o.Result.Summary||'Run mapping to collect evidence.')+'</p>'+
 (o.Failure && o.Observed?'<p>Earlier observation · '+esc(o.Result.Summary)+'</p>':'')+
 '<small>'+esc(environment(o.Environment).Name)+' / '+esc(o.Target)+'<br>'+esc(o.Source)+'<br>Instance ID · '+esc(o.ID)+'<br>'+date(o.Observed)+' · '+o.Calls+' checks</small>'+pqcSection(o)+'</div>'
}
function pqcSection(source){
 const surfaces=source.Result.PQC||[]
 const retained=surfaces.length&&!live(source)
 return '<details class="pqc-detail"><summary>Post-quantum cryptography (PQC)</summary>'+
  (retained?'<p>Retained evidence · '+esc(date(source.Observed))+'</p>':'')+
  (surfaces.length?surfaces.map(surface=>{
   const evidence={Configured:surface.Configured,Reported:surface.Reported,Observed:surface.Observed}
   const cert=surface.Observed?.Certificates?.[0]||surface.Reported?.Certificates?.[0]||surface.Configured?.Certificates?.[0]
   const group=surface.Observed?.KeyExchange
   const cipher=surface.Observed?.Cipher
   return '<section class="pqc-surface"><b>'+esc(surface.Protocol)+' · '+esc(surface.Location)+'</b> '+badge(surface.Verdict)+
    '<p>'+esc(surface.Reason)+'</p>'+
    (group?'<p>Negotiated key exchange · '+esc(group)+'</p>':'')+
    (cipher?'<p>Negotiated cipher · '+esc(cipher)+'</p>':'')+
    (cert?'<p>Certificate · '+esc(cert.Subject||cert.SHA256)+'</p>':'')+
    '<details><summary>Raw evidence</summary><pre>'+esc(JSON.stringify(evidence,null,2))+'</pre></details></section>'
  }).join(''):'<p>Unknown · This instance has no collected PQC evidence.</p>')+'</details>'
}
function evidence(ids){
 const cards=ids.split(',').map(id=>sourceCard(state.Sources[id])).join('')
 const env=state.Sources[ids.split(',')[0]].Environment
 show('<h2>Supporting evidence</h2>'+cards+'<a href="#wiki/'+env+'" data-close>Open environment wiki</a>')
}
function switcher(label,action,checked,id=''){
 return '<button role="switch" aria-label="'+esc(label)+'" aria-checked="'+checked+'" data-act="'+action+'" data-id="'+id+'"><span></span></button>'
}
function title(name,subtitle,button=''){
 return '<section class="heading"><div><h1>'+name+'</h1><p>'+subtitle+'</p></div>'+button+'</section>'
}
function node(name,meta,type,ids){
 return '<button class="node" data-evidence="'+ids+'"><span class="symbol">'+icon(type)+'</span><b>'+name+'</b><small>'+meta+'</small></button>'
}
function link(label,kind=''){return '<div class="link '+kind+'"><small>'+label+'</small></div>'}
const subjects={
 app:'Reports · Application',user:'Alex · Okta user',account:'report-reader · Account',
 linux:'app-01 · Host',dbhost:'db-01 · Host',db:'orders-pg · Service',
 nginx:'NGINX · Proxy',apache:'Apache · Proxy'
}
function subjectPicker(){
 const options=Object.entries(subjects).map(([id,label])=>'<option value="'+id+'" '+(focusID===id?'selected':'')+'>'+label+'</option>')
 return '<label class="subject">Start from <select id="subject">'+options.join('')+'</select></label>'
}
// These views describe the named lab fixtures. Grants never propagate through
// group membership, service placement, a proxy route or an app assignment.
function impact(app,account,db,grant){
 const seen=id=>live(state.Sources[id]) && state.Sources[id].Result.Proof
 const edge=(id,label)=>seen(id)?link(label,'ok'):link('Unknown')
 const report=node('Daily report','Local file · app-01','app','nginx,apache')
 const totals=node('daily_totals','Table · orders','db','postgresql')
 const confirmed=access()==='Verified'
 const read=confirmed?'The reporting role can read daily_totals on db-01.':access()==='Denied'?
  'PostgreSQL denies this role a read of daily_totals.':'The role’s read access is unknown until both sources are refreshed.'
 const binding=seen('linux')?'Reports connects to orders-pg as report-reader.':'The application’s database identity is unconfirmed.'
 const view=(cols,direct,next,ids='linux,postgresql',label=access(),heading='Cross-host access')=>
  ({cols,explanation:'<b>Direct</b> · '+esc(direct)+'<br><b>Second step</b> · '+esc(next),ids,label,heading})
 switch(focusID){
  case 'user':{
   const assigned=seen('okta')
   return view([node('Alex','Okta · Reporting','user','okta'),edge('okta','Assigned'),app,link('Unverified'),db],
    assigned?'Okta assigns Alex to Reports. There is no session evidence.':'No current direct assignment is verified for Alex.',
    'An app assignment gives no evidence of a personal database grant. The report uses a separate service identity.',
    'okta,linux,postgresql',assigned?'Assigned':'Unknown','User access')
  }
  case 'linux':
   return view([node('app-01','Linux host','app','linux'),edge('linux','Runs'),app,grant,db],
    seen('linux')?'The Reports application runs on app-01.':'The application binding needs a fresh SSH check.',
    read+' Other host accounts have no implied access.')
  case 'account':
   return view([account,grant,db,link('Contains','declared'),totals],read,
    confirmed?'The report can use these totals. No evidence establishes write access or access to other tables.':'Report generation depends on this read. Earlier files can remain on disk.')
  case 'dbhost':
   return view([node('db-01','Database host','app','postgresql'),link('Hosts','declared'),db,link('Supports','declared'),app],
    'The lab places orders-pg on db-01.','Loss of this host would interrupt new reports. The local volume can still hold a previous report.',
    'postgresql,nginx,apache','Declared','Host dependency')
  case 'db':
   return view([db,link('Supports','declared'),app,link('Produces','declared'),report],
    'Reports requires a read from daily_totals. '+read,'Both web routes rely on the same report. A past local copy does not confirm a successful refresh.',
    'postgresql,linux,nginx,apache','Declared','Service dependency')
  case 'nginx':case 'apache':{
   const name=state.Sources[focusID].Name
   return view([node(name,'Web proxy','route',focusID),edge(focusID,'Routes to'),app,grant,db],
    seen(focusID)?state.Sources[focusID].Result.Summary:'The proxy route needs a fresh check.',
    read+' The proxy itself has no verified database grant.',
    focusID+',linux,postgresql',seen(focusID)?'Observed':'Unknown','Proxy dependency')
  }
  default:return view([app,edge('linux','Uses'),account,grant,db],binding,read+' Access to other tables remains unverified.')
 }
}
function graph(){
 const result=access(), ok=result==='Verified', denied=result==='Denied'
 const mode=ok?'ok':denied?'warn':''
 const application=node('Reports','App · app-01','app','linux,nginx,apache')
 const account=node('report-reader','Account · app-01','user','linux')
 const db=node('orders-pg','Database · db-01','db','postgresql')
 const ability=ok?'SELECT':denied?'Denied':'Unknown'
 const view=tab==='impact'?impact(application,account,db,link(ability,mode)):tab==='review'?{
  cols:[db,link(ok?'Readable by':ability,mode),account,link(live(state.Sources.linux)?'Used by':'Unknown',live(state.Sources.linux)?'ok':''),application],
  heading:'Cross-host access',ids:'linux,postgresql',label:result,
  explanation:ok?'PostgreSQL grants report-reader SELECT on daily_totals. The sample app uses that role. The control role report-auditor has no SELECT grant.':
   denied?'PostgreSQL denied the reporting role’s read access.':'A current conclusion needs the application identity binding and the PostgreSQL grant.'
 }:{
  cols:[db,link('Supports','declared'),application,link('Served by','declared'),node('Web routes','NGINX · Apache','route','nginx,apache')],
  heading:'Report availability',ids:'nginx,apache,postgresql',label:'Declared',
  explanation:'The daily report depends on orders-pg. Both web routes serve the same app, so either route can be affected by a database outage. These are declared lab dependencies.'
 }
 const style=view.label==='Denied'?'warn':['Verified','Observed','Assigned'].includes(view.label)?'ok':''
 return '<div class="panel"><div class="bar tabs">'+[['impact','Potential impact'],['review','Access review'],['dependency','Dependency impact']].map(([key,label])=>'<button data-tab="'+key+'" class="'+(tab===key?'active':'')+'">'+label+'</button>').join('')+(tab==='impact'?subjectPicker():'')+'</div>'+
 '<div class="map">'+view.cols.join('')+'</div><div class="explain"><div>'+badge(view.label,style)+' <b>'+view.heading+'</b></div><p>'+view.explanation+'</p><button class="text" data-evidence="'+view.ids+'">Inspect evidence</button></div></div>'
}
function overview(){
 const sources=instances('lab')
 const coverage=sources.filter(live).length
 return title('Impact map','Reporting lab · Explore the reporting app and its dependencies.','<a class="btn" target="_blank" href="http://127.0.0.1:8741/">Open sample app</a>')+
 graph()+'<div class="heading minor"><h2>Collection coverage <span>'+coverage+' of '+sources.length+'</span></h2><a href="#collection/plugins">Manage plugins</a></div>'+
 '<div class="coverage">'+sources.map(o=>'<button data-evidence="'+o.ID+'"><b>'+esc(o.Name)+'<small>'+esc(o.Target)+'</small></b>'+status(o)+'</button>').join('')+'</div>'
}
const expanded=new Set()
function plugins(){
 const sources=Object.values(state.Sources)
 const groups=Object.keys(state.Plugins).map(id=>sources.filter(o=>o.PluginID===id)).filter(g=>g.length)
 groups.sort((a,b)=>a[0].Name.localeCompare(b[0].Name))
 return title('Plugins',groups.length+' plugins · '+sources.length+' instances across all environments. Expand a plugin to manage its targets.')+
 '<div class="panel"><div class="bar"><h2>All plugins</h2><div class="actions"><button class="btn" data-act="all" data-value="true">Select all</button>'+switcher('All plugins','global',state.Enabled)+'</div></div>'+
 groups.map(pluginGroup).join('')+'</div>'
}
function pluginGroup(group){
 const {Name:name,PluginID:id}=group[0], open=expanded.has(id)
 const count=group.length, healthy=group.filter(live).length
 const selected=group.filter(enabled).length, failed=group.filter(o=>enabled(o)&&o.Failure).length
 const summary=count===1?status(group[0]):!selected?badge('Paused'):
  failed?badge(failed+' failed','warn'):healthy===count?badge('Collected','ok'):badge(healthy+' of '+count+' current')
 const targets=count===1?group[0].Target+' · '+group[0].Source:count+' instances · '+group.map(o=>o.Target).join(', ')
 const children=group.map(o=>{
  const scope=environment(o.Environment).Name+' / '+o.Target
  return '<div class="plugin instance" data-instance="'+o.ID+'"><button data-evidence="'+o.ID+'"><b>'+esc(scope)+'</b><small>'+esc(o.Source)+' · '+date(o.Observed)+'</small></button>'+
   status(o)+'<small>'+o.Calls+' checks</small>'+switcher(name+' · '+scope,'instance',o.Enabled,o.ID)+'</div>'+pqcSection(o)
 }).join('')
 return '<div class="plugin"><button class="expand" data-group="'+id+'" aria-expanded="'+open+'" aria-controls="instances-'+id+'"><b>'+esc(name)+'</b><small>'+esc(targets)+'</small></button>'+
  summary+'<small>'+group.reduce((total,o)=>total+o.Calls,0)+' checks</small>'+switcher(name,'plugin',state.Plugins[id],id)+'</div>'+
  '<div id="instances-'+id+'" '+(open?'':'hidden')+'>'+children+'</div>'
}
function incident(){
 const next={Ready:'Open',Open:'Investigating',Investigating:'Resolved',Resolved:'Open'}[state.Incident]
 const label={Ready:'Replay alert',Open:'Investigate',Investigating:'Resolve exercise',Resolved:'Reopen incident'}[state.Incident]
 const open=state.Incident!=='Ready'
 return title('Incidents','Reporting lab · Practice triage with the fictional INC-82 alert.')+'<article class="panel padded">'+badge(state.Incident,'warn')+
 '<h2>Unusual reporting login</h2><p>INC-82 · 09:03 UTC · Synthetic exercise</p>'+(open?'<p>The scenario reports a successful login to orders-pg from an unusual client. Data access and compromise are unconfirmed.</p><h3>Current lab evidence</h3>'+
 '<p>Read access · '+access()+' at the last check. The synthetic event and current permissions describe different times.</p>'+
 '<button class="text" data-evidence="linux,postgresql">Review account evidence</button><h3>Response checklist</h3><ol><li>Confirm the identity and observation time with the reporting owner.</li><li>Review data access and active sessions. This lab has no historical session evidence.</li><li>Consider the impact of suspending the job on report delivery. Production changes require separate approval.</li></ol>':'')+
 '<button class="primary" data-act="incident" data-id="'+next+'">'+label+'</button></article>'
}
function activity(){
 return title('Activity','Recent mapping runs, access changes and operator decisions.')+
 '<div class="panel">'+(state.Events||[]).map(e=>'<div class="event"><small>'+date(e.At)+'</small>'+esc(e.Detail)+'</div>').join('')+'</div>'
}
async function request(url,args){
 const res=await fetch(url,args)
 if(res.status===401&&url!=="/api/login"){signIn();throw new Error("Sign in to Dartex.")}
 if(!res.ok)throw new Error(await res.text())
 return res
}
async function wiki(seq){
 const selection=wikiReader.locationRoute()
 const content=$('content')
 const {id, page, revision}=selection
 if(selection.search){
  const query=new URLSearchParams({q:selection.search})
  if(id)query.set('environment',id)
  if(revision)query.set('rev',revision)
  const results=await (await request('/api/wiki-search?'+query)).json()
  if(seq!==sequence)return
  content.innerHTML=wikiReader.searchResults(selection,environment(id)?.Name,results)
  wikiReader.bindSearch(content)
  return
 }
 if(!id){
  content.innerHTML=state.Environments.length?wikiReader.root(state.Environments, 'Browse the evidence, dependencies and response options for each environment.'):
   title('Wiki','No active environments.', '<a class="btn" href="#environments">Open Environments</a>')
  wikiReader.bindSearch(content)
  return
 }
 const env=environment(id)
 if(!env)throw Error('Environment unavailable.')
 if(!state.Revisions[id]){
  content.innerHTML='<a href="#wiki">Environments</a>'+title(esc(env.Name),'The first wiki revision is awaiting evidence and analysis.')+
   wikiReader.searchForm()+analysisNote(id)
  wikiReader.bindSearch(content)
  return
 }
 const query=new URLSearchParams({environment:id})
 const entries=(await (await request('/api/history?'+query)).text()).split('\n')
 if(seq!==sequence)return
 const latest=entries[0].split(' ')[0]
 const rev=revision||latest
 query.set('rev',rev)
 const tree=await fetch('/api/wiki-tree?'+query)
 if(seq!==sequence)return
 const versions='<label>Wiki revision <select id="versions" aria-label="Wiki revision">'+entries.map(row=>{
  const hash=row.split(' ')[0]
  return '<option value="'+esc(hash)+'" '+(hash===rev?'selected':'')+'>'+esc(hash.slice(0,8))+' · '+date(row.split(' ').at(-1))+'</option>'
 }).join('')+'</select></label>'
 if(tree.status===404){
  // Old revisions only have the original Markdown page.
  const legacy=await (await request('/api/wiki?'+query)).text()
  if(seq!==sequence)return
  content.innerHTML='<a href="#wiki">Environments</a>'+title(esc(env.Name),'Archived single-page revision.')+wikiReader.searchForm()+
   '<div class="panel"><div class="bar">'+versions+'</div><pre id="source">'+esc(legacy)+'</pre></div>'
 }else{
  if(!tree.ok)throw Error(await tree.text())
  const snapshot=await tree.json()
  if(seq!==sequence)return
  const hasFile=Object.hasOwn(snapshot.Pages,page)
  const mayEdit=hasFile&&rev===latest&&state.Actor.Role!=='viewer'
  if(hasFile)query.set('page',page)
  const rawURL='/api/wiki?'+query
  const rendered=hasFile?await request(rawURL+'&view=rendered-edit'):null
  const edited=rendered?.status===200?await rendered.json():null
  if(seq!==sequence)return
  const raw=hasFile?'<a id="raw" target="_blank" rel="noopener" href="'+esc(rawURL)+'">Raw Markdown</a>':''
  const edit=mayEdit?'<button class="btn" id="edit-markdown" aria-controls="wiki-edit-panel" aria-expanded="false">Edit Markdown</button>':''
  const toolbar='<div class="dw-archives">'+versions+raw+edit+'</div>'
  content.innerHTML=wikiReader.render(snapshot,selection,{toolbar})
  if(edited)wikiEditor.showEditedPage(edited)
  if(page==='overview'&&snapshot.Analysis)content.insertAdjacentHTML('afterbegin','<div class="review"><b>Inference summary</b> '+esc(snapshot.Analysis)+'</div>')
  if(!revision&&state.Analysis[id]?.Pending?.length)content.insertAdjacentHTML('afterbegin',analysisNote(id))
  if(mayEdit)wikiEditor.attach({id,page,rev,url:rawURL,edited})
 }
 wikiReader.bindSearch(content)
 $('versions').onchange=()=>{location.hash=wikiReader.path(id,page,$('versions').value)}
 const editedMitigations=document.querySelector('.wiki-markdown #mitigation-options')
 if(selection.section==='mitigations'&&editedMitigations)editedMitigations.scrollIntoView({block:'start'})
 else{
  const collected=document.querySelector('.wiki-collected')
  if(selection.section==='mitigations'&&collected)collected.open=true
  wikiReader.focusSection(selection)
 }
}
function render(){
 const seq=++sequence, name=!environment('lab')&&['map','incident'].includes(current())?'environments':current()
 document.body.classList.remove('signed-out')
 document.querySelector('.scope span').textContent=state.Actor.Name+' · '+state.Actor.Role
 $('stop').hidden=$('map').hidden=state.Actor.Role!=='admin'
 $('scope').textContent=state.Environments.length===1?state.Environments[0].Name:state.Environments.length+' environments'
 $('nav').innerHTML=Object.entries(nav).filter(([k])=>environment('lab')||!['incident','map'].includes(k)).map(([k,label])=>'<a href="#'+k+(k==='wiki'&&name==='environments'&&environment(route()[1])?'/'+route()[1]:'')+'" class="'+(name===k?'selected':'')+'">'+icon(k)+label+'</a>').join('')
 $('crumb').textContent='Workspace  /  '+nav[name]
 document.title='Dartex · '+nav[name]
 $('when').textContent=state.Running?'Collecting evidence…':date(state.LastRun)
 $('map').disabled=state.Running||!Object.values(state.Sources).some(enabled)
 $('map').title='Check all enabled instances across the workspace'
 $('map').innerHTML=icon('refresh')+(state.Running?'Mapping…':'Run mapping')
 $('stop').textContent=state.Stopped?'Resume dispatch':'Emergency stop'
 notice(state.Stopped?'Emergency stop active. Stored evidence is available.':!state.Enabled?'Collection paused. Showing earlier observations.':'')
 if(name==='wiki'){
  const editor=$('wiki-edit-panel')
  if(editor&&!editor.hidden&&editor.dataset.route===location.hash)return
  $('content').innerHTML='<p>Reading revision…</p>'
  wiki(seq).catch(e=>{if(seq===sequence)$('content').textContent=e.message})
 }else $('content').innerHTML=({environments, map:overview,collection:collectionPage,settings:settingsPage,incident,activity})[name]()
 if(state.Actor.Role!=='admin')document.querySelectorAll('[data-act]').forEach(el=>el.disabled=true)
}
let poll
async function sync(action, id='',value=false){
 if(pending)return
 pending=true
 clearTimeout(poll)
 try{
  const res=action?await request('/api/control',{method:'POST',headers:{'Content-Type':'application/json','X-Dartex':'lab'},body:JSON.stringify({action,id,value})}):await request('/api/state')
  state=await res.json()
  render()
  if(state.Running||state.Analyzing)poll=setTimeout(refreshWhenIdle,500)
  else if(current()==='collection'&&route()[1]==='scheduled')poll=setTimeout(refreshWhenIdle,15000)
 }catch(e){notice(e.message);if(state)poll=setTimeout(()=>sync(),2400)}
 finally{pending=false}
}
$('map').onclick=()=>sync('map')
$('stop').onclick=()=>sync('stop','',!state.Stopped)
document.addEventListener('click',e=>{
 const b=e.target.closest('button,a');if(!b)return
 const d=b.dataset
 if(d.evidence)evidence(d.evidence)
 if(d.tab){tab=d.tab;render()}
 if(d.group){
  if(expanded.has(d.group))expanded.delete(d.group)
  else expanded.add(d.group)
  render()
  document.querySelector('[data-group="'+d.group+'"]').focus({preventScroll:true})
 }
 if(d.act)sync(d.act,d.id||'',d.value==='true'||b.getAttribute('aria-checked')==='false')
 if(d.close!==undefined)$('modal').close()
})
window.addEventListener('hashchange',()=>{if(state)render()})
document.addEventListener('change',e=>{
 if(e.target.id==='subject'){focusID=e.target.value;render();$('subject').focus()}
})
window.addEventListener('DOMContentLoaded',()=>sync())
