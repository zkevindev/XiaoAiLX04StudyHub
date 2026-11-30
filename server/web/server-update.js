(() => {
  const endpoint = '/api/v1/admin/server-update';
  const status = $('serverReleaseStatus');
  const error = $('serverReleaseError');
  const upload = $('serverReleaseUpload');
  const rollback = $('serverReleaseRollback');
  const progress = $('serverReleaseProgress');
  const progressBar = $('serverReleaseProgressBar');
  const progressText = $('serverReleaseProgressText');
  const submitButtons = [upload, rollback].map(form => form.querySelector('button[type="submit"]'));
  let timer;
  let watchUntil = 0;
  let active = false;
  let submission;
  let revision = 0;

  function versionLabel(version) {
    return version === 'image' ? 'Docker 镜像内置版本' : version;
  }

  function showProgress(message, percent) {
    progress.hidden = !message;
    progressBar.hidden = percent === null;
    if (typeof percent === 'number') progressBar.value = percent;
    else progressBar.removeAttribute('value');
    if (progressText.textContent !== message) progressText.textContent = message;
  }

  async function refresh() {
    clearTimeout(timer);
    if (!active || submission) return;
    const read = ++revision;
    try {
      const state = await api(endpoint, { cache: 'no-store' });
      if (revision !== read) return;
      const applying = state.result === 'applying';
      const pending = applying || !!state.pending;
      if (!state.enabled) status.textContent = '服务端更新需要在 服务器 上启用发布公钥和更新进程。';
      else {
        const details = [ `当前版本 ${versionLabel(state.active)}` ];
        if (state.previous) details.push(`可回滚到 ${versionLabel(state.previous)}`);
        if (!state.can_upload) details.push('请通过已配置的 HTTPS 或局域网入口发布');
        status.textContent = details.join(' · ');
      }
      upload.classList.toggle('hidden', !state.enabled || !state.can_upload || pending);
      rollback.classList.toggle('hidden', !state.enabled || !state.can_upload || !state.previous || pending);
      if (pending) {
        if (!watchUntil) watchUntil = Date.now() + 120000;
        if (watchUntil <= Date.now()) showProgress('服务器 仍在处理，可点击刷新状态。', null);
        else if (applying) showProgress(state.message || '正在切换服务并检查健康状态…');
        else showProgress(`已提交 ${versionLabel(state.pending)}，等待 服务器 开始切换…`);
      } else {
        watchUntil = 0;
        if (state.result === 'applied') showProgress('切换完成，当前版本已通过健康检查。', 100);
        else showProgress(state.message || '', null);
      }
    } catch (e) {
      if (revision !== read) return;
      if (watchUntil > Date.now()) showProgress('服务正在切换，等待重连并确认健康状态…');
      else if (watchUntil) showProgress('暂时无法确认切换结果，可点击刷新状态。', null);
      else status.textContent = `读取发布状态失败：${e.message}`;
    }
    if (active && watchUntil > Date.now()) timer = setTimeout(refresh, 1500);
  }

  function sendPackage(body, operation) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.upload.addEventListener('progress', event => {
        if (submission === operation && event.lengthComputable && event.total > 0) {
          const percent = Math.floor(event.loaded / event.total * 100);
          showProgress(`正在上传发布包和签名 · ${percent}%`, percent);
        }
      });
      xhr.upload.addEventListener('load', () => {
        if (submission === operation) showProgress('上传完成，等待 服务器 校验签名…');
      });
      xhr.addEventListener('load', () => {
        if (xhr.status === 202 && xhr.response?.version) resolve(xhr.response);
        else {
          if (xhr.status === 401 && submission === operation) showLogin();
          reject(new Error(xhr.response?.error || `上传请求失败（${xhr.status}）`));
        }
      });
      xhr.addEventListener('error', () => reject(new Error('上传连接中断，请刷新状态后再试')));
      xhr.addEventListener('timeout', () => reject(new Error('上传等待超时，请刷新状态后再试')));
      xhr.open('POST', `${endpoint}/upload`);
      xhr.responseType = 'json';
      xhr.timeout = 210000;
      xhr.send(body);
    });
  }

  function submit(form, send, message) {
    form.addEventListener('submit', async event => {
      event.preventDefault();
      if (submission) return;
      const operation = {};
      submission = operation;
      revision++;
      clearTimeout(timer);
      submitButtons.forEach(button => { button.disabled = true; });
      error.textContent = '';
      showProgress(message);
      try {
        const result = await send(new FormData(form), operation);
        if (submission !== operation) return;
        form.reset();
        upload.classList.add('hidden');
        rollback.classList.add('hidden');
        showProgress(`已提交 ${versionLabel(result.version)}，等待 服务器 开始切换…`);
        watchUntil = Date.now() + 120000;
      } catch (e) {
        if (submission === operation) {
          showProgress('', null);
          error.textContent = e.message;
        }
      } finally {
        if (submission === operation) {
          submission = null;
          submitButtons.forEach(button => { button.disabled = false; });
          if (watchUntil) refresh();
        }
      }
    });
  }

  submit(upload, sendPackage, '正在上传发布包和签名…');
  submit(rollback, body => api(`${endpoint}/rollback`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ current_password: body.get('current_password') }),
  }), '正在提交回滚请求…');
  $('serverReleaseRefresh').addEventListener('click', () => {
    if (watchUntil <= Date.now()) watchUntil = 0;
    refresh();
  });
  document.addEventListener('console:navigate', event => {
    active = event.detail.page === 'settings' && event.detail.pane === 'server-update';
    if (active) refresh();
    else {
      revision++;
      clearTimeout(timer);
    }
  });
  document.addEventListener('console:logout', () => {
    active = false;
    submission = null;
    watchUntil = 0;
    revision++;
    clearTimeout(timer);
    upload.reset();
    rollback.reset();
    submitButtons.forEach(button => { button.disabled = false; });
    showProgress('', null);
    error.textContent = '';
  });
})();
