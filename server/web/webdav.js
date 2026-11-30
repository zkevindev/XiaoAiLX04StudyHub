const webdavDirectory = (() => {
  const endpoint = '/api/v1/admin/webdav';
  const json = (method, body) => ({method, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});

  function node(tag, text, className) {
    const el = document.createElement(tag);
    if (text) el.textContent = text;
    if (className) el.className = className;
    return el;
  }

  function button(text, action) {
    const el = node('button', text, 'btn sm');
    el.type = 'button';
    el.addEventListener('click', action);
    return el;
  }

  function browser(trigger, container, kind, fileActions, onClose = () => {}) {
    const toolbar = node('div', '', 'webdav-directory-toolbar');
    const list = node('ul', '', 'webdav-files');
    const status = node('p', '', 'muted');
    status.setAttribute('role', 'status');
    container.append(toolbar, status, list);
    let sequence = 0;

    async function show(path = '') {
      const request = ++sequence;
      const parent = path.split('/').slice(0, -1).join('/');
      toolbar.replaceChildren(node('strong', path || (kind === 'textbooks' ? '教材目录' : '媒体目录'), 'webdav-path'));
      if (path) toolbar.prepend(button('上一级', () => show(parent)));
      list.replaceChildren();
      status.textContent = '正在读取 WebDAV 目录…';
      try {
        const {items} = await api(`${endpoint}/files?${new URLSearchParams({kind, path})}`);
        if (request !== sequence) return;
        status.textContent = items.length ? '' : '这个目录里没有可选文件。';
        for (const item of items) {
          const row = node('li', '', 'webdav-file');
          const label = node('div', '', 'webdav-path');
          label.append(node('strong', item.name));
          if (item.directory) label.append(node('small', '文件夹', 'muted'));
          else if (item.size) label.append(node('small', `${(item.size / (1024 * 1024)).toFixed(2)} MiB`, 'muted'));
          const actions = node('div', '', 'inline-actions');
          actions.append(...(item.directory ? [button('打开', () => show(item.path))] : fileActions(item)));
          row.append(label, actions);
          list.append(row);
        }
      } catch (error) {
        if (request !== sequence) return;
        const link = node('a', '打开 WebDAV 设置', 'btn sm');
        link.href = '#/settings/webdav';
        link.dataset.route = 'settings/webdav';
        status.textContent = error.message;
        toolbar.append(button('重试', () => show(path)), link);
      }
    }

    function close(restoreFocus = false) {
      sequence++;
      container.hidden = true;
      trigger.setAttribute('aria-expanded', 'false');
      if (restoreFocus) trigger.focus();
      onClose();
    }

    trigger.addEventListener('click', () => {
      if (container.hidden) {
        container.hidden = false;
        trigger.setAttribute('aria-expanded', 'true');
        show();
      } else {
        close();
      }
    });
    return {close};
  }

  const settingsForm = $('webdavSettingsForm');
  const fields = $('webdavFields');
  const settingsStatus = $('webdavSettingsStatus');
  const backupStatus = $('webdavBackupStatus');
  const backupButton = $('webdavBackupNow');
  let settingsOpen = false;
  let settingsBusy = false;
  let backupTimer;
  let settingsVisit = 0;

  const inputFields = {
    enabled: 'webdavEnabled', url: 'webdavURL', username: 'webdavUsername', media_dir: 'webdavMediaDir',
    textbook_dir: 'webdavTextbookDir', backup_dir: 'webdavBackupDir', daily_backup: 'webdavDailyBackup',
  };

  function fillSettings(state) {
    for (const [key, id] of Object.entries(inputFields)) {
      const field = $(id);
      if (field.type === 'checkbox') field.checked = key === 'enabled' && !state.url ? true : state[key];
      else field.value = state[key] || '';
    }
    $('webdavPassword').value = '';
    $('webdavPassword').placeholder = state.password_set ? '已保存，账号和地址不变时可留空' : '';
  }

  function renderBackup(state) {
    clearTimeout(backupTimer);
    backupButton.disabled = state.backup_running || !state.enabled || !state.backup_dir;
    const {file, last_success, error} = state.backup || {};
    const last = last_success ? `上次成功于 ${new Date(last_success).toLocaleString('zh-CN', {hour12: false})}，文件 ${file}。` : '';
    if (state.backup_running) {
      backupStatus.textContent = '正在生成并上传备份…';
    } else if (error) {
      backupStatus.textContent = `最近一次备份失败。 ${error} ${last}`;
    } else {
      backupStatus.textContent = last || '尚无备份记录。';
    }
    if (settingsOpen && (state.backup_running || (state.enabled && state.daily_backup))) {
      backupTimer = setTimeout(() => refreshSettings(false), state.backup_running ? 1500 : 30000);
    }
  }

  async function refreshSettings(fill) {
    const visit = settingsVisit;
    if (fill) {
      fields.disabled = true;
      backupButton.disabled = true;
      settingsStatus.textContent = '正在读取 WebDAV 设置…';
    }
    try {
      const state = await api(endpoint);
      if (visit !== settingsVisit) return;
      if (fill) {
        fillSettings(state);
        fields.disabled = false;
        settingsStatus.textContent = '';
      }
      renderBackup(state);
    } catch (error) {
      if (visit !== settingsVisit) return;
      const status = fill ? settingsStatus : backupStatus;
      status.replaceChildren(document.createTextNode(`${error.message} `), button('重试', () => refreshSettings(fill)));
    }
  }

  async function submitSettings(test) {
    if (settingsBusy || !settingsForm.reportValidity()) return;
    const visit = settingsVisit;
    const data = {};
    for (const [key, id] of Object.entries(inputFields)) {
      const field = $(id);
      data[key] = field.type === 'checkbox' ? field.checked : field.value.trim();
    }
    if ($('webdavPassword').value) data.password = $('webdavPassword').value;
    settingsBusy = true;
    fields.disabled = true;
    settingsStatus.textContent = test ? '正在测试 WebDAV 连接…' : '正在保存设置…';
    try {
      const state = await api(test ? endpoint + '/test' : endpoint, json(test ? 'POST' : 'PUT', data));
      if (visit !== settingsVisit) return;
      if (!test) {
        fillSettings(state);
        renderBackup(state);
      }
      settingsStatus.textContent = test ? '连接成功，已检查填写的目录。备份写入权限可通过「立即备份」确认。' : 'WebDAV 设置已保存。';
    } catch (error) {
      if (visit === settingsVisit) settingsStatus.textContent = error.message;
    } finally {
      settingsBusy = false;
      if (visit === settingsVisit) fields.disabled = false;
    }
  }

  settingsForm.addEventListener('submit', event => { event.preventDefault(); submitSettings(false); });
  $('webdavTest').addEventListener('click', () => submitSettings(true));
  backupButton.addEventListener('click', async () => {
    const visit = settingsVisit;
    backupButton.disabled = true;
    try {
      await api(endpoint + '/backup', json('POST', {}));
      if (visit === settingsVisit) renderBackup({backup_running: true});
    } catch (error) {
      if (visit !== settingsVisit) return;
      backupStatus.textContent = error.message;
      backupButton.disabled = false;
    }
  });

  const mediaPreview = $('webdavMediaPreview');
  const musicForm = $('webdavMusicImport');
  const mediaStatus = $('webdavMediaStatus');
  let selectedMusic = '';

  function clearMusic() {
    selectedMusic = '';
    musicForm.hidden = true;
  }

  function clearPreview() {
    const player = mediaPreview.querySelector('audio, video');
    mediaPreview.hidden = true;
    mediaPreview.replaceChildren();
    if (player) {
      player.pause();
      player.removeAttribute('src');
      player.load();
    }
  }

  function showPreview(item, tag, url) {
    clearPreview();
    const player = node(tag);
    if (tag === 'img') player.alt = item.name;
    else {
      player.controls = true;
      player.preload = 'metadata';
    }
    player.addEventListener('error', () => {
      if (mediaPreview.contains(player)) mediaStatus.textContent = '无法预览此文件，可以下载后打开。';
    });
    player.src = url;
    mediaStatus.textContent = '';
    mediaPreview.hidden = false;
    mediaPreview.replaceChildren(node('strong', item.name, 'webdav-path'), player, button('关闭预览', clearPreview));
  }

  const media = browser($('webdavBrowseMedia'), $('webdavMediaBrowser'), 'media', item => {
    const params = new URLSearchParams({path: item.path});
    const url = endpoint + '/media?' + params;
    const download = node('a', '下载', 'btn sm');
    download.href = url + '&download=1';
    const audio = /\.(mp3|m4a|wav|ogg|flac|aac)$/i.test(item.name);
    const tag = audio ? 'audio' : /\.(mp4|webm)$/i.test(item.name) ? 'video' : /\.(jpe?g|png|webp|gif)$/i.test(item.name) ? 'img' : '';
    const actions = [download];
    if (tag) actions.unshift(button('预览', () => showPreview(item, tag, url)));
    if (audio) actions.push(button('导入到音箱', () => {
      selectedMusic = item.path;
      $('webdavMusicSelection').textContent = item.name;
      musicForm.hidden = false;
      mediaStatus.textContent = '';
      $('webdavMusicPlaylist').focus();
    }));
    return actions;
  }, () => { clearPreview(); clearMusic(); });

  $('webdavMusicCancel').addEventListener('click', clearMusic);
  musicForm.addEventListener('submit', async event => {
    event.preventDefault();
    if (!selectedMusic) return;
    const submit = event.submitter || musicForm.querySelector('[type="submit"]');
    if (submit.disabled) return;
    submit.disabled = true;
    const path = selectedMusic;
    mediaStatus.textContent = '正在导入音频…';
    try {
      await api(endpoint + '/music/import', json('POST', {path, playlist: $('webdavMusicPlaylist').value}));
      if (selectedMusic === path) clearMusic();
      mediaStatus.textContent = '音频已导入音箱曲库。';
      await loadMusic().catch(() => { mediaStatus.textContent = '音频已导入，歌单刷新失败，请重新扫描目录。'; });
    } catch (error) {
      mediaStatus.textContent = error.message;
    } finally {
      submit.disabled = false;
    }
  });

  document.addEventListener('console:navigate', ({detail: {page, pane}}) => {
    settingsOpen = page === 'settings' && pane === 'webdav';
    settingsVisit++;
    clearTimeout(backupTimer);
    if (settingsOpen) refreshSettings(true);
    if (page !== 'music') media.close();
  });
  document.addEventListener('console:logout', () => {
    settingsOpen = false;
    settingsVisit++;
    clearTimeout(backupTimer);
    $('webdavPassword').value = '';
    media.close();
  });

  return {browser, button};
})();
