const wikiReader = (() => {
  const quote = text => String(text).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;')
  const policy = new Set(['auth', 'users', 'accounts', 'trust'])
  const path = (id, page = 'overview', revision = '', section = '') => {
    const query = new URLSearchParams()
    if (revision) query.set('rev', revision)
    if (section) query.set('section', section)
    return '#wiki/' + encodeURIComponent(id) + (page === 'overview' ? '' : '/' + page.split('/').map(encodeURIComponent).join('/')) + (query.size ? '?' + query : '')
  }
  function locationRoute() {
    const [route, params = ''] = location.hash.slice(1).split('?')
    const parts = route.split('/')
    if (parts[0] !== 'wiki') return {id: '', page: 'overview'}
    const query = new URLSearchParams(params)
    return {
      id: parts[1] || '',
      page: parts.slice(2).join('/') || 'overview',
      revision: query.get('rev') || '',
      section: query.get('section') || '',
      search: (query.get('q') || '').trim().slice(0, 120),
    }
  }
  function root(environments, intro) {
    return '<div class="dw-root"><h1>Environment wiki</h1><p>' + quote(intro) + '</p>' + searchForm() + '<div class="dw-environments">' +
      environments.map(env => '<a href="' + path(env.ID) + '"><strong>' + quote(env.Name) + '</strong><span>' + quote(env.Description) + '</span></a>').join('') + '</div></div>'
  }
  function searchForm({id = '', revision = '', search = ''} = {}, name = '') {
    const label = name ? 'Search ' + name + (revision ? ' at this revision' : '') : 'Search all environments'
    const scope = id ? path(id, 'overview', revision) : '#wiki'
    return '<form class="dw-search" role="search" data-scope="' + quote(scope) + '">' +
      '<label><span>' + quote(label) + '</span><input type="search" name="q" maxlength="120" value="' +
      quote(search) + '" required></label><button type="submit">Search</button></form>'
  }
  function searchResults(route, name, matches) {
    const back = route.id ? path(route.id, 'overview', route.revision) : '#wiki'
    const items = matches.map(match => '<li><a href="' +
      quote(path(match.Environment, match.Page, route.revision, match.Section)) + '">' + quote(match.Title) +
      '</a><small>' + quote(match.Name) + (match.Page === 'overview' ? '' : ' / ' + quote(match.Page)) +
      '</small>' + (match.Snippet ? '<p>' + quote(match.Snippet) + '</p>' : '') + '</li>').join('')
    return '<div class="dw-root dw-results"><a href="' + quote(back) + '">' + (name ? 'Back to environment' : 'Back to environments') +
      '</a><h1 tabindex="-1">Wiki search results</h1>' + searchForm(route, name) +
      (items ? '<ol class="dw-matches">' + items + '</ol>' : '<p>No pages match your search.</p>') + '</div>'
  }
  function bindSearch(content) {
    const form = content.querySelector('.dw-search')
    if (form) form.onsubmit = event => {
      event.preventDefault()
      const query = form.elements.q.value.trim()
      if (!query) return
      const scope = form.dataset.scope
      const next = scope + (scope.includes('?') ? '&' : '?') + new URLSearchParams({q: query})
      if (location.hash === next) content.querySelector('.dw-results h1')?.focus()
      else location.hash = next
    }
    content.querySelector('.dw-results h1')?.focus()
  }
  function render(tree, route, options = {}) {
    const {Environment: env, Pages: pages, Fields: fields, Sources: sources, Sections: sections} = tree
    const revision = route.revision || ''
    const selected = Object.hasOwn(pages, route.page) ? pages[route.page] : null
    const category = sections.find(section => section.ID === route.page)
    const assetLink = (id, label) => '<a href="' + quote(path(env.ID, id, revision)) + '">' + quote(label || pages[id]?.Title || id) + '</a>'
    const index = [...Object.values(pages)].filter(p => p.ID !== 'overview').sort((a, b) => a.Title.localeCompare(b.Title))
    const byCategory = id => index.filter(p => p.ID.startsWith(id + '/'))
    const taxonomy = sections.map(s => '<li' + (s.ID === route.page.split('/')[0] ? ' class="dw-selected"' : '') + '>' +
      assetLink(s.ID, s.Title) + '<span>' + byCategory(s.ID).length + '</span></li>').join('')
    const sidebar = '<nav class="dw-nav" aria-label="Wiki sections"><a href="#wiki">Environments</a>' +
      assetLink('overview', env.Name) + '<ul>' + taxonomy + '</ul></nav>'
    const crumbs = ['<a href="#wiki">Environments</a>', assetLink('overview', env.Name)]
    function parentScopes(page) {
      const scope = []
      for (let parent = page.Parent; parent && pages[parent]; parent = pages[parent].Parent) scope.unshift(pages[parent])
      return scope
    }
    if (category) crumbs.push(quote(category.Title))
    if (selected?.Parent) {
      const section = sections.find(s => selected.ID.startsWith(s.ID + '/'))
      if (section) crumbs.push(assetLink(section.ID, section.Title))
      crumbs.push(...parentScopes(selected).filter(p => p.ID !== 'overview').map(p => assetLink(p.ID)))
    }
    const toolbar = '<div class="dw-toolbar"><nav class="dw-crumbs" aria-label="Wiki breadcrumb">' + crumbs.join('<span aria-hidden="true"> / </span>') + '</nav>' + (options.toolbar || '') + '</div>'
    let content
    if (selected) content = pageContent(selected)
    else if (category) content = '<h1>' + quote(category.Title) + '</h1>' + assetList(byCategory(category.ID))
    else content = '<h1>Page unavailable</h1><p>Choose a section from the environment index.</p>'
    return '<div class="dw-library">' + sidebar + '<div class="dw-main">' + toolbar +
      searchForm(route, env.Name) + '<article class="dw-page">' + content + '</article></div></div>'

    function assetList(items) {
      return items.length ? '<ul class="dw-assets">' + items.map(p => '<li>' + assetLink(p.ID) + '<p>' + quote(p.Purpose) + '</p></li>').join('') + '</ul>' :
        '<p>No assets are registered in this section.</p>'
    }
    function factsList(facts) {
      return '<ul class="dw-facts">' + facts.map(f => {
        const source = sources[f.Source]
        const observed = source?.Observed ? ' · ' + new Date(source.Observed).toISOString().slice(0, 16).replace('T', ' ') + ' UTC' : ''
        const target = f.Link && Object.hasOwn(pages, f.Link) ? ' ' + assetLink(f.Link) : ''
        return '<li>' + quote(f.Text) + target + '<small>' + quote(source?.Plugin || 'Source unavailable') + ' · ' +
          quote(source?.Status || 'Coverage unknown') + observed + '</small></li>'
      }).join('') + '</ul>'
    }
    function localContent(p) {
      const groups = []
      const missing = []
      for (const field of fields) {
        const facts = (p.Facts || []).filter(f => f.Field === field.ID)
        if (facts.length) groups.push('<section class="dw-field"><h3>' + quote(field.Title) + '</h3>' + factsList(facts) + '</section>')
        else missing.push('<li>' + quote(field.Title) + '</li>')
      }
      const note = groups.length ? '' : '<p>No local evidence has been collected for this asset.</p>'
      const gaps = missing.length ? '<details class="dw-gaps"><summary>Fields without local evidence (' + missing.length + ')</summary><ul>' +
        missing.join('') + '</ul></details>' : ''
      return '<section class="dw-block"><h2>Local configuration and evidence</h2>' + note + '<div class="dw-fields">' +
        groups.join('') + '</div>' + gaps + '</section>'
    }
    function inheritance(p) {
      const scopes = parentScopes(p)
      if (!scopes.length) return ''
      return '<section class="dw-block"><h2>Inherited context</h2><p>These settings are recorded at the scopes below. Confirm which policies apply to this asset before acting.</p>' +
        scopes.map(scope => {
          const facts = (scope.Facts || []).filter(f => policy.has(f.Field))
          return '<section class="dw-field"><h3>' + assetLink(scope.ID) + '</h3>' + (facts.length ? factsList(facts) :
            '<p>No shared identity or trust settings were collected here.</p>') + '</section>'
        }).join('') + '</section>'
    }
    function related(p) {
      const childPages = index.filter(other => other.Parent === p.ID && p.ID !== 'overview')
      const links = (p.Links || []).map(l => '<li><span>' + quote(l.Label) + '</span> ' + assetLink(l.Target) + '</li>')
      if (!links.length && !childPages.length) return ''
      return '<section class="dw-block"><h2>Related assets</h2><p>These links describe the declared topology. Confirm current access in the evidence.</p>' +
        (links.length ? '<ul class="dw-related">' + links.join('') + '</ul>' : '') +
        (childPages.length ? '<h3>Within this scope</h3>' + assetList(childPages) : '') + '</section>'
    }
    function coverage() {
      return '<details class="dw-block"><summary>Collection sources</summary><ul class="dw-facts">' +
        Object.values(sources).map(s => '<li><b>' + quote(s.Plugin + ' · ' + s.Target) + '</b><small>' +
          quote(s.Status) + '</small><p>' + quote(s.Summary) + '</p></li>').join('') + '</ul></details>'
    }
    function pageContent(p) {
      const overview = p.ID === 'overview'
      const categories = overview ? '<div class="dw-categories">' + sections.map(s => '<section><h2>' + assetLink(s.ID, s.Title) + '</h2>' +
        (byCategory(s.ID).length ? byCategory(s.ID).slice(0, 4).map(item => assetLink(item.ID)).join('') : '<p>No assets registered.</p>') + '</section>').join('') + '</div>' : ''
      const options = '<section class="dw-block" id="wiki-mitigations"><h2>Mitigation options</h2><p>Confirm current evidence and the scope of any change before applying an option.</p>' +
        p.Mitigations.map(m => '<section class="dw-option"><h3>' + quote(m.Action) + '</h3><dl><dt>Impact</dt><dd>' + quote(m.Impact) +
          '</dd><dt>Verification</dt><dd>' + quote(m.Verify) + '</dd></dl></section>').join('') + '</section>'
      return '<h1>' + quote(p.Title) + '</h1><p class="dw-purpose">' + quote(p.Purpose) + '</p><p class="dw-meta">' +
        quote(optionsLabel()) + ' · ' + '<a href="' + quote(path(env.ID, p.ID, revision, 'mitigations')) + '">Mitigation options</a></p>' +
        categories + localContent(p) + inheritance(p) + related(p) + options + (overview ? coverage() : '')
    }
    function optionsLabel() {
      if (options.demo) return 'Synthetic lab · Read-only example'
      const at = tree.Published ? new Date(tree.Published).toISOString().slice(0, 16).replace('T', ' ') + ' UTC' : ''
      return 'Published evidence' + (at ? ' · ' + at : '')
    }
  }
  function focusSection(route) {
    if (route.section !== 'mitigations') return
    const target = document.getElementById('wiki-mitigations')
    if (!target) return
    target.tabIndex = -1
    target.focus({preventScroll: true})
    target.scrollIntoView({block: 'start'})
  }
  return {root, render, path, locationRoute, focusSection, searchForm, searchResults, bindSearch}
})()
