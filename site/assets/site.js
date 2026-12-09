const REPO = 'nimero/gorizon-router'
const root = document.documentElement

function stored(key) {
  try { return localStorage.getItem(key) } catch { return null }
}
function store(key, value) {
  try { localStorage.setItem(key, value) } catch { /* private mode: the choice lasts for this page only */ }
}

function applyMode(mode) {
  root.dataset.mode = mode
  for (const btn of document.querySelectorAll('[data-set-mode]')) {
    btn.setAttribute('aria-pressed', String(btn.dataset.setMode === mode))
  }
  refreshShots()
}

function applyLang(lang) {
  root.lang = lang
  document.title = root.dataset[lang === 'ru' ? 'titleRu' : 'titleEn'] || document.title
  for (const btn of document.querySelectorAll('[data-set-lang]')) {
    btn.setAttribute('aria-pressed', String(btn.dataset.setLang === lang))
  }
  refreshShots()
  renderRepo(lastRepo)
}

// Screenshots exist per language and theme, so the gallery follows both switches.
function refreshShots() {
  const lang = root.lang === 'en' ? 'en' : 'ru'
  const mode = root.dataset.mode === 'light' ? 'light' : 'dark'
  for (const img of document.querySelectorAll('img[data-shot]')) {
    const mobile = img.dataset.shot.startsWith('mobile-')
    const name = mobile ? `en-${mode}-${img.dataset.shot}` : `${lang}-${mode}-${img.dataset.shot}`
    img.src = `assets/shots/${name}.png`
  }
}

function initSwitches() {
  const mode = stored('gorizon-site-mode') || (matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark')
  const lang = stored('gorizon-site-lang') || ((navigator.language || 'en').toLowerCase().startsWith('ru') ? 'ru' : 'en')
  for (const btn of document.querySelectorAll('[data-set-mode]')) {
    btn.addEventListener('click', () => { store('gorizon-site-mode', btn.dataset.setMode); applyMode(btn.dataset.setMode) })
  }
  for (const btn of document.querySelectorAll('[data-set-lang]')) {
    btn.addEventListener('click', () => { store('gorizon-site-lang', btn.dataset.setLang); applyLang(btn.dataset.setLang) })
  }
  applyMode(mode)
  applyLang(lang)
}

function initCopy() {
  for (const btn of document.querySelectorAll('[data-copy]')) {
    btn.addEventListener('click', async () => {
      const text = document.getElementById(btn.dataset.copy).textContent
      const label = btn.querySelector('[data-copy-label]')
      try {
        await navigator.clipboard.writeText(text)
        if (label) {
          label.hidden = false
          setTimeout(() => { label.hidden = true }, 2000)
        }
      } catch {
        const range = document.createRange()
        range.selectNodeContents(document.getElementById(btn.dataset.copy))
        const selection = getSelection()
        selection.removeAllRanges()
        selection.addRange(range)
      }
    })
  }
}

function initShotTabs() {
  for (const group of document.querySelectorAll('[data-shot-tabs]')) {
    const target = document.getElementById(group.dataset.shotTabs)
    for (const btn of group.querySelectorAll('[data-pick]')) {
      btn.addEventListener('click', () => {
        target.dataset.shot = btn.dataset.pick
        for (const other of group.querySelectorAll('[data-pick]')) other.setAttribute('aria-pressed', String(other === btn))
        refreshShots()
      })
    }
  }
}

let lastRepo = null
const number = (n) => new Intl.NumberFormat(root.lang === 'ru' ? 'ru-RU' : 'en-US').format(n)
const day = (iso) => new Intl.DateTimeFormat(root.lang === 'ru' ? 'ru-RU' : 'en-US', { dateStyle: 'medium' }).format(new Date(iso))

function renderRepo(repo) {
  const box = document.getElementById('gh-live')
  if (!box) return
  box.hidden = !repo
  document.getElementById('gh-static').hidden = Boolean(repo)
  if (!repo) return
  document.getElementById('gh-stars').textContent = number(repo.stars)
  document.getElementById('gh-forks').textContent = number(repo.forks)
  document.getElementById('gh-issues').textContent = number(repo.issues)
  document.getElementById('gh-pushed').textContent = day(repo.pushed)
  const release = document.getElementById('gh-release')
  release.hidden = !repo.release
  if (repo.release) release.querySelector('b').textContent = repo.release
}

// The public API allows 60 calls per hour per visitor IP, so a fetched card is
// reused for an hour. A private or missing repo keeps the static card.
async function initRepoCard() {
  if (!document.getElementById('gh-live')) return
  const cached = stored('gorizon-site-repo')
  if (cached) {
    try {
      const parsed = JSON.parse(cached)
      if (Date.now() - parsed.at < 3600 * 1000) {
        lastRepo = parsed.repo
        renderRepo(lastRepo)
        return
      }
    } catch { /* a broken cache entry is refetched below */ }
  }
  try {
    const res = await fetch(`https://api.github.com/repos/${REPO}`, { headers: { Accept: 'application/vnd.github+json' } })
    if (!res.ok) return
    const data = await res.json()
    let release = ''
    const rel = await fetch(`https://api.github.com/repos/${REPO}/releases/latest`, { headers: { Accept: 'application/vnd.github+json' } })
    if (rel.ok) release = (await rel.json()).tag_name || ''
    lastRepo = { stars: data.stargazers_count, forks: data.forks_count, issues: data.open_issues_count, pushed: data.pushed_at, release }
    store('gorizon-site-repo', JSON.stringify({ at: Date.now(), repo: lastRepo }))
    renderRepo(lastRepo)
  } catch { /* offline or blocked: the static card stays */ }
}

initSwitches()
initCopy()
initShotTabs()
initRepoCard()
