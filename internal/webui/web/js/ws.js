import { t } from './i18n.js'
import { $ } from './utils.js'

export let stream = null

export let streamLive = false

export function setStreamState(live) {
  streamLive = live
  $('stream-state').textContent = live ? t('top.live') : t('top.offline')
  $('stream-state').classList.toggle('live', live)
}

export function startStream() {
  if (stream) return
  stream = new EventSource('/admin/logs/stream', { withCredentials: true })
  stream.onopen = () => {
    setStreamState(true)
    window.dispatchEvent(new CustomEvent('gorizon:stream-open'))
  }
  stream.onerror = () => {
    setStreamState(false)
    if (stream && stream.readyState === EventSource.CLOSED) stream = null
  }
  stream.onmessage = (event) => {
    try {
      window.dispatchEvent(new CustomEvent('gorizon:stream-event', { detail: JSON.parse(event.data) }))
    } catch {
      // The hub only sends JSON; ignore a partial frame instead of breaking the stream.
    }
  }
}

export function stopStream() {
  if (!stream) return
  stream.close()
  stream = null
}
