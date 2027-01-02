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
  function searchForm(search = '') {
    return '<form class="dw-search" role="search">' +
      '<label><span>Search all wiki pages</span><input type="search" name="q" maxlength="120" value="' +
      quote(search) + '" required></label><button type="submit">Search</button></form>'
  }
  function searchResults(route, name, matches) {
    const back = route.id ? path(route.id, 'overview', route.revision) : '#wiki'
    const items = matches.map(match => '<li><a href="' +
      quote(path(match.Environment, match.Page, route.revision, match.Section)) + '">' + quote(match.Title) +
      '</a><small>' + quote(match.Name) + (match.Page === 'overview' ? '' : ' / ' + quote(match.Page)) +
      '</small>' + (match.Snippet ? '<p>' + quote(match.Snippet) + '</p>' : '') + '</li>').join('')
    return '<div class="dw-root dw-results"><a href="' + quote(back) + '">' + (name ? 'Back to environment' : 'Back to environments') +
      '</a><h1 tabindex="-1">Wiki search results</h1>' + searchForm(route.search) +
      (items ? '<p class="dw-result-count">' + matches.length + (matches.length === 1 ? ' matching page' : ' matching pages') +
      '</p><ol class="dw-matches">' + items + '</ol>' : '<p>No pages match your search.</p>') + '</div>'
  }
  function bindSearch(content) {
    const form = content.querySelector('.dw-search')
    if (form) form.onsubmit = event => {
      event.preventDefault()
      const query = form.elements.q.value.trim()
      if (!query) return
      const next = '#wiki?' + new URLSearchParams({q: query})
      if (location.hash === next) content.querySelector('.dw-results h1')?.focus()
      else location.hash = next
    }
    content.querySelector('.dw-results h1')?.focus()
  }
  function pageLinks(pages, id) {
    const outgoing = new Map(), incoming = new Map()
    function add(from, to, label, fact) {
      if (from === to || !Object.hasOwn(pages, to)) return
      const links = from === id ? outgoing : to === id ? incoming : null
      if (!links) return
      const other = from === id ? to : from
      if (!links.has(other)) links.set(other, {labels: [], facts: []})
      const entry = links.get(other)
      if (fact) entry.facts.push(fact)
      else entry.labels.push(label)
    }
    for (const page of Object.values(pages).sort((a, b) => a.ID.localeCompare(b.ID))) {
      for (const fact of page.Facts || []) add(page.ID, fact.Link, '', fact)
      for (const link of page.Links || []) add(page.ID, link.Target, link.Label)
      add(page.ID, page.Parent, 'Parent scope')
    }
    return {outgoing, incoming}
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
      searchForm() + '<article class="dw-page">' + content + '</article></div></div>'

    function assetList(items) {
      return items.length ? '<ul class="dw-assets">' + items.map(p => '<li>' + assetLink(p.ID) + '<p>' + quote(p.Purpose) + '</p></li>').join('') + '</ul>' :
        '<p>No assets are registered in this section.</p>'
    }
    function factsList(facts, showField = false) {
      return '<ul class="dw-facts">' + facts.map(f => {
        const source = sources[f.Source]
        const observed = source?.Observed ? ' · ' + new Date(source.Observed).toISOString().slice(0, 16).replace('T', ' ') + ' UTC' : ''
        const target = f.Link && Object.hasOwn(pages, f.Link) ? ' ' + assetLink(f.Link) : ''
        const field = showField ? fields.find(field => field.ID === f.Field)?.Title : ''
        return '<li>' + (field ? '<b>' + quote(field) + '</b> · ' : '') + quote(f.Text) + target + '<small>' + quote(source?.Plugin || 'Source unavailable') + ' · ' +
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
      const {outgoing, incoming} = pageLinks(pages, p.ID)
      function list(links, title, empty) {
        return '<section class="dw-block"><h2>' + title + ' (' + links.size + ')</h2>' +
          (links.size ? '<ul class="dw-page-links">' + [...links].map(([id, entry]) => '<li><h3>' + assetLink(id) + '</h3>' +
            (entry.labels.length ? '<p>Declared relationship · ' + entry.labels.map(quote).join(' · ') + '</p>' : '') +
            (entry.facts.length ? factsList(entry.facts, true) : '') + '</li>').join('') + '</ul>' : '<p>' + empty + '</p>') + '</section>'
      }
      return '<p class="dw-link-note">Links come from this environment’s published evidence and declared relationships. Read the relationship and collection status to determine access; a link alone does not establish permission.</p>' +
        list(outgoing, 'Outgoing links', 'This page has no outgoing asset links.') +
        list(incoming, 'Incoming links', 'No other asset page links to this page in this revision.')
    }
    function coverage() {
      return '<details class="dw-block"><summary>Collection sources</summary><ul class="dw-facts">' +
        Object.values(sources).map(s => '<li><b>' + quote(s.Plugin + ' · ' + s.Target) + '</b><small>' +
          quote(s.Status) + '</small><p>' + quote(s.Summary) + '</p></li>').join('') + '</ul></details>'
    }
    function alerting(p) {
      const review = p.Alerting
      if (options.demo && !review) return ''
      const optionsList = review?.Recommendations || []
      let status = 'This revision has no alerting review.'
      if (review?.Status === 'Insufficient evidence') status = 'Current local evidence is insufficient to recommend an alert for this page.'
      if (review?.Status === 'Review unavailable') status = optionsList.length ? 'Some recommendations could not be verified.' : 'The model did not return a valid review for this page.'
      if (options.demo) status = 'Synthetic example from the reporting lab wiki.'
      else if (review?.Status === 'Reviewed') status = optionsList.length ? 'AI-generated suggestions for review before enabling alerts.' :
        'The model recommended no alerts from the evidence reviewed.'
      return '<section class="dw-block" id="wiki-alerting"><h2>Alerting recommendations</h2><p>' + status + '</p>' +
        (review?.Sampled ? '<p>The review used a subset of available evidence.</p>' : '') +
        (review?.CoverageGap ? '<p><b>Telemetry gap</b> · ' + quote(review.CoverageGap) + '</p>' : '') +
        optionsList.map(option => '<section class="dw-option"><h3>' + quote(option.Title) + '</h3><dl><dt>Suggested severity</dt><dd>' +
          quote(option.Severity) + '</dd><dt>Signal</dt><dd>' + quote(option.Signal) + '</dd><dt>Condition</dt><dd>' +
          quote(option.Condition) + '</dd><dt>Rationale</dt><dd>' + quote(option.Rationale) +
          '</dd></dl><details><summary>Supporting evidence</summary><ul class="dw-facts">' +
          option.Evidence.map(fact => '<li>' + quote(fact.Text) + '<small>' +
            (fact.Page === p.ID ? quote(p.Title) : assetLink(fact.Page)) + ' · ' + quote(fact.Plugin) +
            (fact.Observed ? ' · ' + quote(fact.Observed) : '') + '</small></li>').join('') + '</ul></details></section>').join('') + '</section>'
    }
    function pageContent(p) {
      const overview = p.ID === 'overview'
      const categories = overview ? '<div class="dw-categories">' + sections.map(s => '<section><h2>' + assetLink(s.ID, s.Title) + '</h2>' +
        (byCategory(s.ID).length ? byCategory(s.ID).slice(0, 4).map(item => assetLink(item.ID)).join('') : '<p>No assets registered.</p>') + '</section>').join('') + '</div>' : ''
      const mitigations = '<section class="dw-block" id="wiki-mitigations"><h2>Mitigation options</h2><p>Confirm current evidence and the scope of any change before applying an option.</p>' +
        p.Mitigations.map(m => '<section class="dw-option"><h3>' + quote(m.Action) + '</h3><dl><dt>Impact</dt><dd>' + quote(m.Impact) +
          '</dd><dt>Verification</dt><dd>' + quote(m.Verify) + '</dd></dl></section>').join('') + '</section>'
      return '<h1>' + quote(p.Title) + '</h1><p class="dw-purpose">' + quote(p.Purpose) + '</p><p class="dw-meta">' +
        quote(optionsLabel()) + ' · ' + '<a href="' + quote(path(env.ID, p.ID, revision, 'mitigations')) + '">Mitigation options</a>' +
        (!options.demo || p.Alerting ? ' · <a href="' + quote(path(env.ID, p.ID, revision, 'alerting')) + '">Alerting recommendations</a>' : '') + '</p>' +
        categories + localContent(p) + inheritance(p) + related(p) + alerting(p) + mitigations + (overview ? coverage() : '')
    }
    function optionsLabel() {
      if (options.demo) return 'Synthetic lab · Read-only example'
      const at = tree.Published ? new Date(tree.Published).toISOString().slice(0, 16).replace('T', ' ') + ' UTC' : ''
      return 'Published evidence' + (at ? ' · ' + at : '')
    }
  }
  function focusSection(route) {
    if (!['mitigations', 'alerting'].includes(route.section)) return
    const target = document.querySelector('.dw-page > #wiki-' + route.section) || document.getElementById('wiki-' + route.section)
    if (!target) return
    target.tabIndex = -1
    target.focus({preventScroll: true})
    target.scrollIntoView({block: 'start'})
  }
  return {root, render, path, locationRoute, focusSection, searchForm, searchResults, bindSearch, pageLinks}
})()
