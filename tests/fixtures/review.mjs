// Deterministic, isolated Chat Completions fixture. Refuse unexpected fields
// and simulate an outage on the first non-test request.
import http from 'node:http'
let calls=0
http.createServer(async(req,res)=>{
 let raw=''
 for await(const chunk of req)raw+=chunk
 const body=JSON.parse(raw)
 const entries=JSON.parse(body.messages[1].content)
 if(req.url!='/v1/chat/completions'||req.headers.authorization!=='Bearer test-key'||body.model!=='review-test'||body.response_format.type!=='json_object'||entries.some(v=>Object.keys(v).sort().join(',')!=='Current,ID,Previous')||/test-key|Password|TokenHash/.test(raw)){
  res.writeHead(400).end()
  return
 }
 const item=entries.find(v=>v.ID.startsWith('extra-'))||entries[0]
 if(item.ID!=='example'&&++calls===1){res.writeHead(503).end();return}
 const answer={summary:'Reviewed capacity report '+calls+'.',source:item.ID,follow_up:item.Current.includes('Disk space')&&!item.Current.includes('memory')?'memory':''}
 res.end(JSON.stringify({choices:[{message:{content:JSON.stringify(answer)}}]}))
}).listen(8080)
