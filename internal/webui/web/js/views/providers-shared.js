import { t } from '../i18n.js'
import { el } from '../utils.js'
import { api } from '../api.js'

export let adminPools = []

export let compatPresets = []

export let balanceProbePresets = []

export async function loadCompatPresets() {
  if (compatPresets.length) return
  const result = await api('/admin/compat-presets')
  if (result.ok) compatPresets = result.data.data || []
}

export async function loadBalanceProbePresets() {
  if (balanceProbePresets.length) return
  const result = await api('/admin/balance-probe/presets')
  if (result.ok) balanceProbePresets = result.data.data || []
}

export function rotationOptions() {
  return [
    { value: 'round_robin', label: t('providers.rotation.round_robin') },
    { value: 'least_used', label: t('providers.rotation.least_used') },
    { value: 'failover', label: t('providers.rotation.failover') },
  ]
}

export function poolOptions(selected) {
  const options = [{ value: 0, label: t('providers.direct') }]
  for (const pool of adminPools) options.push({ value: pool.ID, label: pool.Name })
  if (selected && !options.some((option) => Number(option.value) === Number(selected))) {
    options.push({ value: selected, label: t('providers.poolFallback', { id: selected }) })
  }
  return options
}

export const modalityOrder = ['chat', 'embedding', 'tts', 'stt', 'image', 'video', 'rerank']

export const modalityLabels = {
  chat: 'modalities.chat',
  embedding: 'modalities.embedding',
  tts: 'modalities.tts',
  stt: 'modalities.stt',
  image: 'modalities.image',
  video: 'modalities.video',
  rerank: 'modalities.rerank',
}

export const modalityPaths = {
  chat: '<path d="M2.5 3.5h11v7h-5.5L4.5 13v-2.5h-2z"/>',
  embedding: '<circle cx="4" cy="8" r="1.5"/><circle cx="12" cy="4" r="1.5"/><circle cx="12" cy="12" r="1.5"/><path d="m5.3 7.4 5.4-2.8M5.3 8.6l5.4 2.8"/>',
  tts: '<path d="M3 6h2l3-2.5v9L5 10H3z"/><path d="M10.5 5.5a4 4 0 0 1 0 5"/><path d="M12.5 3.5a7 7 0 0 1 0 9"/>',
  stt: '<rect x="6" y="2.5" width="4" height="7"/><path d="M3.5 8a4.5 4.5 0 0 0 9 0M8 12.5v2M6 14.5h4"/>',
  image: '<rect x="2.5" y="3.5" width="11" height="9"/><circle cx="6" cy="6.5" r="1"/><path d="M3 12 6.5 8l2 2 2-1.5 2.5 2"/>',
  video: '<rect x="2.5" y="4" width="11" height="8"/><path d="m7 6 3 2-3 2z"/>',
  rerank: '<path d="M3 4h10M3 8h7M3 12h4"/><path d="m12 6 2 2-2 2"/>',
}

export function modelModalities(model) {
  if (model && Array.isArray(model.Modalities) && model.Modalities.length) return model.Modalities
  return model && model.Modality ? [model.Modality] : ['chat']
}

export function modalityLabel(name) {
  return t(modalityLabels[name] || 'modalities.chat')
}

export function modalityIcon(name) {
  const label = modalityLabel(name)
  const wrap = el('span', 'modality-icon modality-' + name)
  wrap.title = label
  wrap.setAttribute('role', 'img')
  wrap.setAttribute('aria-label', label)
  wrap.innerHTML = '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" stroke-linejoin="miter" aria-hidden="true">' + (modalityPaths[name] || modalityPaths.chat) + '</svg>'
  return wrap
}

export function modalityIcons(modalities) {
  const wrap = el('div', 'modality-icons')
  for (const name of modalities) wrap.append(modalityIcon(name))
  return wrap
}

export function setAdminPools(list) { adminPools = list }

export let reloadProviders = () => {}

export function setReloadProviders(fn) { reloadProviders = fn }
