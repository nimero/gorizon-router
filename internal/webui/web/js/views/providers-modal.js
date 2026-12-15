import { t } from '../i18n.js'
import { el, formatDecimal } from '../utils.js'
import { api } from '../api.js'
import { openDrawer, closeDrawer, drawerForm, formField, makeInput, makeTextarea, makeSelect, makeCheckbox, smallButton, makeButton, armConfirm, showApiDrawerError, showDrawerError, showNotice } from '../ui.js'
import { compatPresets, balanceProbePresets, rotationOptions, poolOptions, modalityOrder, modelModalities, modalityIcon, modalityLabel, reloadProviders } from './providers-shared.js'

export const providerPresets = [
  { label: 'Anthropic', name: 'anthropic', type: 'anthropic', base: 'https://api.anthropic.com', auth: 'x-api-key' },
  { label: 'OpenAI', name: 'openai', type: 'openai', base: 'https://api.openai.com', auth: 'bearer' },
  { label: 'Gemini', name: 'gemini', type: 'custom', base: 'https://generativelanguage.googleapis.com/v1beta/openai', auth: 'bearer', compatPreset: 'gemini' },
  { label: 'Mistral', name: 'mistral', type: 'mistral', base: 'https://api.mistral.ai', auth: 'bearer', compatPreset: 'mistral' },
  { label: 'DeepSeek', name: 'deepseek', type: 'deepseek', base: 'https://api.deepseek.com', auth: 'bearer', compatPreset: 'deepseek' },
  { label: 'OpenRouter', name: 'openrouter', type: 'openrouter', base: 'https://openrouter.ai/api', auth: 'bearer', compatPreset: 'openrouter' },
  { label: 'OpenCode Go', name: 'opencode-go', type: 'opencode-go', base: 'https://opencode.ai/inference/go', auth: 'bearer', compatPreset: 'opencode-go' },
  { label: 'Groq', name: 'groq', type: 'groq', base: 'https://api.groq.com/openai', auth: 'bearer' },
  { label: 'Ollama', name: 'ollama', type: 'ollama', base: 'http://localhost:11434', auth: 'none' },
  { label: 'Custom', name: 'custom', type: 'custom', base: '', auth: 'bearer' },
]

export function defaultAuthForType(providerType) {
  if (providerType === 'anthropic') return 'x-api-key'
  if (providerType === 'gemini') return 'x-goog-api-key'
  if (providerType === 'ollama') return 'none'
  return 'bearer'
}

export function authOptions() {
  return [
    { value: 'bearer', label: t('providers.auth.bearer') },
    { value: 'x-api-key', label: t('providers.auth.x-api-key') },
    { value: 'x-goog-api-key', label: t('providers.auth.x-goog-api-key') },
    { value: 'none', label: t('providers.auth.none') },
  ]
}

const currencyCodes = ['USD', 'EUR', 'RUB', 'CNY', 'KZT']

function currencyOptions(current) {
  const value = String(current || '').trim().toUpperCase()
  const codes = currencyCodes.slice()
  if (value && !codes.includes(value)) codes.push(value)
  return [{ value: '', label: t('providers.currencyInherited') }]
    .concat(codes.map((code) => ({ value: code, label: code })))
}

function priceValue(value) {
  const number = Number(value)
  return Number.isFinite(number) ? number.toFixed(2) : '0.00'
}

function roundPrice(value) {
  const number = Number(value)
  return Number.isFinite(number) ? Math.max(0, Math.round(number * 100) / 100) : 0
}

