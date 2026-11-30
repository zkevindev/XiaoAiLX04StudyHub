const $ = (id) => document.getElementById(id);

function toast(msg) {
  const el = $('toast');
  el.textContent = msg;
  el.classList.remove('hidden');
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add('hidden'), 2400);
}

let activeChildProfileId = 1;
let cachedChildProfiles = [];

async function api(path, opts = {}, readResponse) {
  const method = (opts.method || 'GET').toUpperCase();
  const mergedOpts = { ...opts };
  if (activeChildProfileId > 1 && String(path).startsWith('/api/v1/')) {
    const hdrs = new Headers(opts.headers || {});
    if (!hdrs.has('X-Child-Profile')) hdrs.set('X-Child-Profile', String(activeChildProfileId));
    mergedOpts.headers = hdrs;
  }
  let res;
  try { res = await fetch(path, mergedOpts); }
  catch (_) {const error = new Error('网络连接中断，请检查连接'); error.requestMethod = method; throw error;}
  if (res.ok && readResponse) return readResponse(res);
  const data = await res.json().catch(() => ({}));
  if (res.status === 401 && (!String(path).startsWith('/api/v1/admin/auth/') || String(path).startsWith('/api/v1/admin/auth/mail'))) showLogin();
  if (!res.ok) {const error = new Error(data.error || (res.status === 401 ? '请重新登录' : `请求失败（${res.status}）`)); error.requestMethod = method; throw error;}
  return data;
}
function safeAdminAction(callback) {
  let pending = false;
  return async (...args) => {
    if (args[0]?.type === 'submit') args[0].preventDefault();
    if (pending) return;
    pending = true;
    const buttons = args[0]?.currentTarget?.querySelectorAll?.('button:not([type="button"]):not([type="reset"]), input[type="submit"]') || [];
    buttons.forEach(button => {button.disabled = true;});
    try {return await callback(...args);}
    catch (error) {toast(error.requestMethod === 'GET' ? `操作已完成，列表刷新失败：${error.message}。请稍后刷新。` : `操作未完成：${error.message}。内容已保留，请核对后重试。`);}
    finally {pending = false; buttons.forEach(button => {button.disabled = false;});}
  };
}
function sectionLoadError(id, label, error, retry) {
  $(id).innerHTML = `<div class="load-error" role="status"><p>${esc(label)}读取失败：${esc(error.message || '暂时无法连接')}</p><button type="button" class="btn sm" onclick="${retry}()">重试</button></div>`;
}

let adminAuthStatus = {};

function showAdminAuthMode(mode) {
  const panels = { login: 'loginForm', setup: 'adminSetupForm', reset: 'adminResetPanel', saved: 'adminRecoverySaved' };
  const titles = { login: '登录家长控制台', setup: '设置家长密码', reset: '找回家长密码', saved: '保存离线恢复码' };
  const focusFields = { login: 'loginPassword', setup: 'adminSetupCode', saved: 'adminNewRecoveryCode', reset: 'adminBackToLogin' };
  for (const [key, id] of Object.entries(panels)) $(id).classList.toggle('hidden', key !== mode);
  const hasEmail = !!adminAuthStatus.email_recovery_available;
  const hasRecovery = !!adminAuthStatus.recovery_code_available;
  $('adminEmailCodeForm').classList.toggle('hidden', !hasEmail);
  $('adminResetForm').classList.toggle('hidden', !hasEmail && !hasRecovery);
  $('adminRecoveryUnavailable').classList.toggle('hidden', hasEmail || hasRecovery);
  $('adminAuthTitle').textContent = titles[mode];
  $('loginErr').textContent = '';
  const focus = mode === 'reset' && (hasEmail || hasRecovery) ? (hasEmail ? 'adminRecoveryEmail' : 'adminResetCode') : focusFields[mode];
  $(focus).focus();
}

function showLogin(mode = 'login') {
  $('bootView').classList.add('hidden');
  $('appShell').classList.add('hidden');
  $('loginView').classList.remove('hidden');
  document.title = '登录 · LX04 家长控制台';
  document.dispatchEvent(new Event('console:logout'));
  showAdminAuthMode(mode);
}

function showApp(passwordRequired) {
  $('bootView').classList.add('hidden');
  $('loginView').classList.add('hidden');
  $('appShell').classList.remove('hidden');
  $('logoutBtn').classList.toggle('hidden', !passwordRequired);
  $('adminSecurityStatus').textContent = adminAuthStatus.email_recovery_available
    ? '邮件找回已启用。也可以保存离线恢复码备用。'
    : '邮件找回未启用。可以先保存离线恢复码。';
  document.dispatchEvent(new Event('console:session'));
}

let cachedWordLists = [];
let cachedTemplates = [];
let lastParsedHomework = null;
let savedLearningProfile = null;

