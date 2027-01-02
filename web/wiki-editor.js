const wikiEditor = (() => {
  const drafts = new Map()

  function attach({id, page, rev, url, edited}) {
    const toggle = document.getElementById('edit-markdown')
    const article = document.querySelector('.dw-page')
    const panel = document.createElement('section')
    panel.className = 'wiki-edit-panel'
    panel.id = 'wiki-edit-panel'
    panel.dataset.route = location.hash
    panel.hidden = true
    panel.innerHTML = '<form><label for="wiki-markdown">Raw Markdown</label>' +
      '<textarea id="wiki-markdown" spellcheck="false" required></textarea>' +
      '<p>Edits are saved as a new Git revision. Collected evidence stays available alongside your version.</p>' +
      '<div class="wiki-edit-actions"><button class="primary" type="submit">Save Markdown</button>' +
      '<button class="btn" type="button" id="wiki-discard">Discard draft</button>' +
      (edited ? '<button class="btn" type="button" id="wiki-use-collected">Load collected Markdown</button>' : '') +
      '<span role="status"></span></div></form>'
    article.after(panel)

    const key = JSON.stringify([id, page, rev])
    const textarea = panel.querySelector('textarea')
    const form = panel.querySelector('form')
    const save = panel.querySelector('[type="submit"]')
    const discard = panel.querySelector('#wiki-discard')
    const loadCollected = panel.querySelector('#wiki-use-collected')
    const status = panel.querySelector('[role="status"]')
    let original

    function updateDraft() {
      const changed = textarea.value !== original
      if (changed) drafts.set(key, textarea.value)
      else drafts.delete(key)
      save.disabled = !changed
      discard.disabled = !changed
    }
    function closeEditor() {
      panel.hidden = true
      article.hidden = false
      toggle.textContent = 'Edit Markdown'
      toggle.setAttribute('aria-expanded', 'false')
      toggle.focus()
    }

    toggle.onclick = async () => {
      if (!panel.hidden) {
        closeEditor()
        return
      }
      toggle.disabled = true
      try {
        if (original === undefined) original = (await (await request(url)).text()).replaceAll('\r\n', '\n')
        if (!panel.isConnected) return
        textarea.value = drafts.get(key) ?? original
        updateDraft()
        status.textContent = ''
        panel.hidden = false
        article.hidden = true
        toggle.textContent = 'Read page'
        toggle.setAttribute('aria-expanded', 'true')
        textarea.focus()
      } catch (error) {
        if (panel.isConnected) notice(error.message)
      } finally {
        toggle.disabled = false
      }
    }
    textarea.oninput = updateDraft
    discard.onclick = () => {
      textarea.value = original
      updateDraft()
      status.textContent = 'Draft discarded.'
      textarea.focus()
    }
    if (loadCollected) loadCollected.onclick = async () => {
      loadCollected.disabled = true
      try {
        textarea.value = await (await request(url + '&view=collected')).text()
        updateDraft()
        status.textContent = 'Collected Markdown loaded as a draft.'
        textarea.focus()
      } catch (error) {
        status.textContent = error.message
      } finally {
        loadCollected.disabled = false
      }
    }
    form.onsubmit = async event => {
      event.preventDefault()
      save.disabled = true
      discard.disabled = true
      toggle.disabled = true
      if (loadCollected) loadCollected.disabled = true
      textarea.readOnly = true
      status.textContent = 'Saving…'
      try {
        const response = await request('/api/wiki', {
          method: 'POST',
          headers: {'Content-Type': 'application/json', 'X-Dartex': 'lab'},
          body: JSON.stringify({Environment: id, Page: page, Revision: rev, Markdown: textarea.value}),
        })
        const result = await response.json()
        original = textarea.value
        drafts.delete(key)
        state.Revisions[id] = result.Revision
        if (id === 'lab') state.Revision = result.Revision
        if (!panel.isConnected) return
        history.replaceState(null, '', wikiReader.path(id, page))
        closeEditor()
        render()
        notice('Wiki Markdown saved.')
      } catch (error) {
        if (panel.isConnected) status.textContent = error.message
      } finally {
        if (panel.isConnected) updateDraft()
        toggle.disabled = false
        if (loadCollected) loadCollected.disabled = false
        textarea.readOnly = false
      }
    }
  }

  function showEditedPage(edited) {
    const article = document.querySelector('.dw-page')
    const alerting = article.querySelector('#wiki-alerting')
    alerting?.remove()
    const collected = document.createElement('details')
    collected.className = 'wiki-collected'
    collected.innerHTML = '<summary>Collected wiki evidence</summary>'
    collected.append(...article.childNodes)
    article.innerHTML = '<p class="dw-meta">Operator-edited Markdown</p><div class="wiki-markdown"></div>'
    article.querySelector('.wiki-markdown').innerHTML = edited.HTML
    if (alerting) article.append(alerting)
    article.append(collected)
  }

  return {attach, showEditedPage}
})()
