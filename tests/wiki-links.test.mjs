import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {runInNewContext} from 'node:vm'
import {test} from 'node:test'

const reader = runInNewContext(await readFile(new URL('../web/wiki-reader.js', import.meta.url), 'utf8') + '\nwikiReader', {URLSearchParams})
const archive = JSON.parse(await readFile(new URL('../website/wiki-demo.json', import.meta.url), 'utf8'))

test('identity backlinks show service-account configuration with source evidence', () => {
  const tree = structuredClone(archive.Snapshots.lab)
  const host = tree.Pages['hosts/app-01']
  host.Facts.push({Field: 'accounts', Text: 'Configured service identity <report-reader>.', Link: 'users/report-reader', Source: 'linux'})
  const links = reader.pageLinks(tree.Pages, 'users/report-reader')
  assert.ok(links.incoming.has('hosts/app-01'))
  assert.equal(links.incoming.get('hosts/app-01').facts.at(-1).Field, 'accounts')
  const html = reader.render(tree, {page: 'users/report-reader', revision: 'earlier'})
  const incoming = html.slice(html.indexOf('<h2>Incoming links'))
  assert.match(incoming, /Configured service accounts/)
  assert.match(incoming, /Configured service identity &lt;report-reader&gt;/)
  assert.match(incoming, /Linux \/ SSH/)
  assert.match(incoming, /#wiki\/lab\/hosts\/app-01\?rev=earlier/)
})

test('host authentication is visible without deriving access from shared membership', () => {
  const tree = structuredClone(archive.Snapshots.lab)
  const links = reader.pageLinks(tree.Pages, 'users/app-inventory')
  assert.ok(links.incoming.has('hosts/app-01'))
  assert.ok(!links.incoming.has('hosts/edge-01'))
  assert.ok(!reader.pageLinks(tree.Pages, 'users/alex').outgoing.has('hosts/app-01'))
  tree.Pages['users/app-inventory'].Links = [{Target: 'missing', Label: 'Invalid'}]
  assert.ok(!reader.pageLinks(tree.Pages, 'users/app-inventory').outgoing.has('missing'))
})

test('a failed collection preserves denied-grant wording and observation time', () => {
  const tree = structuredClone(archive.Snapshots.lab)
  tree.Pages['users/report-reader'].Facts = [{Field: 'access', Text: 'No SELECT grant; reads denied.', Link: 'datastores/orders', Source: 'postgresql'}]
  tree.Sources.postgresql.Status = 'Check failed'
  tree.Sources.postgresql.Observed = '2026-12-29T10:00:00Z'
  const html = reader.render(tree, {page: 'datastores/orders'})
  const incoming = html.slice(html.indexOf('<h2>Incoming links'))
  assert.match(incoming, /No SELECT grant; reads denied\./)
  assert.match(incoming, /Check failed · 2026-12-29 10:00 UTC/)
})