function todayStr() {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

async function init() {
  $('todoDate').value = todayStr();
  $('bootRetry').classList.add('hidden');
  $('bootStatus').textContent = '正在连接学习桌面…';
  let status;
  try {
    const response = await fetch('/api/v1/admin/auth/status', { cache: 'no-store' });
    if (!response.ok) throw new Error();
    status = await response.json();
  } catch (_) {
    $('bootStatus').textContent = '无法连接学习桌面，请检查后端服务。';
    $('bootRetry').classList.remove('hidden');
    return;
  }
  adminAuthStatus = status;
  if (status.setup_required || !status.authenticated) {
    showLogin(status.setup_required ? 'setup' : 'login');
    return;
  }
  showApp(status.password_required);
  await loadAll();
}

async function loadAll() {
  const overview = $('tab-overview').classList.contains('active') ? null : loadOverview();
  const results = await Promise.allSettled([loadChildProfiles(), overview, loadReviewPlans(), loadDevices(), loadWordLists(), loadTemplates(), loadTodos(), loadMusic(), loadSettings(), loadStars(), loadOta(), loadMessages(), loadPoems(), loadStories()]);
  if (results.some(result => result.status === 'rejected')) toast('部分内容暂未加载，请稍后刷新页面');
}

const devicePageNames = {
  home: '学习首页', todo: '今日作业', en: '英语词卡', cn: '语文听写', cn_hub: '语文中心',
  textbooks: '我的教材', math: '数学口算', focus: '专注番茄钟', music: '音乐熏听',
  stars: '星星罐', poem: '古诗背诵', mistakes: '错题本', story: '注音故事', ai: 'AI 老师',
  pet_standby: '桌宠待机', night: '夜间护眼时钟',
};
const devicePetNames = { cat: '小橘（橘猫）', dog: '豆包（柴犬）', bunny: '棉棉（小白兔）' };
const deviceOtaStatusNames = { downloading: '下载中', ready: '待安装', installing: '安装中', success: '安装成功', error: '升级失败' };

let cachedDevices = [];

function syncDeviceTargetSelects() {
  const opts = '<option value="">全部在线设备</option>' + cachedDevices.map(d =>
    `<option value="${esc(d.device_id)}">${esc(d.display_name || d.device_id)}${d.online ? '（在线）' : '（离线）'}</option>`
  ).join('');
  ['msgTargetDevice', 'storyTargetDevice'].forEach(id => {
    const el = $(id);
    if (!el) return;
    const prev = el.value;
    el.innerHTML = opts;
    if (prev && cachedDevices.some(d => d.device_id === prev)) el.value = prev;
  });
}

async function loadDevices() {
  const box = $('devicesList');
  if (!box) return;
  try {
    const res = await api('/api/v1/admin/devices');
    const items = res.items || [];
    cachedDevices = items;
    syncDeviceTargetSelects();
    const online = res.online_count || 0;
    if ($('devicesCountBadge')) $('devicesCountBadge').textContent = `在线 ${online} / 共 ${items.length} 台`;
    if ($('devicesNavCount')) $('devicesNavCount').textContent = String(online);
    if ($('devCount')) $('devCount').textContent = res.ws_count ?? online;
    if ($('devDot')) $('devDot').classList.toggle('on', (res.ws_count ?? online) > 0);
    if (!items.length) {
      box.innerHTML = '<p class="muted">暂无设备记录。音箱连上后端后会自动出现在这里，支持多台设备分别改名、远程音量/夜间控制与语音点名。</p>';
      return;
    }
    box.innerHTML = items.map(d => {
      const meta = [];
      if (d.model) meta.push(`型号：${esc(d.model)}`);
      if (d.android_version) meta.push(`Android ${esc(d.android_version)}`);
      if (d.app_version_name) meta.push(`应用 v${esc(d.app_version_name)}${d.app_version_code ? ` (build ${d.app_version_code})` : ''}`);
      if (d.local_ip) meta.push(`局域网 IP：${esc(d.local_ip)}`);
      if (d.remote_ip && d.remote_ip !== d.local_ip) meta.push(`来源 IP：${esc(d.remote_ip)}`);
      if (d.screen_res) meta.push(`屏幕：${esc(d.screen_res)}`);
      if (d.current_page) meta.push(`页面：${esc(devicePageNames[d.current_page] || d.current_page)}`);
      if (d.pet_kind) meta.push(`桌宠：${esc(devicePetNames[d.pet_kind] || d.pet_kind)}`);
      if (d.volume_pct >= 0) meta.push(`音量：${d.volume_pct}%`);
      if (d.last_seen_at) meta.push(`最近活跃：${esc(d.last_seen_at)}`);
      meta.push(`更新通道：${d.ota_channel === 'test' ? '测试' : '稳定'}`);
      if (d.ota_status) meta.push(`升级状态：${esc(deviceOtaStatusNames[d.ota_status] || d.ota_status)} build ${Number(d.ota_target_code || 0)}${d.ota_status === 'downloading' ? ` · ${Number(d.ota_progress || 0)}%` : ''}${d.ota_updated_at ? ` · ${esc(d.ota_updated_at)}` : ''}`);
      if (d.ota_status === 'error' && d.ota_message) meta.push(`失败原因：${esc(d.ota_message)}`);
      meta.push(`ID：${esc(d.device_id)}`);
      const curVol = d.volume_pct >= 0 ? d.volume_pct : 60;
      const curPid = Number(d.profile_id || 1), otaChannel = d.ota_channel === 'test' ? 'test' : 'stable';
      const childOpts = (cachedChildProfiles.length ? cachedChildProfiles : [{ id: 1, name: '默认宝贝' }])
        .map(c => `<option value="${c.id}" ${Number(c.id) === curPid ? 'selected' : ''}>档案：${esc(c.name)}</option>`).join('');
      return `
        <div class="device-item">
          <div class="device-main">
            <div class="device-title">
              <span class="device-badge ${d.online ? 'online' : ''}">${d.online ? '● 在线' : '○ 离线'}</span>
              <span>${esc(d.display_name || d.device_id)}</span>
              ${d.in_night_mode ? '<span class="device-badge">夜间护眼</span>' : ''}
              ${d.update_available ? `<span class="device-badge update">${d.ota_channel === 'test' ? '测试版' : '稳定版'}可升级</span>` : ''}
            </div>
            <div class="device-meta">${meta.map(m => `<span>${m}</span>`).join('')}</div>
          </div>
          <div class="inline-actions">
            <select class="device-vol-select" data-dev-ota-channel="${esc(d.device_id)}" aria-label="OTA 更新通道"><option value="stable" ${otaChannel === 'stable' ? 'selected' : ''}>稳定通道</option><option value="test" ${otaChannel === 'test' ? 'selected' : ''}>测试通道</option></select>
            ${cachedChildProfiles.length > 1 ? `<select class="device-vol-select" data-dev-profile="${esc(d.device_id)}" aria-label="绑定孩子档案">${childOpts}</select>` : ''}
            ${d.online ? `<button type="button" class="btn sm" data-dev-ping="${esc(d.device_id)}">语音点名</button>` : ''}
            <button type="button" class="btn sm" data-dev-diag="${esc(d.device_id)}">诊断日志</button>
            <button type="button" class="btn sm" data-dev-rename="${esc(d.device_id)}" data-dev-name="${esc(d.name || d.display_name || '')}">改名</button>
            ${!d.online ? `<button type="button" class="btn sm danger" data-dev-del="${esc(d.device_id)}">移除</button>` : ''}
          </div>
          ${d.online ? `
          <div class="device-controls">
            <select class="device-vol-select" data-dev-vol-val="${esc(d.device_id)}" aria-label="远程音量">
              ${[0, 20, 40, 60, 80, 100].map(v => `<option value="${v}" ${Math.abs(curVol - v) <= 10 ? 'selected' : ''}>音量 ${v}%</option>`).join('')}
            </select>
            <button type="button" class="btn sm" data-dev-vol="${esc(d.device_id)}">调音量</button>
            <button type="button" class="btn sm" data-dev-night="${esc(d.device_id)}" data-night-next="${d.in_night_mode ? '0' : '1'}">${d.in_night_mode ? '退出夜间' : '切夜间护眼'}</button>
            <button type="button" class="btn sm" data-dev-stop="${esc(d.device_id)}">停止播放</button>
          </div>` : ''}
          <pre class="device-diag-pre hidden" data-dev-diag-box="${esc(d.device_id)}"></pre>
        </div>
      `;
    }).join('');
  } catch (err) {
    box.innerHTML = `<p class="muted">加载设备列表失败：${esc(err.message)}</p>`;
  }
}

async function loadOverview() {
  const ov = await api('/api/v1/admin/overview');
  $('devCount').textContent = ov.devices_online;
  $('devDot').classList.toggle('on', ov.devices_online > 0);
  $('dsStatus').textContent = (ov.llm_ready ?? ov.deepseek_ready) ? '已配置' : '未配置';
  $('dsStatus').title = [ov.llm_name, ov.llm_model].filter(Boolean).join(' · ');

  const mistakes = ov.mistakes || [];
  if ($('mistakesCount')) $('mistakesCount').textContent = String(mistakes.length);
  const mb = $('mistakesBox');
  mb.innerHTML = mistakes.length ? mistakes.map(m => `
    <div class="row-item">
      <div class="row-main">
        <div class="row-title"><span class="tag">${esc(subjectNames[m.subject] || m.subject)}</span>${esc(m.question)}</div>
        <div class="row-sub">孩子作答：${esc(m.user_answer || '-')} ｜ 正确答案：${esc(m.correct_answer || '-')}</div>
      </div>
    </div>
  `).join('') : '<div class="muted" style="padding:12px 0;">暂无错题记录</div>';

  const chats = ov.chat_logs || [];
  if ($('chatsCount')) $('chatsCount').textContent = String(chats.length);
  const cb = $('chatsBox');
  cb.innerHTML = chats.length ? chats.map(c => `
    <div class="row-item">
      <div class="row-main">
        <div class="row-title"><span class="qa-q">问</span>${esc(c.user_text)}</div>
        <div class="row-sub"><span class="qa-a">答</span>${esc(c.assistant_text)}</div>
      </div>
    </div>
  `).join('') : '<div class="muted" style="padding:12px 0;">暂无语音提问记录</div>';
  return ov;
}

async function loadReviewPlans() {
  const box = $('reviewPlansBox');
  if (!box) return;
  const data = await api('/api/v1/admin/review/plans');
  const items = data.items || [];
  const summary = data.summary || {};
  $('reviewPlanSummary').textContent = `待复习 ${summary.active || 0} 题 · 今天到期 ${summary.due_today || 0} 题 · 已暂停 ${summary.paused || 0} 题 · 已掌握 ${summary.mastered || 0} 题`;
  box.innerHTML = items.length ? items.map(m => {
    const id = Number(m.id);
    const nextDate = String(m.next_review_at || '').slice(0, 10);
    const due = nextDate && nextDate <= todayStr();
    const status = m.reviewed ? '已掌握' : m.review_paused ? '已暂停' : m.review_todo_id > 0 ? '已加入今日复习任务' : due ? '今天到期' : `下次复习 ${nextDate || '待安排'}`;
    const actions = m.reviewed
      ? `<button type="button" class="btn sm" data-review-action="reset" data-review-id="${id}">重新复习</button>`
      : m.review_paused
        ? `<button type="button" class="btn sm" data-review-action="resume" data-review-id="${id}">恢复计划</button><button type="button" class="btn sm" data-review-action="reset" data-review-id="${id}">重新开始</button>`
        : `<button type="button" class="btn sm" data-review-action="tomorrow" data-review-id="${id}">明天复习</button><button type="button" class="btn sm" data-review-action="pause" data-review-id="${id}">暂停</button><input class="review-plan-date" type="date" min="${todayStr()}" value="${esc(nextDate)}" data-review-date="${id}" aria-label="指定复习日期"><button type="button" class="btn sm" data-review-action="due_date" data-review-id="${id}">保存日期</button>`;
    return `<div class="row-item${m.reviewed ? ' done' : ''}">
      <div class="row-main"><div class="row-title"><span class="tag">${esc(subjectNames[m.subject] || m.subject)}</span>${esc(m.question)}</div><div class="row-sub">${esc(status)} · 已记牢 ${Number(m.review_count || 0)} / 3 次<br>正确答案：${esc(m.correct_answer || '-')}</div></div>
      <div class="inline-actions">${actions}</div>
    </div>`;
  }).join('') : '<p class="muted">还没有错题复习计划。孩子完成口算或听写后，错题会自动进入次日复习。</p>';
}

$('refreshReviewPlans').addEventListener('click', () => loadReviewPlans());
$('reviewPlansBox').addEventListener('click', safeAdminAction(async event => {
  const button = event.target.closest('[data-review-action]');
  if (!button) return;
  const id = Number(button.dataset.reviewId);
  const action = button.dataset.reviewAction;
  const payload = { action };
  if (action === 'due_date') {
    const input = $('reviewPlansBox').querySelector(`[data-review-date="${id}"]`);
    if (!input || !input.value) return toast('请选择复习日期');
    payload.due_date = input.value;
  }
  await api(`/api/v1/admin/review/plans/${id}`, { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
  toast('复习计划已更新');
  await loadTodos();
  await loadReviewPlans();
}));

const subjectNames = { general: '综合', chinese: '语文', english: '英语', math: '数学', focus: '专注', music: '音乐' };
const actionNames = { plain: '自定义作业 · 手动打卡', chinese_dictation: '联动听写', english_words: '联动单词', math_quiz: '联动口算', mistake_review: '错题复习 · 自动计划', focus_timer: '联动番茄钟' };
const mathDifficultyNames = { easy: '轻松', standard: '标准', hard: '挑战' };

function formatMathTodoDetail(t) {
  if (t.action_type !== 'math_quiz') return '';
  try {
    const p = JSON.parse(t.action_payload || '{}');
    const parts = [];
    if (p.count) parts.push(`${p.count} 题`);
    if (p.difficulty && mathDifficultyNames[p.difficulty]) parts.push(mathDifficultyNames[p.difficulty]);
    if (p.source === 'ai' || p.ai === true) parts.push('AI出题');
    return parts.length ? ' · ' + parts.join(' · ') : '';
  } catch (e) {
    return '';
  }
}

async function loadTodos() {
  const date = $('todoDate').value || todayStr();
  const data = await api(`/api/v1/todos?date=${encodeURIComponent(date)}`);
  const items = data.items || [];
  const done = items.filter(i => i.status === 'done').length;
  $('todoProgress').textContent = `${done} / ${items.length}`;

  const box = $('todoList');
  box.innerHTML = items.length ? items.map(t => `
    <div class="row-item ${t.status === 'done' ? 'done' : ''}">
      <button class="chk-btn" onclick="toggleTodo(${t.id}, '${t.status === 'done' ? 'pending' : 'done'}')">${t.status === 'done' ? '✓' : ''}</button>
      <div class="row-main">
        <div class="row-title"><span class="tag">${subjectNames[t.subject] || t.subject}</span>${esc(t.title)}</div>
        <div class="row-sub">${actionNames[t.action_type] || t.action_type}${formatMathTodoDetail(t)} · 约 ${t.estimated_min} 分钟 ${t.completed_at ? '· 完成于 ' + t.completed_at : ''}</div>
      </div>
      <button class="btn sm danger" onclick="deleteTodo(${t.id})">删除</button>
    </div>
  `).join('') : '<div class="muted" style="padding:16px 0;">当天还没有作业，右侧可新建或点击“一键套用模板”</div>';
}

window.toggleTodo = async (id, nextStatus) => {
  await api(`/api/v1/todos/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: nextStatus }),
  });
  await loadTodos();
};

window.deleteTodo = async (id) => {
  await api(`/api/v1/todos/${id}`, { method: 'DELETE' });
  toast('已删除任务');
  await loadTodos();
};

let templateDraft = null;
let templateSaving = false;
let templateRowSequence = 0;
const templateActionLabels = {...actionNames, music: '联动 · 音乐页面'};
const templateSubjectLabels = {...subjectNames};

function renderTemplateList() {
  $('applyTplBtn').textContent = cachedTemplates.length > 1 ? '选择作业模板' : cachedTemplates.length === 1 ? '套用常用模板' : '新建常用模板';
  $('templateList').innerHTML = cachedTemplates.map(tp => `
    <div class="row-item">
      <div class="row-main">
        <div class="row-title">${esc(tp.name)}</div>
        <div class="row-sub">包含 ${(tp.items || []).length} 项作业</div>
      </div>
      <div class="template-list-actions">
        <button type="button" class="btn sm" onclick="editTpl(${Number(tp.id)})" ${templateSaving ? 'disabled' : ''}>编辑</button>
        <button type="button" class="btn sm" onclick="applyTpl(${Number(tp.id)})" ${templateSaving ? 'disabled' : ''}>套用到当天</button>
      </div>
    </div>`).join('') || '<div class="muted">还没有模板，可以新建一份常用作业清单。</div>';
}
async function loadTemplates() {
  const data = await api('/api/v1/admin/templates');
  cachedTemplates = data.items || [];
  if (/列表.*刷新/.test($('templateFeedback').textContent)) $('templateFeedback').textContent = '';
  renderTemplateList();
}
function templateRow(item = {}) {
  const raw = typeof item.action_payload === 'string' && item.action_payload.trim() ? item.action_payload : '{}';
  let payload = {}, payloadError = '';
  try { payload = JSON.parse(raw); if (!payload || typeof payload !== 'object' || Array.isArray(payload)) throw new Error(); }
  catch (_) { payloadError = '原任务参数无法安全读取，请删除这一项后重新添加。'; }
  return {key: `template-row-${++templateRowSequence}`, title: String(item.title || ''), subject: String(item.subject || 'general'), action_type: String(item.action_type || 'plain'), estimated_min: String(item.estimated_min ?? 15), raw, payload, payloadError, payloadChanged: false, payloadEdits: Object.create(null)};
}
// Replace edited top-level fields while preserving the original bytes of all
// unknown JSON values (including nested data and integers beyond JS precision).
function patchTemplatePayload(raw, edits) {
  const text = raw.trim(), parts = []; let start = 1, depth = 0, quoted = false, escaped = false;
  for (let i = 1; i < text.length - 1; i++) {
    const char = text[i];
    if (quoted) {if (escaped) escaped = false; else if (char === '\\') escaped = true; else if (char === '"') quoted = false; continue;}
    if (char === '"') quoted = true;
    else if (char === '{' || char === '[') depth++;
    else if (char === '}' || char === ']') depth--;
    else if (char === ',' && depth === 0) {parts.push(text.slice(start, i)); start = i + 1;}
  }
  if (text.slice(start, -1).trim()) parts.push(text.slice(start, -1));
  const seen = new Set(), output = [];
  for (const part of parts) {
    const match = /^\s*("(?:\\.|[^"\\])*")\s*:/.exec(part); const key = match && JSON.parse(match[1]);
    if (!Object.hasOwn(edits, key)) {output.push(part); continue;}
    if (!seen.has(key) && edits[key] !== undefined) output.push(`${JSON.stringify(key)}:${JSON.stringify(edits[key])}`);
    seen.add(key);
  }
  for (const key of Object.keys(edits)) if (!seen.has(key) && edits[key] !== undefined) output.push(`${JSON.stringify(key)}:${JSON.stringify(edits[key])}`);
  return `{${output.join(',')}}`;
}
function templateRowPayload(row) { return row.payloadChanged ? patchTemplatePayload(row.raw, row.payloadEdits) : row.raw; }
function templateSetParameter(row, key, value) {
  if (value === undefined) delete row.payload[key]; else row.payload[key] = value;
  row.payloadEdits[key] = value; row.payloadChanged = true;
}
function templateFingerprint() {
  return templateDraft ? JSON.stringify({name: templateDraft.name, items: templateDraft.items.map(row => ({title: row.title, subject: row.subject, action_type: row.action_type, estimated_min: row.estimated_min, action_payload: templateRowPayload(row)}))}) : '';
}
function templateHasChanges() { return templateDraft && templateDraft.original !== templateFingerprint(); }
function templateStatus(message, error = false) {
  $('templateEditorStatus').textContent = message;
  $('templateEditorStatus').dataset.state = error ? 'error' : 'info';
}
function maySwitchTemplate() {
  if (templateSaving) { toast('正在保存模板，请稍候'); return false; }
  return !templateHasChanges() || window.confirm('当前模板还有未保存的修改。确认放弃这些修改并继续吗？');
}
function openTemplateEditor(template) {
  if (!maySwitchTemplate()) return;
  templateDraft = {id: Number(template?.id || 0), name: String(template?.name || ''), items: (template?.items || [{}]).map(templateRow)};
  templateDraft.original = templateFingerprint();
  $('templateName').value = templateDraft.name;
  $('templateEditorHeading').textContent = templateDraft.id ? '编辑作业模板' : '新建作业模板';
  $('templateEditor').classList.remove('hidden');
  templateStatus('修改只影响下次套用，已经下发的作业保持原样。');
  renderTemplateRows(); $('templateName').focus();
}
window.editTpl = id => {
  const template = cachedTemplates.find(value => Number(value.id) === Number(id));
  if (!template) return toast('模板列表已变化，请刷新后重试');
  openTemplateEditor(template);
};
function templateOptions(labels, value) {
  const known = Object.hasOwn(labels, value);
  return (known ? '' : `<option value="${esc(value)}" selected>原设置：${esc(value)}</option>`) + Object.entries(labels).map(([key, label]) => `<option value="${esc(key)}" ${key === value ? 'selected' : ''}>${esc(label)}</option>`).join('');
}
function templateWordListOptions(row) {
  const subject = row.action_type === 'english_words' ? 'english' : 'chinese';
  const current = row.payload.list_id == null || Number(row.payload.list_id) === 0 ? '' : String(row.payload.list_id);
  const lists = cachedWordLists.filter(list => list.subject === subject && wordListMatchesSavedProfile(list));
  const options = ['<option value="">使用孩子当前年级的默认词表</option>'];
  if (current && !lists.some(list => String(list.id) === current)) options.push(`<option value="${esc(current)}">${row.payload.textbook_id && row.payload.lesson_id && row.payload.school_grade === 1 ? '原教材课文词表' : '原绑定词表（当前年级 / 学期不可用，请修改）'} · 编号 ${esc(current)}</option>`);
  for (const list of lists) options.push(`<option value="${Number(list.id)}">${esc(list.title)}</option>`);
  return {html: options.join(''), value: current};
}
function templateParameters(row) {
  if (row.payloadError) return `<p class="template-editor-status" data-state="error">${esc(row.payloadError)}</p>`;
  const p = row.payload;
  if (row.action_type === 'chinese_dictation' || row.action_type === 'english_words') {
    const options = templateWordListOptions(row);
    return `<label>使用的词表<select data-template-field="list_id">${options.html}</select></label>`;
  }
  if (row.action_type === 'math_quiz') return `<div class="row-2">
    <label>口算题数<input type="number" min="1" max="30" value="${esc(String(p.count ?? 10))}" data-template-field="count" /></label>
    <label>难度<select data-template-field="difficulty">${templateOptions({'': '由孩子选择', easy: '轻松', standard: '标准', hard: '挑战'}, String(p.difficulty || ''))}</select></label>
    <label>出题方式<select data-template-field="source">${templateOptions({standard: '常规题库', ai: 'AI 出题'}, p.source === 'ai' || p.ai === true ? 'ai' : String(p.source || 'standard'))}</select></label>
  </div>`;
  if (row.action_type === 'focus_timer') return `<label>专注计时（分钟）<input type="number" min="1" max="120" value="${esc(String(p.minutes ?? row.estimated_min))}" data-template-field="minutes" /></label>`;
  return '';
}
function renderTemplateRows() {
  if (!templateDraft) return;
  $('templateRows').innerHTML = templateDraft.items.map((row, index) => `<section class="template-task" data-template-key="${row.key}">
    <div class="template-task-head"><h4>任务 ${index + 1}</h4><div class="inline-actions">
      <button type="button" class="btn sm" data-template-task-action="up" aria-label="任务 ${index + 1} 上移" ${index === 0 ? 'disabled' : ''}>上移</button>
      <button type="button" class="btn sm" data-template-task-action="down" aria-label="任务 ${index + 1} 下移" ${index === templateDraft.items.length - 1 ? 'disabled' : ''}>下移</button>
      <button type="button" class="btn sm danger" data-template-task-action="delete" aria-label="删除任务 ${index + 1}">删除</button>
    </div></div>
    <div class="template-task-fields">
      <label>任务内容<input type="text" maxlength="200" value="${esc(row.title)}" data-template-field="title" placeholder="例如：朗读课文两遍" required /></label>
      <div class="row-2"><label>学科<select data-template-field="subject">${templateOptions(templateSubjectLabels, row.subject)}</select></label><label>完成方式<select data-template-field="action_type">${templateOptions(templateActionLabels, row.action_type)}</select></label></div>
      <label>预计用时（分钟）<input type="number" min="1" max="120" value="${esc(row.estimated_min)}" data-template-field="estimated_min" required /></label>
      <div class="template-task-params">${templateParameters(row)}</div>
    </div></section>`).join('');
  $('templateItemCount').textContent = `${templateDraft.items.length} / 50 项`;
  $('templateAddTask').disabled = templateDraft.items.length >= 50;
  refreshTemplateWordListOptions();
}
function refreshTemplateWordListOptions() {
  if (!templateDraft) return;
  $('templateRows').querySelectorAll('[data-template-field="list_id"]').forEach(select => {
    const row = templateDraft.items.find(value => value.key === select.closest('[data-template-key]').dataset.templateKey);
    if (row) {const options = templateWordListOptions(row); select.innerHTML = options.html; select.value = options.value;}
  });
}
function editTemplateField(event) {
  if (!templateDraft || templateSaving) return;
  const control = event.target.closest('[data-template-field]'), element = control?.closest('[data-template-key]');
  if (!element) return;
  const row = templateDraft.items.find(value => value.key === element.dataset.templateKey), key = control.dataset.templateField;
  if (!row) return;
  if (['title', 'subject', 'estimated_min'].includes(key)) row[key] = control.value;
  else if (key === 'action_type') {
    if (row.action_type !== control.value && ['chinese_dictation', 'english_words'].includes(row.action_type)) {
      for (const key of ['list_id', 'textbook_id', 'lesson_id', 'school_grade', 'semester']) templateSetParameter(row, key, undefined);
    }
    row.action_type = control.value; renderTemplateRows();
  } else {
    if (key === 'list_id') {
      const before = row.payload.list_id == null || Number(row.payload.list_id) === 0 ? '' : String(row.payload.list_id);
      if (before !== control.value) {
        templateSetParameter(row, 'textbook_id', undefined); templateSetParameter(row, 'lesson_id', undefined);
        if (control.value) {
          templateSetParameter(row, 'list_id', Number(control.value));
          const list = cachedWordLists.find(value => String(value.id) === control.value);
          if (list && Number.isInteger(list.school_grade) && list.school_grade >= 0) templateSetParameter(row, 'school_grade', list.school_grade);
          if (list && ['first', 'second', 'all'].includes(list.semester)) templateSetParameter(row, 'semester', list.semester);
        } else for (const key of ['list_id', 'school_grade', 'semester']) templateSetParameter(row, key, undefined);
      }
    } else if (key === 'difficulty') { templateSetParameter(row, 'difficulty', control.value || undefined); }
    else if (key === 'source') { templateSetParameter(row, 'source', control.value); if (control.value !== 'ai') templateSetParameter(row, 'ai', undefined); }
    else if (key === 'count' || key === 'minutes') templateSetParameter(row, key, Number(control.value));
    row.payloadChanged = true;
  }
  templateStatus('有未保存的修改。保存后，下次套用会使用这份清单。');
}
function templateRequest() {
  const name = templateDraft.name.trim();
  if (!name || [...name].length > 100) throw new Error('模板名称请填写 1—100 个字');
  if (!templateDraft.items.length || templateDraft.items.length > 50) throw new Error('每份模板需要 1—50 项任务');
  return {name, items: templateDraft.items.map((row, index) => {
    const title = row.title.trim(), minutes = Number(row.estimated_min);
    if (!title || [...title].length > 200) throw new Error(`任务 ${index + 1} 请填写 1—200 字的内容`);
    if (!Object.hasOwn(templateSubjectLabels, row.subject) || !Object.hasOwn(templateActionLabels, row.action_type)) throw new Error(`任务 ${index + 1} 请重新选择学科和完成方式`);
    if (!Number.isInteger(minutes) || minutes < 1 || minutes > 120) throw new Error(`任务 ${index + 1} 的预计用时应为 1—120 分钟`);
    if (row.payloadError) throw new Error(`任务 ${index + 1}：${row.payloadError}`);
    for (const [key, max] of [['count', 30], ['minutes', 120]]) if (row.payload[key] != null && (!Number.isInteger(row.payload[key]) || row.payload[key] < 1 || row.payload[key] > max)) throw new Error(`任务 ${index + 1} 的${key === 'count' ? '口算题数' : '专注时长'}应为 1—${max} 的整数`);
    if (row.payload.difficulty != null && !['easy', 'standard', 'hard'].includes(row.payload.difficulty)) throw new Error(`任务 ${index + 1} 请重新选择口算难度`);
    if (row.payload.list_id != null && (!Number.isSafeInteger(row.payload.list_id) || row.payload.list_id < 0)) throw new Error(`任务 ${index + 1} 请重新选择有效词表`);
    return {title, subject: row.subject, action_type: row.action_type, action_payload: templateRowPayload(row), estimated_min: minutes};
  })};
}
function setTemplateSaving(saving) {
  templateSaving = saving; $('templateEditorFields').disabled = saving;
  $('newTemplateBtn').disabled = saving; $('applyTplBtn').disabled = saving;
  $('templateList').querySelectorAll('button').forEach(button => {button.disabled = saving;});
}
function closeTemplateEditor() { templateDraft = null; $('templateEditor').classList.add('hidden'); }
$('newTemplateBtn').addEventListener('click', () => openTemplateEditor(null));
$('templateName').addEventListener('input', () => { if (templateDraft) {templateDraft.name = $('templateName').value; templateStatus('有未保存的修改。');} });
$('templateRows').addEventListener('input', editTemplateField);
$('templateRows').addEventListener('change', editTemplateField);
$('templateRows').addEventListener('click', event => {
  const button = event.target.closest('[data-template-task-action]'); if (!button || !templateDraft || templateSaving) return;
  const index = templateDraft.items.findIndex(row => row.key === button.closest('[data-template-key]').dataset.templateKey);
  if (index < 0) return;
  const action = button.dataset.templateTaskAction;
  if (action === 'delete') templateDraft.items.splice(index, 1);
  if (action === 'up' && index > 0) [templateDraft.items[index-1], templateDraft.items[index]] = [templateDraft.items[index], templateDraft.items[index-1]];
  if (action === 'down' && index < templateDraft.items.length-1) [templateDraft.items[index+1], templateDraft.items[index]] = [templateDraft.items[index], templateDraft.items[index+1]];
  renderTemplateRows(); templateStatus('有未保存的修改。');
});
$('templateAddTask').addEventListener('click', () => {
  if (!templateDraft || templateSaving || templateDraft.items.length >= 50) return;
  templateDraft.items.push(templateRow()); renderTemplateRows(); templateStatus('已添加空白任务，请填写后保存。');
});
$('templateCancel').addEventListener('click', () => { if (maySwitchTemplate()) closeTemplateEditor(); });
$('templateForm').addEventListener('submit', async event => {
  event.preventDefault(); if (!templateDraft || templateSaving) return;
  let request; try {request = templateRequest();} catch (error) {templateStatus(error.message, true); return;}
  const id = templateDraft.id; setTemplateSaving(true); templateStatus('正在保存模板…');
  try {
    const saved = await api(`/api/v1/admin/templates${id ? '/' + id : ''}`, {method: id ? 'PUT' : 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(request)});
    const value = {...request, ...saved, id: saved.id || id};
    const index = cachedTemplates.findIndex(template => Number(template.id) === Number(value.id));
    if (index < 0) cachedTemplates.push(value); else cachedTemplates[index] = value;
    closeTemplateEditor(); renderTemplateList(); $('templateFeedback').textContent = '模板已保存，下次套用会使用新清单。已下发的作业未改变。'; toast('作业模板已保存');
    try {if (await loadTemplates() === false) $('templateFeedback').textContent = '模板已保存，列表暂未刷新，请稍后重试。';} catch (_) {$('templateFeedback').textContent = '模板已保存，列表稍后刷新即可。';}
  } catch (error) {templateStatus(`未确认保存成功：${error.message}。草稿已保留，可核对后重试。`, true);}
  finally {setTemplateSaving(false);}
});

window.applyTpl = async (id) => {
  if (templateSaving) return toast('正在保存模板，请稍候再套用');
  if (templateDraft?.id === Number(id) && templateHasChanges()) return toast('请先保存或取消模板编辑，再套用这份清单');
  await api('/api/v1/todos/apply-template', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ template_id: id, date: $('todoDate').value || todayStr() }),
  });
  toast('已套用模板并同步到音箱');
  await loadTodos();
};

async function loadWordLists() {
  const data = await api('/api/v1/admin/wordlists');
  cachedWordLists = data.items || [];
  $('wordListsBox').innerHTML = cachedWordLists.map(w => `
    <div class="row-item">
      <div class="row-main">
        <div class="row-title"><span class="tag">${w.subject === 'english' ? '英语' : '语文'}</span>${esc(w.title)}</div>
        <div class="row-sub">${w.school_grade != null && Number(w.school_grade) >= 0 ? esc(schoolGradeLabels[Number(w.school_grade)] || '未指定年级') + ' · ' + esc(w.semester === 'first' ? '上学期' : w.semester === 'second' ? '下学期' : '全年 / 通用') : '学段通用 / 未细分 · ' + esc(w.grade_level)} · 共 ${(w.items || []).length} 项</div>
      </div>
      <div class="inline-actions">
        <button type="button" class="btn sm" onclick="editWL(${w.id})">编辑</button>
        <button type="button" class="btn sm danger" onclick="deleteWL(${w.id})">删除</button>
      </div>
    </div>
  `).join('') || '<div class="muted">暂无词表</div>';
  refreshWordListDropdown();
  refreshTemplateWordListOptions();
}

function resetWordListForm() {
  if ($('wlEditId')) $('wlEditId').value = '';
  if ($('wlFormHeading')) $('wlFormHeading').textContent = '新建听写表 / 单词表';
  if ($('wlCancelEditBtn')) $('wlCancelEditBtn').classList.add('hidden');
  $('wlTitle').value = '';
  $('wlRaw').value = '';
}

window.editWL = (id) => {
  const wl = cachedWordLists.find(x => Number(x.id) === Number(id));
  if (!wl) return toast('未找到该词表，请刷新重试');
  if ($('wlEditId')) $('wlEditId').value = String(wl.id);
  if ($('wlFormHeading')) $('wlFormHeading').textContent = `编辑词表：${wl.title}`;
  if ($('wlCancelEditBtn')) $('wlCancelEditBtn').classList.remove('hidden');
  $('wlTitle').value = wl.title || '';
  $('wlSubject').value = wl.subject || 'chinese';
  if ($('wlSchoolGrade')) $('wlSchoolGrade').value = String(wl.school_grade != null ? wl.school_grade : -1);
  if ($('wlSemester')) $('wlSemester').value = wl.semester || 'all';
  if ($('wlGrade')) $('wlGrade').value = wl.grade_level || 'primary_low';
  syncWordListGradeControls();
  const lines = (wl.items || []).map(it => {
    if (wl.subject === 'english') {
      return [it.word || '', it.phonetic || '', it.meaning || '', it.example || ''].filter((_, idx, arr) => idx === 0 || arr.slice(idx).some(Boolean)).join(' | ');
    }
    return [it.word || '', it.pinyin || '', it.note || ''].filter((_, idx, arr) => idx === 0 || arr.slice(idx).some(Boolean)).join(' | ');
  });
  $('wlRaw').value = lines.join('\n');
  $('wlTitle').focus();
};

$('wlCancelEditBtn')?.addEventListener('click', resetWordListForm);

function wordListMatchesSavedProfile(list) {
  if (list.is_active === false || !savedLearningProfile) return false;
  const year = list.school_grade == null ? -1 : Number(list.school_grade);
  if (year < 0) return list.grade_level === savedLearningProfile.grade_level;
  return year === savedLearningProfile.school_grade && (!list.semester || list.semester === 'all' || list.semester === savedLearningProfile.semester || savedLearningProfile.semester === 'all');
}
function savedSchoolProfile() {
  if (!savedLearningProfile) throw new Error('请先加载已保存的年级设置，再准备作业');
  return {...savedLearningProfile};
}
function refreshWordListDropdown() {
  const action = $('tAction').value;
  const wrap = $('tWordListWrap');
  const mathWrap = $('tMathOptsWrap');
  if (action === 'chinese_dictation' || action === 'english_words') {
    const subj = action === 'english_words' ? 'english' : 'chinese';
    const opts = cachedWordLists.filter(w => w.subject === subj && wordListMatchesSavedProfile(w));
    $('tWordList').innerHTML = '<option value="">默认当前年级 / 学期词表</option>' +
      opts.map(w => `<option value="${w.id}">${esc(w.title)}</option>`).join('');
    wrap.classList.remove('hidden');
  } else {
    wrap.classList.add('hidden');
  }
  if (mathWrap) {
    mathWrap.classList.toggle('hidden', action !== 'math_quiz');
  }
}

window.deleteWL = async (id) => {
  await api(`/api/v1/admin/wordlists/${id}`, { method: 'DELETE' });
  toast('已删除词表');
  await loadWordLists();
};

async function loadMusic() {
  const data = await api('/api/v1/music/playlists');
  const playlists = data.playlists || [];
  const box = $('musicBox');
  box.innerHTML = playlists.map(p => `
    <div class="playlist-hdr">${esc(p.name)}（${p.tracks.length} 首）</div>
    ${p.tracks.length ? p.tracks.map(tr => `
      <div class="row-item">
        <div class="row-main">
          <div class="row-title">${esc(tr.name)}</div>
          <div class="row-sub">${(tr.size / 1024 / 1024).toFixed(2)} MB</div>
        </div>
        <audio src="${esc(tr.stream_url)}" controls preload="none" style="height:28px;max-width:180px;"></audio>
        <button class="btn sm danger" data-delete-playlist="${esc(encodeURIComponent(tr.playlist))}" data-delete-file="${esc(encodeURIComponent(tr.filename))}">删</button>
      </div>
    `).join('') : '<div class="muted" style="padding:6px 0 10px;">空歌单（可右侧上传或放入宿主机音乐目录）</div>'}
  `).join('');
}

window.deleteTrack = async (pl, fn) => {
  await api(`/api/v1/admin/music/${pl}/${fn}`, { method: 'DELETE' });
  toast('已删除音频');
  await loadMusic();
};

const schoolGradeLabels = ['学龄前', '一年级', '二年级', '三年级', '四年级', '五年级', '六年级', '初一', '初二', '初三'];
function legacyGradeForYear(year) { return year === 0 ? 'preschool' : year <= 3 ? 'primary_low' : year <= 6 ? 'primary_high' : 'junior'; }
function inferSchoolGrade(settings) {
  const explicit = Number(settings.school_grade);
  if (settings.school_grade !== '' && settings.school_grade != null && Number.isInteger(explicit) && explicit >= 0 && explicit <= 9) return explicit;
  const label = String(settings.grade_label || '').trim();
  if (/学前|学龄前|幼儿/.test(label)) return 0;
  if (/^[0-9]$/.test(label)) return Number(label);
  for (let n = 7; n <= 9; n++) if (label.includes(schoolGradeLabels[n]) || label.includes(['七', '八', '九'][n - 7] + '年级') || label.includes(n + '年级')) return n;
  for (let n = 1; n <= 6; n++) if (label.includes(schoolGradeLabels[n]) || label.includes(n + '年级')) return n;
  return settings.grade_level === 'preschool' ? 0 : settings.grade_level === 'primary_high' ? 4 : settings.grade_level === 'junior' ? 7 : 1;
}
function selectedSchoolProfile() {
  const year = inferSchoolGrade({school_grade: $('sSchoolGrade') ? $('sSchoolGrade').value : '', grade_level: $('sGradeLevel').value, grade_label: $('sGradeLabel').value});
  const term = $('sSemester') ? $('sSemester').value : 'first';
  return {school_grade: year, semester: ['first', 'second', 'all'].includes(term) ? term : 'first', grade_level: legacyGradeForYear(year), grade_label: schoolGradeLabels[year]};
}
function syncSchoolGradeControls() {
  const node = $('sSchoolGrade'); if (!node) return;
  const year = Math.max(0, Math.min(9, Number(node.value) || 0));
  $('sGradeLevel').value = legacyGradeForYear(year); $('sGradeLabel').value = schoolGradeLabels[year];
}
function syncWordListGradeControls() {
  const node = $('wlSchoolGrade'); if (!node) return;
  const year = Number(node.value); const legacy = $('wlLegacyGradeWrap');
  if (legacy) legacy.classList.toggle('hidden', year >= 0);
  if (year >= 0) $('wlGrade').value = legacyGradeForYear(year);
  if (year < 0 && $('wlSemester')) $('wlSemester').value = 'all';
}
if ($('sSchoolGrade')) $('sSchoolGrade').addEventListener('change', syncSchoolGradeControls);
if ($('wlSchoolGrade')) $('wlSchoolGrade').addEventListener('change', syncWordListGradeControls);

async function loadSettings() {
  const s = await api('/api/v1/admin/settings');
  const schoolGrade = inferSchoolGrade(s);
  savedLearningProfile = {school_grade: schoolGrade, semester: ['first', 'second', 'all'].includes(s.semester) ? s.semester : 'first', grade_level: legacyGradeForYear(schoolGrade), grade_label: schoolGradeLabels[schoolGrade]};
  if ($('sSchoolGrade')) $('sSchoolGrade').value = String(schoolGrade);
  if ($('sSemester')) $('sSemester').value = ['first', 'second', 'all'].includes(s.semester) ? s.semester : 'first';
  $('sGradeLevel').value = legacyGradeForYear(schoolGrade); $('sGradeLabel').value = schoolGradeLabels[schoolGrade];
  if ($('wlSchoolGrade')) $('wlSchoolGrade').value = String(schoolGrade);
  if ($('wlSemester')) $('wlSemester').value = $('sSemester') ? $('sSemester').value : 'first';
  syncWordListGradeControls();
  $('sWakeWord').value = s.wake_word || '小智老师';
  $('sWakePinyin').value = s.wake_word_pinyin || '';
  const cloneZhVoiceOptions = (targetEl) => {
    if (!targetEl || targetEl.dataset.zhCloned === '1') return;
    const source = $('sVoiceZh');
    if (!source) return;
    Array.from(source.children).forEach(node => {
      targetEl.appendChild(node.cloneNode(true));
    });
    targetEl.dataset.zhCloned = '1';
  };
  ['sVoiceStory', 'sVoicePetCat', 'sVoicePetDog', 'sVoicePetBunny'].forEach(id => cloneZhVoiceOptions($(id)));

  const setVoiceSelect = (el, val, fallback) => {
    if (!el) return;
    const target = val != null ? val : fallback;
    if (target && !Array.from(el.options).some(opt => opt.value === target)) {
      const opt = document.createElement('option');
      opt.value = target;
      opt.textContent = `${target}（自定义）`;
      el.appendChild(opt);
    }
    el.value = target;
  };
  setVoiceSelect($('sVoiceZh'), s.tts_voice_zh || 'zh-CN-XiaoxiaoNeural', 'zh-CN-XiaoxiaoNeural');
  setVoiceSelect($('sVoiceEn'), s.tts_voice_en || 'en-US-AriaNeural', 'en-US-AriaNeural');
  setVoiceSelect($('sTtsRate'), s.tts_rate || '+0%', '+0%');
  setVoiceSelect($('sVoiceStory'), s.tts_voice_story || '', '');
  setVoiceSelect($('sVoicePetCat'), s.tts_voice_pet_cat || '', '');
  setVoiceSelect($('sVoicePetDog'), s.tts_voice_pet_dog || '', '');
  setVoiceSelect($('sVoicePetBunny'), s.tts_voice_pet_bunny || '', '');
  $('sAsrURL').value = s.asr_base_url || '';
  $('sAsrModel').value = s.asr_model || 'whisper-1';
  $('sAsrRealtimeURL').value = s.asr_realtime_url || '';
  $('sAsrRealtimeKey').value = '';
  $('sAsrRealtimeKeyHint').textContent = s.asr_realtime_api_key_set === 'true'
    ? '已保存密钥。留空保留。'
    : '请填写实时识别服务的密钥。';
  $('sWakeEnabled').checked = s.wake_word_enabled === 'true';
  $('sAnnounceTodo').checked = s.announce_new_todo !== 'false';
  $('sMusicLock').checked = s.music_require_todos === 'true';
  $('sNightEnabled').checked = s.night_mode_enabled !== 'false';
  $('sNightStart').value = s.night_mode_start || '21:30';
  $('sNightEnd').value = s.night_mode_end || '06:30';
  $('sEyeCareMin').value = s.eye_care_minutes || '20';
  $('sPetIdleSec').value = s.pet_idle_seconds || '60';
  $('sPetKind').value = s.pet_kind || 'cat';
  if ($('sReportEnabled')) $('sReportEnabled').checked = s.report_push_enabled === 'true';
  if ($('sReportRealtime')) $('sReportRealtime').checked = s.report_realtime_events === 'true';
  if ($('sReportTime')) $('sReportTime').value = s.report_push_time || '20:30';
  if ($('sReportWebhook')) $('sReportWebhook').value = s.report_webhook_url || '';
  if ($('botKeyMask')) $('botKeyMask').textContent = s.bot_api_key_masked ? `(${s.bot_api_key_masked})` : '(未配置，微信机器人尚未启用)';
  if ($('sBotApiKey')) $('sBotApiKey').value = '';
  refreshWordListDropdown(); refreshTemplateWordListOptions();
}

// --- Events ---
$('bootRetry').addEventListener('click', init);

function adminAuthPost(action, body) {
  return api(`/api/v1/admin/auth/${action}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

function newAdminPassword(input, confirmation) {
  const password = $(input).value;
  if ([...password].length < 15) throw new Error('新密码需至少 15 个字符');
  if (password !== $(confirmation).value) throw new Error('两次输入的新密码不一致');
  return password;
}

for (const [formId, action, prefix] of [['adminSetupForm', 'setup', 'adminSetup'], ['adminResetForm', 'reset', 'adminReset']]) {
  $(formId).addEventListener('submit', safeAdminAction(async () => {
    try {
      const password = newAdminPassword(`${prefix}Password`, `${prefix}Confirm`);
      const result = await adminAuthPost(action, { password, code: $(`${prefix}Code`).value });
      $(formId).reset();
      $('adminEmailCodeForm').reset();
      $('adminEmailStatus').textContent = '';
      $('adminNewRecoveryCode').value = result.recovery_code;
      showAdminAuthMode('saved');
    } catch (error) {
      $('loginErr').textContent = error.message;
    }
  }));
}

$('forgotAdminPassword').addEventListener('click', () => {
  $('loginForm').reset();
  showAdminAuthMode('reset');
});
$('adminBackToLogin').addEventListener('click', () => {
  $('adminResetForm').reset();
  $('adminEmailCodeForm').reset();
  $('adminEmailStatus').textContent = '';
  showAdminAuthMode('login');
});
$('adminRecoveryContinue').addEventListener('click', () => {
  $('adminNewRecoveryCode').value = '';
  $('loginView').classList.add('hidden');
  $('bootView').classList.remove('hidden');
  init();
});
$('adminEmailCodeForm').addEventListener('submit', safeAdminAction(async () => {
  $('loginErr').textContent = '';
  $('adminEmailStatus').textContent = '';
  try {
    await adminAuthPost('email-code', { email: $('adminRecoveryEmail').value });
    $('adminEmailStatus').textContent = '如果邮箱匹配，会收到 15 分钟内有效的重置码。';
    $('adminResetCode').focus();
  } catch (error) {
    $('loginErr').textContent = error.message;
  }
}));

function clearAdminSecurityCode() {
  $('adminSecurityCode').value = '';
  $('adminSecurityCodeBox').classList.add('hidden');
}
$('adminSecurityClear').addEventListener('click', clearAdminSecurityCode);
document.addEventListener('console:logout', () => {
  clearAdminSecurityCode();
  $('adminSecurityError').textContent = '';
  $('adminChangePasswordForm').reset();
  $('adminOfflineCodeForm').reset();
});
for (const [formId, action, passwordId] of [['adminChangePasswordForm', 'password', 'adminCurrentPassword'], ['adminOfflineCodeForm', 'recovery-code', 'adminOfflinePassword']]) {
  $(formId).addEventListener('submit', safeAdminAction(async () => {
    $('adminSecurityError').textContent = '';
    try {
      const body = { current_password: $(passwordId).value };
      if (action === 'password') body.password = newAdminPassword('adminChangePassword', 'adminChangeConfirm');
      const result = await adminAuthPost(action, body);
      $(formId).reset();
      adminAuthStatus.recovery_code_available = true;
      $('adminSecurityCode').value = result.recovery_code;
      $('adminSecurityCodeBox').classList.remove('hidden');
      $('adminSecurityCode').focus();
    } catch (error) {
      $('adminSecurityError').textContent = error.message;
    }
  }));
}

$('loginForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  try {
    await adminAuthPost('login', { password: $('loginPassword').value });
    $('loginErr').textContent = '';
    $('loginPassword').value = '';
    showApp(true);
    await loadAll();
  } catch (err) {
    $('loginErr').textContent = err.message;
  }
}));

$('logoutBtn').addEventListener('click', safeAdminAction(async () => {
  await api('/api/v1/admin/auth/logout', { method: 'POST' });
  activeChildProfileId = 1;
  showLogin();
}));

function selectSettingsPane(paneName) {
  const target = paneName || 'learning';
  document.querySelectorAll('#settingsSubNav .settings-nav-item').forEach(btn => {
    const active = btn.dataset.settingsPane === target;
    btn.classList.toggle('active', active);
    if (active) btn.setAttribute('aria-current', 'true');
    else btn.removeAttribute('aria-current');
  });
  document.querySelectorAll('#tab-settings .settings-pane').forEach(pane => {
    pane.classList.toggle('active', pane.dataset.settingsPane === target);
  });
  const saveBar = $('settingsSaveBar');
  if (saveBar) {
    const needsSave = target === 'learning' || target === 'voice' || target === 'integrations';
    saveBar.classList.toggle('hidden', !needsSave);
  }
  if (target === 'children') loadChildProfiles();
  if (target === 'schedules') loadSchedules();
  if (target === 'devices') loadDevices();
  if (target === 'ota') loadOta();
}

$('settingsSubNav')?.addEventListener('click', (e) => {
  const btn = e.target.closest('.settings-nav-item');
  if (!btn) return;
  selectSettingsPane(btn.dataset.settingsPane);
});

$('devicesList')?.addEventListener('change', safeAdminAction(async (e) => {
  const otaSel = e.target.closest('[data-dev-ota-channel]');
  if (otaSel) {
    const devId = otaSel.dataset.devOtaChannel;
    otaSel.disabled = true;
    try {
      await api(`/api/v1/admin/devices/${encodeURIComponent(devId)}/ota-channel`, {method: 'PATCH', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({channel: otaSel.value})});
      toast(otaSel.value === 'test' ? '设备已加入测试通道' : '设备已恢复稳定通道');
      await loadDevices();
    } finally {
      otaSel.disabled = false;
    }
    return;
  }
  const sel = e.target.closest('[data-dev-profile]');
  if (!sel) return;
  const devId = sel.dataset.devProfile;
  const pid = Number(sel.value) || 1;
  await api(`/api/v1/admin/devices/${encodeURIComponent(devId)}/profile`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ profile_id: pid }),
  });
  toast('已绑定设备对应的孩子档案并通知音箱切换');
  await loadDevices();
}));

