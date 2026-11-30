// Parent-only model management. No API secret is returned or stored in the browser.
(() => {
  const node = id => document.getElementById(id);
  const endpoint = '/api/v1/admin/llm';
  const state = {profiles: [], presets: [], active: 0, loaded: false, configError: false, editing: null, snapshot: '', busy: false, configVersion: 0, usageVersion: 0, usageData: null, trendMetric: 'calls', trendModel: '', rankMetric: 'tokens', selectedDay: '', catalogProvider: '', catalogModels: [], profileModels: {}, modelLoading: {}, modelErrors: {}, openModelMenu: null, serviceQuery: '', serviceProvider: '', balances: {}, chat: new Map(), chatProfile: null, channelProbes: new Map(), logVersion: 0, logPage: 1};
  const usageDetails = {dimension:'model', page:1};
  const availability = {data:null, filter:'all', page:1};
  const detailPageSize = 10;
  let chatRequest = null;
  const purposeNames = {math_generate:'智能出题',homework_parse:'作业解析',story_generate:'故事创作',textbook_draft:'教材整理',poem_check:'古诗练习',ai_chat:'AI 老师',chat:'AI 老师',voice_chat:'语音问答',math:'智能出题',math_quiz:'智能出题',homework:'作业解析',parse_homework:'作业解析',story:'故事创作',textbook:'教材整理',textbook_lesson:'教材整理',poem:'古诗练习',english_shadowing:'英语跟读',connection_test:'连通性测试',test:'连通性测试',admin_chat:'家长试聊',weather_summary:'天气问答'};
  const number = value => Number(value || 0).toLocaleString('zh-CN');
  const profileName = id => state.profiles.find(profile => Number(profile.id) === Number(id))?.name || `${state.loaded ? '已删除渠道' : '渠道'} #${id}`;
  const preset = provider => state.presets.find(item => item.provider === provider);
  const safeLink = (url, label) => {
    try { const parsed = new URL(url); if (parsed.protocol !== 'https:') return ''; return `<a href="${esc(parsed.href)}" target="_blank" rel="noopener noreferrer">${esc(label)}</a>`; } catch (_) {return '';}
  };
  function feedback(id, message, error = false, html = '') {
    const el = node(id); el.classList.remove('hidden');
    el.classList.toggle('llm-error', error); el.textContent = message;
    if (html) el.insertAdjacentHTML('beforeend', html);
  }
  function showRetry(id, message, kind) {
    const el = node(id); el.innerHTML = `<div class="load-error" role="status"><p>${esc(message)}</p><button type="button" class="btn sm" data-llm-retry="${kind}">重试</button></div>`;
  }
  function balanceValue() {
    return {balance_url:node('llmBalanceURL').value.trim(),balance_total_path:node('llmBalanceTotalPath').value.trim(),balance_used_path:node('llmBalanceUsedPath').value.trim(),balance_remaining_path:node('llmBalanceRemainingPath').value.trim(),balance_unit:node('llmBalanceUnit').value.trim()};
  }
  function formValue() {
    return JSON.stringify({name:node('llmName').value,provider:node('llmProvider').value,base_url:node('llmBaseURL').value,model:node('llmModel').value,api_key:node('llmKey').value,...balanceValue()});
  }
  function updateBalanceVisibility() {
    node('llmCustomBalance').classList.toggle('hidden', node('llmProvider').value !== 'custom');
  }
  function resetModelDiscovery() {
    node('llmModelOptions').innerHTML = '';
    node('llmModelsStatus').textContent = 'OpenAI 兼容接口可读取 /models，手动输入仍然可用';
  }
  function isDirty() { return !node('llmEditor').classList.contains('hidden') && formValue() !== state.snapshot; }
  function discardConfirmed() { return !isDirty() || window.confirm('当前模型配置尚未保存，放弃这次修改吗？'); }
  function closeEditor() {
    node('llmEditor').close();
    node('llmEditor').classList.add('hidden'); node('llmKey').value = ''; state.editing = null; state.snapshot = ''; resetModelDiscovery();
  }
  function applyPreset() {
    const selected = preset(node('llmProvider').value);
    if (!selected) return;
    node('llmBaseURL').value = selected.base_url || ''; node('llmModel').value = selected.model || '';
    node('llmName').value = selected.name || '';
    ['llmBalanceURL','llmBalanceTotalPath','llmBalanceUsedPath','llmBalanceRemainingPath','llmBalanceUnit'].forEach(id => {node(id).value = '';});
    node('llmKey').value = ''; resetModelDiscovery(); updateBalanceVisibility(); updateProviderNote();
  }
  function updateProviderNote() {
    const selected = preset(node('llmProvider').value);
    node('llmProviderNote').textContent = selected?.balance_note || '账户余额和免费额度请以该平台控制台为准。';
  }
  function openEditor(profile) {
    if (state.busy || !discardConfirmed()) return;
    node('llmActionStatus').classList.add('hidden');
    state.editing = profile ? Number(profile.id) : null;
    node('llmEditorHeading').textContent = profile ? '编辑渠道' : '新增渠道';
    node('llmProvider').innerHTML = state.presets.map(item => `<option value="${esc(item.provider)}">${esc(item.name)}</option>`).join('');
    node('llmProvider').value = profile?.provider || state.presets[0]?.provider || 'deepseek';
    node('llmProvider').disabled = profile?.id === 0;
    if (profile) {
      node('llmName').value = profile.name || ''; node('llmBaseURL').value = profile.base_url || ''; node('llmModel').value = profile.model || ''; node('llmKey').value = '';
      node('llmBalanceURL').value = profile.balance_url || ''; node('llmBalanceTotalPath').value = profile.balance_total_path || ''; node('llmBalanceUsedPath').value = profile.balance_used_path || ''; node('llmBalanceRemainingPath').value = profile.balance_remaining_path || ''; node('llmBalanceUnit').value = profile.balance_unit || '';
      updateBalanceVisibility(); updateProviderNote();
    } else applyPreset();
    resetModelDiscovery();
    node('llmKey').required = !profile?.api_key_set;
    node('llmKeyHint').textContent = profile?.api_key_set ? '已保存密钥。留空保留原密钥；更换平台或服务地址时请重新输入。' : '请输入该平台的密钥；保存后不会在页面回显。';
    node('llmSaveStatus').textContent = ''; node('llmEditor').classList.remove('hidden');
    state.snapshot = formValue();
    node('llmEditor').showModal();
    node('llmName').focus({preventScroll:true});
  }
  function catalogProfile(provider) {
    const candidates = state.profiles.filter(profile => profile.provider === provider && profile.api_key_set);
    return candidates.find(profile => Number(profile.id) === state.active) || candidates[0] || null;
  }
  function renderCatalog() {
    node('llmCatalogGrid').innerHTML = state.presets.map(item => {
      const profile = catalogProfile(item.provider), active = profile && Number(profile.id) === state.active, selected = state.catalogProvider === item.provider;
      const detail = profile ? (profile.model || '未设置模型') : '未配置';
      return `<button type="button" class="llm-catalog-item${active ? ' active' : ''}${selected ? ' selected' : ''}" data-catalog-provider="${esc(item.provider)}"><strong>${esc(item.name)}</strong><span>${esc(detail)}${active ? ' · 当前' : ''}</span></button>`;
    }).join('');
  }
  function openCatalogBrowser() {
    if (state.busy || !state.loaded || state.configError) return;
    renderCatalog();
    node('llmCatalogTitle').textContent = '浏览厂商模型';
    if (!state.catalogProvider) {node('llmCatalogDetail').classList.add('hidden'); node('llmCatalogStatus').textContent = ''; node('llmCatalogModels').innerHTML = '';}
    node('llmCatalogBrowser').classList.remove('hidden');
    node('llmCatalogClose').focus();
  }
  function openCatalog(provider) {
    if (state.busy || !preset(provider)) return;
    const item = preset(provider), profile = catalogProfile(provider);
    state.catalogProvider = provider;
    node('llmCatalogTitle').textContent = `${item.name} · 模型列表`;
    node('llmCatalogBase').value = profile?.base_url || item.base_url || '';
    node('llmCatalogBase').readOnly = provider !== 'custom';
    node('llmCatalogKeyLabel').classList.toggle('hidden', Boolean(profile?.api_key_set));
    node('llmCatalogKey').value = '';
    node('llmCatalogHint').textContent = profile ? `将复用「${profile.name}」的已保存密钥` : 'Key 仅用于本次读取，不会自动保存';
    node('llmCatalogStatus').textContent = '';
    node('llmCatalogManualModel').value = profile?.model || '';
    state.catalogModels = [];
    node('llmCatalogModels').innerHTML = '';
    node('llmCatalogDetail').classList.remove('hidden');
    node('llmCatalogBrowser').classList.remove('hidden');
    renderCatalog();
  }
  function closeCatalog() {
    node('llmCatalogBrowser').classList.add('hidden'); node('llmCatalogDetail').classList.add('hidden'); state.catalogProvider = '';
  }
  function modelLabel(provider, model, profileId) {
    const deepseek = {'deepseek-flash':'DeepSeek-V4.1-Flash-1017','deepseek-v4-pro':'DeepSeek-V4-Pro-0813'};
    const profile = profileId == null ? state.profiles.find(item => item.provider === provider) : state.profiles.find(item => Number(item.id) === Number(profileId));
    const inline = profile ? state.profileModels[profile.id]?.find(item => item.id === model)?.name : '';
    const upstream = inline || state.catalogModels.find(item => item.id === model)?.name;
    return upstream || (provider === 'deepseek' ? deepseek[model] : '') || model;
  }
  function renderCatalogModels() {
    const profile = catalogProfile(state.catalogProvider);
    node('llmCatalogModels').innerHTML = state.catalogModels.map(model => {
      const current = profile?.model === model.id;
      const meta = [model.context_window ? `上下文 ${number(model.context_window)}` : '', model.max_output_tokens ? `最大输出 ${number(model.max_output_tokens)}` : ''].filter(Boolean).join(' · ');
      return `<div class="llm-catalog-model${current ? ' current' : ''}"><div><strong>${esc(modelLabel(state.catalogProvider, model.id))}</strong><code>${esc(model.id)}</code>${meta ? `<small class="muted">${esc(meta)}</small>` : ''}</div><button type="button" class="btn sm${current ? '' : ' primary'}" data-catalog-use="${esc(model.id)}" ${current ? 'disabled' : ''}>${current ? '当前模型' : profile ? '切换到此模型' : '配置并使用'}</button></div>`;
    }).join('');
  }
  async function fetchCatalogModels() {
    if (state.busy) return;
    const provider = state.catalogProvider, profile = catalogProfile(provider);
    const baseURL = node('llmCatalogBase').value.trim(), apiKey = node('llmCatalogKey').value.trim();
    if (!baseURL) {node('llmCatalogStatus').textContent = '请先填写服务地址'; return;}
    const changedCredential = profile && (provider !== profile.provider || baseURL.replace(/\/$/,'') !== profile.base_url.replace(/\/$/,''));
    if (!apiKey && (!profile || changedCredential)) {node('llmCatalogStatus').textContent = '请先输入该厂商的 API Key'; node('llmCatalogKeyLabel').classList.remove('hidden'); return;}
    state.busy = true; node('llmCatalogFetch').disabled = true; node('llmCatalogStatus').textContent = '正在读取模型列表…';
    try {
      const data = await api(`${endpoint}/models`, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({profile_id:profile?.id ?? null,provider,base_url:baseURL,api_key:apiKey})});
      if (state.catalogProvider !== provider || node('llmCatalogBase').value.trim() !== baseURL) {node('llmCatalogStatus').textContent = '服务配置已变化，本次结果未应用'; return;}
      const items = data.items || [];
      state.catalogModels = Array.isArray(data.models) && data.models.length ? data.models : items.map(id => ({id}));
      if (profile?.model && !state.catalogModels.some(model => model.id === profile.model)) state.catalogModels.push({id:profile.model});
      state.catalogModels.sort((a,b) => a.id.localeCompare(b.id));
      renderCatalogModels();
      node('llmCatalogStatus').textContent = `平台返回 ${items.length} 个模型。产品名与 API 名称分别展示；当前保存但未出现在平台列表中的模型也会保留。`;
    } catch (error) {node('llmCatalogStatus').textContent = `获取失败：${error.message}。该平台可能未实现 /models，可在配置中手动填写模型。`;}
    finally {state.busy = false; node('llmCatalogFetch').disabled = false;}
  }
  async function useCatalogModel(model) {
    if (!model || state.busy) return;
    const provider = state.catalogProvider, baseURL = node('llmCatalogBase').value.trim(), profile = catalogProfile(provider);
    if (profile) {
      state.busy = true; node('llmCatalogStatus').textContent = `正在切换到 ${model}…`;
      try {
        await persistProfileModel(profile, model);
        renderCatalogModels();
        node('llmCatalogManualModel').value = model;
        node('llmCatalogStatus').textContent = `已切换到 ${model}，Provider 地址与密钥均未改变`;
        await loadOverview();
      } catch (error) {node('llmCatalogStatus').textContent = `切换失败：${error.message}`;}
      finally {state.busy = false; renderProfiles();}
      return;
    }
    if (!discardConfirmed()) return;
    closeEditor();
    closeCatalog();
    openEditor(null);
    node('llmProvider').value = provider; applyPreset();
    node('llmBaseURL').value = baseURL; node('llmModel').value = model;
    node('llmName').value = `${preset(provider)?.name || provider} · ${model}`.slice(0,80);
    node('llmKey').required = true; state.snapshot = formValue();
    node('llmKey').focus({preventScroll:true});
  }
  function profileModels(profile) {
    const models = [...(state.profileModels[profile.id] || [])];
    if (profile.model && !models.some(model => model.id === profile.model)) models.push({id:profile.model});
    return models.sort((a,b) => a.id.localeCompare(b.id));
  }
  function renderProfileModelOptions(id) {
    const profile = state.profiles.find(item => Number(item.id) === Number(id));
    const menu = node('llmProfiles').querySelector(`[data-llm-model-menu="${Number(id)}"]`);
    if (!profile || !menu) return;
    const query = menu.querySelector('[data-llm-model-search]').value.trim().toLowerCase();
    const models = profileModels(profile).filter(model => !query || model.id.toLowerCase().includes(query) || modelLabel(profile.provider, model.id).toLowerCase().includes(query));
    const options = models.map(model => {
      const current = profile.model === model.id;
      return `<button type="button" class="llm-model-option${current ? ' current' : ''}" data-llm-model-choice="${Number(id)}" data-model="${esc(model.id)}" ${current ? 'disabled' : ''}><strong>${esc(modelLabel(profile.provider, model.id))}</strong><span>${esc(model.id)}</span></button>`;
    }).join('');
    const manual = query && !models.some(model => model.id === query) ? `<button type="button" class="llm-model-option manual" data-llm-model-choice="${Number(id)}" data-model="${esc(menu.querySelector('[data-llm-model-search]').value.trim())}"><strong>使用手动模型</strong><span>${esc(menu.querySelector('[data-llm-model-search]').value.trim())}</span></button>` : '';
    menu.querySelector('[data-llm-model-options]').innerHTML = options + manual;
    let status = `${models.length} 个可选模型；可搜索或直接输入名称`;
    if (state.modelLoading[id]) status = '正在获取模型列表…';
    else if (state.modelErrors[id]) status = state.modelErrors[id];
    else if (!profile.api_key_set) status = '请先配置 API Key；仍可使用手动模型';
    menu.querySelector('[data-llm-model-status]').textContent = status;
  }
  async function loadProfileModels(id, force = false) {
    const profile = state.profiles.find(item => Number(item.id) === Number(id));
    if (!profile || state.modelLoading[id]) return;
    if (state.profileModels[id] && !force) {renderProfileModelOptions(id); return;}
    if (!profile.api_key_set) {renderProfileModelOptions(id); return;}
    state.modelLoading[id] = true; delete state.modelErrors[id]; renderProfileModelOptions(id);
    if (probeProfile?.id === profile.id) renderProbeControls();
    try {
      const data = await api(`${endpoint}/models`, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({profile_id:profile.id,provider:profile.provider,base_url:profile.base_url,api_key:''})});
      const items = data.items || [];
      state.profileModels[id] = Array.isArray(data.models) && data.models.length ? data.models : items.map(model => ({id:model}));
    } catch (error) {
      state.modelErrors[id] = `获取失败：${error.message}；仍可使用当前或手动模型`;
    } finally {
      state.modelLoading[id] = false; renderProfileModelOptions(id);
      if (Number(state.chatProfile) === Number(id)) fillChatModelOptions(state.profiles.find(item => Number(item.id) === Number(id)));
      if (probeProfile?.id === profile.id) renderProbeModels();
    }
  }
  async function persistProfileModel(profile, model) {
    const data = await api(`${endpoint}/profiles/${profile.id}/model`, {method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({model,activate:false})});
    const index = state.profiles.findIndex(item => Number(item.id) === Number(profile.id));
    if (index >= 0) state.profiles[index] = {...state.profiles[index],...(data.profile || {}),model};
    renderProfiles(); renderCatalog(); await loadOverview();
  }
  async function selectProfileModel(id, model) {
    const profile = state.profiles.find(item => Number(item.id) === Number(id));
    model = String(model || '').trim();
    if (!profile || !model || state.busy) return;
    state.busy = true;
    try {
      await persistProfileModel(profile, model);
      state.openModelMenu = null; renderProfiles(); toast(`已切换到 ${model}`);
    } catch (error) {
      state.openModelMenu = Number(id); state.modelErrors[id] = `切换失败：${error.message}`;
      renderProfiles();
    } finally {state.busy = false; renderProfiles();}
  }
  function visibleProfiles() {
    const query = state.serviceQuery.trim().toLowerCase();
    const status = node('llmServiceStatus').value;
    return state.profiles.filter(profile => {
      if (state.serviceProvider && profile.provider !== state.serviceProvider) return false;
      if (status && channelStatus(profile) !== status) return false;
      if (!query) return true;
      const provider = preset(profile.provider)?.name || profile.provider;
      return [profile.name, provider, profile.provider, profile.model, profile.base_url, modelLabel(profile.provider, profile.model)].some(value => String(value || '').toLowerCase().includes(query));
    });
  }
  function channelStatus(profile) {
    if (!profile.api_key_set) return 'unconfigured';
    return Number(profile.id) === state.active ? 'active' : 'ready';
  }
  function renderServiceFilter() {
    const current = state.serviceProvider;
    node('llmServiceFilter').innerHTML = `<option value="">全部平台</option>${state.presets.map(item => `<option value="${esc(item.provider)}">${esc(item.name)}</option>`).join('')}`;
    node('llmServiceFilter').value = state.presets.some(item => item.provider === current) ? current : '';
    state.serviceProvider = node('llmServiceFilter').value;
  }
  function renderProfiles() {
    if (state.configError) return;
    const profiles = visibleProfiles();
    const head = '<div class="llm-table-head" aria-hidden="true"><span>渠道</span><span>平台</span><span>状态</span><span>默认模型</span><span>额度</span><span>操作</span></div>';
    const rows = profiles.map(profile => {
      const id = Number(profile.id), active = id === state.active;
      const provider = preset(profile.provider)?.name || profile.provider;
      const menuOpen = state.openModelMenu !== null && Number(state.openModelMenu) === id;
      const channel = channelStatus(profile);
      const label = modelLabel(profile.provider, profile.model);
      const status = {active:'<span class="llm-active-tag">当前使用</span>',ready:'<span class="llm-status-tag">待命</span>',unconfigured:'<span class="llm-status-tag warn">缺少密钥</span>'}[channel];
      const balance = state.balances[id] ? `<strong>${esc(state.balances[id])}</strong>` : '<span class="llm-profile-meta">尚未查询</span>';
      const button = (action, name, disabled = false) => `<button type="button" class="llm-row-action${action === 'delete' ? ' danger' : ''}" data-llm-action="${action}" data-id="${id}" ${disabled ? 'disabled' : ''}>${name}</button>`;
      return `<article class="llm-service${channel === 'active' ? ' active' : ''}" data-llm-profile="${id}">
        <div class="llm-svc-name"><strong>${esc(profile.name)}</strong><p class="llm-profile-meta">${esc(profile.base_url)}</p><small class="llm-profile-meta hidden" data-llm-latency="${id}"></small></div>
        <div class="llm-svc-provider"><span class="llm-cell-label">平台</span>${esc(provider)}</div>
        <div class="llm-svc-status"><span class="llm-cell-label">状态</span>${status}</div>
        <div class="llm-svc-model"><span class="llm-cell-label">默认模型</span>
          <details class="llm-model-menu" data-llm-model-menu="${id}" ${menuOpen ? 'open' : ''}>
            <summary title="切换默认模型"><strong>${esc(label)}</strong>${label !== profile.model && profile.model ? `<small>${esc(profile.model)}</small>` : ''}<svg class="ui-icon" aria-hidden="true"><use href="#ui-chevron"/></svg></summary>
            <div class="llm-model-popover">
              <div class="llm-model-search-row"><input type="search" data-llm-model-search placeholder="搜索或输入模型名称" aria-label="搜索或输入模型名称" /><button type="button" class="btn sm" data-llm-model-refresh="${id}">刷新列表</button></div>
              <div class="llm-model-options" data-llm-model-options></div><p class="muted" data-llm-model-status></p>
            </div>
          </details>
        </div>
        <div class="llm-svc-balance"><span class="llm-cell-label">额度</span>${balance}${button('balance','查询',!profile.api_key_set)}</div>
        <div class="llm-svc-actions">
          <span class="llm-cell-label">操作</span>${button('edit','编辑')}${button('test','测试',!profile.api_key_set)}${button('probe','测速',!profile.api_key_set)}
          <details class="llm-action-menu" data-llm-action-menu="${id}" name="llm-channel-actions">
            <summary>更多<svg class="ui-icon" aria-hidden="true"><use href="#ui-chevron"/></svg></summary>
            <div class="llm-action-popover">
              ${active ? '' : button('activate','设为当前',!profile.api_key_set)}
              ${button('try','在试用页打开',!profile.api_key_set)}
              ${id > 0 && !active ? button('delete','删除渠道') : ''}
            </div>
          </details>
        </div>
      </article>`;
    }).join('');
    node('llmProfiles').innerHTML = rows ? head + rows : `<p class="llm-list-empty">${state.profiles.length ? '没有符合筛选条件的渠道。' : '还没有渠道。点击「新增渠道」添加。'}</p>`;
    node('llmChannelCount').textContent = `显示 ${number(profiles.length)} 条，共 ${number(state.profiles.length)} 条渠道`;
    renderRecentProbes();
    if (state.openModelMenu !== null) renderProfileModelOptions(state.openModelMenu);
    if (state.busy) node('llmProfiles').querySelectorAll('button').forEach(button => {button.disabled = true;});
  }
  let configRequest;
  function ensureConfig() {
    if (state.loaded) return Promise.resolve(true);
    configRequest ||= loadConfig().finally(() => { configRequest = null; });
    return configRequest;
  }
  async function loadConfig() {
    const version = ++state.configVersion;
    try {
      const data = await api(endpoint); if (version !== state.configVersion) return false;
      state.profiles = data.profiles || []; state.presets = data.presets || []; state.active = Number(data.active_profile_id || 0); state.loaded = true; state.configError = false;
      node('llmNew').disabled = false; node('llmBrowse').disabled = false; renderServiceFilter(); renderProfiles(); renderCatalog(); renderChatTargets(); return true;
    } catch (error) {if (version === state.configVersion) {state.configError = true; node('llmNew').disabled = true; node('llmBrowse').disabled = true; closeCatalog(); node('llmCatalogGrid').innerHTML = ''; node('llmChannelCount').textContent = ''; showRetry('llmProfiles', `模型配置读取失败：${error.message}`, 'config');} return false;}
  }
  function amount(value) {const n = Number(value); return Number.isFinite(n) && n > 0 ? n : 0;}
  function usagePeriod(data) {
    if (!data.from || !data.to) return '';
    return `${data.from === data.to ? data.from : `${data.from} 至 ${data.to}`} · 北京时间`;
  }
  function providerName(provider) {
    return preset(provider)?.name || provider || '兼容接口';
  }
  function dataCell(label, contents, className = '') {
    return `<td role="cell" class="${className}"><span class="llm-data-label" aria-hidden="true">${esc(label)}</span>${contents}</td>`;
  }
  function dataTable(label, columns, rows, className) {
    return `<table class="llm-data-table ${className}" role="table" aria-label="${esc(label)}">
      <thead role="rowgroup"><tr role="row">${columns.map(title => `<th role="columnheader" scope="col">${esc(title)}</th>`).join('')}</tr></thead>
      <tbody role="rowgroup">${rows}</tbody>
    </table>`;
  }
  function dataPage(items, view, pager) {
    const pages = Math.max(1, Math.ceil(items.length / detailPageSize));
    view.page = Math.min(view.page, pages);
    const start = (view.page - 1) * detailPageSize;
    const end = Math.min(items.length, start + detailPageSize);
    node(pager).innerHTML = items.length ? `<div class="llm-data-pager">
      <p class="llm-data-muted" role="status">${pages > 1 ? `第 ${number(start + 1)}–${number(end)} 条 / ` : ''}共 ${number(items.length)} 条</p>
      ${pages > 1 ? `<div class="inline-actions"><button type="button" class="btn sm" data-llm-data-page="-1" ${view.page === 1 ? 'disabled' : ''}>上一页</button><button type="button" class="btn sm" data-llm-data-page="1" ${view.page === pages ? 'disabled' : ''}>下一页</button></div>` : ''}
    </div>` : '';
    return items.slice(start, end);
  }
  function outcomeCounts(item) {
    return `<span class="llm-data-counts">
      <span class="${amount(item.success_calls) ? 'llm-data-success' : ''}">成功 ${number(item.success_calls)}</span>
      <span class="${amount(item.failed_calls) ? 'llm-data-failure' : ''}">失败 ${number(item.failed_calls)}</span>
      ${amount(item.cancelled_calls) ? `<span>取消 ${number(item.cancelled_calls)}</span>` : ''}
    </span>`;
  }
  function renderUsageDetails() {
    const data = state.usageData;
    if (!data) return;
    const dimension = usageDetails.dimension;
    const group = {
      model: {title:'模型', items:data.by_model || [], name:item => item.model || '未返回模型', context:item => `${profileName(item.profile_id)} · ${providerName(item.provider)}`},
      purpose: {title:'功能', items:data.by_purpose || [], name:item => purposeNames[item.purpose] || item.purpose || '其他请求'},
      profile: {title:'渠道', items:data.by_profile || [], name:item => profileName(item.profile_id), context:item => providerName(item.provider)},
      daily: {title:'日期', items:[...calendarDays(data)].reverse(), name:item => item.day, context:item => item.day === data.to ? '今天' : ''},
    }[dimension];
    const items = dimension === 'daily' ? group.items : [...group.items].sort((a,b) => amount(b.calls) - amount(a.calls));
    const selectedModel = dimension === 'daily' ? data.model || '' : '';
    node('llmUsageDetailsPeriod').textContent = usagePeriod(data);
    node('llmUsageDetailsScope').textContent = selectedModel ? `趋势模型 · ${selectedModel}` : '全部模型';
    const rows = dataPage(items, usageDetails, 'llmUsageDetailPager').map(item => {
      const context = group.context?.(item);
      const missing = amount(item.unknown_usage_calls);
      const noTokenData = missing > 0 && missing >= amount(item.calls) && !amount(item.total_tokens);
      const token = noTokenData ? '<span class="llm-data-muted">—</span>' : `<strong>${number(item.total_tokens)}</strong>`;
      return `<tr role="row">
        <th scope="row" role="rowheader" class="llm-data-identity"><strong>${esc(group.name(item))}</strong>${context ? `<small>${esc(context)}</small>` : ''}</th>
        ${dataCell('调用次数', `<strong>${number(item.calls)}</strong>`, 'llm-data-number')}
        ${dataCell('已知 Token', token, 'llm-data-number')}
        ${dataCell('调用结果', amount(item.calls) ? outcomeCounts(item) : '<span class="llm-data-muted">无调用</span>')}
        ${dataCell('用量缺失', missing ? `<span class="llm-status-tag warn">${number(missing)} 次</span>` : '<span class="llm-data-muted">—</span>', 'llm-data-number')}
      </tr>`;
    }).join('');
    node('llmUsageDetailRows').innerHTML = rows ? dataTable(`按${group.title}查看用量`, [group.title,'调用次数','已知 Token','调用结果','用量缺失'], rows, 'llm-usage-table') : '<p class="llm-data-empty">这个时段还没有调用记录。</p>';
  }
  function chartEmpty(text) {return `<div class="llm-chart-empty">${esc(text)}</div>`;}
  function legend(items) {return `<div class="llm-chart-legend">${items.map(([color,label]) => `<span><i class="llm-series-${color}"></i>${esc(label)}</span>`).join('')}</div>`;}
  function calendarDays(data) {
    const rows = new Map((data.daily || []).map(item => [item.day,item]));
    const start = /^\d{4}-\d{2}-\d{2}$/.test(data.from || '') ? Date.parse(data.from + 'T00:00:00Z') : NaN;
    const end = /^\d{4}-\d{2}-\d{2}$/.test(data.to || '') ? Date.parse(data.to + 'T00:00:00Z') : NaN;
    const days = [];
    if (Number.isFinite(start) && Number.isFinite(end) && end >= start && end - start < 31 * 86400000) {
      for (let time = start; time <= end; time += 86400000) {const day = new Date(time).toISOString().slice(0,10); days.push(rows.get(day) || {day,calls:0});}
    } else for (const item of data.daily || []) if (/^\d{4}-\d{2}-\d{2}$/.test(item.day || '')) days.push(item);
    return days;
  }
  function dayDescription(day) {
    return `${day.day}：${number(day.calls)} 次调用，成功 ${number(day.success_calls)}，失败 ${number(day.failed_calls)}，取消 ${number(day.cancelled_calls)}；已知输入 ${number(day.prompt_tokens)}、输出 ${number(day.completion_tokens)} Token，输入中缓存命中 ${number(day.cached_tokens)}；${number(day.unknown_usage_calls)} 次未返回用量。`;
  }
  function zeroTokenMessage(totals) {
    const calls = amount(totals?.calls), unknown = amount(totals?.unknown_usage_calls);
    if (!calls) return '暂无 Token 记录。调用后展示输入与输出构成。';
    if (!unknown) return '平台返回的已知输入与输出均为 0 Token，暂无可展示的构成。';
    if (unknown >= calls) return '本时段调用均未返回完整 Token 用量，暂不能确认实际消耗。';
    return `已返回的输入与输出合计为 0 Token；另有 ${number(unknown)} 次调用未返回完整用量，暂无法判断全部消耗。`;
  }
  function trendChart(data) {
    const days = calendarDays(data), metric = state.trendMetric;
    const models = [...new Set((data.by_model || []).map(item => item.model).filter(Boolean))].sort();
    if (state.trendModel && !models.includes(state.trendModel)) models.push(state.trendModel);
    const modelOptions = `<label class="llm-period-label">趋势模型<select id="llmTrendModel"><option value="">全部模型</option>${models.map(model => `<option value="${esc(model)}" ${model === state.trendModel ? 'selected' : ''}>${esc(model)}</option>`).join('')}</select></label>`;
    if (!days.some(day => day.day === state.selectedDay)) state.selectedDay = [...days].reverse().find(day => amount(day.calls))?.day || days.at(-1)?.day || '';
    const selected = days.find(day => day.day === state.selectedDay);
    const value = day => metric === 'calls' ? amount(day.calls) : amount(day.prompt_tokens) + amount(day.completion_tokens);
    const max = Math.max(0,...days.map(value));
    const metricButtons = `<div class="llm-chart-toggle" role="group" aria-label="每日趋势指标"><button type="button" data-trend-metric="calls" aria-pressed="${metric === 'calls'}">调用次数</button><button type="button" data-trend-metric="tokens" aria-pressed="${metric === 'tokens'}">已知 Token</button></div>`;
    const bars = days.map((day,index) => {
      const count = value(day), height = max ? count / max * 100 : 0;
      const segments = metric === 'calls' ? `<span class="llm-series-calls" style="height:100%"></span>` : `<span class="llm-series-input" style="height:${count ? amount(day.prompt_tokens) / count * 100 : 0}%"></span><span class="llm-series-output" style="height:${count ? amount(day.completion_tokens) / count * 100 : 0}%"></span>`;
      const showLabel = days.length <= 8 || index === 0 || index === days.length - 1;
      return `<button type="button" class="llm-day${day.day === state.selectedDay ? ' selected' : ''}" data-llm-day="${esc(day.day)}" aria-pressed="${day.day === state.selectedDay}" aria-label="${esc(dayDescription(day))}" title="${esc(dayDescription(day))}"><span class="llm-day-column"><span class="llm-day-stack" style="height:${height}%">${segments}</span>${amount(day.unknown_usage_calls) ? '<span class="llm-day-unknown" aria-hidden="true">*</span>' : ''}</span><span class="llm-day-label${showLabel ? '' : ' quiet'}">${esc(day.day.slice(5).replace('-','/'))}</span></button>`;
    }).join('');
    return `<section class="llm-chart-card llm-trend-card" aria-labelledby="llmTrendHeading"><div class="llm-chart-heading"><div><h3 id="llmTrendHeading">每日用量趋势</h3><p class="muted">点击日期查看明细，也可用左右方向键选择。</p></div>${modelOptions}${metricButtons}</div>${legend(metric === 'calls' ? [['calls','调用次数']] : [['input','已知输入'],['output','已知输出']])}<div id="llmTrend" class="llm-trend" role="group" aria-label="每日${metric === 'calls' ? '调用次数' : '已知输入与输出 Token'}柱状图"><div class="llm-trend-scale" aria-hidden="true"><span>${number(max)}</span><span>${number(max/2)}</span><span>0</span></div><div class="llm-trend-bars">${bars}</div></div>${!max ? `<p class="muted llm-chart-zero">${amount((state.trendModel ? data.daily_totals : data.totals)?.calls) && metric === 'tokens' ? esc(zeroTokenMessage(state.trendModel ? data.daily_totals : data.totals)) : '本时段暂无调用，图中日期均为 0 次。'}</p>` : ''}<div class="llm-day-detail"><label>查看日期<select id="llmDaySelect" aria-label="查看某日用量">${days.map(day => `<option value="${esc(day.day)}" ${day.day === state.selectedDay ? 'selected' : ''}>${esc(day.day)} · ${number(day.calls)} 次</option>`).join('')}</select></label><p id="llmDayDetail" role="status">${selected ? esc(dayDescription(selected)) : '暂无日期记录。'}</p></div>${state.trendModel ? `<p class="llm-chart-footnote">趋势图仅统计 ${esc(state.trendModel)}，共 ${number((data.daily_totals || {}).calls)} 次调用；顶部总计与排行仍为全部模型。</p>` : ''}<p class="llm-chart-footnote">${metric === 'tokens' ? '柱高按已知输入与输出之和展示；缓存命中属于输入的一部分。' : '补齐的空白日期表示该日没有本系统调用记录。'} * 表示该日有调用未返回 Token 用量。</p></section>`;
  }
  function statusChart(totals) {
    const rows = [['success','成功',amount(totals.success_calls)],['error','失败',amount(totals.failed_calls)],['cancel','取消',amount(totals.cancelled_calls)]];
    const calls = amount(totals.calls), sum = rows.reduce((n,row) => n+row[2],0);
    const percent = sum ? rows[0][2]/sum*100 : 0, end = sum ? (rows[0][2]+rows[1][2])/sum*100 : 0;
    const chart = calls && sum ? `<div class="llm-status-body"><div class="llm-status-ring" role="img" aria-label="成功 ${number(rows[0][2])} 次，失败 ${number(rows[1][2])} 次，取消 ${number(rows[2][2])} 次" style="background:conic-gradient(var(--llm-success) 0 ${percent}%,var(--llm-error) ${percent}% ${end}%,var(--llm-cancel) ${end}% 100%)"><div><b>${(rows[0][2]/calls*100).toFixed(1)}<small>%</small></b><span>成功调用占比</span></div></div><div class="llm-status-key">${rows.map(([color,label,value]) => `<div><span><i class="llm-series-${color}"></i>${label}</span><strong>${number(value)} 次</strong><small>${(value/calls*100).toFixed(1)}%</small></div>`).join('')}</div></div>` : chartEmpty('本时段暂无调用，产生记录后显示状态分布。');
    return `<section id="llmStatusChart" class="llm-chart-card" aria-labelledby="llmStatusHeading"><h3 id="llmStatusHeading">调用状态分布</h3><p class="muted">以本系统记录的请求结果为准。</p>${chart}</section>`;
  }
  function tokenChart(totals) {
    const input = amount(totals.prompt_tokens), output = amount(totals.completion_tokens), cached = Math.min(input,amount(totals.cached_tokens)), sum = input+output;
    const segments = [['input',input-cached,'其余输入'],['cache',cached,'输入内缓存命中'],['output',output,'输出']];
    const content = sum ? `<div class="llm-token-total"><b>${number(sum)}</b><span>已知输入 + 输出 Token</span></div><div class="llm-token-stack" role="img" aria-label="已知输入 ${number(input)}，其中缓存命中 ${number(cached)}；输出 ${number(output)} Token">${segments.map(([color,value,label]) => value ? `<span class="llm-series-${color}" style="width:${value/sum*100}%" title="${label} ${number(value)} Token"></span>` : '').join('')}</div>${legend([['input','其余输入'],['cache','输入内缓存命中'],['output','输出']])}<div class="llm-token-numbers"><span>输入 <strong>${number(input)}</strong></span><span>输出 <strong>${number(output)}</strong></span><span>缓存命中 <strong>${number(cached)}</strong></span></div><p class="llm-chart-footnote">缓存命中占已知输入 ${input ? (cached/input*100).toFixed(1) : '0.0'}%，已包含在输入中，不额外相加。</p>` : chartEmpty(zeroTokenMessage(totals));
    return `<section id="llmTokenChart" class="llm-chart-card" aria-labelledby="llmTokenHeading"><h3 id="llmTokenHeading">Token 使用构成</h3><p class="muted">展示平台已返回的用量。</p>${content}${amount(totals.unknown_usage_calls) ? `<p class="llm-chart-incomplete">${number(totals.unknown_usage_calls)} 次调用用量缺失，图中统计不完整。</p>` : ''}</section>`;
  }
  function rankRows(items, label, metric, empty) {
    const sorted = [...items].sort((a,b) => amount(b[metric])-amount(a[metric])), max = Math.max(0,...sorted.map(item => amount(item[metric])));
    if (!items.some(item => amount(item.calls))) return chartEmpty(empty);
    return `<div class="llm-rank-list">${sorted.slice(0,8).map((item,index) => `<div class="llm-rank-row"><div class="llm-rank-label"><span class="llm-rank-index">${index+1}</span><strong>${esc(label(item))}</strong><span>${number(item[metric])} ${metric === 'calls' ? '次' : 'Token'}</span></div><div class="llm-rank-track" aria-hidden="true"><span style="width:${max ? amount(item[metric])/max*100 : 0}%"></span></div><p class="llm-chart-footnote">${number(item.calls)} 次调用${amount(item.unknown_usage_calls) ? ` · ${number(item.unknown_usage_calls)} 次用量未返回` : ''}</p></div>`).join('')}</div>${items.length>8 ? '<p class="llm-chart-footnote">按当前指标显示前 8 项，全部记录可在下方明细查看。</p>' : ''}`;
  }
  function rankingCharts(data) {
    const models = data.by_model || [], purposes = data.by_purpose || [];
    const tokenMetric = state.rankMetric === 'tokens';
    return `<section id="llmModelRank" class="llm-chart-card" aria-labelledby="llmModelHeading"><div class="llm-chart-heading"><h3 id="llmModelHeading">模型使用排行</h3><div class="llm-chart-toggle" role="group" aria-label="模型排行指标"><button type="button" data-rank-metric="calls" aria-pressed="${!tokenMetric}">调用</button><button type="button" data-rank-metric="tokens" aria-pressed="${tokenMetric}">Token</button></div></div>${rankRows(models,item => `${profileName(item.profile_id)} · ${preset(item.provider)?.name || item.provider || '兼容接口'} · ${item.model || '未返回模型'}`,tokenMetric ? 'total_tokens':'calls','暂无模型调用，使用后显示排行。')}</section><section id="llmPurposeChart" class="llm-chart-card" aria-labelledby="llmPurposeHeading"><h3 id="llmPurposeHeading">AI 功能使用分布</h3><p class="muted">按功能比较调用次数，含连接测试。</p>${rankRows(purposes,item => purposeNames[item.purpose] || item.purpose || '其他请求','calls','暂无功能调用记录。')}</section>`;
  }
  function renderUsage(data) {
    state.usageData = data;
    const totals = data.totals || {};
    const rateText = value => {const n = Number(value); if (!Number.isFinite(n) || n <= 0) return '0'; if (n < 0.01) return '< 0.01'; return n >= 100 ? Math.round(n).toLocaleString('zh-CN') : n.toLocaleString('zh-CN', {maximumFractionDigits: 2});};
    const durationText = ms => {const n = Number(ms); if (!Number.isFinite(n) || n <= 0) return '0 毫秒'; if (n < 1000) return `${Math.round(n).toLocaleString('zh-CN')} 毫秒`; return `${(n / 1000).toLocaleString('zh-CN', {maximumFractionDigits: 1})} 秒`;};
    node('llmUsage').innerHTML = `<p class="muted">${esc(data.from || '')} 至 ${esc(data.to || '')} · 北京时间</p><div class="llm-stats"><div class="llm-stat"><b>${number(totals.calls)}</b><span>调用次数</span></div><div class="llm-stat"><b>${number(totals.success_calls)}</b><span>成功调用</span></div><div class="llm-stat"><b>${number(totals.failed_calls)}</b><span>失败调用</span></div><div class="llm-stat"><b>${number(totals.total_tokens)}</b><span>已知 Token 总量</span></div><div class="llm-stat"><b>${number(totals.cached_tokens)}</b><span>缓存命中 Token</span></div><div class="llm-stat"><b>${rateText(data.avg_rpm)}</b><span>平均每分钟调用</span></div><div class="llm-stat"><b>${rateText(data.avg_tpm)}</b><span>平均每分钟 Token</span></div><div class="llm-stat"><b>${durationText(data.avg_duration_ms)}</b><span>平均耗时</span></div></div><p class="muted">输入 ${number(totals.prompt_tokens)} · 输出 ${number(totals.completion_tokens)} · 输入缓存命中 ${number(totals.cached_tokens)} Token。缓存命中已包含在输入中。</p><p class="muted">已取消 ${number(totals.cancelled_calls)} 次；${number(totals.unknown_usage_calls)} 次未返回用量${amount(totals.unknown_usage_calls) ? '，Token 合计不完整，未计入的调用仍可能产生费用' : ''}。平均速率按所选时段的全部分钟计算，今天只计算已经过去的时间。平台实际费用与账户总用量请以官方账单为准。</p><div class="llm-charts">${trendChart(data)}${statusChart(totals)}${tokenChart(totals)}${rankingCharts(data)}</div>`;
  }
  function selectDay(day, focus = false) {
    if (!state.usageData) return;
    const selected = calendarDays(state.usageData).find(item => item.day === day); if (!selected) return;
    state.selectedDay = day; node('llmDaySelect').value = day; node('llmDayDetail').textContent = dayDescription(selected);
    node('llmTrend').querySelectorAll('[data-llm-day]').forEach(button => {const current = button.dataset.llmDay === day; button.classList.toggle('selected',current); button.setAttribute('aria-pressed',String(current)); if (focus && current) button.focus();});
  }
  async function loadUsage() {
    const version = ++state.usageVersion; const days = node('llmUsageDays').value;
    node('llmUsageRefresh').disabled = true;
    const config = ensureConfig();
    config.then(() => {if (version === state.usageVersion) loadAvailability(version, days);});
    try {
      const [data] = await Promise.all([api(`${endpoint}/usage?days=${encodeURIComponent(days)}&model=${encodeURIComponent(state.trendModel)}`), config]);
      if (version === state.usageVersion) {
        renderUsage(data);
        renderUsageDetails();
      }
      return true;
    } catch (error) {
      if (version === state.usageVersion) {
        state.usageData = null;
        showRetry('llmUsage', `用量读取失败：${error.message}`, 'usage');
        showRetry('llmUsageDetailRows', `用量明细读取失败：${error.message}`, 'usage');
        for (const id of ['llmUsageDetailsPeriod','llmUsageDetailsScope','llmUsageDetailPager']) node(id).textContent = '';
      }
      return false;
    }
    finally {if (version === state.usageVersion) node('llmUsageRefresh').disabled = false;}
  }
  function percent(rate) {
    const n = Number(rate) * 100;
    if (!Number.isFinite(n)) return '';
    return Number.isInteger(Math.round(n * 10) / 10) && Math.abs(n - Math.round(n)) < 0.05 ? `${Math.round(n)}%` : `${n.toFixed(1)}%`;
  }
  function availabilityRate(item) {
    if (!amount(item.calls)) return '<span class="llm-status-tag">尚未探测</span>';
    const counts = outcomeCounts(item);
    if (item.success_rate == null) return `<span class="llm-status-tag">仅取消</span>${counts}`;
    const rate = Math.min(1, Math.max(0, Number(item.success_rate) || 0));
    const failed = amount(item.failed_calls);
    const status = !failed ? '无失败' : rate === 0 ? '全部失败' : '有失败';
    const tone = !failed ? 'success' : rate === 0 ? 'failure' : 'warn';
    return `<div class="llm-availability-rate">
      <strong>${percent(rate)}</strong>
      <span class="llm-status-tag ${tone}">${status}</span>
    </div>
    <div class="llm-availability-bar" aria-hidden="true"><span style="width:${rate * 100}%"></span></div>
    ${counts}`;
  }
  function availabilityRecent(item) {
    const entries = [['成功', 'success', item.last_success_at], ['失败', 'failure', item.last_failure_at]];
    const rows = entries.filter(([, , at]) => at).map(([label, tone, at]) => {
      const time = logTime(at);
      return `<span class="llm-data-timed"><span class="llm-data-${tone}">${label}</span><time datetime="${esc(at)}" title="${esc(time)}">${esc(time.slice(5))}</time></span>`;
    });
    return rows.length ? rows.join('') : '<span class="llm-data-muted">暂无结果</span>';
  }
  function availabilityProbe(item) {
    if (!amount(item.probe_calls)) return '<span class="llm-data-muted">尚未测速</span>';
    return `<div class="llm-data-probe"><span>最近 <strong>${esc(logDuration(item.last_probe_ms))}</strong></span>
      <small>平均 ${esc(logDuration(item.avg_probe_ms))} · ${number(item.probe_calls)} 次</small></div>`;
  }
  function renderAvailability() {
    const data = availability.data;
    if (!data) return;
    const items = data.items || [];
    const groups = {
      all: {label:'全部', items},
      failed: {label:'有失败', items:items.filter(item => amount(item.failed_calls))},
      unprobed: {label:'尚未探测', items:items.filter(item => !amount(item.calls))},
    };
    node('llmAvailabilityPeriod').textContent = usagePeriod(data);
    node('llmAvailabilityToolbar').classList.remove('hidden');
    node('llmAvailabilityFilters').querySelectorAll('button').forEach(button => {
      const filter = button.dataset.llmAvailability;
      button.setAttribute('aria-pressed', String(filter === availability.filter));
      button.textContent = `${groups[filter].label} ${number(groups[filter].items.length)}`;
    });
    const rows = dataPage(groups[availability.filter].items, availability, 'llmAvailabilityPager').map(item => `<tr class="llm-avail-row" role="row">
      <th scope="row" role="rowheader" class="llm-data-identity"><strong>${esc(item.model || '未返回模型')}</strong><small>${esc(profileName(item.profile_id))} · ${esc(providerName(item.provider))}</small></th>
      ${dataCell('成功率', availabilityRate(item), 'llm-avail-rate-cell')}
      ${dataCell('最近结果', availabilityRecent(item))}
      ${dataCell('测速耗时', availabilityProbe(item))}
    </tr>`).join('');
    const empty = {all:'这个时段还没有可用性记录。', failed:'这个时段没有失败记录。', unprobed:'所有显示的模型均已有调用记录。'}[availability.filter];
    node('llmAvailability').innerHTML = rows ? dataTable('模型可用性', ['模型 / 渠道','成功率','最近结果','测速耗时'], rows, 'llm-avail-table') : `<p class="llm-data-empty">${empty}</p>`;
  }
  async function loadAvailability(version, days) {
    const section = node('llmAvailability');
    section.setAttribute('aria-busy', 'true');
    try {
      const data = await api(`${endpoint}/availability?days=${encodeURIComponent(days)}`);
      if (version === state.usageVersion) {
        availability.data = data;
        renderAvailability();
      }
    } catch (error) {
      if (version === state.usageVersion) {
        availability.data = null;
        node('llmAvailabilityToolbar').classList.add('hidden');
        node('llmAvailabilityPager').textContent = '';
        node('llmAvailabilityPeriod').textContent = '';
        showRetry('llmAvailability', `可用性读取失败：${error.message}`, 'availability');
      }
    } finally {
      if (version === state.usageVersion) section.setAttribute('aria-busy', 'false');
    }
  }
  function renderRecentProbes() {
    for (const label of node('llmProfiles').querySelectorAll('[data-llm-latency]')) {
      const sample = state.channelProbes.get(Number(label.dataset.llmLatency));
      label.classList.toggle('hidden', !sample);
      if (!sample) continue;
      label.textContent = `最近测试 ${logDuration(sample.duration)}`;
      label.title = [sample.model, logTime(sample.at)].filter(Boolean).join(' · ');
    }
  }
  async function loadRecentProbes() {
    const saved = state.channelProbes;
    try {
      const data = await api(`${endpoint}/availability?days=30`);
      if (state.channelProbes !== saved) return;
      for (const item of data.items || []) {
        if (!item.last_probe_at) continue;
        const id = Number(item.profile_id);
        const current = saved.get(id);
        if (!current || Date.parse(item.last_probe_at) > Date.parse(current.at)) {
          saved.set(id, {model:item.model, duration:item.last_probe_ms, at:item.last_probe_at});
        }
      }
      renderRecentProbes();
    } catch (_) {
      // This secondary statistic never blocks the channel list.
    }
  }
  const batchProbeConcurrency = 3;
  let probeProfile = null;
  let probeAbort = null;
  function probeCatalog() {
    const id = probeProfile.id;
    return state.modelLoading[id] || state.modelErrors[id] ? [] : state.profileModels[id] || [];
  }
  function renderProbeControls() {
    if (!probeProfile) return;
    const id = probeProfile.id;
    const all = node('llmProbeAll').checked;
    const busy = Boolean(probeAbort);
    const select = node('llmProbeModel');
    const manual = !all && select.value === '';
    const catalog = probeCatalog();
    const runs = Number(node('llmProbeRuns').value);
    node('llmProbeScope').disabled = busy;
    node('llmProbeModelLabel').classList.toggle('hidden', all);
    node('llmProbeManualLabel').classList.toggle('hidden', !manual);
    select.disabled = all || busy;
    node('llmProbeManual').disabled = !manual || busy;
    node('llmProbeManual').required = manual;
    node('llmProbeRuns').disabled = busy;
    node('llmProbeRefresh').disabled = busy || state.modelLoading[id];
    node('llmProbeClose').disabled = busy;
    node('llmProbeStart').classList.toggle('hidden', busy);
    node('llmProbeStart').disabled = busy || (all && !catalog.length);
    node('llmProbeStop').classList.toggle('hidden', !busy);
    node('llmProbeCatalogStatus').textContent = state.modelLoading[id] ? '正在获取渠道模型…'
      : state.modelErrors[id] || (catalog.length ? `供应商返回 ${catalog.length} 个模型` : '供应商未返回模型列表。');
    node('llmProbeHint').textContent = all
      ? (catalog.length ? `同时测试最多 ${Math.min(batchProbeConcurrency, catalog.length)} 个模型，共 ${catalog.length * runs} 次请求，计入渠道用量。部分模型可能不支持文本对话。` : '获取模型列表后即可批量测速。')
      : `将发送 ${runs} 次短请求，计入渠道用量。`;
  }
  function renderProbeModels(preferred = node('llmProbeModel').value) {
    const profile = probeProfile;
    const select = node('llmProbeModel');
    const options = document.createDocumentFragment();
    for (const model of profileModels(profile)) {
      const name = model.name;
      options.append(new Option(name && name !== model.id ? `${name} · ${model.id}` : model.id, model.id));
    }
    options.append(new Option('手动输入模型 ID', ''));
    select.replaceChildren(options);
    select.value = preferred;
    if (select.selectedIndex === -1) select.value = '';
    renderProbeControls();
  }
  function openProbe(profile) {
    if (!profile.api_key_set) return;
    probeProfile = profile;
    node('llmProbeChannel').textContent = profile.name;
    node('llmProbeForm').reset();
    node('llmProbeRuns').value = '3';
    node('llmProbeStatus').textContent = '';
    node('llmProbeStatus').classList.remove('llm-error');
    node('llmProbeResults').textContent = '';
    renderProbeModels(profile.model);
    loadProfileModels(profile.id, true);
    node('llmProbeDialog').showModal();
  }
  function closeProbe() {
    probeAbort?.abort();
    probeAbort = null;
    node('llmProbeDialog').close();
    probeProfile = null;
  }
  function renderProbeResult(model, samples, all, error) {
    const successful = samples.filter(sample => sample.ok);
    const average = successful.length ? Math.round(successful.reduce((sum,sample) => sum+Number(sample.duration_ms),0)/successful.length) : null;
    const results = node('llmProbeResults');
    if (all) {
      const message = error || samples.find(sample => !sample.ok)?.error;
      results.insertAdjacentHTML('beforeend', `
        <div class="llm-probe-model-result"><strong>${esc(model)}</strong>
        <span class="llm-status-tag ${successful.length ? 'success' : 'failure'}">成功 ${successful.length}/${samples.length || Number(node('llmProbeRuns').value)}</span>
        <span>${average === null ? '—' : esc(logDuration(average))}</span>
        ${message ? `<small>${esc(message)}</small>` : ''}</div>`);
    } else {
      const status = node('llmProbeStatus');
      status.classList.toggle('llm-error', Boolean(error));
      status.textContent = error ? `测速失败：${error}` : `成功 ${successful.length} / ${samples.length} 次${average === null ? '' : ' · 平均 ' + logDuration(average)}`;
      results.innerHTML = samples.map((sample,index) => `
        <div class="llm-probe-sample"><span>第 ${index+1} 次</span><span class="llm-status-tag ${sample.ok ? 'success' : 'failure'}">${sample.ok ? '成功' : '失败'}</span>
        <strong>${esc(logDuration(sample.duration_ms))}</strong>
        ${sample.error ? `<small>${esc(sample.error)}</small>` : ''}</div>`).join('');
    }
    return successful.length > 0;
  }
  node('llmProbeClose').addEventListener('click', closeProbe);
  node('llmProbeDialog').addEventListener('cancel', event => {event.preventDefault(); if (!probeAbort) closeProbe();});
  node('llmProbeScope').addEventListener('change', () => {
    node('llmProbeRuns').value = node('llmProbeAll').checked ? '1' : '3';
    renderProbeControls();
  });
  node('llmProbeModel').addEventListener('change', renderProbeControls);
  node('llmProbeRuns').addEventListener('change', renderProbeControls);
  node('llmProbeRefresh').addEventListener('click', () => {if (probeProfile) loadProfileModels(probeProfile.id, true);});
  node('llmProbeStop').addEventListener('click', () => {probeAbort?.abort();});
  node('llmProbeForm').addEventListener('submit', async event => {
    event.preventDefault();
    if (!probeProfile || probeAbort || state.busy) return;
    const profile = probeProfile;
    const all = node('llmProbeAll').checked;
    const model = node('llmProbeModel').value || node('llmProbeManual').value.trim();
    const models = all ? probeCatalog().map(item => item.id) : [model].filter(Boolean);
    if (!models.length) return;
    const runs = Number(node('llmProbeRuns').value);
    const status = node('llmProbeStatus');
    const controller = new AbortController();
    probeAbort = controller;
    renderProbeControls();
    node('llmProbeStop').focus();
    status.classList.remove('llm-error');
    node('llmProbeResults').textContent = '';
    let nextModel = 0;
    let completed = 0;
    let available = 0;
    status.textContent = all ? `正在测速 · 已完成 0 / ${models.length} 个模型` : '正在测速…';

    async function runProbe() {
      while (!controller.signal.aborted && nextModel < models.length) {
        const target = models[nextModel++];
        let samples = [];
        let error = '';
        try {
          const data = await api(`${endpoint}/probe`, {method:'POST', headers:{'Content-Type':'application/json'}, signal:controller.signal, body:JSON.stringify({profile_id:Number(profile.id), model:target, runs})});
          samples = Array.isArray(data.samples) ? data.samples : [];
          if (!samples.length) error = '没有返回测速结果。';
        } catch (failure) {error = failure.message;}
        if (controller.signal.aborted) return;
        if (renderProbeResult(target, samples, all, error)) available++;
        completed++;
        if (all) status.textContent = `正在测速 · 已完成 ${completed} / ${models.length} 个模型`;
        const last = samples.at(-1);
        if (last) state.channelProbes.set(Number(profile.id),{model:target, duration:last.duration_ms, at:new Date().toISOString()});
      }
    }

    const workerCount = Math.min(batchProbeConcurrency, models.length);
    try {
      await Promise.all(Array.from({length: workerCount}, runProbe));
      if (probeAbort !== controller) return;
      if (controller.signal.aborted) status.textContent = `已停止 · 已完成 ${completed} / ${models.length} 个模型`;
      else if (all) status.textContent = `已完成 ${completed} / ${models.length} 个模型 · ${available} 个可用`;
      renderRecentProbes();
    } finally {
      controller.abort();
      if (probeAbort === controller) {
        probeAbort = null;
        renderProbeControls();
        node('llmProbeStart').focus();
      }
    }
  });
  function logTime(value) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value || '';
    const parts = new Intl.DateTimeFormat('zh-CN', {timeZone:'Asia/Shanghai', year:'numeric', month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', hour12:false}).formatToParts(date);
    const get = type => parts.find(part => part.type === type)?.value || '';
    return `${get('year')}-${get('month')}-${get('day')} ${get('hour')}:${get('minute')}`;
  }
  function logDuration(ms) {
    const n = Number(ms);
    if (!Number.isFinite(n) || n < 0) return '—';
    if (n < 1000) return `${Math.round(n)} 毫秒`;
    return `${(n / 1000).toLocaleString('zh-CN', {maximumFractionDigits: 1})} 秒`;
  }
  function renderLogs(data) {
    const items = data.items || [];
    const pages = Math.max(1, Math.ceil(Number(data.total || 0) / Number(data.page_size || 20)));
    const rows = items.map(item => {
      const status = item.status === 'success' ? '成功' : item.status === 'error' ? '失败' : item.status === 'cancelled' ? '取消' : item.status;
      const tone = item.status === 'success' ? ' success' : item.status === 'error' ? ' failure' : '';
      const tokens = item.tokens_known ? `输入 ${number(item.prompt_tokens)} · 输出 ${number(item.completion_tokens)} · 缓存 ${number(item.cached_tokens)}` : '用量未返回';
      return `<article class="llm-log-row"><div><span class="llm-cell-label">时间</span>${esc(logTime(item.started_at))}</div><div><span class="llm-cell-label">服务</span>${esc(profileName(item.profile_id))}<p class="llm-profile-meta">${esc(preset(item.provider)?.name || item.provider || '')}</p></div><div><span class="llm-cell-label">模型</span>${esc(item.model || '未返回模型')}</div><div><span class="llm-cell-label">用途</span>${esc(purposeNames[item.purpose] || item.purpose || '其他请求')}</div><div><span class="llm-cell-label">结果</span><span class="llm-status-tag${tone}">${esc(status)}</span>${item.http_status ? `<p class="llm-profile-meta">HTTP ${number(item.http_status)}</p>` : ''}</div><div><span class="llm-cell-label">耗时</span>${esc(logDuration(item.duration_ms))}</div><div><span class="llm-cell-label">Token</span>${esc(tokens)}</div></article>`;
    }).join('');
    const pager = `<div class="llm-log-pager"><span class="muted">共 ${number(data.total)} 条 · 第 ${number(data.page)} / ${number(pages)} 页</span><div class="inline-actions"><button type="button" class="btn sm" data-llm-log-page="${Number(data.page) - 1}" ${Number(data.page) <= 1 ? 'disabled' : ''}>上一页</button><button type="button" class="btn sm" data-llm-log-page="${Number(data.page) + 1}" ${Number(data.page) >= pages ? 'disabled' : ''}>下一页</button></div></div>`;
    node('llmLogs').innerHTML = `<p class="muted">${esc(data.from || '')} 至 ${esc(data.to || '')} · 北京时间</p>${items.length ? `<div class="llm-log-head" aria-hidden="true"><span>时间</span><span>服务</span><span>模型</span><span>用途</span><span>结果</span><span>耗时</span><span>Token</span></div>${rows}` : '<p class="muted">这个筛选条件下没有调用记录。</p>'}${pager}`;
  }
  async function loadLogs() {
    const version = ++state.logVersion;
    const params = new URLSearchParams({days: node('llmLogDays').value, status: node('llmLogStatus').value, purpose: node('llmLogPurpose').value, model: node('llmLogModel').value.trim(), page: String(state.logPage), page_size: '20'});
    node('llmLogRefresh').disabled = true;
    try {
      const [data] = await Promise.all([api(`${endpoint}/logs?${params.toString()}`), ensureConfig()]);
      if (version === state.logVersion) renderLogs(data);
      return true;
    } catch (error) {if (version === state.logVersion) showRetry('llmLogs', `使用日志读取失败：${error.message}`, 'logs'); return false;}
    finally {if (version === state.logVersion) node('llmLogRefresh').disabled = false;}
  }
  async function action(button) {
    if (state.busy || probeAbort) return;
    const id = Number(button.dataset.id); const kind = button.dataset.llmAction;
    const profile = state.profiles.find(item => Number(item.id) === id); if (!profile) return;
    if (kind === 'edit') return openEditor(profile);
    if (kind === 'try') {
      if (chatRequest) return feedback('llmActionStatus', '试用页的请求仍在进行，请稍后再切换渠道。');
      state.chatProfile = id;
      renderChatTargets();
      fillChatModelOptions(profile, profile.model || '');
      document.querySelector('#mainTabs [data-route="llm/chat"]').click();
      return;
    }
    if (Number(state.editing) === id && state.editing !== null && isDirty()) return feedback('llmActionStatus', '该配置有未保存的修改，请先保存或取消，再进行测试、测速、查询或切换。', true);
    if (kind === 'delete' && !window.confirm(`删除「${profile.name}」的模型配置？历史用量记录会保留。`)) return;
    if (kind === 'test' && !window.confirm(`将使用「${profile.name}」发送一句简短测试，消耗少量 Token。继续吗？`)) return;
    if (kind === 'probe') return openProbe(profile);
    state.busy = true; renderProfiles(); node('llmNew').disabled = true; node('llmBrowse').disabled = true;
    feedback('llmActionStatus', kind === 'test' ? '正在测试连接…' : kind === 'balance' ? '正在查询账户信息…' : '正在保存…');
    try {
      if (kind === 'activate') {
        await api(`${endpoint}/active`, {method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({profile_id:id})});
        feedback('llmActionStatus', `已切换到「${profile.name}」，后续 AI 请求使用此配置。`); await loadConfig(); await loadOverview();
      } else if (kind === 'delete') {
        await api(`${endpoint}/profiles/${id}`, {method:'DELETE'});
        if (state.editing === id) closeEditor(); feedback('llmActionStatus', '模型配置已删除，历史用量已保留。'); await loadConfig();
      } else if (kind === 'test') {
        const data = await api(`${endpoint}/profiles/${id}/test`, {method:'POST'});
        feedback('llmActionStatus', `「${profile.name}」连接成功。${data.answer_text ? '测试回复：' + data.answer_text : ''}`); await loadRecentProbes();
      } else if (kind === 'balance') {
        const data = await api(`${endpoint}/profiles/${id}/balance`, {method:'POST'});
        const rows = data.balances || []; const link = safeLink(data.console_url || profile.console_url, '打开平台用量与账单');
        state.balances[id] = data.supported && rows.length ? rows.map(row => `${row.currency || '额度'} ${row.total_balance ?? '未返回'}`).join(' · ') : (data.supported ? '未返回额度' : '暂不支持查询');
        const details = rows.map(row => `<p><strong>${esc(row.currency || '')} 可用余额：${esc(String(row.total_balance ?? '未返回'))}</strong>${row.limit_balance != null ? `<br>总额度：${esc(String(row.limit_balance))}` : ''}${row.used_balance != null ? `<br>已用额度：${esc(String(row.used_balance))}` : ''}${row.granted_balance != null ? `<br>${profile.provider === 'kimi' ? '代金券余额' : '赠送额度余额'}：${esc(String(row.granted_balance))}` : ''}${row.topped_up_balance != null ? `<br>${profile.provider === 'kimi' ? '现金余额' : '充值余额'}：${esc(String(row.topped_up_balance))}` : ''}</p>`).join('');
        feedback('llmActionStatus', `「${profile.name}」${data.supported ? '账户查询结果' : '暂不支持直接查询账户余额'}`, false, `${details}${data.available === false ? '<p>平台当前标记为不可调用，请核对余额或账户状态。</p>' : ''}<p class="muted">${esc(data.note || profile.balance_note || '')}</p>${data.queried_at ? `<p class="muted">查询时间：${esc(new Date(data.queried_at).toLocaleString('zh-CN'))}</p>` : ''}${link ? `<p>${link}</p>` : ''}`);
      }
    } catch (error) {feedback('llmActionStatus', `操作未完成：${error.message}。请核对后重试。`, true); if (kind === 'test') await loadRecentProbes();}
    finally {state.busy = false; renderProfiles(); node('llmNew').disabled = !state.loaded || state.configError; node('llmBrowse').disabled = !state.loaded || state.configError;}
  }
  node('llmForm').addEventListener('submit', async event => {
    event.preventDefault(); if (state.busy) return;
    const editing = state.editing; const original = state.profiles.find(profile => Number(profile.id) === editing);
    const payload = {name:node('llmName').value.trim(),provider:node('llmProvider').value,base_url:node('llmBaseURL').value.trim(),model:node('llmModel').value.trim(),api_key:node('llmKey').value.trim(),...balanceValue()};
    if (original?.api_key_set && (payload.provider !== original.provider || payload.base_url.replace(/\/$/,'') !== original.base_url.replace(/\/$/,'')) && !payload.api_key) return feedback('llmSaveStatus','已修改平台或服务地址，请重新输入该服务的密钥。',true);
    state.busy = true; node('llmForm').querySelectorAll('input,select,button').forEach(control => {control.disabled = true;}); renderProfiles();
    try {
      await api(editing === null ? `${endpoint}/profiles` : `${endpoint}/profiles/${editing}`, {method:editing === null ? 'POST':'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});
      if (editing !== null) {
        delete state.profileModels[editing];
        delete state.modelErrors[editing];
        delete state.balances[editing];
        if (payload.api_key || payload.base_url !== original?.base_url || payload.provider !== original?.provider) {
          for (const key of state.chat.keys()) {
            if (JSON.parse(key)[0] === editing) state.chat.delete(key);
          }
        }
      }
      closeEditor(); feedback('llmActionStatus', editing === null ? '新配置已保存。选择「设为当前模型」后供学习桌面使用。' : '模型配置已保存。');
      await loadConfig(); await loadOverview();
    } catch (error) {feedback('llmSaveStatus',`保存失败：${error.message}。输入内容已保留。`,true);}
    finally {state.busy = false; node('llmForm').querySelectorAll('input,select,button').forEach(control => {control.disabled = false;}); node('llmProvider').disabled = state.editing === 0; renderProfiles();}
  });
  node('llmFetchModels').addEventListener('click', async () => {
    if (state.busy) return;
    const original = state.profiles.find(profile => Number(profile.id) === state.editing);
    const provider = node('llmProvider').value, baseURL = node('llmBaseURL').value.trim(), apiKey = node('llmKey').value.trim();
    if (!baseURL) {node('llmModelsStatus').textContent = '请先填写服务地址'; return;}
    const changedCredential = original?.api_key_set && (provider !== original.provider || baseURL.replace(/\/$/,'') !== original.base_url.replace(/\/$/,''));
    if (!apiKey && (!original?.api_key_set || changedCredential)) {node('llmModelsStatus').textContent = '请先输入 API Key；更换地址后需重新输入'; return;}
    state.busy = true; node('llmFetchModels').disabled = true; node('llmModelsStatus').textContent = '正在读取模型列表…';
    const signature = formValue();
    try {
      const data = await api(`${endpoint}/models`, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({profile_id:state.editing,provider,base_url:baseURL,api_key:apiKey})});
      if (signature !== formValue()) {node('llmModelsStatus').textContent = '配置已修改，本次结果未应用，请重新获取'; return;}
      const items = data.items || [];
      node('llmModelOptions').innerHTML = items.map(id => `<option value="${esc(id)}"></option>`).join('');
      if (!node('llmModel').value && items.length) node('llmModel').value = items[0];
      node('llmModelsStatus').textContent = `已获取 ${items.length} 个模型，可选择或继续手填；请核对后保存配置`;
    } catch (error) {node('llmModelsStatus').textContent = `获取失败：${error.message}。可继续手动输入模型名称。`;}
    finally {state.busy = false; node('llmFetchModels').disabled = false;}
  });
  node('llmUsage').addEventListener('click', event => {
    const day = event.target.closest('[data-llm-day]'); if (day) return selectDay(day.dataset.llmDay);
    const metric = event.target.closest('[data-trend-metric], [data-rank-metric]');
    if (metric && state.usageData) {
      const trend = metric.dataset.trendMetric; const rank = metric.dataset.rankMetric;
      if (trend) state.trendMetric = trend; if (rank) state.rankMetric = rank;
      renderUsage(state.usageData); node('llmUsage').querySelector(trend ? `[data-trend-metric="${trend}"]` : `[data-rank-metric="${rank}"]`)?.focus({preventScroll:true});
    }
  });
  node('llmUsage').addEventListener('change', event => {
    if (event.target.id === 'llmTrendModel') {
      state.trendModel = event.target.value; state.selectedDay = '';
      if (usageDetails.dimension === 'daily') usageDetails.page = 1;
      loadUsage();
    }
    else if (event.target.id === 'llmDaySelect') selectDay(event.target.value);
  });
  node('llmUsage').addEventListener('keydown', event => {
    const button = event.target.closest('[data-llm-day]'); if (!button || !['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return;
    const days = calendarDays(state.usageData), current = days.findIndex(day => day.day === button.dataset.llmDay);
    const index = event.key === 'Home' ? 0 : event.key === 'End' ? days.length-1 : Math.max(0,Math.min(days.length-1,current+(event.key === 'ArrowLeft' ? -1:1)));
    event.preventDefault(); if (days[index]) selectDay(days[index].day,true);
  });
  node('llmUsage').addEventListener('focusin', event => {const day = event.target.closest('[data-llm-day]'); if (day) selectDay(day.dataset.llmDay);});
  node('llmUsageJumps').addEventListener('click', event => {
    const button = event.target.closest('[data-llm-usage-jump]');
    if (!button) return;
    const heading = node(button.dataset.llmUsageJump);
    heading.focus({preventScroll:true});
    heading.closest('section').scrollIntoView({block:'start'});
  });
  function selectDetailTab(tab) {
    if (usageDetails.dimension === tab.dataset.llmDetail) return;
    usageDetails.dimension = tab.dataset.llmDetail;
    usageDetails.page = 1;
    for (const option of node('llmUsageDetailTabs').querySelectorAll('button')) {
      option.setAttribute('aria-selected', String(option === tab));
      option.tabIndex = option === tab ? 0 : -1;
    }
    node('llmUsageDetailPanel').setAttribute('aria-labelledby', tab.id);
    renderUsageDetails();
  }
  node('llmUsageDetailTabs').addEventListener('click', event => {
    const tab = event.target.closest('[data-llm-detail]');
    if (tab) selectDetailTab(tab);
  });
  node('llmUsageDetailTabs').addEventListener('keydown', event => {
    const tab = event.target.closest('[data-llm-detail]');
    if (!tab || !['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return;
    const tabs = [...event.currentTarget.querySelectorAll('button')];
    const next = event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1
      : (tabs.indexOf(tab) + tabs.length + (event.key === 'ArrowLeft' ? -1 : 1)) % tabs.length;
    event.preventDefault();
    selectDetailTab(tabs[next]);
    tabs[next].focus();
  });
  node('llmAvailabilityFilters').addEventListener('click', event => {
    const button = event.target.closest('[data-llm-availability]');
    if (!button || availability.filter === button.dataset.llmAvailability) return;
    availability.filter = button.dataset.llmAvailability;
    availability.page = 1;
    renderAvailability();
  });
  for (const [id, view, render] of [['llmUsageDetailPager',usageDetails,renderUsageDetails], ['llmAvailabilityPager',availability,renderAvailability]]) {
    node(id).addEventListener('click', event => {
      const button = event.target.closest('[data-llm-data-page]');
      if (!button || button.disabled) return;
      view.page += Number(button.dataset.llmDataPage);
      render();
      const pager = event.currentTarget;
      (pager.querySelector(`[data-llm-data-page="${button.dataset.llmDataPage}"]:not(:disabled)`) || pager.querySelector('button:not(:disabled)'))?.focus({preventScroll:true});
    });
  }
  node('llmCatalogGrid').addEventListener('click', event => {const button = event.target.closest('[data-catalog-provider]'); if (button) openCatalog(button.dataset.catalogProvider);});
  node('llmCatalogBrowser').addEventListener('click', event => {if (event.target === node('llmCatalogBrowser') && !state.busy) closeCatalog();});
  node('llmCatalogFetch').addEventListener('click', fetchCatalogModels);
  node('llmCatalogManualUse').addEventListener('click', () => useCatalogModel(node('llmCatalogManualModel').value.trim()));
  node('llmCatalogClose').addEventListener('click', () => {if (!state.busy) closeCatalog();});
  document.addEventListener('keydown', event => {if (event.key === 'Escape' && !state.busy && !node('llmCatalogBrowser').classList.contains('hidden')) closeCatalog();});
  node('llmCatalogModels').addEventListener('click', event => {const button = event.target.closest('[data-catalog-use]'); if (button) useCatalogModel(button.dataset.catalogUse);});
  node('llmProfiles').addEventListener('click', event => {
    const choice = event.target.closest('[data-llm-model-choice]');
    if (choice) {selectProfileModel(Number(choice.dataset.llmModelChoice), choice.dataset.model); return;}
    const refresh = event.target.closest('[data-llm-model-refresh]');
    if (refresh) {loadProfileModels(Number(refresh.dataset.llmModelRefresh), true); return;}
    const button = event.target.closest('[data-llm-action]');
    if (!button) return;
    const menu = button.closest('[data-llm-action-menu]');
    if (menu) {
      menu.open = false;
      menu.querySelector('summary').focus();
    }
    action(button);
  });
  node('llmProfiles').addEventListener('input', event => {
    if (!event.target.hasAttribute('data-llm-model-search')) return;
    const menu = event.target.closest('[data-llm-model-menu]');
    if (menu) renderProfileModelOptions(Number(menu.dataset.llmModelMenu));
  });
  node('llmProfiles').addEventListener('toggle', event => {
    const menu = event.target;
    if (!menu.matches?.('[data-llm-model-menu]')) return;
    const id = Number(menu.dataset.llmModelMenu);
    if (menu.open) {
      state.openModelMenu = id;
      node('llmProfiles').querySelectorAll('[data-llm-model-menu]').forEach(other => {if (Number(other.dataset.llmModelMenu) !== id) other.open = false;});
      loadProfileModels(id);
    } else if (state.openModelMenu === id) state.openModelMenu = null;
  }, true);
  node('tab-llm').addEventListener('click', event => {const button = event.target.closest('[data-llm-retry]'); if (!button) return; if (button.dataset.llmRetry === 'config') loadConfig(); else if (button.dataset.llmRetry === 'logs') loadLogs(); else if (button.dataset.llmRetry === 'availability') loadAvailability(state.usageVersion, node('llmUsageDays').value); else loadUsage();});
  node('llmProvider').addEventListener('change', applyPreset);
  node('llmBaseURL').addEventListener('input', resetModelDiscovery);
  node('llmNew').addEventListener('click', () => {if (state.loaded) openEditor(null);});
  node('llmBrowse').addEventListener('click', openCatalogBrowser);
  node('llmServiceSearch').addEventListener('input', () => {state.serviceQuery = node('llmServiceSearch').value; if (!state.configError) renderProfiles();});
  node('llmServiceFilter').addEventListener('change', () => {state.serviceProvider = node('llmServiceFilter').value; if (!state.configError) renderProfiles();});
  node('llmServiceStatus').addEventListener('change', renderProfiles);
  function dismissEditor() {
    if (!state.busy && discardConfirmed()) closeEditor();
  }
  node('llmCancel').addEventListener('click', dismissEditor);
  node('llmEditorClose').addEventListener('click', dismissEditor);
  node('llmEditor').addEventListener('cancel', event => { event.preventDefault(); dismissEditor(); });
  document.addEventListener('click', event => {
    const menu = node('llmProfiles').querySelector('[data-llm-action-menu][open]');
    if (menu && !menu.contains(event.target)) menu.open = false;
  });
  node('llmProfiles').addEventListener('keydown', event => {
    const menu = event.target.closest('[data-llm-action-menu][open]');
    if (menu && event.key === 'Escape') {
      menu.open = false;
      menu.querySelector('summary').focus();
    }
  });
  node('llmRefresh').addEventListener('click', () => {if (!state.busy) {loadConfig(); loadRecentProbes();}});
  node('llmUsageRefresh').addEventListener('click', loadUsage);
  node('llmUsageDays').addEventListener('change', () => {
    usageDetails.page = 1;
    availability.page = 1;
    loadUsage();
  });
  node('llmLogPurpose').innerHTML += Object.entries(purposeNames).filter(([key], index, list) => list.findIndex(item => item[1] === purposeNames[key]) === index).map(([key, label]) => `<option value="${esc(key)}">${esc(label)}</option>`).join('');
  node('llmLogRefresh').addEventListener('click', () => {state.logPage = 1; loadLogs();});
  node('llmLogReset').addEventListener('click', () => {
    node('llmLogDays').value = '7';
    ['llmLogStatus', 'llmLogPurpose', 'llmLogModel'].forEach(id => {node(id).value = '';});
    state.logPage = 1;
    loadLogs();
  });
  ['llmLogDays', 'llmLogStatus', 'llmLogPurpose'].forEach(id => node(id).addEventListener('change', () => {state.logPage = 1; loadLogs();}));
  node('llmLogModel').addEventListener('change', () => {state.logPage = 1; loadLogs();});
  node('llmLogModel').addEventListener('keydown', event => {if (event.key === 'Enter') {event.preventDefault(); state.logPage = 1; loadLogs();}});
  node('llmLogs').addEventListener('click', event => {
    const pageButton = event.target.closest('[data-llm-log-page]');
    if (!pageButton || pageButton.disabled) return;
    state.logPage = Number(pageButton.dataset.llmLogPage);
    loadLogs();
  });
  function selectLLMPane(name) {
    document.querySelectorAll('#tab-llm .settings-pane').forEach(pane => pane.classList.toggle('active', pane.dataset.llmPane === name));
  }
  function chatProfile() {
    return state.profiles.find(item => Number(item.id) === Number(state.chatProfile)) || null;
  }
  function selectedChatModel() {
    const select = node('llmChatModel');
    if (!select || select.value === '__manual__') return node('llmChatModelManual').value.trim();
    return select.value.trim();
  }
  function fillChatModelOptions(profile, preferred) {
    const select = node('llmChatModel');
    const manualInput = node('llmChatModelManual');
    const wanted = preferred !== undefined ? preferred : (select.value === '__manual__' ? '__manual__' : select.value);
    if (!profile) {
      select.innerHTML = '<option value="">还没有可试用的服务</option>';
      node('llmChatModelStatus').textContent = '';
      node('llmChatModelManualLabel').classList.add('hidden');
      return;
    }
    const models = profileModels(profile);
    select.innerHTML = models.map(model => {
      const label = modelLabel(profile.provider, model.id, profile.id);
      const saved = model.id === profile.model ? ' · 当前保存' : '';
      const text = label && label !== model.id ? `${label} · ${model.id}${saved}` : `${model.id}${saved}`;
      return `<option value="${esc(model.id)}">${esc(text)}</option>`;
    }).join('') + '<option value="__manual__">手动输入模型名称</option>';
    if (wanted === '__manual__' || (wanted && !models.some(model => model.id === wanted))) {
      select.value = '__manual__';
      if (wanted && wanted !== '__manual__' && !manualInput.value.trim()) manualInput.value = wanted;
    } else if (models.some(model => model.id === wanted)) select.value = wanted;
    else if (profile.model && models.some(model => model.id === profile.model)) select.value = profile.model;
    else select.value = '__manual__';
    node('llmChatModelManualLabel').classList.toggle('hidden', select.value !== '__manual__');
    const count = models.length;
    node('llmChatModelStatus').textContent = state.modelLoading[profile.id] ? '正在获取模型列表…' : state.modelErrors[profile.id] ? state.modelErrors[profile.id] : !profile.api_key_set ? '请先配置此渠道的 API Key。' : count ? `${count} 个模型。下拉显示名称和接口 ID，发送时使用接口 ID。` : '平台没有返回模型，可以手动填写。';
  }
  function renderChatTargets() {
    const select = node('llmChatProfile');
    const previous = state.chatProfile;
    select.innerHTML = state.profiles.length ? state.profiles.map(profile => {
      const provider = preset(profile.provider)?.name || profile.provider || '兼容接口';
      const missing = profile.api_key_set ? '' : '（缺少密钥）';
      return `<option value="${Number(profile.id)}">${esc(profile.name)} · ${esc(provider)}${missing}</option>`;
    }).join('') : '<option value="">还没有可试用的服务</option>';
    const keep = previous == null ? null : state.profiles.find(item => Number(item.id) === Number(previous));
    const profile = keep || state.profiles.find(item => Number(item.id) === state.active) || state.profiles[0] || null;
    state.chatProfile = profile ? Number(profile.id) : null;
    if (profile) select.value = String(profile.id);
    if (!keep) {node('llmChatModelManual').value = ''; fillChatModelOptions(profile, profile?.model || '');}
    else fillChatModelOptions(profile);
    renderChat();
  }
  function chatKey() {
    const profile = chatProfile();
    const model = selectedChatModel();
    return profile && model ? JSON.stringify([Number(profile.id), model]) : '';
  }
  function trialMessages(history, text) {
    const messages = [{role:'user', content:text}];
    const pairedHistory = history.filter(message => message.role !== 'user' || !message.interrupted);
    let remaining = 8000 - [...text].length;
    for (let i = pairedHistory.length - 2; i >= 0 && messages.length < 19; i -= 2) {
      const pair = pairedHistory.slice(i, i + 2).map(({role, content}) => ({role, content:[...content].slice(0, 2000).join('')}));
      const length = pair.reduce((total, item) => total + [...item.content].length, 0);
      if (length > remaining) break;
      messages.unshift(...pair);
      remaining -= length;
    }
    return messages;
  }
  async function readChatReply(response, onText) {
    if (response.headers.get('Content-Type')?.split(';', 1)[0].trim() !== 'text/event-stream') {
      return response.json();
    }
    const reader = response.body?.getReader();
    if (!reader) throw new Error('无法读取流式回复');
    const decoder = new TextDecoder();
    let buffer = '';
    try {
      for (;;) {
        const {value, done} = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, {stream: true});
        let boundary;
        while ((boundary = /\r?\n\r?\n/.exec(buffer))) {
          const frame = buffer.slice(0, boundary.index);
          buffer = buffer.slice(boundary.index + boundary[0].length);
          const event = /^event: (delta|done|error)\r?\ndata: (.+)$/.exec(frame);
          if (!event) continue;
          const data = JSON.parse(event[2]);
          if (event[1] === 'done') return data;
          if (event[1] === 'error') throw new Error(data.error || '模型回复中断');
          if (typeof data.text !== 'string') throw new Error('流式回复格式无效');
          onText(data.text);
        }
      }
      throw new Error('流式回复提前结束，请重试');
    } finally {
      void reader.cancel().catch(() => {});
    }
  }
  function renderChatActions() {
    const showInterrupt = chatRequest?.key === chatKey();
    const send = node('llmChatSend');
    const interrupt = node('llmChatInterrupt');
    send.disabled = Boolean(chatRequest);
    send.classList.toggle('hidden', showInterrupt);
    interrupt.classList.toggle('hidden', !showInterrupt);
    interrupt.disabled = !showInterrupt || !node('llmChatInput').value.trim();
  }
  function renderChat() {
    const messages = state.chat.get(chatKey()) || [];
    const profile = chatProfile();
    const model = selectedChatModel();
    node('llmChatHint').textContent = profile ? `试用「${profile.name}」的 ${modelLabel(profile.provider, model || profile.model, profile.id)}。切换渠道或模型时会打开对应的会话。` : '请先在渠道管理中添加渠道。';
    const log = node('llmChatLog');
    log.innerHTML = messages.length ? messages.map(message => {
      const isUser = message.role === 'user';
      const label = isUser ? '我' : esc(message.label || '模型');
      const details = [];
      if (Number.isFinite(message.firstTextMs)) details.push(`首字耗时 ${logDuration(message.firstTextMs)}`);
      if (Number.isFinite(message.totalMs)) details.push(`总耗时 ${logDuration(message.totalMs)}`);
      if (message.interrupted) details.push('已打断');
      const footer = details.length ? `<span class="llm-chat-duration">${esc(details.join(' · '))}</span>` : '';
      return `<div class="llm-chat-msg ${isUser ? 'user' : 'assistant'}"><span>${label}</span><p>${esc(message.content)}</p>${footer}</div>`;
    }).join('') : '<p class="muted">选择服务和模型后发送一句话。</p>';
    log.scrollTop = log.scrollHeight;
    renderChatActions();
  }
  function ensureChatModels() {
    renderChatTargets();
    const id = state.chatProfile;
    if (id == null) return;
    loadProfileModels(id);
  }
  document.addEventListener('console:navigate', async ({ detail: { page, pane } }) => {
    if (page !== 'llm') return;
    const target = pane || 'services';
    selectLLMPane(target);
    if (target === 'usage') return loadUsage();
    if (target === 'logs') return loadLogs();
    if (!state.loaded) {
      node('llmNew').disabled = true;
      node('llmBrowse').disabled = true;
      await ensureConfig();
    }
    if (target === 'chat') ensureChatModels();
    if (target === 'services') loadRecentProbes();
  });
  async function sendChat(interrupting = false) {
    const key = chatKey();
    if (interrupting ? chatRequest?.key !== key : Boolean(chatRequest)) return;
    const text = node('llmChatInput').value.trim();
    if (!text) return;
    const profile = chatProfile();
    const model = selectedChatModel();
    if (!profile) {node('llmChatStatus').textContent = '请先选择服务'; return;}
    if (!profile.api_key_set) {node('llmChatStatus').textContent = '请先配置此渠道的 API Key'; return;}
    if (!model || model === '__manual__') {node('llmChatStatus').textContent = '请选择或输入模型'; return;}
    if (interrupting) chatRequest.interrupt();
    const transcripts = state.chat;
    const previous = transcripts.get(key) || [];
    const question = {role:'user', content:text};
    const messages = previous.concat(question);
    const reply = {role:'assistant', content:'', label:`${profile.name} · ${model}`};
    const withReply = messages.concat(reply);
    const isCurrent = () => state.chat === transcripts && chatKey() === key;
    const controller = new AbortController();
    const request = {
      key, controller,
      interrupt() {
        const message = reply.content ? reply : question;
        message.interrupted = true;
        controller.abort();
      },
    };
    chatRequest = request;
    const isActive = () => chatRequest === request;
    let renderFrame = 0;
    const startedAt = performance.now();
    node('llmChatStatus').textContent = '正在回复…'; node('llmChatInput').value = '';
    transcripts.set(key, messages); renderChat();
    node('llmChatInput').focus();
    const onText = chunk => {
      if (!isActive()) return;
      if (reply.firstTextMs === undefined) {
        if (!chunk.trim()) return;
        reply.firstTextMs = performance.now() - startedAt;
        transcripts.set(key, withReply);
      }
      reply.content += chunk;
      if (isCurrent() && !renderFrame) {
        renderFrame = requestAnimationFrame(() => {
          renderFrame = 0;
          if (isActive() && isCurrent()) renderChat();
        });
      }
    };
    try {
      const data = await api(`${endpoint}/chat`, {
        method:'POST', headers:{'Content-Type':'application/json', Accept:'text/event-stream, application/json'},
        signal:controller.signal,
        body:JSON.stringify({profile_id:Number(profile.id), model, messages:trialMessages(previous,text), stream:true}),
      }, response => readChatReply(response, onText));
      if (!isActive()) return;
      reply.totalMs = performance.now() - startedAt;
      if (typeof data.answer_text !== 'string' || !data.answer_text.trim()) throw new Error('模型未返回可用内容');
      reply.firstTextMs ??= reply.totalMs;
      const label = [data.profile_name, data.model].filter(Boolean).join(' · ');
      reply.label = data.data_source === 'open-meteo' ? `${label} · 数据来自 Open-Meteo` : label;
      reply.content = data.answer_text;
      transcripts.set(key, withReply);
      if (isCurrent()) {
        node('llmChatStatus').textContent = data.model ? `由 ${label} 回复` : '';
        renderChat();
      }
    } catch (error) {
      if (!isActive()) return;
      transcripts.set(key, previous);
      if (isCurrent()) {
        if (!node('llmChatInput').value) node('llmChatInput').value = text;
        node('llmChatStatus').textContent = `回复失败：${error.message}`;
        renderChat();
      }
    } finally {
      if (renderFrame) cancelAnimationFrame(renderFrame);
      if (isActive()) {
        chatRequest = null;
        renderChatActions();
        if (isCurrent()) node('llmChatInput').focus();
      }
    }
  }
  node('llmChatForm').addEventListener('submit', event => {
    event.preventDefault();
    void sendChat();
  });
  node('llmChatInterrupt').addEventListener('click', () => {void sendChat(true);});
  node('llmChatProfile').addEventListener('change', () => {
    node('llmChatStatus').textContent = '';
    state.chatProfile = Number(node('llmChatProfile').value);
    const profile = chatProfile();
    node('llmChatModelManual').value = '';
    fillChatModelOptions(profile, profile?.model || '');
    renderChat();
    if (profile) loadProfileModels(profile.id, false);
  });
  node('llmChatModel').addEventListener('change', () => {
    node('llmChatStatus').textContent = '';
    node('llmChatModelManualLabel').classList.toggle('hidden', node('llmChatModel').value !== '__manual__');
    if (node('llmChatModel').value === '__manual__') node('llmChatModelManual').focus();
    renderChat();
  });
  node('llmChatModelManual').addEventListener('input', () => {node('llmChatStatus').textContent = ''; renderChat();});
  node('llmChatModels').addEventListener('click', () => {if (state.chatProfile != null) loadProfileModels(state.chatProfile, true);});
  node('llmChatInput').addEventListener('input', renderChatActions);
  node('llmChatInput').addEventListener('keydown', event => {if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {event.preventDefault(); node('llmChatForm').requestSubmit();}});
  node('llmChatClear').addEventListener('click', () => {
    const key = chatKey();
    if (!chatRequest && (state.chat.get(key) || []).length && window.confirm('清空这次试用对话？')) {
      state.chat.delete(key);
      node('llmChatStatus').textContent = '';
      renderChat();
    }
  });
  document.addEventListener('console:logout', () => {
    chatRequest?.controller.abort();
    chatRequest = null;
    closeEditor(); closeCatalog(); closeProbe(); state.channelProbes = new Map(); state.configVersion++; state.usageVersion++; state.logVersion++;
    state.loaded = false; state.profiles = []; state.chat = new Map(); state.chatProfile = null; state.catalogProvider = '';
    node('llmCatalogGrid').innerHTML = '';
    node('llmChatLog').innerHTML = '<p class="muted">选择渠道和模型后发送一句话。</p>';
    node('llmChatInput').value = '';
    node('llmChatModelManual').value = '';
    node('llmChatStatus').textContent = '';
    renderChatActions();
  });
})();
