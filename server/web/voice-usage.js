(() => {
  const providers = { openai: 'OpenAI Realtime', gemini: 'Gemini Live', moss: 'MOSS Live' };
  const sources = { web: '网页试聊', lx04: 'LX04' };
  const statuses = { completed: '已完成', interrupted: '已打断', timed_out: '已超时', failed: '未完成' };
  const modalities = { text: '文字', audio: '音频', image: '图片', video: '视频' };
  const integer = new Intl.NumberFormat('zh-CN');
  const decimal = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 6 });
  const date = new Intl.DateTimeFormat('zh-CN', {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit',
  });
  const filters = [$('voiceUsageDays'), $('voiceUsageProvider'), $('voiceUsageSource')];
  const totals = $('voiceUsageTotals');
  const details = $('voiceUsageDetails');
  const status = $('voiceUsageStatus');
  let active = false;
  let revision = 0;
  let page = 1;

  function element(tag, text, className) {
    const el = document.createElement(tag);
    if (text != null) el.textContent = text;
    if (className) el.className = className;
    return el;
  }

  function count(value) { return value == null ? '—' : integer.format(value); }
  function seconds(ms) { return decimal.format(ms / 1000) + ' 秒'; }

  function estimated(value, currency, credits) {
    if (value == null) return '未获取';
    const number = decimal.format(value / 1e9);
    const label = (currency === 'CNY' ? '¥' : 'US$') + (number === '0' && value > 0 ? '<0.000001' : number);
    return credits == null ? label : label + ' · ' + decimal.format(credits / 1e9) + ' 积分';
  }

  function tokens(input, output) {
    return '输入 ' + count(input) + ' · 输出 ' + count(output) + ' Token';
  }

  function renderTotals(groups) {
    const cards = groups.map(group => {
      const card = element('div', null, 'voice-usage-total');
      const units = group.connection_ms == null ? tokens(group.input_tokens, group.output_tokens) : '连接 ' + seconds(group.connection_ms);
      const hasUsage = group.connection_ms != null || group.input_tokens != null || group.output_tokens != null;
      card.append(
        element('h3', providers[group.provider] || group.provider),
        element('strong', estimated(group.amount_nanos, group.currency, group.credits_nanos)),
        element('p', count(group.turns) + ' 轮 · ' + count(group.completed) + ' 轮完成'),
        element('p', hasUsage ? units : '未获取计量数据'),
        element('p', group.incomplete_estimates ? count(group.incomplete_estimates) + ' 轮费用缺失或仅部分估算' : '已按公开费率估算', 'muted'),
      );
      return card;
    });
    totals.replaceChildren(...cards);
  }

  function cell(row, heading, content, className) {
    const td = element('td', null, className);
    td.append(element('span', heading, 'llm-data-label'));
    td.append(content);
    row.append(td);
    return td;
  }

  function formatModalities(breakdown) {
    return Object.entries(breakdown || {}).map(([key, value]) => (modalities[key] || key) + ' ' + count(value)).join(' · ');
  }

  function renderUsage(usage) {
    const output = element('div');
    if (usage.connection) {
      output.append(element('span', '连接 ' + seconds(usage.connection.duration_ms)));
      return output;
    }
    const generation = usage.generation;
    if (generation) output.append(element('p', tokens(generation.input_tokens, generation.output_tokens)));
    const lines = [];
    if (generation) {
      for (const [label, fields] of [['输入', generation.input_details], ['输出', generation.output_details], ['缓存', generation.cached_details]]) {
        const value = formatModalities(fields);
        if (value) lines.push(label + ' · ' + value);
      }
      if (generation.thinking_tokens != null) lines.push('思考 · ' + count(generation.thinking_tokens) + ' Token');
    }
    if (usage.transcription) {
      const { seconds: duration, tokens: usageTokens } = usage.transcription;
      const amount = duration == null ? tokens(usageTokens?.input_tokens, usageTokens?.output_tokens) : seconds(duration * 1000);
      if (!generation) output.append(element('p', '转写 · ' + amount));
      else lines.push('转写 · ' + amount);
    }
    if (lines.length) {
      const more = element('details', null, 'voice-usage-details');
      more.append(element('summary', '用量分项'), ...lines.map(line => element('p', line, 'muted')));
      output.append(more);
    }
    if (!output.childElementCount) output.append(element('span', '未获取', 'muted'));
    return output;
  }

  function renderTurns(turns) {
    if (!turns.length) {
      details.replaceChildren(element('p', '该筛选范围内暂无语音调用。', 'llm-data-empty'));
      return;
    }
    const headings = ['厂商与模型', '时间与来源', '状态', '模型用量', '费用估算'];
    const table = element('table', null, 'llm-data-table');
    table.setAttribute('aria-label', '实时语音逐轮用量');
    const header = table.createTHead().insertRow();
    for (const heading of headings) {
      const th = element('th', heading);
      th.scope = 'col';
      header.append(th);
    }
    const body = table.createTBody();
    for (const turn of turns) {
      const row = body.insertRow();
      const model = cell(row, headings[0], element('strong', providers[turn.provider] || turn.provider), 'llm-data-identity');
      model.append(element('small', turn.model));
      const origin = element('div');
      origin.append(element('div', date.format(turn.started_ms)), element('small', sources[turn.source] || turn.source, 'muted'));
      cell(row, headings[1], origin);
      const tone = turn.status === 'completed' ? 'success' : (turn.status === 'failed' ? 'failure' : 'warn');
      cell(row, headings[2], element('span', statuses[turn.status] || turn.status, 'llm-status-tag ' + tone));
      cell(row, headings[3], renderUsage(turn.usage));
      const fee = element('div');
      fee.append(element('strong', estimated(turn.estimate.amount_nanos, turn.estimate.currency, turn.estimate.credits_nanos)));
      if (turn.estimate.partial) fee.append(element('p', '部分估算', 'muted'));
      if (turn.estimate.rate_version) fee.title = '费率快照 ' + turn.estimate.rate_version;
      cell(row, headings[4], fee);
    }
    details.replaceChildren(table);
  }

  async function load() {
    const current = ++revision;
    const [days, provider, source] = filters.map(input => input.value);
    const query = new URLSearchParams({ days, provider, source, page });
    status.textContent = '正在读取语音用量…';
    $('voiceUsagePager').hidden = true;
    $('voiceUsageCount').textContent = '';
    totals.replaceChildren();
    details.replaceChildren();
    try {
      const result = await api('/api/v1/admin/voice/usage?' + query, { cache: 'no-store' });
      if (!active || current !== revision) return;
      page = result.page;
      const last = Math.max(1, Math.ceil(result.count / result.limit));
      status.textContent = result.count ? '费用按公开费率估算，缺失用量单独标记。' : '所选范围暂无用量数据。';
      $('voiceUsageCount').textContent = '共 ' + count(result.count) + ' 轮';
      $('voiceUsagePager').hidden = last <= 1;
      $('voiceUsagePage').textContent = page + ' / ' + last;
      $('voiceUsagePrev').disabled = page <= 1;
      $('voiceUsageNext').disabled = page >= last;
      renderTotals(result.totals);
      renderTurns(result.turns);
    } catch (error) {
      if (active && current === revision) status.textContent = error.message;
    }
  }

  for (const filter of filters) filter.addEventListener('change', () => { page = 1; void load(); });
  $('voiceUsageRefresh').addEventListener('click', () => void load());
  $('voiceUsagePrev').addEventListener('click', () => { page--; void load(); });
  $('voiceUsageNext').addEventListener('click', () => { page++; void load(); });
  document.addEventListener('console:navigate', ({ detail }) => {
    active = detail.page === 'voice' && detail.pane === 'usage';
    revision++;
    if (detail.page !== 'voice') return;
    $('voiceTrial').hidden = active;
    $('voiceUsage').hidden = !active;
    $('voicePageTitle').textContent = active ? '语音用量与费用' : '实时语音';
    $('voicePageDescription').textContent = active
      ? '查看网页试聊和 LX04 的实时语音调用，按厂商核对费用。'
      : '用电脑麦克风试聊，选出适合音箱的语音厂商。';
    for (const link of document.querySelectorAll('.voice-nav a')) {
      if (link.dataset.route === (active ? 'voice/usage' : 'voice')) link.setAttribute('aria-current', 'page');
      else link.removeAttribute('aria-current');
    }
    if (active) void load();
  });
  document.addEventListener('console:logout', () => {
    active = false;
    revision++;
    page = 1;
    totals.replaceChildren();
    details.replaceChildren();
    $('voiceUsageCount').textContent = '';
  });
})();
