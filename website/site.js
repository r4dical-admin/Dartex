const scenarios = [
  ['SELECT','Read access verified','The account can read daily_totals on db-01. Revoking that grant would stop the daily report.',
   'Review database activity around the login to find out whether the account actually read the table.'],
  ['Denied','Grant revoked','The account can no longer read daily_totals. Both web routes still reach the app, but the report fails.',
   'Compare the time of the login with the grant change. Was the account still able to read orders at that point?'],
  ['Unknown','Evidence needed','The app still uses report-reader. The last database check failed, so its current permissions are unknown.',
   'Refresh the PostgreSQL check before ruling out access. The earlier grant is still visible in the wiki.']
]
function select(index){
  const [caption,finding,reason,next]=scenarios[index]
  for(const b of document.querySelectorAll('[data-index]'))b.setAttribute('aria-pressed',Number(b.dataset.index)===index)
  document.querySelector('#grant span').textContent=caption
  document.querySelector('#grant').classList.toggle('dashed',index!==0)
  document.querySelector('#finding').textContent=finding
  document.querySelector('#reason').textContent=reason
  document.querySelector('#next').textContent=next
}
for(const b of document.querySelectorAll('[data-index]'))b.onclick=()=>select(Number(b.dataset.index))
select(0)
document.querySelector('#copy').onclick=async function(){
  const code=document.querySelector('#commands')
  try{
    await navigator.clipboard.writeText(code.textContent)
    this.textContent='Copied'
  }catch{
    const selection=getSelection()
    selection.selectAllChildren(code)
    this.textContent='Commands selected'
  }
  setTimeout(()=>this.textContent='Copy commands',2200)
}

// Project an interwoven lattice of points onto the hero.
const canvas=document.querySelector('#field')
const ctx=canvas.getContext('2d')
function draw(){
  const w=canvas.clientWidth,h=canvas.clientHeight
  const scale=Math.min(devicePixelRatio,2)
  canvas.width=w*scale;canvas.height=h*scale
  ctx.scale(scale,scale)
  const mobile=w<=690
  const x0=mobile?w*.57:w*(w<=1040?.88:.817), y0=mobile?h*.56:h*.55
  const size=mobile?Math.min(w*.49,242):Math.min(w*.27,h*.51)
  const glow=ctx.createRadialGradient(x0,y0,0,x0,y0,size*1.32)
  glow.addColorStop(0,'#0a4640');glow.addColorStop(.65,'#0a312f');glow.addColorStop(1,'#07171900')
  ctx.fillStyle=glow;ctx.fillRect(0,0,w,h)
  const points=[]
  for(let j=0;j<64;j++){
    const u=j/64*2*Math.PI
    const row=[]
    for(let i=0;i<275;i++){
      const t=i/274*Math.PI*2
      const twist=u+t*1.5
      const band=.3*Math.cos(twist)+.075*Math.sin(4*t)
      const r=.72+band
      const x=r*Math.cos(t),y=r*Math.sin(t),z=.32*Math.sin(twist)+.26*Math.sin(2*t+.7)
      const a=.63*y-.78*z,depth=.78*y+.63*z
      const px=x0+size*(x*.89+a*.46),py=y0+size*(a*.89-x*.46)
      row.push({x:px,y:py,z:depth})
    }
    points.push(row)
  }
  ctx.globalCompositeOperation='lighter'
  for(const [j,row] of points.entries()){
    for(const [i,p] of row.entries()){
      const d=Math.max(.04,(p.z+1.25)/2.5)
      const tone=j<24||j>50?'95,237,187':'58,163,185'
      ctx.fillStyle='rgba('+tone+','+(.06+d*d*.82)+')'
      const radius=.45+d*d*1.18
      ctx.beginPath();ctx.arc(p.x,p.y,radius,0,Math.PI*2);ctx.fill()
      if(i&&j%4===0){
        const prev=row[i-1]
        ctx.beginPath();ctx.moveTo(prev.x,prev.y);ctx.lineTo(p.x,p.y)
        ctx.strokeStyle='rgba('+tone+','+(.04+d*.24)+')';ctx.lineWidth=.65;ctx.stroke()
      }
    }
  }
  ctx.globalCompositeOperation='source-over'
  const mask=mobile?ctx.createLinearGradient(0,0,0,h):ctx.createLinearGradient(0,0,w,0)
  mask.addColorStop(mobile?0:.32,'#071719')
  mask.addColorStop(mobile?.38:.62,'#07171900')
  ctx.fillStyle=mask;ctx.fillRect(0,0,w,h)
}
new ResizeObserver(draw).observe(canvas)
