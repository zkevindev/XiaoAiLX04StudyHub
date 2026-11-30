(() => {
  const sidebar = $('consoleSidebar');
  const menu = $('mainTabs');
  const workspace = $('consoleWorkspace');
  const navToggle = $('navToggle');
  const backdrop = $('navBackdrop');
  const mobile = matchMedia('(max-width: 840px)');
  const routes = new Map([...menu.querySelectorAll('[data-route]')].map(link => [
    link.dataset.route,
    { link, label: link.textContent.trim(), group: link.closest('.nav-group').querySelector('.nav-label')?.textContent || '控制台' },
  ]));
  const settingsCopy = {
    settings: '管理孩子档案、学习习惯、声音和通知。',
    'settings/devices': '查看音箱连接和诊断，管理设备与更新通道。',
    'settings/ota': '发布 LX04 安装包，查看历史版本与发布通道。',
    'settings/webdav': '连接家里的 WebDAV，读取媒体和教材，备份学习数据。',
    'settings/security': '管理家长登录密码和找回方式。',
    'settings/server-update': '上传已签名的版本，查看发布状态和回滚。',
    'settings/certificate': '查看公网证书的有效期和自动续期状态。',
  };
  const llmCopy = {
    llm: '管理上游服务，为 LX04 选择默认模型。',
    'llm/usage': '查看 AI 调用、Token 用量和模型可用性。',
    'llm/logs': '按模型、用途或结果查找调用记录。',
    'llm/chat': '选择渠道和模型，单独试用对话效果。',
  };
  let currentRoute = '';

  function toggleDrawer(open, restoreFocus = false) {
    const visible = open && mobile.matches;
    navToggle.setAttribute('aria-expanded', String(visible));
    navToggle.closest('.shell').classList.toggle('drawer-open', visible);
    backdrop.hidden = !visible;
    sidebar.inert = mobile.matches && !visible;
    workspace.inert = visible;
    if (visible) {
      sidebar.setAttribute('role', 'dialog');
      sidebar.setAttribute('aria-modal', 'true');
      $('navClose').focus();
    } else {
      sidebar.removeAttribute('role');
      sidebar.removeAttribute('aria-modal');
      if (restoreFocus && mobile.matches) navToggle.focus();
    }
  }

  function applyRoute(route, { force = false, focus = false, resetScroll = true } = {}) {
    const entry = routes.get(route);
    if (!entry || $('appShell').classList.contains('hidden')) return;
    if (route === currentRoute && !force) return;
    currentRoute = route;
    const [page, pane] = route.split('/');
    menu.querySelectorAll('[aria-current]').forEach(link => link.removeAttribute('aria-current'));
    entry.link.setAttribute('aria-current', 'page');
    $('routeGroup').textContent = entry.group;
    $('routeLabel').textContent = entry.label;
    document.title = entry.label + ' · LX04 家长控制台';
    workspace.querySelectorAll('.panel[id^="tab-"]').forEach(panel => panel.classList.toggle('active', panel.id === 'tab-' + page));

    if (page === 'settings') {
      const isRoot = !pane;
      $('settingsSubNav').hidden = !isRoot;
      $('settingsLoadStatus').hidden = !isRoot;
      $('settingsPageTitle').textContent = entry.label;
      $('settingsPageDescription').textContent = settingsCopy[route];
      selectSettingsPane(pane || 'learning');
    }
    if (page === 'llm') {
      $('llmPageTitle').textContent = entry.label;
      $('llmPageDescription').textContent = llmCopy[route];
    }

    if (resetScroll) window.scrollTo(0, 0);
    if (focus) $('consoleContent').focus({ preventScroll: true });
    document.dispatchEvent(new CustomEvent('console:navigate', { detail: { page, pane } }));
  }

  function routeFromLocation() {
    const route = location.hash.slice(2);
    return location.hash.startsWith('#/') && routes.has(route) ? route : 'overview';
  }

  function navigate(route, target) {
    if (!routes.has(route)) return;
    if (location.hash !== '#/' + route) history.pushState(null, '', '#/' + route);
    const drawerWasOpen = !backdrop.hidden;
    toggleDrawer(false);
    applyRoute(route, { focus: true, force: drawerWasOpen && route === currentRoute, resetScroll: route !== currentRoute });
    if (target) {
      $(target)?.focus({ preventScroll: true });
      $(target)?.scrollIntoView({ block: 'center' });
    }
  }

  document.addEventListener('click', event => {
    const link = event.target.closest('a[href^="#"]');
    if (!link || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if (link.dataset.route) {
      event.preventDefault();
      navigate(link.dataset.route, link.dataset.focus);
      return;
    }
    const section = $(link.hash.slice(1));
    if (section) {
      event.preventDefault();
      section.focus({ preventScroll: true });
      section.scrollIntoView({ block: 'start' });
    }
  });
  window.addEventListener('hashchange', () => {
    if (location.hash && !location.hash.startsWith('#/')) return;
    toggleDrawer(false);
    applyRoute(routeFromLocation());
  });
  navToggle.addEventListener('click', () => toggleDrawer(true));
  $('navClose').addEventListener('click', () => toggleDrawer(false, true));
  backdrop.addEventListener('click', () => toggleDrawer(false, true));
  mobile.addEventListener('change', () => toggleDrawer(false));
  sidebar.addEventListener('keydown', event => {
    if (!mobile.matches || backdrop.hidden) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      toggleDrawer(false, true);
    }
    if (event.key === 'Tab') {
      const links = sidebar.querySelectorAll('a[href], button');
      const first = links[0];
      const last = links[links.length - 1];
      if (event.shiftKey ? document.activeElement === first : document.activeElement === last) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
      }
    }
  });
  toggleDrawer(false);

  document.addEventListener('console:session', () => {
    applyRoute(routeFromLocation(), { force: true, resetScroll: false });
  });
  document.addEventListener('console:logout', () => {
    currentRoute = '';
    toggleDrawer(false);
  });

  document.addEventListener('console:navigate', ({ detail: { page } }) => {
    if (page === 'review') { loadOverview(); loadReviewPlans(); }
    if (page === 'history') { loadTodoHistory(); loadWeeklyReport(); }
    if (page === 'stars') loadStars();
    if (page === 'messages') { loadDevices(); loadMessages(); }
  });
})();
