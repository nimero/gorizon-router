import { t } from '../i18n.js'
import { el, badge, chip } from '../utils.js'
import { api } from '../api.js'
import { adminProviders, setAdminProviders, sectionData, sectionMatchers, sectionRenderers } from '../state.js'
import { refreshSection, showSectionLoadError, renderStoredSection, openDrawer, closeDrawer, drawerForm, formField, makeInput, makeSelect, showApiDrawerError, actionMenu, showApiNotice, showNotice, showDrawerError, makeButton } from '../ui.js'

export function matchCombos(combo, term) {
  const parts = [combo.Name, String(combo.Strategy || '')]
  for (const target of combo.Targets || []) parts.push(target.Model)
  return parts.join(' ').toLowerCase().includes(term)
}

export const loadCombos = () => refreshSection('combos', fetchCombos)

async function fetchCombos() {
  const [combosResult, providersResult] = await Promise.all([
    api('/admin/combos'),
    api('/admin/providers'),
  ])
  if (!combosResult.ok) {
    if (!combosResult.unauthorized) showSectionLoadError('combos')
    return
  }
  if (providersResult.ok) setAdminProviders(providersResult.data.data || [])
  sectionData.combos = combosResult.data.data || []
  sectionRenderers.combos = renderCombo
  sectionMatchers.combos = matchCombos
  renderStoredSection('combos')
}

export function comboStrategy(strategy) {
  const key = 'combos.strategy.' + strategy
  const label = t(key)
  return label === key ? String(strategy || '').toUpperCase() : label
}

export function renderCombo(combo) {
  const card = el('article', 'panel')
  const head = el('header', 'panel-head')
  const titleBlock = el('div')
  const title = el('h2', 'provider-name')
  title.append(el('span', '', combo.Name))
  title.append(badge(comboStrategy(combo.Strategy), 'status-warn'))
  const targets = combo.Targets || []
  titleBlock.append(title, el('p', 'note mono', t('combos.targets', { count: targets.length })))

  const chips = el('div', 'chips mono')
  if (combo.Config && combo.Config.context_threshold) {
    chips.append(chip(t('combos.context', { value: combo.Config.context_threshold })))
  }
  if (combo.Config && combo.Config.long_context_model) {
    chips.append(chip(t('combos.long', { value: combo.Config.long_context_model })))
  }
  if (combo.Config && combo.Config.image_model) {
    chips.append(chip(t('combos.image', { value: combo.Config.image_model })))
  }
  chips.append(actionMenu([
    { label: t('common.edit'), action: () => openComboDrawer(combo) },
    {
      label: t('common.delete'),
      confirmLabel: t('common.confirmDelete'),
      danger: true,
      action: async () => {
        const result = await api('/admin/combos/' + combo.ID, { method: 'DELETE' })
        if (!result.ok) {
          showApiNotice('combos', result)
          return
        }
        showNotice('combos', 'common.deleted', false)
        loadCombos()
      },
    },
  ]))
  head.append(titleBlock, chips)
  card.append(head)

  if (!targets.length) {
    card.append(el('p', 'empty', t('combos.noTargets')))
    return card
  }
  const pipeline = el('ol', 'pipeline')
  targets.forEach((target, index) => {
    const step = el('li', 'pipeline-step')
    const modelCell = el('span', 'pipeline-model mono')
    const provider = target.ProviderID ? adminProviders.find((item) => Number(item.ID) === Number(target.ProviderID)) : null
    if (provider) modelCell.append(el('span', 'pipeline-provider', provider.Name))
    modelCell.append(document.createTextNode(target.Model))
    step.append(
      el('span', 'pipeline-index mono', String(index + 1).padStart(2, '0')),
      modelCell,
    )
    if (combo.Strategy === 'weighted_round_robin') step.append(el('span', 'note mono', t('combos.weight', { value: target.Weight })))
    if (target.TimeoutSeconds || target.Retries) {
      step.append(el('span', 'note mono', t('combos.stepLimits', { timeout: target.TimeoutSeconds || '-', retries: target.Retries || '-' })))
    }
    pipeline.append(step)
  })
  card.append(pipeline)
  return card
}

export function modelPublicName(model) {
  return model.Alias || model.ModelID
}

export function modelsForProvider(providerID) {
  const provider = adminProviders.find((item) => Number(item.ID) === Number(providerID))
  return provider ? (provider.Models || []) : []
}

