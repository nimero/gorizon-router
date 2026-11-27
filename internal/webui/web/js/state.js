
export let lang = initialLanguage()

export let adminProviders = []

export let sectionData = {}

export let sectionMatchers = {}

export let sectionRenderers = {}

export const sectionBoxes = {
  quotas: { panel: 'quotas-list', rows: 'quotas-list' },
  providers: { panel: 'providers-list', rows: 'providers-list' },
  combos: { panel: 'combos-list', rows: 'combos-list' },
  'client-keys': { panel: 'client-keys-table', rows: 'client-keys-rows' },
  proxies: { panel: 'proxies-list', rows: 'proxies-list' },
  settings: { panel: 'settings-table', rows: 'settings-rows' },
}

export function initialLanguage() {
  const saved = localStorage.getItem('gorizon-lang')
  if (saved === 'en' || saved === 'ru') return saved
  return (navigator.language || 'en').toLowerCase().startsWith('ru') ? 'ru' : 'en'
}



export function setLang(next) { lang = next }

export function setAdminProviders(list) { adminProviders = list }

export function clearSectionData() {
  for (const name of Object.keys(sectionData)) delete sectionData[name]
}
