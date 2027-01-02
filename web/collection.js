let selectedEnv
const admin=()=>state.Actor.Role==='admin'
const operator=()=>['admin','operator'].includes(state.Actor.Role)
const initialized=()=>Object.keys(state.Users).length>0||!admin()
const uploadOnly=method=>['cron','manual','inventory'].includes(method)
const activeEnv=()=>environment(selectedEnv)?.ID||state.Environments[0]?.ID
const actionButton=(label,action,id='',disabled=false)=>`<button type="button" class="btn" data-action="${action}" data-id="${esc(id)}" ${disabled?'disabled':''}>${label}</button>`
const submit=label=>`<button class="primary" type="submit">${label}</button>`
const options=(items,id)=>Object.entries(items).map(([key,name])=>`<option value="${esc(key)}" ${key===id?'selected':''}>${esc(name)}</option>`).join('')
const envOptions=()=>options(Object.fromEntries(state.Environments.map(e=>[e.ID,e.Name])),activeEnv())
function tabs(area,items,page,scoped=true){
 return `<div class="c-tabs">${Object.entries(items).map(([k,v])=>`<a href="#${area}/${k}" ${k===page?'aria-current="page"':''}>${v}</a>`).join('')}
 ${scoped?`<select id="c-env" aria-label="Collection environment">${envOptions()}</select>`:''}</div>`
}
function analysisNote(id){
 const a=state.Analysis[id]||{}, pending=a.Pending?.length||0
 const status=state.Analyzing===id?'Analyzing changes…':a.Status||'Awaiting collection'
 return `<div class="review"><div><b>${esc(status)}</b>${pending?`<small>${pending} ${pending===1?'change':'changes'} since publication. ${state.Revisions[id]?'The wiki still shows the last published revision.':'The first revision is pending.'}${admin()&&!state.Endpoints[id]?' <a href="#settings/inference">Configure inference</a>':''}</small>`:`<small>Last wiki publication · ${date(a.LastPublication)}</small>`}</div>
 ${a.FollowUp?'<a href="#collection/scripts">Review follow-up</a>':state.Revisions[id]?`<a href="#wiki/${id}">Open wiki</a>`:''}</div>`
}
function collectionPage(){
 const items={sources:'Sources',plugins:'Plugins',scheduled:'Scheduled collections',scripts:'Scripts and results'}
 const page=route()[0]==='plugins'?'plugins':Object.hasOwn(items,route()[1])?route()[1]:'sources'
 if(environment(route()[2]))selectedEnv=route()[2]
 const id=activeEnv()
 if(!id)return title('Collection','Add an environment before configuring collection.','<a class="btn" href="#environments">Open Environments</a>')
 return tabs('collection',items,page,page!=='plugins')+({plugins,sources:sourceList,scheduled:scheduleView,scripts:scriptView})[page](id)
}
const setup=()=>'<div class="review"><span>Create a Dartex administrator before connecting a source or inference endpoint.</span><a href="#settings/users">Set up admin</a></div>'
function sourceList(id){
 const rows=instances(id).sort((a,b)=>Number(!!state.Registered[b.ID])-Number(!!state.Registered[a.ID])||a.Target.localeCompare(b.Target))
 return title('Sources','Review the hosts, services and accounts that supply evidence.',admin()?actionButton('Add source','new','',!initialized()):'')+
 (!initialized()?setup():'')+analysisNote(id)+
 `<div class="panel">${rows.map(o=>`<div class="c-row"><button data-evidence="${o.ID}"><b>${esc(o.Target)}</b><small>${esc(o.Name)}</small></button>
 <span>${esc(o.Source)}<small>${date(o.Observed)}</small></span>${status(o)}
 ${uploadOnly(state.Registered[o.ID]?.Method)?'<a href="#collection/scripts">Scripts</a>':admin()?switcher(o.Name+' on '+o.Target,'instance',o.Enabled,o.ID):''}</div>`).join('')}</div>`
}
function newSource(){
 show(`<h2>Add source</h2><form class="c-form" data-form="register">
 <p>${esc(environment(activeEnv()).Name)}</p>
 <label>Host or source name<input required name="Target" placeholder="reports-02" maxlength="81"></label>
 <label>Collection method<select name="Method">${options({cron:'Host cron job',manual:'Manual upload',inventory:'Asset inventory upload',aws:'AWS role with web identity',...(state.HealthTargets?.length?{health:'Service health check'}:{}),...(state.MariaDBTargets?.length?{mariadb:'MariaDB'}:{})})}</select></label>
 <div id="c-method"></div>${submit('Register source')}</form>`)
 const method=$('detail').querySelector('[name=Method]')
 method.onchange=()=>{
  const target=$('detail').querySelector('[name=Target]')
  target.disabled=['health','mariadb'].includes(method.value)
  target.closest('label').hidden=target.disabled
  if(target.disabled){
   const isDB=method.value==='mariadb'
   const targets=isDB?state.MariaDBTargets:state.HealthTargets
   const help=isDB?'Reads MariaDB server settings and schema counts with the configured inventory login.':'Runs the read-only availability check configured for this service.'
   $('c-method').innerHTML=`<label>Approved target<select name="Probe">${options(Object.fromEntries(targets.map(t=>[t.ID,t.Name])))}</select></label><p>${help}</p>`
   return
  }
  if(method.value==='inventory'){
   $('c-method').innerHTML='<p>Upload a snapshot of container hosts and application accounts. A script is available for the local CTFd lab.</p>'
   return
  }
  $('c-method').innerHTML=method.value==='aws'?`<label>Role ARN<input name="RoleARN" required placeholder="arn:aws:iam::123456789012:role/inventory"></label><label>Region<input name="Region" required placeholder="us-east-1"></label><p>Uses the server’s approved workload identity to count S3 buckets. No writes to AWS.</p>`:method.value==='cron'?
 '<p>Install the disk health check locally as the host owner. The hourly job needs Python 3, crontab and an HTTPS report address. Your login credentials stay on the host.</p>':
 '<p>Download the disk health check, run it on the host, then upload the JSON file here.</p>'
 }
 method.onchange()
}
function scheduleView(id){
 const sch=state.Schedules[id], can=operator(), busy=state.Running||state.Stopped||!state.Enabled
 const runs=state.Runs.filter(r=>r.Environment===id)
 const eligible=instances(id).filter(o=>!uploadOnly(state.Registered[o.ID]?.Method))
 return title('Scheduled collections','Compare each run with the previous result. Host cron jobs run separately.',actionButton('Refresh','refresh'))+
 analysisNote(id)+`<div class="panel c-block"><div class="bar"><div><h2>${sch?sch.Minutes===1?'Every minute':'Every '+sch.Minutes+' minutes':'No active schedule'}</h2>
 <small>${sch?esc(sch.Enabled?'Next run · '+date(sch.Next):'Paused')+' · '+esc(sch.Outcome||'No runs yet'):'Set an interval for this environment.'}</small></div>
 <div class="actions">${can&&sch?actionButton('Run once','run','',busy||!sch.Enabled)+actionButton(sch.Enabled?'Pause':'Resume',sch.Enabled?'pause':'resume')+actionButton('Remove','remove') :''}</div></div>
 ${can?`<details ${sch?'':'open'}><summary>${sch?'Edit schedule':'Create schedule'}</summary>
 <form class="c-form" data-form="schedule"><label>Interval in minutes<input type="number" min="1" max="43200" name="Minutes" required value="${sch?.Minutes||60}"></label>
 <p>Leave all unchecked to include every eligible instance. Paused plugins and instances are skipped.</p>
 <div class="c-checks">${eligible.map(o=>`<label><input name="Instances" type="checkbox" value="${o.ID}" ${sch?.Instances?.includes(o.ID)?'checked':''}>${esc(o.Name)} · ${esc(o.Target)}</label>`).join('')}</div>${submit(sch?'Save and enable':'Enable schedule')}</form></details>`:''}</div>
 <h2 class="c-heading">Run history</h2><div class="panel">${runs.map(r=>`<div class="c-row"><span><b>${esc(r.Trigger)}</b><small>${date(r.At)}</small></span><span>${esc((r.Changes||[]).map(key=>state.Sources[key]?.Target||key).join(', ')||'No changes')}<small>${r.Failures?.length?'Failed checks · '+esc(r.Failures.join(', ')):''}</small></span>${badge(r.Outcome,r.Failures?.length?'warn':'')}${r.Revision?`<a href="${wikiReader.path(id,'overview',r.Revision)}">Wiki</a>`:''}</div>`).join('')||'<p class="padded">No runs recorded yet.</p>'}</div>`
}
function scriptView(id){
 const sources=instances(id).filter(o=>uploadOnly(state.Registered[o.ID]?.Method))
 return title('Scripts and results','Run checks and upload results for this environment. Reports expire after 24 hours.',actionButton('Refresh','refresh'))+
 (!sources.length?'<div class="panel padded">Register an upload source in <a href="#collection/sources">Sources</a> to get its script.</div>':'')+
 sources.map(o=>{
 const reg=state.Registered[o.ID],direct=reg.Method==='cron',inventory=reg.Method==='inventory',follow=!inventory&&state.Analysis[id]?.FollowUp===o.ID&&!reg.Memory
 const download='/api/script?id='+o.ID
 const file='dartex-'+o.ID+'.py'
 return `<div class="panel c-block"><div class="bar"><div><h2>${esc(o.Target)}</h2><small>${esc(o.Source)} · ${date(o.Observed)}</small></div>${status(o)}</div>
 <div class="c-form"><p>${esc(o.Result.Summary||(inventory?'Waiting for a first inventory report.':'Waiting for a first disk health report.'))}</p>
 ${direct?`<p>Hourly at minute 17 · ${reg.Revoked?'Token revoked. Remove the local job separately.':reg.Issued?'Reporting token active':'Token required for direct delivery'}</p>`:''}
 ${operator()&&enabled(o)&&!reg.Revoked?`<div class="actions"><a class="btn" href="${download}" download>${inventory?'Download CTFd inventory script':'Download script'}</a>
 ${follow?`<a class="btn" href="${download}&check=memory" download>Download memory follow-up</a>`:''}</div>
 ${follow?'<p>Inference requested a memory reading. Review the follow-up script and upload its output manually.</p>':''}
 ${direct?`<p>Review the script, then install or remove the job as the host owner. Installation asks for your HTTPS report URL and token.</p><code>python3 ${file} install</code><code>python3 ${file} remove</code>`:''}
 <p>${inventory?'Run the inventory script on the machine running the CTFd containers.':'For a file upload, run the downloaded check and save its output.'}</p><code>python3 ${file} &gt; report.json</code>
 <form class="actions" data-form="upload" data-id="${o.ID}"><input aria-label="Report for ${esc(o.Target)}" type="file" accept="application/json,.json" required name="file">${submit('Upload result')}</form>`:''}
 ${admin()&&direct?`<div class="actions">${actionButton(reg.Issued?'Rotate token':'Issue token','issue',o.ID,!enabled(o))}${reg.Issued?actionButton('Revoke token','revoke',o.ID):''}</div>`:''}
 ${admin()&&!enabled(o)?'<a href="#collection/plugins">Enable in Plugins</a>':''}</div></div>`
 }).join('')
}

