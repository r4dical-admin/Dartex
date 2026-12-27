// Environments and targets come from the active lab registry. Keep a host
// lookup local to one environment even when another uses the same hostname.
function hostsFor(sources){
 const hosts=new Map()
 for(const o of sources.filter(o=>o.Host)){
  if(!hosts.has(o.Target))hosts.set(o.Target,[])
  hosts.get(o.Target).push(o)
 }
 return [...hosts.entries()].sort(([a],[b])=>a.localeCompare(b))
}
function environmentList(){
 const rows=state.Environments.map(e=>{
  const sources=instances(e.ID),hosts=hostsFor(sources)
  const count=sources.filter(live).length
  return '<a class="environment-row" href="#environments/'+e.ID+'"><span class="symbol">'+icon('environments')+'</span>'+
   '<span><b>'+esc(e.Name)+'</b><small>'+esc(e.Description)+'</small></span>'+
   '<span>'+hosts.length+(hosts.length===1?' host':' hosts')+'<small>'+sources.length+(sources.length===1?' instance':' instances')+'</small></span>'+
   '<span>'+badge(count+' of '+sources.length+' current',count===sources.length?'ok':'')+'<small>'+date(state.Updated[e.ID])+'</small></span>'+
   '<span class="chevron" aria-hidden="true"></span></a>'
 }).join('')
 return title('Environments','Choose an environment to see its data flow, hosts and collection coverage.')+
  '<div class="panel">'+rows+'</div>'
}
function flowNode(name,meta,type,label,kind,ids){
 const start=ids?'<button data-evidence="'+ids+'"':'<div'
 return start+' class="flow-node"><span class="symbol">'+icon(type)+'</span><span><b>'+esc(name)+'</b><small>'+esc(meta)+'</small></span>'+
  badge(label,kind)+(ids?'</button>':'</div>')
}
function observedNode(id,name,meta,type,yes){
 const o=state.Sources[id],ok=live(o)&&o.Result.Proof
 return flowNode(name,meta,type,ok?yes:!enabled(o)?'Paused':o.Failure?'Failed':'Unknown',ok?'ok':o.Failure?'warn':'',id)
}
function flowColumn(name,body){
 return '<div class="flow-col"><h3>'+name+'</h3><div>'+body+'</div></div>'
}
function reportingFlow(){
 const grant=access()
 const confirmed=id=>live(state.Sources[id])&&state.Sources[id].Result.Proof
 const routes=['nginx','apache'].filter(confirmed).length
 const dns=confirmed('cloudflare')?'reports.example.test resolves to NGINX. ':''
 const routeNote=routes===2?'Both proxy routes reached Reports. ':routes===1?'One proxy route reached Reports. ':'Neither route has current evidence. '
 const ingress=observedNode('nginx','NGINX','edge-01 · HTTP','route','Routed')+
  observedNode('apache','Apache','edge-02 · HTTP','route','Routed')
 const app=observedNode('linux','Reports','app-01 · report-reader','app','Bound')
 const data=flowNode('orders-pg','db-01 · daily_totals','db',grant==='Verified'?'SELECT':grant,grant==='Verified'?'ok':grant==='Denied'?'warn':'','linux,postgresql')+
  flowNode('Local report','/reports/daily.txt','wiki','Declared','','')
 return '<div class="flow branched">'+flowColumn('Web routes',ingress)+flowColumn('Application',app)+flowColumn('Data and storage',data)+'</div>'+
  '<div class="flow-note"><b>Report generation</b><span>'+dns+routeNote+(
   grant==='Verified'?'Reports can read PostgreSQL totals and saves the result locally.':
   grant==='Denied'?'PostgreSQL denies the read, so the app cannot refresh the local report.':
   'The database read is unverified. Both the app identity and the PostgreSQL grant need a current check.')+
   '</span></div>'
}
function previewFlow(){
 const web=observedNode('preview-nginx','NGINX','edge-01 · HTTP','route','Serving')
 return '<div class="flow">'+flowColumn('Request',flowNode('Browser','127.0.0.1:8743','app','Local','',''))+
  flowColumn('Web server',web)+flowColumn('Content',flowNode('Website','HTML, CSS and JavaScript','wiki','Static','',''))+
  '</div><div class="flow-note"><b>Static delivery</b><span>NGINX serves the website files directly from a read-only mount.</span></div>'
}
function hostInventory(hosts){
 const rows=hosts.map(([target,group])=>{
  const tags=group.map(o=>'<button class="instance-tag" data-evidence="'+o.ID+'" title="Inspect '+esc(o.Name)+' evidence"><i class="'+(live(o)?'ok':enabled(o)&&o.Failure?'warn':'')+'"></i>'+esc(o.Name)+'</button>').join('')
  return '<div class="host-row" data-host="'+esc(target)+'"><b>'+esc(target)+'</b><div>'+tags+'</div><small>'+group.filter(live).length+' of '+group.length+' current</small></div>'
 })
 return '<div class="heading minor"><h2>Hosts <span>'+hosts.length+'</span></h2><a href="#collection/plugins">Manage plugins</a></div><div class="panel">'+rows.join('')+'</div>'
}
function environments(){
 const id=route()[1],single=state.Environments.length===1
 if(!id&&!single)return environmentList()
 const env=environment(id||state.Environments[0].ID)
 if(!env)return title('Environment unavailable','This environment is no longer configured.','<a class="btn" href="#environments">View environments</a>')
 const sources=instances(env.ID),hosts=hostsFor(sources),services=sources.filter(o=>!o.Host)
 const active=sources.filter(live).length
 const back=single?'':'<a class="back" href="#environments">‹ All environments</a>'
 const open=env.ID==='lab'?'<a class="btn" href="#map">View impact map</a>':'<a class="btn" href="http://127.0.0.1:8743/" target="_blank" rel="noopener">Open website</a>'
 const serviceRows=services.map(o=>'<button data-evidence="'+o.ID+'"><b>'+esc(o.Name)+'<small>'+esc(o.Target)+'</small></b>'+status(o)+'</button>').join('')
 const coverage=badge(active+' of '+sources.length+' current',active===sources.length?'ok':'')
 return back+title(esc(env.Name),esc(env.Description),open)+
  '<section class="panel"><div class="bar"><h2>Data flow</h2><div class="flow-stats"><small>'+new Set(sources.map(o=>o.PluginID)).size+' plugin types · '+sources.length+' instances</small>'+coverage+'</div></div>'+
  (env.ID==='lab'?reportingFlow():previewFlow())+'</section>'+
  hostInventory(hosts)+(services.length?'<div class="heading minor"><h2>Connected services <span>'+services.length+'</span></h2><a href="#wiki/'+env.ID+'">Open wiki</a></div><div class="coverage">'+serviceRows+'</div>':'')
}