export function openModelDrawer(provider, model) {
  const editing = !!model
  openDrawer(t(editing ? 'providers.editModel' : 'providers.createModel'), (body) => {
    const { form, actions, save } = drawerForm({ editing })
    const modelID = makeInput('text', model ? model.ModelID : '')
    const alias = makeInput('text', model ? model.Alias : '')
    const selectedModalities = new Set(modelModalities(model))
    const modalities = el('div', 'modality-grid')
    for (const name of modalityOrder) {
      const option = el('label', 'modality-option')
      const box = el('input')
      box.type = 'checkbox'
      box.value = name
      box.checked = selectedModalities.has(name)
      option.append(box, modalityIcon(name), el('span', 'modality-option-label', modalityLabel(name)))
      modalities.append(option)
    }
    const inputPrice = makeInput('number', priceValue(model ? model.InputPrice : 0))
    const outputPrice = makeInput('number', priceValue(model ? model.OutputPrice : 0))
    inputPrice.min = outputPrice.min = '0'
    inputPrice.step = outputPrice.step = '0.01'
    const currencyValue = model ? String(model.Currency || '').toUpperCase() : ''
    const currency = makeSelect(currencyOptions(currencyValue), currencyValue)
    currency.id = 'model-currency'
    const context = makeInput('number', model ? model.ContextLength : '')
    const enabled = makeCheckbox(t('providers.modelEnabled'), model ? model.Enabled : true)

    const route = (model && model.Upstream) || {}
    const order = makeInput('text', (route.Order || []).join(', '))
    const ignore = makeInput('text', (route.Ignore || []).join(', '))
    const quant = makeInput('text', (route.Quantizations || []).join(', '))
    order.placeholder = 'deepinfra, together'
    ignore.placeholder = 'azure'
    quant.placeholder = 'fp8, bf16'
    const fallbacks = makeSelect([
      { value: '', label: t('providers.upstreamDefault') },
      { value: 'true', label: t('providers.upstreamYes') },
      { value: 'false', label: t('providers.upstreamNo') },
    ], route.AllowFallbacks === true ? 'true' : route.AllowFallbacks === false ? 'false' : '')
    const sort = makeSelect([
      { value: '', label: t('providers.upstreamDefault') },
      { value: 'price', label: t('providers.upstreamSortPrice') },
      { value: 'throughput', label: t('providers.upstreamSortThroughput') },
      { value: 'latency', label: t('providers.upstreamSortLatency') },
    ], route.Sort || '')
    const extraBody = makeTextarea(route.ExtraBody ? JSON.stringify(route.ExtraBody) : '', '{"seed": 7}')
    const extraHeaders = makeTextarea(route.ExtraHeaders ? JSON.stringify(route.ExtraHeaders) : '', '{"X-Title": "gorizon"}')
    form.append(
      formField(t('providers.modelId'), modelID),
      formField(t('providers.modelAlias'), alias),
      formField(t('providers.modelModality'), modalities, true),
      formField(t('providers.modelInput'), inputPrice),
      formField(t('providers.modelOutput'), outputPrice),
      formField(t('providers.modelCurrency'), currency),
      formField(t('providers.modelContext'), context),
      enabled,
      el('h3', 'form-section-title', t('providers.upstreamTitle')),
      formField(t('providers.upstreamOrder'), order),
      formField(t('providers.upstreamIgnore'), ignore),
      formField(t('providers.upstreamQuant'), quant),
      formField(t('providers.upstreamFallbacks'), fallbacks),
      formField(t('providers.upstreamSort'), sort),
      formField(t('providers.upstreamExtraBody'), extraBody, true),
      formField(t('providers.upstreamExtraHeaders'), extraHeaders, true),
    )
    body.append(form)
    body.append(actions)
    save.addEventListener('click', async () => {
      const chosen = modalityOrder.filter((name) => {
        const box = modalities.querySelector('input[value="' + name + '"]')
        return box && box.checked
      })
      if (!chosen.length) {
        showDrawerError(t('providers.modalityRequired'))
        return
      }
      const splitList = (value) => value.split(',').map((item) => item.trim()).filter(Boolean)
      const parseObject = (value) => {
        const text = value.trim()
        if (!text) return undefined
        const parsed = JSON.parse(text)
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('not an object')
        return parsed
      }
      let extraBodyValue
      let extraHeadersValue
      try {
        extraBodyValue = parseObject(extraBody.value)
        extraHeadersValue = parseObject(extraHeaders.value)
      } catch {
        showDrawerError(t('providers.upstreamInvalidJson'))
        return
      }
      const upstream = {}
      const orderValue = splitList(order.value)
      const ignoreValue = splitList(ignore.value)
      const quantValue = splitList(quant.value)
      if (orderValue.length) upstream.order = orderValue
      if (ignoreValue.length) upstream.ignore = ignoreValue
      if (quantValue.length) upstream.quantizations = quantValue
      if (fallbacks.value) upstream.allow_fallbacks = fallbacks.value === 'true'
      if (sort.value) upstream.sort = sort.value
      if (extraBodyValue) upstream.extra_body = extraBodyValue
      if (extraHeadersValue) upstream.extra_headers = extraHeadersValue

      save.disabled = true
      const payload = {
        model_id: modelID.value.trim(),
        alias: alias.value.trim(),
        modality: chosen[0],
        modalities: chosen,
        input_price: roundPrice(inputPrice.value),
        output_price: roundPrice(outputPrice.value),
        currency: currency.value.trim().toUpperCase(),
        context_length: Number(context.value) || 0,
        enabled: enabled.input.checked,
        upstream,
      }
      const path = '/admin/providers/' + provider.ID + '/models' + (editing ? '/' + model.ID : '')
      const result = await api(path, { method: editing ? 'PUT' : 'POST', body: JSON.stringify(payload) })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      closeDrawer()
      reloadProviders()
      showNotice('providers', 'providers.modelSaved', false)
    })
  })
}

