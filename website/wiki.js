const content = document.getElementById('wiki-content')
const archive = fetch('wiki-demo.json').then(response => {
  if (!response.ok) throw Error('The example wiki could not be loaded.')
  return response.json()
})
let generation = 0
async function openWiki() {
  const request = ++generation
  let route = wikiReader.locationRoute()
  const legacy = {
    '#mitigations': ['users/report-reader','mitigations'],
    '#environment': ['overview'],
    '#hosts': ['hosts'],
    '#services': ['services'],
    '#identities': ['users'],
    '#dependencies': ['services/reports'],
    '#evidence': ['overview'],
  }[location.hash]
  if (Array.isArray(legacy)) {
    history.replaceState(null, '', wikiReader.path('lab', legacy[0], '', legacy[1]))
    route = wikiReader.locationRoute()
  }
  try {
    const {Environments, Snapshots} = await archive
    if (request !== generation) return
    const tree = Object.hasOwn(Snapshots, route.id) ? Snapshots[route.id] : null
    content.innerHTML = tree ? wikiReader.render(tree, route, {demo: true}) :
      wikiReader.root(Environments, 'Read-only examples from the synthetic Dartex lab.')
    document.title = (tree?.Pages[route.page]?.Title || 'Environment wiki') + ' · Dartex'
    if (route.section === 'mitigations') wikiReader.focusSection(route)
    else window.scrollTo(0, 0)
  } catch (error) {
    if (request === generation) content.textContent = error.message
  }
}
window.addEventListener('hashchange', openWiki)
openWiki()
