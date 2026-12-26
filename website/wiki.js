const pages = [...document.querySelectorAll('.pages article')]
const links = [...document.querySelectorAll('aside nav a')]

function openPage(moveFocus) {
  const page = pages.find(item => '#' + item.id === location.hash) || pages[0]
  for (const item of pages) item.hidden = item !== page
  for (const link of links) {
    if (link.hash === '#' + page.id) link.setAttribute('aria-current','page')
    else link.removeAttribute('aria-current')
  }
  const title = page.querySelector('h1')
  document.querySelector('#page-name').textContent = title.textContent
  document.title = title.textContent + ' · Reporting lab wiki · Dartex'
  if (moveFocus) {
    title.tabIndex = -1
    title.focus({preventScroll: true})
  }
  window.scrollTo({top:0,behavior:'instant'})
}
window.addEventListener('hashchange', () => openPage(true))
window.addEventListener('pageshow', () => openPage(false))
openPage(false)