$('refreshDevicesBtn')?.addEventListener('click', () => loadDevices());

$('devicesList')?.addEventListener('click', safeAdminAction(async (e) => {
  const pingBtn = e.target.closest('[data-dev-ping]');
  if (pingBtn) {
    const id = pingBtn.dataset.devPing;
    await api(`/api/v1/admin/devices/${encodeURIComponent(id)}/ping`, { method: 'POST' });
    toast('已向该设备发送语音点名播报');
    return;
  }
  const volBtn = e.target.closest('[data-dev-vol]');
  if (volBtn) {
    const id = volBtn.dataset.devVol;
    const sel = $('devicesList').querySelector(`[data-dev-vol-val="${CSS.escape(id)}"]`);
    const vol = sel ? Number(sel.value) : 60;
    const res = await api(`/api/v1/admin/devices/${encodeURIComponent(id)}/control`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action: 'volume', volume: vol }),
    });
    toast(res.message || `音量已调整为 ${vol}%`);
    await loadDevices();
    return;
  }
  const nightBtn = e.target.closest('[data-dev-night]');
  if (nightBtn) {
    const id = nightBtn.dataset.devNight;
    const en = nightBtn.dataset.nightNext === '1';
    const res = await api(`/api/v1/admin/devices/${encodeURIComponent(id)}/control`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action: 'night_mode', enabled: en }),
    });
    toast(res.message || (en ? '已切入夜间护眼' : '已退出夜间模式'));
    await loadDevices();
    return;
  }
  const stopBtn = e.target.closest('[data-dev-stop]');
  if (stopBtn) {
    const id = stopBtn.dataset.devStop;
    await api(`/api/v1/admin/devices/${encodeURIComponent(id)}/control`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action: 'stop_audio' }),
    });
    toast('已远程停止设备当前播放');
    return;
  }
  const diagBtn = e.target.closest('[data-dev-diag]');
  if (diagBtn) {
    const id = diagBtn.dataset.devDiag;
    const pre = $('devicesList').querySelector(`[data-dev-diag-box="${CSS.escape(id)}"]`);
    if (pre && !pre.classList.contains('hidden')) { pre.classList.add('hidden'); return; }
    const d = await api(`/api/v1/admin/devices/${encodeURIComponent(id)}/diagnostics`);
    if (pre) {
      pre.textContent = d.report ? `上报时间：${d.last_diag_at || '-'}\n\n${d.report}` : '该设备暂未上报诊断日志（升级到 v1.14.0 后在异常或重连时会自动上报）。';
      pre.classList.remove('hidden');
    }
    return;
  }
  const renameBtn = e.target.closest('[data-dev-rename]');
  if (renameBtn) {
    const id = renameBtn.dataset.devRename;
    const cur = renameBtn.dataset.devName || '';
    const next = prompt('请输入设备名称（如：书房小爱、卧室小爱）：', cur);
    if (next === null) return;
    await api(`/api/v1/admin/devices/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: next.trim() }),
    });
    toast('设备名称已更新');
    await loadDevices();
    return;
  }
  const delBtn = e.target.closest('[data-dev-del]');
  if (delBtn) {
    const id = delBtn.dataset.devDel;
    if (!confirm('确定要移除这台离线设备的记录吗？（该设备重新联网后会自动重新登记）')) return;
    await api(`/api/v1/admin/devices/${encodeURIComponent(id)}`, { method: 'DELETE' });
    toast('已移除设备记录');
    await loadDevices();
  }
}));

$('todoDate').addEventListener('change', () => loadTodos());
$('tAction').addEventListener('change', refreshWordListDropdown);
$('applyTplBtn').addEventListener('click', () => {
  if (cachedTemplates.length === 1) return applyTpl(cachedTemplates[0].id);
  $('templateManager').scrollIntoView?.({block: 'start'});
  if (cachedTemplates.length === 0) return openTemplateEditor(null);
  $('templateList').querySelector('button')?.focus();
});

$('todoForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  const action = $('tAction').value;
  const payloadObj = {};
  if (action === 'chinese_dictation' || action === 'english_words') {
    const lid = $('tWordList').value;
    if (lid) payloadObj.list_id = Number(lid);
  } else if (action === 'focus_timer') {
    payloadObj.minutes = Number($('tMinutes').value) || 20;
  } else if (action === 'math_quiz') {
    const cnt = Math.max(1, Math.min(30, Number($('tMathCount')?.value) || 10));
    payloadObj.count = cnt;
    const diff = $('tMathDifficulty')?.value || '';
    if (diff) payloadObj.difficulty = diff;
    const src = $('tMathSource')?.value || 'standard';
    if (src === 'ai') payloadObj.source = 'ai';
  }
  await api('/api/v1/todos', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      task_date: $('todoDate').value || todayStr(),
      title: $('tTitle').value.trim(),
      subject: $('tSubject').value,
      action_type: action,
      action_payload: JSON.stringify(payloadObj),
      estimated_min: Number($('tMinutes').value) || 15,
      announce_tts: $('tAnnounce').checked,
    }),
  });
  $('tTitle').value = '';
  toast('作业已下发并同步到 LX04');
  await loadTodos();
}));

$('wlForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  const subj = $('wlSubject').value;
  const lines = $('wlRaw').value.split('\n').map(l => l.trim()).filter(Boolean);
  if (!lines.length) return toast('请至少输入一行内容');
  const items = lines.map(line => {
    const p = line.split('|').map(s => s.trim());
    if (subj === 'english') {
      return { word: p[0] || '', phonetic: p[1] || '', meaning: p[2] || '', example: p[3] || '' };
    }
    return { word: p[0] || '', pinyin: p[1] || '', note: p[2] || '' };
  });
  const editId = $('wlEditId') ? $('wlEditId').value.trim() : '';
  const url = editId ? `/api/v1/admin/wordlists/${encodeURIComponent(editId)}` : '/api/v1/admin/wordlists';
  await api(url, {
    method: editId ? 'PUT' : 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      subject: subj,
      title: $('wlTitle').value.trim(),
      grade_level: $('wlGrade').value,
      school_grade: $('wlSchoolGrade') ? Number($('wlSchoolGrade').value) : -1,
      semester: $('wlSemester') ? $('wlSemester').value : 'all',
      items,
      is_active: true,
    }),
  });
  resetWordListForm();
  toast(editId ? '词表已更新' : '词表已保存');
  await loadWordLists();
}));

$('musicForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  const fd = new FormData();
  fd.append('playlist', $('mPlaylist').value.trim() || '儿歌与流行');
  fd.append('file', $('mFile').files[0]);
  try {
    await api('/api/v1/admin/music/upload', { method: 'POST', body: fd });
    $('mFile').value = '';
    toast('上传成功');
    await loadMusic();
  } catch (err) {
    toast('上传失败: ' + err.message);
  }
}));

$('refreshMusicBtn').addEventListener('click', () => loadMusic());

$('settingsForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  if (!savedLearningProfile) return toast('设置尚未读取成功，请先重试加载再保存');
  const profile = selectedSchoolProfile();
  await api('/api/v1/admin/settings', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      ...profile,
      school_grade: String(profile.school_grade),
      wake_word: $('sWakeWord').value.trim(),
      wake_word_pinyin: $('sWakePinyin').value.trim(),
      wake_word_enabled: String($('sWakeEnabled').checked),
      tts_voice_zh: $('sVoiceZh').value,
      tts_voice_en: $('sVoiceEn').value,
      tts_rate: $('sTtsRate') ? $('sTtsRate').value : '+0%',
      tts_voice_story: $('sVoiceStory') ? $('sVoiceStory').value : '',
      tts_voice_pet_cat: $('sVoicePetCat') ? $('sVoicePetCat').value : '',
      tts_voice_pet_dog: $('sVoicePetDog') ? $('sVoicePetDog').value : '',
      tts_voice_pet_bunny: $('sVoicePetBunny') ? $('sVoicePetBunny').value : '',
      asr_base_url: $('sAsrURL').value.trim(),
      asr_model: $('sAsrModel').value.trim(),
      asr_realtime_url: $('sAsrRealtimeURL').value.trim(),
      asr_realtime_api_key: $('sAsrRealtimeKey').value.trim(),
      announce_new_todo: String($('sAnnounceTodo').checked),
      music_require_todos: String($('sMusicLock').checked),
      night_mode_enabled: String($('sNightEnabled').checked),
      night_mode_start: $('sNightStart').value.trim() || '21:30',
      night_mode_end: $('sNightEnd').value.trim() || '06:30',
      eye_care_minutes: $('sEyeCareMin').value.trim() || '20',
      pet_idle_seconds: $('sPetIdleSec').value.trim() || '60',
      pet_kind: $('sPetKind').value || 'cat',
      report_push_enabled: $('sReportEnabled') ? String($('sReportEnabled').checked) : 'false',
      report_realtime_events: $('sReportRealtime') ? String($('sReportRealtime').checked) : 'false',
      report_push_time: ($('sReportTime') && $('sReportTime').value.trim()) || '20:30',
      report_webhook_url: $('sReportWebhook') ? $('sReportWebhook').value.trim() : '',
      bot_api_key: $('sBotApiKey') ? $('sBotApiKey').value.trim() : '',
    }),
  });
  savedLearningProfile = {...profile}; refreshWordListDropdown(); refreshTemplateWordListOptions();
  if ($('sBotApiKey')) $('sBotApiKey').value = '';
  toast('设置已保存并通知音箱同步');
  const refreshed = await Promise.all([loadSettings(), loadOverview()]);
  if (refreshed.includes(false)) toast('设置已保存，页面暂未刷新，请稍后重试');
}));

function previewTtsVoice(lang, voice, sampleText, rateOverride) {
  const audio = $('previewAudio');
  const rate = rateOverride || ($('sTtsRate') ? $('sTtsRate').value : '+0%');
  audio.src = `/api/v1/tts?lang=${encodeURIComponent(lang)}&voice=${encodeURIComponent(voice)}&rate=${encodeURIComponent(rate)}&text=${encodeURIComponent(sampleText)}`;
  audio.classList.remove('hidden');
  audio.play().catch(() => toast('音频加载失败，请检查网络'));
}

$('testTtsBtn').addEventListener('click', () => {
  previewTtsVoice('zh', $('sVoiceZh').value, '你好，我是小智老师，今天的作业已经准备好了。');
});

$('testTtsEnBtn')?.addEventListener('click', () => {
  previewTtsVoice('en', $('sVoiceEn').value, 'Hello! I am your study buddy. Let us practice English together!');
});

$('testTtsStoryBtn')?.addEventListener('click', () => {
  const voice = ($('sVoiceStory') && $('sVoiceStory').value) || $('sVoiceZh').value;
  const rawRate = $('sTtsRate') ? $('sTtsRate').value : '+0%';
  const storyRate = rawRate === '+0%' ? '-6%' : rawRate;
  previewTtsVoice('zh', voice, '很久很久以前，有一只爱看星星的小狐狸，每天都会在树下读书。', storyRate);
});

$('testTtsPetBtn')?.addEventListener('click', () => {
  const kind = ($('sPetKind') && $('sPetKind').value) || 'cat';
  const map = {
    cat: { sel: 'sVoicePetCat', def: 'zh-CN-XiaoxiaoNeural', line: '喵呜，我是小橘，今天也要一起认真打卡拿星星哦！' },
    dog: { sel: 'sVoicePetDog', def: 'zh-CN-YunxiNeural', line: '汪汪，我是豆包，写完作业我陪你玩一会儿！' },
    bunny: { sel: 'sVoicePetBunny', def: 'zh-CN-XiaoyiNeural', line: '蹦蹦跳跳，我是棉棉，今天想先学哪一门呢？' },
  };
  const cfg = map[kind] || map.cat;
  const voice = ($(cfg.sel) && $(cfg.sel).value) || cfg.def;
  previewTtsVoice('zh', voice, cfg.line);
});

let lastGeneratedBotKey = '';

function buildOctopOnboardingPrompt(token) {
  const origin = window.location.origin;
  const tok = token || '<请替换为你的BOT_API_KEY>';
  return [
    '请帮我自动接入/升级家里的 LX04 StudyHub 学习桌面技能（v1.15），支持查作业进度、转发布置作业、给指定音箱传话、奖惩星星、点播故事、查看多台设备、远程调音量/夜间模式，以及按孩子姓名隔离管理多孩子档案。',
    `StudyHub 地址：${origin}`,
    `机器人令牌：${tok}`,
    '请你直接执行下面这条一键安装与自检命令，把最新技能装到你的 Octop 工作区并验证连通性（完成后把今日作业日报发给我确认，切勿在回复里打印令牌）：',
    `curl -fsSL -H "Authorization: Bearer ${tok}" "${origin}/api/v1/bot/install.sh?url=${encodeURIComponent(origin)}" | bash`,
    '如果无法运行安装脚本，也可以直接用 Bearer 令牌调用：GET /api/v1/bot/summary、GET /api/v1/bot/devices、GET /api/v1/bot/profiles、POST /api/v1/bot/todos、POST /api/v1/bot/message、POST /api/v1/bot/stars、POST /api/v1/bot/story、POST /api/v1/bot/device-control、POST /api/v1/bot/command。',
  ].join('\n');
}

async function copyTextReliable(text, targetInput) {
  if (window.isSecureContext && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch (_) {
      // Fall through to execCommand fallback
    }
  }
  let el = targetInput;
  let temp = null;
  if (!el) {
    temp = document.createElement('textarea');
    temp.value = text;
    temp.setAttribute('readonly', '');
    temp.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0;';
    document.body.appendChild(temp);
    el = temp;
  }
  const prevReadOnly = el.readOnly;
  try {
    el.readOnly = false;
    el.focus();
    el.select();
    el.setSelectionRange(0, text.length);
    const ok = document.execCommand('copy');
    el.readOnly = prevReadOnly;
    if (temp) document.body.removeChild(temp);
    return !!ok;
  } catch (_) {
    el.readOnly = prevReadOnly;
    if (temp) document.body.removeChild(temp);
    return false;
  }
}

$('genBotKeyBtn')?.addEventListener('click', async () => {
  const bytes = new Uint8Array(18);
  crypto.getRandomValues(bytes);
  const token = 'bot-' + Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
  lastGeneratedBotKey = token;
  const el = $('sBotApiKey');
  if (el) {
    el.type = 'text';
    el.value = token;
  }
  const wrap = $('octopPromptWrap');
  const box = $('octopPromptBox');
  if (wrap && box) {
    box.value = buildOctopOnboardingPrompt(token);
    wrap.classList.remove('hidden');
  }
  const copied = await copyTextReliable(token, el);
  toast(copied
    ? '已生成并复制新令牌！请先点底部「保存设置」，再点「复制给 Octop 的接入指令」'
    : '已生成新令牌（已填在输入框中），请先点底部「保存设置」，再复制下方接入指令');
});

$('copyOctopPromptBtn')?.addEventListener('click', async () => {
  const typed = $('sBotApiKey') ? $('sBotApiKey').value.trim() : '';
  const tok = typed || lastGeneratedBotKey;
  const prompt = buildOctopOnboardingPrompt(tok);
  const wrap = $('octopPromptWrap');
  const box = $('octopPromptBox');
  if (wrap && box) {
    box.value = prompt;
    wrap.classList.remove('hidden');
  }
  const copied = await copyTextReliable(prompt, box);
  if (!tok) {
    toast(copied
      ? '已复制指令模板（当前不含令牌，请先点「一键生成令牌」并保存后再复制）'
      : '已展开指令模板（不含令牌，请先点「一键生成令牌」并保存）');
  } else if (copied) {
    toast('已复制到剪贴板！确保已点保存设置，直接发给微信里的 Octop 即可');
  } else {
    toast('浏览器限制自动复制，已为你选中下方文本框，请直接按 Ctrl/Cmd+C 或长按复制');
  }
});

$('testReportBtn')?.addEventListener('click', safeAdminAction(async () => {
  const url = $('sReportWebhook') ? $('sReportWebhook').value.trim() : '';
  toast('正在发送测试日报...');
  await api('/api/v1/admin/report/test', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ webhook_url: url }),
  });
  toast('测试日报已成功推送！');
}));


function esc(s) {
  return String(s || '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

// --- Stars & Wish List ---
async function loadStars() {
  try {
    const s = await api('/api/v1/stars');
    $('starTotalBadge').textContent = `★ ${s.total_stars} 颗`;
    $('starStreakBadge').textContent = `今日 +${s.today_stars} 颗 · 连续打卡 ${s.streak_days} 天`;
    $('starBadgesBox').innerHTML = (s.badges && s.badges.length)
      ? s.badges.map(b => `<span class="tag">${esc(b)}</span>`).join('')
      : '<span class="muted">完成作业即可解锁成长勋章</span>';

    $('rewardsBox').innerHTML = (s.rewards || []).map(r => {
      const can = s.total_stars >= r.star_cost;
      return `
        <div class="row-item">
          <div class="row-main">
            <div class="row-title">${esc(r.title)} <span class="tag">需 ${r.star_cost} ★</span></div>
            <div class="row-sub">${can ? '已攒够，可随时兑换！' : `还差 ${r.star_cost - s.total_stars} 颗星`} · 已兑换 ${r.redeemed_count} 次</div>
          </div>
          <button class="btn sm ${can ? 'primary' : ''}" ${can ? '' : 'disabled'} onclick="redeemReward(${r.id})">兑换</button>
          <button class="btn sm danger" onclick="deleteReward(${r.id})">删</button>
        </div>
      `;
    }).join('') || '<div class="muted">暂无心愿</div>';

    $('starLogsBox').innerHTML = (s.recent_logs || []).map(l => `
      <div class="row-item">
        <div class="row-main">
          <div class="row-title">${l.delta > 0 ? `+${l.delta} ★` : `${l.delta} ★`} · ${esc(l.reason)}</div>
          <div class="row-sub">${esc(l.created_at)}</div>
        </div>
      </div>
    `).join('') || '<div class="muted">暂无记录</div>';
  } catch (e) {$('starTotalBadge').textContent = '暂不可用'; $('starStreakBadge').textContent = ''; sectionLoadError('rewardsBox', '心愿单', e, 'loadStars'); sectionLoadError('starLogsBox', '星星记录', e, 'loadStars');}
}

window.redeemReward = async (id) => {
  try {
    await api(`/api/v1/admin/rewards/${id}/redeem`, { method: 'POST' });
    toast('心愿兑换成功！快去表扬孩子吧');
    await loadStars();
  } catch (err) { toast(err.message); }
};

window.deleteReward = async (id) => {
  await api(`/api/v1/admin/rewards/${id}`, { method: 'DELETE' });
  toast('已删除心愿');
  await loadStars();
};

$('starAdjustForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  await api('/api/v1/admin/stars/adjust', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ delta: Number($('starDelta').value), reason: $('starReason').value.trim() }),
  });
  $('starReason').value = '';
  toast('星星已更新并同步到 LX04');
  await loadStars();
}));

$('rewardForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  await api('/api/v1/admin/rewards', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title: $('rwTitle').value.trim(), star_cost: Number($('rwCost').value) }),
  });
  $('rwTitle').value = '';
  toast('新心愿已添加');
  await loadStars();
}));

function renderParsedHomeworkPreview(parsed, profile) {
  lastParsedHomework = {...parsed, _profile: profile};
  const html = [];
  if (parsed.todos && parsed.todos.length) {
    html.push(`<div class="row-sub"><b>解析出 ${parsed.todos.length} 项作业：</b></div>`);
    parsed.todos.forEach(t => html.push(`<div class="row-item"><div class="row-main"><div class="row-title"><span class="tag">${subjectNames[t.subject] || t.subject}</span>${esc(t.title)}</div><div class="row-sub">${actionNames[t.action_type] || t.action_type} · 约 ${t.estimated_min || 15} 分钟</div></div></div>`));
  }
  if (parsed.chinese_words && parsed.chinese_words.length) {
    html.push(`<div class="row-sub" style="margin-top:8px;"><b>自动生成语文田字格词表 (${parsed.chinese_words.length} 词)：</b>${parsed.chinese_words.map(w => esc(w.word)).join('、')}</div>`);
  }
  if (parsed.english_words && parsed.english_words.length) {
    html.push(`<div class="row-sub" style="margin-top:6px;"><b>自动生成英语词卡 (${parsed.english_words.length} 词)：</b>${parsed.english_words.map(w => esc(w.word)).join(', ')}</div>`);
  }
  $('aiHwPreview').innerHTML = html.join('') || '<div class="muted">未识别出具体任务</div>';
  $('aiHwApplyBtn').classList.toggle('hidden', !html.length);
}

// --- WeChat AI Homework Parser (Text & Photo) ---
$('aiHwParseBtn').addEventListener('click', async () => {
  const raw = $('aiHwRaw').value.trim();
  if (!raw) return toast('请先粘贴作业文字');
  $('aiHwParseBtn').disabled = true;
  $('aiHwParseBtn').textContent = 'AI 解析中...';
  try {
    const profile = savedSchoolProfile();
    const parsed = await api('/api/v1/admin/ai/parse-homework', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text: raw, ...profile }),
    });
    renderParsedHomeworkPreview(parsed, profile);
  } catch (err) {
    toast('解析失败: ' + err.message);
  } finally {
    $('aiHwParseBtn').disabled = false;
    $('aiHwParseBtn').textContent = 'AI 智能拆解作业与词表';
  }
});

$('aiHwPhotoBtn')?.addEventListener('click', () => $('aiHwPhotoFile')?.click());

$('aiHwPhotoFile')?.addEventListener('change', async () => {
  const file = $('aiHwPhotoFile').files?.[0];
  if (!file) return;
  $('aiHwPhotoBtn').disabled = true;
  $('aiHwPhotoBtn').textContent = 'AI 识图中...';
  try {
    const profile = savedSchoolProfile();
    const fd = new FormData();
    fd.append('image', file);
    fd.append('school_grade', String(profile.school_grade));
    fd.append('semester', profile.semester);
    fd.append('grade_level', profile.grade_level);
    if ($('aiHwRaw').value.trim()) fd.append('note', $('aiHwRaw').value.trim());
    const parsed = await api('/api/v1/admin/ai/parse-homework-image', { method: 'POST', body: fd });
    renderParsedHomeworkPreview(parsed, profile);
    toast('图片作业识别完成，请核对后点「一键全部下发到 LX04」');
  } catch (err) {
    toast('图片识别失败: ' + err.message);
  } finally {
    $('aiHwPhotoFile').value = '';
    $('aiHwPhotoBtn').disabled = false;
    $('aiHwPhotoBtn').textContent = '拍照 / 选图识别作业';
  }
});

$('aiHwApplyBtn').addEventListener('click', async () => {
  if (!lastParsedHomework) return;
  const date = $('todoDate').value || todayStr();
  const profile = lastParsedHomework._profile || savedSchoolProfile();
  const activeProfile = savedSchoolProfile();
  if (profile.school_grade !== activeProfile.school_grade || profile.semester !== activeProfile.semester) return toast('孩子的年级或学期已更改，请按新设置重新解析这份作业');
  const grade = profile.grade_level;
  let cnListId = 0, enListId = 0;

  try {
    if (lastParsedHomework.chinese_words && lastParsedHomework.chinese_words.length) {
      const wl = await api('/api/v1/admin/wordlists', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ subject: 'chinese', title: `${date} 作业生字听写`, grade_level: grade, school_grade: profile.school_grade, semester: profile.semester, items: lastParsedHomework.chinese_words, is_active: true }),
      });
      cnListId = wl.id;
    }
    if (lastParsedHomework.english_words && lastParsedHomework.english_words.length) {
      const wl = await api('/api/v1/admin/wordlists', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ subject: 'english', title: `${date} 作业英语词卡`, grade_level: grade, school_grade: profile.school_grade, semester: profile.semester, items: lastParsedHomework.english_words, is_active: true }),
      });
      enListId = wl.id;
    }
    for (const t of (lastParsedHomework.todos || [])) {
      const payload = {};
      if (t.action_type === 'chinese_dictation' && cnListId) payload.list_id = cnListId;
      if (t.action_type === 'english_words' && enListId) payload.list_id = enListId;
      if (t.action_type === 'focus_timer') payload.minutes = t.estimated_min || 20;
      if (t.action_type === 'math_quiz') payload.count = 10;
      await api('/api/v1/todos', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          task_date: date,
          title: t.title,
          subject: t.subject || 'general',
          action_type: t.action_type || 'plain',
          action_payload: JSON.stringify(payload),
          estimated_min: t.estimated_min || 15,
          announce_tts: true,
        }),
      });
    }
    $('aiHwRaw').value = '';
    $('aiHwPreview').innerHTML = '';
    $('aiHwApplyBtn').classList.add('hidden');
    lastParsedHomework = null;
    toast('已全部下发词表与作业并同步到 LX04！');
    const refreshed = await Promise.allSettled([loadTodos(), loadWordLists()]);
    if (refreshed.some(result => result.status === 'rejected')) toast('作业已下发，列表暂未刷新，请稍后查看');
  } catch (err) {
    toast('下发中断：' + err.message + '。请先核对已下发的作业，再重试未完成的部分');
  }
});

// --- OTA Wireless Firmware ---
async function loadOta() {
  try {
    const data = await api('/api/v1/admin/ota/releases');
    const items = data.items || [], channels = data.channels || {};
    const stable = items.find(item => Number(item.version_code) === Number(channels.stable));
    const test = items.find(item => Number(item.version_code) === Number(channels.test));
    $('otaStatusBox').innerHTML = stable
      ? `稳定版：<b>v${esc(stable.version_name)}</b> (build ${stable.version_code}) · ${(stable.size_bytes / 1048576).toFixed(1)} MB<br>测试版：${test ? `<b>v${esc(test.version_name)}</b> (build ${test.version_code})` : '未单独指定，跟随稳定版'}`
      : '暂未上传可用更新，可在下方上传安装包';
    $('otaCode').value = items.length ? Math.max(...items.map(item => Number(item.version_code) || 0)) + 1 : 2;
    $('otaReleasesBox').innerHTML = items.length ? items.map(item => {
      const code = Number(item.version_code), isStable = code === Number(channels.stable), isTest = code === Number(channels.test);
      const stableAction = isStable ? '' : `<button type="button" class="btn sm" data-ota-promote="stable" data-ota-code="${code}">${code < Number(channels.stable) ? '回滚稳定版到此版本' : '设为稳定版'}</button>`;
      const testAction = isTest ? '' : `<button type="button" class="btn sm" data-ota-promote="test" data-ota-code="${code}">设为测试版</button>`;
      return `<div class="row-item"><div class="row-main"><div class="row-title">${isStable ? '<span class="tag">稳定版</span>' : ''}${isTest ? '<span class="tag">测试版</span>' : ''}v${esc(item.version_name)} · build ${code}</div><div class="row-sub">${(item.size_bytes / 1048576).toFixed(1)} MB · ${esc(item.updated_at || '')} · SHA-256 ${esc(String(item.sha256 || '').slice(0, 16))}…<br>${esc(item.notes || '无更新说明')}</div></div><div class="inline-actions">${stableAction}${testAction}</div></div>`;
    }).join('') : '<p class="muted">暂无历史版本</p>';
  } catch (e) {
    sectionLoadError('otaStatusBox', '更新信息', e, 'loadOta');
    sectionLoadError('otaReleasesBox', '历史版本', e, 'loadOta');
  }
}

$('refreshOtaReleases').addEventListener('click', () => loadOta());
$('otaReleasesBox').addEventListener('click', safeAdminAction(async event => {
  const button = event.target.closest('[data-ota-promote]');
  if (!button) return;
  const channel = button.dataset.otaPromote, code = Number(button.dataset.otaCode);
  await api('/api/v1/admin/ota/promote', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({channel, version_code: code})});
  toast(channel === 'test' ? '测试通道已切换' : '稳定通道已重新发布');
  await Promise.all([loadOta(), loadDevices()]);
}));

$('otaForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  const fd = new FormData();
  fd.append('version_code', $('otaCode').value);
  fd.append('version_name', $('otaName').value.trim());
  fd.append('notes', $('otaNotes').value.trim());
  fd.append('channel', $('otaChannel').value);
  fd.append('file', $('otaFile').files[0]);
  try {
    toast('正在上传更新安装包…');
    await api('/api/v1/admin/ota/upload', { method: 'POST', body: fd });
    $('otaFile').value = '';
    toast($('otaChannel').value === 'test' ? '测试版已发布，仅测试设备可见' : '稳定版已发布，音箱将提示安装');
    await Promise.all([loadOta(), loadDevices()]);
  } catch (err) {
    toast('更新上传未完成：' + err.message);
  }
}));

// --- Parent Real-Time Messages & Poems ---
async function loadMessages() {
  try {
    const res = await api('/api/v1/admin/messages');
    const items = res.items || [];
    $('msgList').innerHTML = items.slice(0, 6).map(m => `
      <div class="row-item">
        <div class="row-main">
          <div class="row-title"><span class="tag">${esc(m.sender)}</span>${esc(m.content)}</div>
          <div class="row-sub">${esc(m.created_at)} ${m.reply_text ? `｜ <b>孩子语音回复：${esc(m.reply_text)}</b> (${esc(m.replied_at)})` : '｜ 等待孩子回复'}</div>
        </div>
      </div>
    `).join('') || '<div class="muted">暂无传话记录</div>';
  } catch (e) {sectionLoadError('msgList', '留言', e, 'loadMessages');}
}

$('msgForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  const deviceId = $('msgTargetDevice') ? $('msgTargetDevice').value : '';
  await api('/api/v1/admin/messages', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      sender: $('msgSender').value.trim() || '爸爸妈妈',
      content: $('msgContent').value.trim(),
      device_id: deviceId,
    }),
  });
  $('msgContent').value = '';
  toast(deviceId ? '已定向推送到指定设备并语音播报！' : '已实时推送到 LX04 并语音播报！');
  await loadMessages();
}));

// --- Multi-Child Profiles & PWA Service Worker ---
async function loadChildProfiles() {
  try {
    const res = await api('/api/v1/admin/profiles');
    const items = res.items || [];
    cachedChildProfiles = items;
    if ($('childrenNavCount')) $('childrenNavCount').textContent = String(items.length || 1);
    const sel = $('childProfileSelect');
    if (sel) {
      if (items.length > 1) {
        sel.innerHTML = items.map(c =>
          `<option value="${c.id}" ${Number(c.id) === Number(activeChildProfileId) ? 'selected' : ''}>${esc(c.name)}（${esc(c.grade_label || '')}）</option>`
        ).join('');
        sel.classList.remove('hidden');
      } else {
        activeChildProfileId = 1;
        sel.classList.add('hidden');
      }
    }
    const listBox = $('childProfilesList');
    if (listBox) {
      listBox.innerHTML = items.map(c => `
        <div class="row-item">
          <div class="row-main">
            <div class="row-title">${esc(c.name)} ${c.is_default ? '<span class="tag">默认</span>' : ''} ${Number(c.id) === Number(activeChildProfileId) ? '<span class="device-badge online">当前查看</span>' : ''}</div>
            <div class="row-sub">${esc(schoolGradeLabels[Number(c.school_grade)] || c.grade_label || '一年级')} · ${c.semester === 'second' ? '下学期' : c.semester === 'all' ? '全年基础' : '上学期'} · 桌宠：${esc(devicePetNames[c.pet_kind] || c.pet_kind || '小橘')}</div>
          </div>
          <div class="inline-actions">
            ${Number(c.id) !== Number(activeChildProfileId) ? `<button type="button" class="btn sm" onclick="switchChildProfile(${c.id})">切换查看</button>` : ''}
            <button type="button" class="btn sm" onclick="renameChildProfile(${c.id}, '${esc(c.name).replace(/'/g, "\\'")}')">改名</button>
            ${!c.is_default ? `<button type="button" class="btn sm danger" onclick="deleteChildProfile(${c.id})">删除</button>` : ''}
          </div>
        </div>
      `).join('') || '<p class="muted">暂无孩子档案</p>';
    }
  } catch (_) { }
}

window.switchChildProfile = async (id) => {
  activeChildProfileId = Number(id) || 1;
  const sel = $('childProfileSelect');
  if (sel) sel.value = String(activeChildProfileId);
  const cur = cachedChildProfiles.find(c => Number(c.id) === activeChildProfileId);
  toast(cur ? `已切换到「${cur.name}」的学习档案` : '已切换孩子档案');
  document.dispatchEvent(new Event('console:profile'));
  const overview = $('tab-overview').classList.contains('active') ? null : loadOverview();
  await Promise.allSettled([loadChildProfiles(), loadTodos(), loadStars(), overview, loadReviewPlans(), loadWeeklyReport()]);
  if (typeof loadTodoHistory === 'function') { try { await loadTodoHistory(); } catch (_) {} }
};

$('childProfileSelect')?.addEventListener('change', (e) => {
  window.switchChildProfile(Number(e.target.value) || 1);
});

window.renameChildProfile = safeAdminAction(async (id, oldName) => {
  const cur = cachedChildProfiles.find(c => Number(c.id) === Number(id));
  if (!cur) return;
  const next = prompt('请输入孩子昵称：', oldName || cur.name);
  if (next === null || !next.trim()) return;
  await api(`/api/v1/admin/profiles/${id}`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...cur, name: next.trim() }),
  });
  toast('孩子档案昵称已更新');
  await Promise.allSettled([loadChildProfiles(), loadDevices()]);
});

window.deleteChildProfile = safeAdminAction(async (id) => {
  if (!confirm('删除后该档案绑定的设备将切回默认档案，确定删除吗？')) return;
  await api(`/api/v1/admin/profiles/${id}`, { method: 'DELETE' });
  if (Number(activeChildProfileId) === Number(id)) activeChildProfileId = 1;
  toast('已删除孩子档案');
  await Promise.allSettled([loadChildProfiles(), loadDevices(), loadTodos(), loadStars()]);
});

$('childProfileForm')?.addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  await api('/api/v1/admin/profiles', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name: $('cpName').value.trim(),
      school_grade: Number($('cpGrade').value),
      semester: $('cpSemester').value,
      pet_kind: $('cpPet').value,
    }),
  });
  $('cpName').value = '';
  toast('新孩子档案已创建！可在顶栏切换，或在「学习设备」中绑定音箱');
  await Promise.allSettled([loadChildProfiles(), loadDevices()]);
}));

if (typeof navigator !== 'undefined' && navigator.serviceWorker && typeof window !== 'undefined' && window.location && window.location.pathname.startsWith('/admin') && (window.location.protocol === 'https:' || window.location.hostname === 'localhost' || window.location.hostname === '127.0.0.1')) {
  navigator.serviceWorker.register('./sw.js').catch(() => {});
}

// --- Daily Routine Schedules & Weekly Report ---
const weekdayLabels = { '1,2,3,4,5,6,0': '每天', '1,2,3,4,5': '工作日', '6,0': '周末' };

async function loadSchedules() {
  const box = $('schedulesList');
  if (!box) return;
  try {
    const res = await api('/api/v1/schedules');
    const items = res.items || [];
    box.innerHTML = items.map(sc => `
      <div class="row-item">
        <div class="row-main">
          <div class="row-title"><span class="tag mono">${esc(sc.time_of_day)}</span>${esc(sc.title)} <span class="muted">${esc(weekdayLabels[sc.weekdays] || sc.weekdays)}</span></div>
          <div class="row-sub">${esc(sc.message || '')}</div>
        </div>
        <div class="inline-actions">
          <button type="button" class="btn sm" onclick="toggleSchedule(${sc.id}, ${!sc.enabled})">${sc.enabled ? '已开启' : '已暂停'}</button>
          <button type="button" class="btn sm danger" onclick="deleteSchedule(${sc.id})">删除</button>
        </div>
      </div>
    `).join('') || '<p class="muted">暂无作息提醒，可在下方添加起床、写作业或睡前提醒。</p>';
  } catch (err) {
    box.innerHTML = `<p class="muted">作息提醒加载失败：${esc(err.message)}</p>`;
  }
}

window.toggleSchedule = safeAdminAction(async (id, nextEnabled) => {
  const res = await api('/api/v1/schedules');
  const cur = (res.items || []).find(s => Number(s.id) === Number(id));
  if (!cur) return;
  await api(`/api/v1/admin/schedules/${id}`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...cur, enabled: nextEnabled }),
  });
  toast(nextEnabled ? '已开启该作息提醒' : '已暂停该作息提醒');
  await loadSchedules();
});

window.deleteSchedule = safeAdminAction(async (id) => {
  await api(`/api/v1/admin/schedules/${id}`, { method: 'DELETE' });
  toast('已删除作息提醒');
  await loadSchedules();
});

$('scheduleForm')?.addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  await api('/api/v1/admin/schedules', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      title: $('scTitle').value.trim(),
      time_of_day: $('scTime').value.trim(),
      weekdays: $('scWeekdays').value,
      message: $('scMessage').value.trim(),
      enabled: true,
    }),
  });
  $('scTitle').value = '';
  $('scMessage').value = '';
  toast('作息提醒已添加并同步到音箱');
  await loadSchedules();
}));

async function loadWeeklyReport() {
  const box = $('weeklyReportBox');
  if (!box) return;
  try {
    const r = await api('/api/v1/admin/report/weekly');
    const days = r.days || [];
    const maxTotal = Math.max(1, ...days.map(d => d.total || 0));
    const bars = days.map(d => {
      const h = d.total > 0 ? Math.max(8, Math.round((d.done / maxTotal) * 100)) : 0;
      return `
        <div class="weekly-bar-col" title="${esc(d.date)}：完成 ${d.done}/${d.total} 项（${d.rate}%）">
          <span class="weekly-bar-val">${d.done}/${d.total}</span>
          <div class="weekly-bar-track"><div class="weekly-bar-fill" style="height:${h}%"></div></div>
          <span class="weekly-bar-day">${esc(d.date.slice(5))}</span>
        </div>`;
    }).join('');
    const subjTags = Object.entries(r.by_subject || {}).map(([k, v]) =>
      `<span class="tag">${esc(subjectNames[k] || k)} · ${v} 项</span>`
    ).join('') || '<span class="muted">近 7 天暂无按学科完成的作业统计</span>';
    box.innerHTML = `
      <div class="weekly-stats">
        <div class="weekly-stat"><b>${r.done_todos || 0} / ${r.total_todos || 0}</b><span>近 7 天完成作业</span></div>
        <div class="weekly-stat"><b>${r.completion_rate || 0}%</b><span>周完成率</span></div>
        <div class="weekly-stat"><b>${r.streak_days || 0} 天</b><span>连续打卡（共 ${r.stars_total || 0} ★）</span></div>
        <div class="weekly-stat"><b>${r.unreviewed_mistakes || 0} 题</b><span>待复习错题</span></div>
      </div>
      <div class="weekly-bars">${bars}</div>
      <div class="weekly-subjects">${subjTags}</div>
    `;
  } catch (err) {
    box.innerHTML = `<p class="muted">学习周报加载失败：${esc(err.message)}</p>`;
  }
}

async function loadPoems() {
  try {
    const res = await api('/api/v1/poems?scope=all');
    const items = res.items || [];
    $('poemsBox').innerHTML = items.map(p => `
      <div class="row-item">
        <div class="row-main">
          <div class="row-title">《${esc(p.title)}》 <span class="muted">${esc(p.author)}</span></div>
          <div class="row-sub">${p.school_grade != null && Number(p.school_grade) >= 0 ? esc(schoolGradeLabels[Number(p.school_grade)] || '未指定年级') + ' · ' + esc(p.semester === 'second' ? '下学期' : p.semester === 'first' ? '上学期' : '全年 / 通用') : '学段通用 / 未细分'} · ${esc(p.content.replace(/\n/g, ' '))}</div>
        </div>
        ${Number(p.id) > 0 ? `<button class="btn sm danger" onclick="deletePoem(${Number(p.id)})">删除</button>` : ''}
      </div>
    `).join('') || '<div class="muted">暂无古诗</div>';
  } catch (e) {sectionLoadError('poemsBox', '自建古诗', e, 'loadPoems');}
}

window.deletePoem = async (id) => {
  if (!Number.isSafeInteger(Number(id)) || Number(id) <= 0) return toast('内置选读内容不在这里删除');
  await api(`/api/v1/admin/poems/${id}`, { method: 'DELETE' });
  toast('已删除古诗');
  await loadPoems();
};

$('poemForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  await api('/api/v1/admin/poems', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      title: $('pmTitle').value.trim(),
      author: $('pmAuthor').value.trim(),
      grade_level: selectedSchoolProfile().grade_level,
      school_grade: selectedSchoolProfile().school_grade,
      semester: selectedSchoolProfile().semester,
      content: $('pmContent').value.trim(),
    }),
  });
  $('pmTitle').value = '';
  $('pmAuthor').value = '';
  $('pmContent').value = '';
  toast('古诗已加入背诵抽查库');
  await loadPoems();
}));

// --- Stories Studio ---
const storyCatNames = { bedtime: '睡前晚安', idiom: '成语故事', science: '科普童话', custom: '定制故事' };

async function loadStories() {
  try {
    const res = await api('/api/v1/stories');
    const items = res.items || [];
    $('storiesBox').innerHTML = items.map(s => `
      <div class="row-item">
        <div class="row-main">
          <div class="row-title"><span class="tag">${storyCatNames[s.category] || s.category}</span>《${esc(s.title)}》${s.is_ai ? ' <span class="muted">AI定制</span>' : ''}</div>
          <div class="row-sub">${esc(s.moral || (s.content || '').slice(0, 42))}</div>
        </div>
        <button class="btn sm primary" onclick="playStoryOnDevice(${s.id})">在音箱讲</button>
        <button class="btn sm danger" onclick="deleteStory(${s.id})">删</button>
      </div>
    `).join('') || '<div class="muted">暂无故事</div>';
  } catch (e) {sectionLoadError('storiesBox', '故事', e, 'loadStories');}
}

window.playStoryOnDevice = async (id) => {
  try {
    const deviceId = $('storyTargetDevice') ? $('storyTargetDevice').value : '';
    await api(`/api/v1/admin/stories/${id}/play`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ device_id: deviceId }),
    });
    toast(deviceId ? '已推送到指定设备开始注音朗读！' : '已推送到 LX04 开始注音朗读！');
  } catch (err) { toast(err.message); }
};

window.deleteStory = async (id) => {
  await api(`/api/v1/admin/stories/${id}`, { method: 'DELETE' });
  toast('已删除故事');
  await loadStories();
};

$('aiStoryForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  $('aiStoryBtn').disabled = true;
  $('aiStoryBtn').textContent = 'AI 创作中...';
  try {
    const st = await api('/api/v1/stories/generate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ topic: $('stTopic').value.trim(), category: $('stCat').value }),
    });
    $('stTopic').value = '';
    toast(`新故事《${st.title}》已创作完成并自动注音！`);
    await loadStories();
  } catch (err) {
    toast('生成失败: ' + err.message);
  } finally {
    $('aiStoryBtn').disabled = false;
    $('aiStoryBtn').textContent = 'AI 生成故事并入库';
  }
}));

$('manualStoryForm').addEventListener('submit', safeAdminAction(async (e) => {
  e.preventDefault();
  await api('/api/v1/admin/stories', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title: $('mstTitle').value.trim(), category: $('stCat').value, content: $('mstContent').value.trim(), moral: '' }),
  });
  $('mstTitle').value = '';
  $('mstContent').value = '';
  toast('手工故事已保存并自动注音');
  await loadStories();
}));

// Inline buttons share the same pending/error feedback as submitted forms.
for (const name of ['toggleTodo','deleteTodo','applyTpl','deleteWL','deleteTrack','redeemReward','deleteReward','deletePoem','deleteStory']) window[name] = safeAdminAction(window[name]);

$('musicBox').addEventListener('click', event => {
  const button = event.target.closest('[data-delete-file]');
  if (button) window.deleteTrack(button.dataset.deletePlaylist, button.dataset.deleteFile);
});

// Keep a failed read distinct from an empty resource list. Settings must be read
// before the full form is allowed to overwrite a previously saved profile.
for (const [name, target, label] of [['loadTodos','todoList','今日作业'],['loadWordLists','wordListsBox','词表'],['loadTemplates','templateList','作业模板'],['loadMusic','musicBox','歌单'],['loadOverview','mistakesBox','学习概况'],['loadReviewPlans','reviewPlansBox','复习计划'],['loadSettings','settingsLoadStatus','设置']]) {
  const original = window[name];
  window[name] = async (...args) => {
    try {
      const result = await original(...args);
      if (name === 'loadSettings') {
        $('settingsLoadStatus').innerHTML = '';
        $('settingsForm').querySelectorAll('input, select, button').forEach(control => {control.disabled = false;});
      }
      return result === undefined ? true : result;
    } catch (error) {
      sectionLoadError(target, label, error, name);
      if (name === 'loadOverview') sectionLoadError('chatsBox', 'AI 提问记录', error, name);
      if (name === 'loadSettings' && !savedLearningProfile) $('settingsForm').querySelectorAll('input, select, button').forEach(control => {control.disabled = true;});
      return false;
    }
  };
}
$('settingsForm').querySelectorAll('input, select, button').forEach(control => {control.disabled = true;});
