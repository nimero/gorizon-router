
export async function api(path, options) {
  const init = Object.assign({ credentials: 'same-origin' }, options || {})
  const method = String(init.method || 'GET').toUpperCase()
  if (!init.headers && (init.body || (method !== 'GET' && method !== 'HEAD'))) {
    init.headers = { 'Content-Type': 'application/json' }
  }
  if (!init.signal) init.signal = AbortSignal.timeout(30000)
  let response
  try {
    response = await fetch(path, init)
  } catch (error) {
    if (error && error.name === 'TimeoutError') return { ok: false, timeout: true }
    return { ok: false, network: true }
  }
  if (response.status === 401) {
    window.dispatchEvent(new CustomEvent('gorizon:unauthorized'))
    return { ok: false, unauthorized: true }
  }
  if (!response.ok) {
    let error = null
    try {
      const payload = await response.json()
      error = payload && payload.error ? payload.error : null
    } catch {
      // A failed response without a JSON body keeps the status only.
    }
    return { ok: false, status: response.status, error }
  }
  try {
    return { ok: true, data: await response.json() }
  } catch {
    return { ok: false, parse: true }
  }
}
