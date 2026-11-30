(() => {
  const endpoint = '/api/v1/admin/auth/mail';
  const form = $('adminMailForm');
  const fields = $('adminMailFields');
  const testButton = $('adminMailTest');
  const status = $('adminMailStatus');
  const error = $('adminMailError');
  const names = ['recipient', 'smtp_from', 'smtp_addr', 'smtp_username', 'tls_mode'];
  const control = name => form.elements.namedItem(name);
  let saved;
  let busy = false;
  let session = 0;

  function settings() {
    return Object.fromEntries([
      ...names.map(name => [name, control(name).value.trim()]),
      ['enabled', control('enabled').checked],
      ['smtp_password', control('smtp_password').value],
    ]);
  }

  function updateTestButton() {
    const draft = settings();
    testButton.disabled = !saved?.configured || draft.smtp_password !== '' ||
      [...names, 'enabled'].some(name => draft[name] !== saved[name]);
  }

  function render(data, message) {
    saved = data;
    for (const name of names) control(name).value = data[name] || (name === 'tls_mode' ? 'implicit' : '');
    control('enabled').checked = data.enabled;
    control('smtp_password').value = '';
    control('current_password').value = '';
    $('adminMailSecretHint').textContent = data.password_set
      ? '已保存授权码。同一 SMTP 地址、加密方式和账号留空可保留。'
      : '请使用邮箱服务商提供的 SMTP 授权码或应用专用密码。';
    status.textContent = message || (data.configured ? '邮件找回已启用。' : '邮件找回尚未启用。');
    adminAuthStatus.email_recovery_available = !!data.configured;
    $('adminSecurityStatus').textContent = data.configured
      ? '邮件找回已启用。也可以保存离线恢复码备用。'
      : '邮件找回未启用。可以先保存离线恢复码。';
    updateTestButton();
  }

  async function refresh() {
    const current = session;
    fields.disabled = true;
    error.textContent = '';
    status.textContent = '正在读取邮件配置…';
    try {
      const data = await api(endpoint, { cache: 'no-store' });
      if (current !== session) return;
      render(data);
      fields.disabled = false;
    } catch (e) {
      if (current !== session) return;
      status.textContent = '';
      error.textContent = e.message;
    }
  }

  form.addEventListener('input', updateTestButton);
  form.addEventListener('submit', async event => {
    event.preventDefault();
    if (busy || !saved) return;
    const testing = event.submitter?.value === 'test';
    const current = session;
    const payload = testing ? {} : settings();
    payload.current_password = control('current_password').value;
    busy = true;
    fields.disabled = true;
    error.textContent = '';
    try {
      const data = await api(testing ? `${endpoint}/test` : endpoint, {
        method: testing ? 'POST' : 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload),
      });
      if (current !== session) return;
      if (testing) {
        control('current_password').value = '';
        status.textContent = 'SMTP 服务器已接收测试邮件。请查看找回邮箱的收件箱或垃圾邮件。';
      } else {
        render(data, data.configured ? '配置已保存。现在可以发送测试邮件。' : '配置已保存，邮件找回已停用。');
      }
    } catch (e) {
      if (current === session) error.textContent = e.message;
    } finally {
      busy = false;
      if (current === session) {
        fields.disabled = false;
        updateTestButton();
      }
    }
  });

  document.addEventListener('console:navigate', event => {
    if (event.detail.page === 'settings' && event.detail.pane === 'security' && !busy) refresh();
  });
  document.addEventListener('console:logout', () => {
    session++;
    saved = undefined;
    form.reset();
    fields.disabled = true;
  });
})();
