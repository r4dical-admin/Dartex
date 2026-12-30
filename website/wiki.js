const content = document.getElementById('wiki-content')
const archive = fetch('wiki-demo.json').then(response => {
  if (!response.ok) throw Error('The example wiki could not be loaded.')
  return response.json()
})
let generation = 0
function searchArchive(trees, query) {
  const terms = query.toLowerCase().split(/\s+/)
  const matches = []
  for (const tree of trees) {
    const {ID: Environment, Name} = tree.Environment
    for (const page of Object.values(tree.Pages)) {
      const label = (page.Title + ' ' + page.ID).toLowerCase()
      const passages = [
        [page.Purpose, ''],
        ...(page.Facts || []).map(fact => [fact.Text, '']),
        ...page.Mitigations.flatMap(option => [option.Action, option.Impact, option.Verify].map(text => [text, 'mitigations'])),
      ]
      const text = passages.map(([passage]) => passage).join(' ').toLowerCase()
      if (!terms.every(term => label.includes(term) || text.includes(term))) continue
      const rank = terms.reduce((total, term) => total + (label.includes(term) ? 4 : 1), 0)
      let best = 0
      let Snippet = page.Purpose
      let Section = ''
      for (const [passage, section] of passages) {
        const normalized = passage.toLowerCase()
        const found = terms.filter(term => normalized.includes(term))
        if (found.length <= best) continue
        best = found.length
        const start = Math.max(0, normalized.indexOf(found[0]) - 35)
        Snippet = (start ? '…' : '') + passage.slice(start, start + 160) + (passage.length > start + 160 ? '…' : '')
        Section = section
      }
      matches.push({Environment, Name, Page: page.ID, Title: page.Title, Snippet, Section, rank})
    }
  }
  return matches.sort((a, b) => b.rank - a.rank || a.Title.localeCompare(b.Title)).slice(0, 30)
}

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
    if (route.search && (!route.id || tree)) {
      const matches = searchArchive(tree ? [tree] : Object.values(Snapshots), route.search)
      content.innerHTML = wikiReader.searchResults(route, tree?.Environment.Name, matches)
      document.title = 'Wiki search results · Dartex'
      wikiReader.bindSearch(content)
      return
    }
    content.innerHTML = tree ? wikiReader.render(tree, route, {demo: true}) :
      wikiReader.root(Environments, 'Read-only examples from the synthetic Dartex lab.')
    wikiReader.bindSearch(content)
    document.title = (tree?.Pages[route.page]?.Title || 'Environment wiki') + ' · Dartex'
    if (route.section === 'mitigations') wikiReader.focusSection(route)
    else window.scrollTo(0, 0)
  } catch (error) {
    if (request === generation) content.textContent = error.message
  }
}
window.addEventListener('hashchange', openWiki)
openWiki()