export function providerForModel(modelName) {
  for (const provider of adminProviders) {
    for (const model of provider.Models || []) {
      if (modelPublicName(model) === modelName) return provider.ID
    }
  }
  return adminProviders.length ? adminProviders[0].ID : 0
}

export function openComboDrawer(combo) {
  const editing = !!combo
  const steps = (combo && combo.Targets ? combo.Targets : []).map((target) => ({
    providerID: target.ProviderID || providerForModel(target.Model),
    model: target.Model,
    weight: target.Weight || 1,
    timeout: target.TimeoutSeconds || 0,
    retries: target.Retries || 0,
  }))
  if (!steps.length && adminProviders.length) {
    const provider = adminProviders[0]
    const model = (provider.Models || [])[0]
    steps.push({ providerID: provider.ID, model: model ? modelPublicName(model) : '', weight: 1, timeout: 0, retries: 0 })
  }
  openDrawer(t(editing ? 'combos.editTitle' : 'combos.createTitle'), (body) => {
    const { form, actions, save } = drawerForm({ editing })
    const name = makeInput('text', combo ? combo.Name : '')
    const strategy = makeSelect([
      { value: 'fallback', label: t('combos.strategy.fallback') },
      { value: 'weighted_round_robin', label: t('combos.strategy.weighted_round_robin') },
      { value: 'least_latency', label: t('combos.strategy.least_latency') },
      { value: 'cheapest_first', label: t('combos.strategy.cheapest_first') },
      { value: 'conditional', label: t('combos.strategy.conditional') },
    ], combo ? combo.Strategy : 'fallback')
    form.append(formField(t('combos.name'), name), formField(t('combos.strategyLabel'), strategy))
    body.append(form)

    const stepsTitle = el('h2', 'note', t('combos.steps'))
    const stepsBox = el('div', 'combo-steps')
    const addStep = makeButton(t('combos.addStep'))
    addStep.classList.add('combo-add')
    addStep.addEventListener('click', () => {
      const provider = adminProviders[0]
      const model = provider ? (provider.Models || [])[0] : null
      steps.push({ providerID: provider ? provider.ID : 0, model: model ? modelPublicName(model) : '', weight: 1, timeout: 0, retries: 0 })
      renderSteps()
    })
    body.append(stepsTitle, stepsBox, addStep)

    const failoverBox = el('div', 'form-grid')
    const firstByte = makeInput('number', combo && combo.Config && combo.Config.first_byte_seconds ? combo.Config.first_byte_seconds : '', t('combos.defaultValue'))
    const retries = makeInput('number', combo && combo.Config && combo.Config.retries ? combo.Config.retries : '', t('combos.defaultValue'))
    firstByte.min = '0'
    firstByte.max = '600'
    retries.min = '0'
    retries.max = '5'
    failoverBox.append(
      formField(t('combos.firstByte'), firstByte),
      formField(t('combos.retries'), retries),
    )
    body.append(failoverBox)

    const configBox = el('div', 'form-grid')
    const threshold = makeInput('number', combo && combo.Config ? combo.Config.context_threshold : '')
    const longContext = makeSelect([], combo && combo.Config ? combo.Config.long_context_model : '')
    const imageModel = makeSelect([], combo && combo.Config ? combo.Config.image_model : '')
    configBox.append(
      formField(t('combos.contextThreshold'), threshold),
      formField(t('combos.longContextModel'), longContext),
      formField(t('combos.imageModel'), imageModel),
    )
    body.append(configBox)

    function refreshConditionOptions() {
      const options = [{ value: '', label: t('common.none') }]
      for (const step of steps) {
        if (step.model) options.push({ value: step.model, label: step.model })
      }
      const longValue = longContext.value || (combo && combo.Config ? combo.Config.long_context_model : '')
      const imageValue = imageModel.value || (combo && combo.Config ? combo.Config.image_model : '')
      const pick = (candidate) => (options.some((option) => option.value === candidate) ? candidate : '')
      longContext.setOptions(options, pick(longValue))
      imageModel.setOptions(options, pick(imageValue))
    }

    function renderSteps() {
      stepsBox.textContent = ''
      steps.forEach((step, index) => {
        const weighted = strategy.value === 'weighted_round_robin'
        const wrapper = el('div', weighted ? 'combo-step weighted' : 'combo-step')
        const indexNode = el('div', 'step-index', String(index + 1).padStart(2, '0'))
        const providerSelect = makeSelect(adminProviders.map((provider) => ({ value: provider.ID, label: provider.Name })), step.providerID)
        providerSelect.setAttribute('aria-label', t('combos.provider'))
        providerSelect.classList.add('step-provider')
        const models = modelsForProvider(step.providerID)
        const modelOptions = models.map((model) => ({ value: modelPublicName(model), label: modelPublicName(model) }))
        if (step.model && !modelOptions.some((option) => option.value === step.model)) {
          modelOptions.unshift({ value: step.model, label: step.model })
        }
        const modelSelect = makeSelect(modelOptions, step.model)
        modelSelect.setAttribute('aria-label', t('combos.model'))
        modelSelect.classList.add('step-model')
        const weight = makeInput('number', step.weight, '1')
        weight.min = '1'
        weight.setAttribute('aria-label', t('combos.weightLabel'))
        weight.classList.add('step-weight')
        providerSelect.addEventListener('change', () => {
          step.providerID = Number(providerSelect.value)
          const first = modelsForProvider(step.providerID)[0]
          step.model = first ? modelPublicName(first) : ''
          renderSteps()
        })
        modelSelect.addEventListener('change', () => {
          step.model = modelSelect.value
          refreshConditionOptions()
        })
        weight.addEventListener('input', () => { step.weight = Number(weight.value) || 1 })
        const actions = actionMenu([
          {
            label: t('combos.moveUp'),
            disabled: index === 0,
            action: () => {
              const previous = steps[index - 1]
              steps[index - 1] = steps[index]
              steps[index] = previous
              renderSteps()
            },
          },
          {
            label: t('combos.moveDown'),
            disabled: index === steps.length - 1,
            action: () => {
              const next = steps[index + 1]
              steps[index + 1] = steps[index]
              steps[index] = next
              renderSteps()
            },
          },
          {
            label: t('combos.removeStep'),
            danger: true,
            action: () => {
              steps.splice(index, 1)
              renderSteps()
            },
          },
        ])
        actions.classList.add('step-actions')
        wrapper.append(indexNode, providerSelect, modelSelect)
        if (weighted) wrapper.append(weight)
        wrapper.append(actions)
        const limits = el('div', 'step-limits')
        const stepTimeout = makeInput('number', step.timeout || '', t('combos.defaultValue'))
        const stepRetries = makeInput('number', step.retries || '', t('combos.defaultValue'))
        stepTimeout.min = '0'
        stepTimeout.max = '600'
        stepRetries.min = '0'
        stepRetries.max = '5'
        stepTimeout.addEventListener('input', () => { step.timeout = Number(stepTimeout.value) || 0 })
        stepRetries.addEventListener('input', () => { step.retries = Number(stepRetries.value) || 0 })
        limits.append(
          formField(t('combos.stepTimeout'), stepTimeout),
          formField(t('combos.retries'), stepRetries),
        )
        const group = el('div', 'combo-step-group')
        group.append(wrapper, limits)
        stepsBox.append(group)
      })
      refreshConditionOptions()
    }

    strategy.addEventListener('change', () => {
      configBox.hidden = strategy.value !== 'conditional'
      renderSteps()
    })
    configBox.hidden = strategy.value !== 'conditional'
    renderSteps()

    body.append(actions)

    save.addEventListener('click', async () => {
      const targets = steps
        .filter((step) => step.model)
        .map((step) => ({
          model: step.model,
          provider_id: Number(step.providerID) || 0,
          weight: Number(step.weight) || 1,
          timeout_seconds: Number(step.timeout) || 0,
          retries: Number(step.retries) || 0,
        }))
      if (!targets.length) {
        showDrawerError(t('combos.needStep'))
        return
      }
      save.disabled = true
      const payload = {
        name: name.value.trim(),
        strategy: strategy.value,
        targets,
        config: {
          first_byte_seconds: Number(firstByte.value) || 0,
          retries: Number(retries.value) || 0,
          ...(strategy.value === 'conditional' ? {
            context_threshold: Number(threshold.value) || 0,
            long_context_model: longContext.value,
            image_model: imageModel.value,
          } : {}),
        },
      }
      const result = await api('/admin/combos' + (editing ? '/' + combo.ID : ''), {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify(payload),
      })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      closeDrawer()
      showNotice('combos', 'common.saved', false)
      loadCombos()
    })
  })
}