const credentials=mode=>`<label>Username<input required autocomplete="username" name="Name" minlength="2" maxlength="64"></label>
 <label data-password-field>Password<input type="password" autocomplete="${mode}-password" name="Password" required minlength="12" maxlength="${mode==='new'?71:72}"></label>`
function settingsPage(){
 const users=route()[1]==='users',id=activeEnv(),ep=state.Endpoints[id]
 const head=tabs('settings',{inference:'Inference',users:'Dartex users'},users?'users':'inference',!users)+
 title(users?'Dartex users':'Inference',users?'Manage workspace access and environment permissions.':'Choose the model that reviews changes before wiki publication.',initialized()?actionButton('Sign out','logout'):'')
 if(!admin())return head+`<div class="panel padded">Signed in as ${esc(state.Actor.Name)} · ${esc(state.Actor.Role)}. An administrator manages these settings.</div>`
 if(users)return head+`<div class="panel">${Object.values(state.Users).map(u=>`<div class="c-row"><div><b>${esc(u.Name)}</b>${u.SSOOnly?' <small>SSO only</small>':u.SSOSubject&&u.SSOIssuer===state.SSOIssuer?' <small>SSO linked</small>':''}</div><span>${esc(environment(u.Environment)?.Name||'All environments')}</span>${badge(u.Role)}${u.Name===state.Actor.Name?'You':actionButton('Remove','deleteUser',u.Name)}</div>`).join('')}
 <form class="c-form" data-form="add"><h2>${initialized()?'Add user':'Create the first administrator'}</h2>
 <p>${initialized()?'Operators can manage schedules, upload results and edit the wiki. Editors can edit the wiki. Viewers have read-only access.':'Creating this account turns on sign-in for the workspace.'} Use a password of 12–71 bytes.</p>${credentials('new')}
 ${initialized()?`<label>Role<select name="Role">${options({viewer:'Viewer',editor:'Editor',operator:'Operator',admin:'Administrator'})}</select></label><label>Environment (administrators have access to all)<select name="Environment">${envOptions()}<option value="">All environments</option></select></label>`:'<input type="hidden" name="Role" value="admin">'}
 ${initialized()&&state.SSOIssuer?`<label>SSO subject<input name="Subject" maxlength="255" autocomplete="off"></label>
 <label><input type="checkbox" name="SSOOnly"> Require SSO for this account</label>`:''}
 ${submit(initialized()?'Add user':'Create administrator')}</form>
 ${initialized()&&state.SSOIssuer?`<form class="c-form" data-form="bindSSO"><h2>Link an existing account to SSO</h2>
 <label>Dartex account<select name="Name" required><option value="">Choose an account</option>${Object.values(state.Users).map(u=>`<option value="${esc(u.Name)}">${esc(u.Name)}</option>`).join('')}</select></label>
 <label>Issuer subject<input name="Subject" maxlength="255" autocomplete="off"></label>
 <p>Use the identity provider’s exact subject ID. Clear the subject to remove the link and end existing sessions for that account.</p>
 ${submit('Save SSO identity')}</form>`:''}</div>`
 if(!id)return head+'<p>No active environments.</p>'
 if(!initialized())return head+setup()
 const a=state.Analysis[id]
 return head+analysisNote(id)+`<div class="panel"><form class="c-form" data-form="endpoint"><h2>Chat Completions endpoint</h2>
 <p>Saving sends pending and future changes for this environment to the model. Requests contain source IDs and their previous and current summaries. A test sends only synthetic data.</p>
 <label>Endpoint URL<input required type="url" name="URL" placeholder="https://model.example/v1/chat/completions" value="${esc(ep?.URL||'')}"></label>
 <div class="c-pair"><label>Model ID<input name="Model" required maxlength="128" value="${esc(ep?.Model||'')}"></label>
 <label>Timeout in seconds<input type="number" min="2" max="120" name="Timeout" required value="${ep?.Timeout||30}"></label></div>
 <div class="c-pair">
  <label>Custom header name<input name="HeaderName" maxlength="64" placeholder="cf-aig-gateway-id" value="${esc(ep?.HeaderName||'')}"></label>
  <label>Custom header value<input name="HeaderValue" maxlength="1024" placeholder="my-gateway" value="${esc(ep?.HeaderValue||'')}"></label>
 </div>
 <p>Optional. Use these fields for a gateway ID or other routing metadata.</p>
 <label><input type="checkbox" name="UseKey" ${ep?.UseKey?'checked':''}> Use the server’s DARTEX_INFERENCE_KEY</label>
 <p>Keys can only be sent to the URL pinned in DARTEX_INFERENCE_URL. The provider must support JSON responses.</p>
 <label><input type="checkbox" name="Alerting" ${ep?.Alerting?'checked':''}> Generate wiki alerting recommendations</label>
 <p>Alerting reviews send selected configuration facts and processed log summaries from this environment to the configured endpoint.</p>
 ${ep?.Alerting&&a?.AlertingStatus?`<p role="status">Alerting · ${esc(a.AlertingStatus)}</p>`:''}
 <div class="actions"><button class="btn" value="test">Test connection</button>${submit('Save endpoint')}${ep?actionButton('Disconnect','disconnect'):''}${ep&&a?.Pending?.length?actionButton('Retry analysis','retry','',!!state.Analyzing):''}</div>
 ${ep?.Alerting&&(state.Revisions[id]||a?.Pending?.length)?actionButton('Refresh alerting recommendations','refresh-alerting','',!!state.Analyzing):''}
 ${a?.Attempts?`<small>Next retry · ${date(a.RetryAt)}</small>`:''}</form></div>`
}
function signIn(){
 state=null
 ++sequence
 clearTimeout(poll)
 $('modal').close()
 $('detail').replaceChildren()
 document.body.classList.add('signed-out')
 const url=new URL(location.href)
 const ssoFailed=url.searchParams.has('sso_error')
 if(ssoFailed){
  url.searchParams.delete('sso_error')
  history.replaceState(null,'',url)
 }
 $('content').innerHTML=`<div class="panel"><form class="c-form" data-form="login"><h1>Sign in to Dartex</h1>
 ${ssoFailed?'<p role="alert">SSO sign-in failed. Check that your Dartex account is linked to the identity provider.</p>':''}
 <a class="btn" id="sso-sign-in" hidden>Sign in with SSO</a>${credentials('current')}${submit('Sign in')}</form></div>`
 const ssoLink=$('sso-sign-in')
 fetch('/api/auth').then(res=>res.ok?res.json():null).then(methods=>{
  if(!methods?.SSO||!ssoLink.isConnected)return
  ssoLink.href='/auth/sso/start?'+new URLSearchParams({return:location.hash})
  ssoLink.hidden=false
 }).catch(()=>{})
}
function refreshWhenIdle(){
 if($('modal').open||document.querySelector('[data-dirty]')||document.querySelector('#wiki-edit-panel:not([hidden])')){
  poll=setTimeout(refreshWhenIdle,1500)
 }else sync()
}
const post=async(path,body)=> (await request('/api/'+path,{method:'POST',headers:{'Content-Type':'application/json','X-Dartex':'lab'},body:JSON.stringify(body)})).json()
const collect=(Action,data={})=>post('collection',{Environment:activeEnv(),Action,...data})
function errorMessage(err){
 if($('modal').open){
  let msg=$('detail').querySelector('[role=alert]')
  if(!msg){msg=document.createElement('p');msg.setAttribute('role','alert');$('detail').append(msg)}
  msg.textContent=err.message
 }else notice(err.message)
}
document.addEventListener('change',e=>{
 const form=e.target.closest('[data-form]')
 if(form?.dataset.form==='add'&&e.target.name==='SSOOnly'){
  form.querySelector('[data-password-field]').hidden=e.target.checked
  form.elements.Password.disabled=e.target.checked
  form.elements.Subject.required=e.target.checked
 }
 if(form?.dataset.form==='bindSSO'&&e.target.name==='Name'){
  const user=state.Users[e.target.value]
  form.elements.Subject.value=user?.SSOIssuer===state.SSOIssuer?user.SSOSubject||'':''
 }
 if(e.target.id==='c-env'){
  selectedEnv=e.target.value
  if(route()[0]==='collection'&&route()[2])history.replaceState(null,'','#collection/'+route()[1]+'/'+selectedEnv)
  render()
 }
})
document.addEventListener('input',e=>{
 const form=e.target.closest('[data-form]')
 if(form)form.dataset.dirty='true'
})
$('modal').addEventListener('close',()=>$('detail').replaceChildren())
document.addEventListener('submit',async e=>{
 const form=e.target,action=form.dataset.form
 if(!action)return
 e.preventDefault()
 const data=new FormData(form),values=Object.fromEntries(data)
 const b=e.submitter
 if(b)b.disabled=true
 try{
  if(action==='login'){await post('login',values)}
  if(action==='newEnvironment'){
   const env=await post('environments',{Action:'create',...values})
   $('modal').close()
   location.hash='environments/'+env.ID
  }
  if(action==='add'){await post('users',{Action:'add',...values,SSOOnly:data.has('SSOOnly')})}
  if(action==='bindSSO'){await post('users',{Action:'bind-sso',...values})}
  if(action==='schedule')await collect(action,{Minutes:Number(values.Minutes),Instances:data.getAll('Instances')})
  if(action==='register'){
   await collect(action,values)
   $('modal').close()
   if(uploadOnly(values.Method))location.hash='collection/scripts'
  }
  if(action==='upload'){
   const limit=state.Registered[form.dataset.id].Method==='inventory'?96:1
   if(values.file.size>limit*1024)throw Error('Report exceeds '+limit+' KiB.')
   const Report=JSON.parse(await values.file.text())
   await collect(action,{ID:form.dataset.id,Report})
  }
  if(action==='endpoint'){
   const test=b?.value==='test'
   await collect(test?'test':action,{Endpoint:{...values,Timeout:Number(values.Timeout),UseKey:data.has('UseKey'),Alerting:data.has('Alerting')}})
   if(test){notice('Connection verified. The model returned a valid review.');return}
  }
  form.removeAttribute('data-dirty')
  await sync()
 }catch(err){errorMessage(err)}finally{if(b)b.disabled=false}
})
document.addEventListener('click',async e=>{
 const b=e.target.closest('[data-action]')
 if(!b)return
 const {action,id}=b.dataset
 if(action==='new')return newSource()
 if(action==='newEnvironment')return newEnvironment()
 if(action==='removeEnvironment'&&!confirm('Remove '+environment(id).Name+'? Collection will stop and its schedule will pause. You can restore the environment later.'))return
 if(['remove','deleteUser','revoke','disconnect'].includes(action)&&!confirm(b.textContent+' '+(state.Sources[id]?.Target||id||environment(activeEnv()).Name)+'?'))return
 if(action==='issue'&&state.Registered[id].Issued&&!confirm('Replace the existing token? Update the host to resume reporting.'))return
 b.disabled=true
 try{
  if(action==='logout'){await post('logout',{});signIn();return}
  if(action==='removeEnvironment'||action==='restoreEnvironment'){
   await post('environments',{Action:action==='removeEnvironment'?'remove':'restore',ID:id})
   location.hash=action==='removeEnvironment'?'environments':'environments/'+id
  }else if(action==='collectEnvironment'){
   await collect('collect',{Environment:id})
  }else if(action==='deleteUser')await post('users',{Action:'remove',Name:id})
  else if(action!=='refresh'){
   const result=await collect(action,{ID:id})
   if(result.Token)show(`<h2>Reporting token</h2><p>Copy this token now for ${esc(state.Sources[id].Target)}. Dartex keeps only its hash. Enter it at the installer prompt.</p><code id="issued-token">${esc(result.Token)}</code>`)
  }
  await sync()
 }catch(err){errorMessage(err)}finally{b.disabled=false}
})
