// Stateless Streamable HTTP MCP fixture. This data is synthetic.
import {createServer} from 'node:http'
createServer(async (req,res)=>{
  if(req.method !== 'POST' || req.url !== '/mcp'){res.writeHead(405);res.end();return}
  let raw=''
  for await(const chunk of req){raw+=chunk;if(raw.length>16384){res.writeHead(413);res.end();return}}
  let body
  try {body=JSON.parse(raw)}catch{res.writeHead(400);res.end();return}
  const {id,method,params}=body
  if(method==='notifications/initialized'){res.writeHead(202);res.end();return}
  const tool={name:'list_dns_records',description:'Synthetic DNS records for reports.example.test',inputSchema:{type:'object',properties:{zone_id:{type:'string'}},required:['zone_id']}}
  const record={name:'reports.example.test',type:'CNAME',content:'nginx',proxied:true}
  let result
  if(method==='initialize')result={protocolVersion:'2025-03-26',capabilities:{tools:{}},serverInfo:{name:'dartex-cf-fixture',version:'1.0'}}
  if(method==='tools/list')result={tools:[tool]}
  if(method==='tools/call' && params?.name===tool.name && params.arguments?.zone_id==='lab')
    result={content:[{type:'text',text:JSON.stringify([record])}]}
  res.writeHead(200,{'Content-Type':'application/json'})
  res.end(JSON.stringify({jsonrpc:'2.0',id,...(result?{result}:{error:{code:-32601,message:'Unknown fixture operation'}})}))
}).listen(8080,'0.0.0.0')