function hasConfig(text) {
  const value = String(text || '').trim()
  return value !== '' && value !== '{}' && value !== 'null'
}

function drawerFold(title, content, open) {
  const fold = el('details', 'fold drawer-fold')
  fold.open = open
  fold.append(el('summary', '', title), content)
  return fold
}

export function openProviderDrawer(provider) {
  const editing = !!provider
  let createdID = editing ? provider.ID : 0
  openDrawer(t(editing ? 'providers.editTitle' : 'providers.createTitle'), (body) => {
    const { form, actions, save } = drawerForm({ editing })
    const name = makeInput('text', provider ? provider.Name : '')
    const type = makeInput('text', provider ? provider.Type : 'custom')
    const base = makeInput('url', provider ? provider.BaseURL : '')
    const priceCurrencyValue = provider ? String(provider.PriceCurrency || '').toUpperCase() : ''
    const priceCurrency = makeSelect(currencyOptions(priceCurrencyValue), priceCurrencyValue)
    priceCurrency.id = 'provider-price-currency'
    const auth = makeSelect(authOptions(), provider && provider.AuthScheme ? provider.AuthScheme : defaultAuthForType(provider ? provider.Type : 'custom'))
    const protocol = makeSelect([
      { value: 'openai', label: 'OPENAI' },
      { value: 'anthropic', label: 'ANTHROPIC' },
    ], provider && provider.APIProtocol ? provider.APIProtocol : (provider && provider.Type === 'anthropic' ? 'anthropic' : 'openai'))
    const compat = makeTextarea(JSON.stringify(provider && provider.Compat ? provider.Compat : {}, null, 2))
    compat.rows = 8
    const compatPreset = makeSelect(
      [{ value: '', label: t('providers.compatNone') }].concat(
        compatPresets.map((preset) => ({ value: preset.id, label: preset.name }))
      ),
      ''
    )
    compatPreset.addEventListener('change', () => {
      const preset = compatPresets.find((item) => item.id === compatPreset.value)
      if (preset) compat.value = JSON.stringify(preset.config, null, 2)
    })
    const balanceProbe = makeTextarea(
      provider && provider.BalanceProbeJSON
        ? provider.BalanceProbeJSON
        : JSON.stringify(provider && provider.BalanceProbe ? provider.BalanceProbe : {}, null, 2)
    )
    balanceProbe.rows = 8
    balanceProbe.id = 'provider-balance-probe'
    const probePreset = makeSelect(
      [{ value: '', label: t('providers.balanceProbeNone') }].concat(
        balanceProbePresets.map((preset) => ({ value: preset.id, label: preset.name }))
      ),
      ''
    )
    probePreset.id = 'provider-balance-preset'
    probePreset.addEventListener('change', () => {
      const preset = balanceProbePresets.find((item) => item.id === probePreset.value)
      if (preset) balanceProbe.value = JSON.stringify(preset.config, null, 2)
    })
    const probeKeys = provider && provider.Keys ? provider.Keys : []
    const probeKey = makeSelect(
      probeKeys.length
        ? probeKeys.map((key) => ({ value: key.ID, label: key.Name }))
        : [{ value: 0, label: t('providers.balanceProbeNoKey') }],
      probeKeys.length ? probeKeys[0].ID : 0
    )
    probeKey.id = 'provider-balance-key'
    const probeResult = el('p', 'note')
    const testProbe = smallButton(t('providers.balanceProbeTest'), async () => {
      if (!createdID) {
        probeResult.textContent = t('providers.balanceProbeSaveFirst')
        probeResult.classList.add('error-state')
        return
      }
      let config = {}
      try {
        config = JSON.parse(balanceProbe.value || '{}')
        if (!config || typeof config !== 'object' || Array.isArray(config)) throw new Error('not an object')
      } catch {
        probeResult.textContent = t('providers.balanceProbeInvalid')
        probeResult.classList.add('error-state')
        return
      }
      const result = await api('/admin/providers/' + createdID + '/balance-probe/test', {
        method: 'POST',
        body: JSON.stringify({ key_id: Number(probeKey.value), config }),
      })
      probeResult.classList.remove('error-state')
      if (!result.ok) {
        let message = result.error && result.error.message ? result.error.message : t('common.failed')
        if (result.error && Array.isArray(result.error.keys) && result.error.keys.length) {
          message += ' [' + result.error.keys.join(', ') + ']'
        }
        probeResult.textContent = message
        probeResult.classList.add('error-state')
        return
      }
      probeResult.textContent = t('providers.balanceProbeResult', {
        balance: result.data.balance === null || result.data.balance === undefined ? '-' : formatDecimal(result.data.balance, 2),
        currency: result.data.currency || '',
      })
    })
    testProbe.id = 'provider-balance-test'
    testProbe.classList.remove('mini')
    testProbe.disabled = !editing || !probeKeys.length
    const rotation = makeSelect(rotationOptions(), provider ? provider.KeyRotation : 'round_robin')
    const pool = makeSelect(poolOptions(provider && provider.ProxyPoolID), provider && provider.ProxyPoolID ? provider.ProxyPoolID : 0)
    const kill = makeCheckbox(t('providers.killSwitch'), provider ? provider.KillSwitch : false)
    const enabled = makeCheckbox(t('providers.enabledLabel'), provider ? provider.Enabled : true)
    const autoSync = makeCheckbox(t('providers.autoSync'), provider ? provider.AutoSyncModels : true)
    const supportsResponses = makeCheckbox(t('providers.supportsResponses'), provider ? provider.SupportsResponses : false)
    const priority = makeInput('number', provider ? provider.Priority || 0 : 0)
    priority.min = '0'
    priority.max = '1000'
    type.addEventListener('change', () => {
      if (!editing) supportsResponses.input.checked = type.value.trim() === 'openai'
    })
    const checks = el('div', 'check-row wide')
    checks.append(enabled, autoSync, supportsResponses, kill)
    form.append(
      formField(t('providers.name'), name),
      formField(t('providers.type'), type),
      formField(t('providers.baseUrl'), base, true),
      formField(t('providers.authScheme'), auth),
      formField(t('providers.apiProtocol'), protocol),
      formField(t('providers.priceCurrency'), priceCurrency),
      formField(t('providers.rotationLabel'), rotation),
      formField(t('providers.priority'), priority),
      formField(t('providers.proxyPool'), pool),
      checks,
    )

    let keys = null
    if (!editing) {
      const presets = el('div', 'preset-grid')
      for (const preset of providerPresets) {
        presets.append(smallButton(preset.label, () => {
          name.value = preset.name
          type.value = preset.type
          base.value = preset.base
          auth.value = preset.auth
          protocol.value = preset.type === 'anthropic' ? 'anthropic' : 'openai'
          supportsResponses.input.checked = preset.type === 'openai'
          if (preset.compatPreset) {
            const selected = compatPresets.find((item) => item.id === preset.compatPreset)
            if (selected) compat.value = JSON.stringify(selected.config, null, 2)
          }
        }))
      }
      body.append(el('h2', 'note', t('providers.presets')), presets)
      keys = el('textarea')
      keys.id = 'provider-keys-input'
      keys.value = ''
      keys.rows = 4
      keys.hidden = true
      keys.setAttribute('autocomplete', 'off')
      keys.setAttribute('spellcheck', 'false')
      const showKeys = smallButton(t('common.show'), () => {
        keys.hidden = !keys.hidden
        showKeys.textContent = t(keys.hidden ? 'common.show' : 'common.hide')
        showKeys.setAttribute('aria-expanded', String(!keys.hidden))
        if (!keys.hidden) keys.focus()
      })
      showKeys.setAttribute('aria-controls', keys.id)
      showKeys.setAttribute('aria-expanded', 'false')
      const keysField = el('div', 'form-field wide')
      const keysLabel = el('label', '', t('providers.apiKeys'))
      keysLabel.htmlFor = keys.id
      keysField.append(keysLabel, showKeys, keys)
      form.append(keysField)
    }
    body.append(form)

    const compatGrid = el('div', 'form-grid')
    compatGrid.append(
      formField(t('providers.compatPreset'), compatPreset),
      formField(t('providers.compat'), compat, true),
    )
    body.append(drawerFold(t('providers.compatSection'), compatGrid, hasConfig(compat.value)))

    const probeKeyRow = el('div', 'field-with-action wide')
    probeKeyRow.append(formField(t('providers.balanceProbeKey'), probeKey), testProbe)
    const probeGrid = el('div', 'form-grid')
    probeGrid.append(
      formField(t('providers.balanceProbePreset'), probePreset),
      formField(t('providers.balanceProbe'), balanceProbe, true),
      probeKeyRow,
      probeResult,
    )
    probeResult.classList.add('wide')
    body.append(drawerFold(t('providers.balanceSection'), probeGrid, hasConfig(balanceProbe.value)))

    let remove = null
    if (editing) {
      remove = makeButton(t('providers.deleteProvider'), { variant: 'danger' })
      armConfirm(remove, { labelKey: 'providers.deleteProvider', confirmKey: 'common.confirmDelete' })
      remove.addEventListener('click', async () => {
        const result = await api('/admin/providers/' + createdID, { method: 'DELETE' })
        if (!result.ok) {
          showApiDrawerError(result)
          return
        }
        closeDrawer()
        reloadProviders()
        showNotice('providers', 'common.deleted', false)
      })
    }
    if (remove) actions.append(remove)
    body.append(actions)

    let retryOnly = false
    const createKeys = async (lines) => {
      const failed = []
      for (let i = 0; i < lines.length; i++) {
        const keyResult = await api('/admin/providers/' + createdID + '/keys', {
          method: 'POST',
          body: JSON.stringify({ name: 'key ' + (i + 1), api_key: lines[i], weight: 1 }),
        })
        if (!keyResult.ok) failed.push(i + 1)
      }
      return failed
    }
    const retryKeys = async () => {
      save.disabled = true
      const lines = keys.value.split('\n').map((line) => line.trim()).filter(Boolean)
      const failed = await createKeys(lines)
      if (failed.length) {
        keys.value = failed.map((line) => lines[line - 1]).join('\n')
        showDrawerError(t('providers.keysFailed', { count: failed.length, lines: failed.join(', ') }))
        save.disabled = false
        return
      }
      closeDrawer()
      reloadProviders()
      showNotice('providers', 'providers.providerSaved', false)
    }

    save.addEventListener('click', async () => {
      if (retryOnly) {
        await retryKeys()
        return
      }
      if (kill.input.checked && !Number(pool.value)) {
        showDrawerError(t('providers.killSwitchNeedsPool'))
        return
      }
      let compatValue = {}
      if (compat.value.trim()) {
        try {
          compatValue = JSON.parse(compat.value)
        } catch {
          showDrawerError(t('providers.compatInvalid'))
          return
        }
      }
      let balanceProbeValue = {}
      if (balanceProbe.value.trim()) {
        try {
          balanceProbeValue = JSON.parse(balanceProbe.value)
          if (!balanceProbeValue || typeof balanceProbeValue !== 'object' || Array.isArray(balanceProbeValue)) {
            throw new Error('not an object')
          }
        } catch {
          showDrawerError(t('providers.balanceProbeInvalid'))
          return
        }
      }
      save.disabled = true
      const payload = {
        name: name.value.trim(),
        type: type.value.trim(),
        base_url: base.value.trim(),
        price_currency: priceCurrency.value.trim().toUpperCase(),
        auth_scheme: auth.value,
        api_protocol: protocol.value,
        compat: compatValue,
        balance_probe: balanceProbeValue,
        key_rotation: rotation.value,
        proxy_pool_id: Number(pool.value) || null,
        kill_switch: kill.input.checked,
        enabled: enabled.input.checked,
        auto_sync_models: autoSync.input.checked,
        supports_responses: supportsResponses.input.checked,
        priority: Math.max(0, Math.min(1000, Number(priority.value) || 0)),
      }
      if (!createdID) {
        const result = await api('/admin/providers', { method: 'POST', body: JSON.stringify(payload) })
        if (!result.ok) {
          showApiDrawerError(result)
          save.disabled = false
          return
        }
        createdID = result.data.id
        const lines = keys.value.split('\n').map((line) => line.trim()).filter(Boolean)
        const failed = await createKeys(lines)
        reloadProviders()
        if (failed.length) {
          keys.value = failed.map((line) => lines[line - 1]).join('\n')
          retryOnly = true
          save.textContent = t('common.retryKeys')
          showDrawerError(t('providers.keysFailed', { count: failed.length, lines: failed.join(', ') }))
          save.disabled = false
          return
        }
        closeDrawer()
        showNotice('providers', 'providers.providerSaved', false)
        return
      }
      const result = await api('/admin/providers/' + createdID, { method: 'PUT', body: JSON.stringify(payload) })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      closeDrawer()
      reloadProviders()
      showNotice('providers', 'providers.providerSaved', false)
    })
  })
}