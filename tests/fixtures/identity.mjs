import {createServer, serve} from '@pompeii-labs/emulate-core'
import {oktaPlugin, seedFromConfig} from '@pompeii-labs/emulate-okta'
const server = createServer(oktaPlugin, {port: 8080, baseUrl:'http://okta:8080',
  tokens:{'fixture-reader':{login:'fixture',id:1}}})
seedFromConfig(server.store, server.baseUrl, {
  users: [{okta_id:'00udartex',login:'alex@example.test',status:'ACTIVE'}],
  groups: [{okta_id:'00gdartex',name:'Reporting'}],
  apps: [{okta_id:'0oadartex',name:'reports',label:'Reports'}],
  group_memberships:[{group_okta_id:'00gdartex',user_okta_id:'00udartex'}],
  app_assignments:[{app_okta_id:'0oadartex',user_okta_id:'00udartex'}]
})
serve({hostname:'0.0.0.0',port:8080,fetch:server.app.fetch})
