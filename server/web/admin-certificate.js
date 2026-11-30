(() => {
  const route = '/api/v1/admin/certificate';
  const summary = $('certificateSummary');
  const actionStatus = $('certificateActionStatus');
  const refreshButton = $('certificateRefresh');
  const renew = $('certificateRenew');
  const error = $('certificateError');
  const clock = new Intl.DateTimeFormat('zh-CN', {
    dateStyle: 'medium', timeStyle: 'medium', timeZone: 'Asia/Shanghai',
  });
  let active = false;
  let timer;
  let lastCheck = '';
  let waiting;
  let revision = 0;

  function format(value) {
    const date = new Date(value || NaN);
    return Number.isFinite(date.getTime()) ? clock.format(date) : '—';
  }

  function render(state) {
    const result = state.renewal;
    $('certificateDetails').hidden = !state.origin;
    $('certificateOrigin').textContent = state.origin || '—';
    $('certificateExpires').textContent = format(state.expires_at);
    $('certificateIssuer').textContent = state.issuer || '—';
    $('certificateNames').textContent = state.names?.join('、') || '—';
    $('certificateNextCheck').textContent = format(result.next_check);
    const outcome = result.result && (result.result === 'success' ? '成功' : '失败');
    $('certificateLastCheck').textContent = result.last_check
      ? [format(result.last_check), outcome].filter(Boolean).join(' · ')
      : '—';
    const hours = Math.max(0, Math.floor((Date.parse(state.expires_at) - Date.parse(state.checked_at)) / 3600000));
    summary.textContent = state.trusted
      ? '证书校验通过，剩余 ' + Math.floor(hours / 24) + ' 天 ' + hours % 24 + ' 小时。'
      : state.message || '暂时无法验证公网证书。';
    lastCheck = result.last_check || '';
    if (waiting && !result.active && lastCheck && lastCheck !== waiting.lastCheck) {
      actionStatus.textContent = result.result === 'success' ? '续期检查已完成。' : '续期检查失败。';
      waiting = null;
    } else if (waiting && Date.now() >= waiting.until) {
      actionStatus.textContent = '已提交续期检查，可稍后刷新查看结果。';
      waiting = null;
    } else if (result.active) {
      actionStatus.textContent = '证书续期检查正在运行。';
    } else if (!result.available && state.origin) {
      actionStatus.textContent = '暂时无法读取自动续期状态。';
    } else if (result.available && !state.can_renew) {
      actionStatus.textContent = '请通过公网 HTTPS 后台发起续期检查。';
    }
    renew.classList.toggle('hidden', !state.can_renew || result.active || !!waiting);
  }

  async function refresh() {
    clearTimeout(timer);
    const request = ++revision;
    refreshButton.disabled = true;
    try {
      const state = await api(route, { cache: 'no-store' });
      if (!active || request !== revision) return;
      error.textContent = '';
      render(state);
    } catch (e) {
      if (!active || request !== revision) return;
      error.textContent = e.message;
    } finally {
      if (request === revision) {
        refreshButton.disabled = false;
        if (active && waiting) {
          if (Date.now() < waiting.until) timer = setTimeout(refresh, 2000);
          else {
            waiting = null;
            actionStatus.textContent = '已提交续期检查，可稍后刷新查看结果。';
          }
        }
      }
    }
  }

  refreshButton.addEventListener('click', refresh);
  renew.addEventListener('submit', safeAdminAction(async () => {
    error.textContent = '';
    try {
      await api(route + '/renew', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ current_password: renew.elements.current_password.value }),
      });
      waiting = { lastCheck, until: Date.now() + 60000 };
      actionStatus.textContent = '已提交续期检查，正在等待结果。';
      renew.reset();
      await refresh();
    } catch (e) {
      error.textContent = e.message;
    }
  }));
  document.addEventListener('console:navigate', ({ detail }) => {
    active = detail.page === 'settings' && detail.pane === 'certificate';
    if (active) refresh();
    else {
      clearTimeout(timer);
      revision++;
      renew.reset();
    }
  });
  document.addEventListener('console:logout', () => {
    active = false;
    waiting = null;
    actionStatus.textContent = '';
    revision++;
    clearTimeout(timer);
    renew.reset();
  });
})();
