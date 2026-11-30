(() => {
  let requestVersion = 0;

  function icon(name) {
    return '<svg class="ui-icon" aria-hidden="true"><use href="#ui-' + name + '"/></svg>';
  }

  function metric(id, value, detail) {
    $('overview' + id + 'Value').textContent = value;
    $('overview' + id + 'Note').textContent = detail;
  }

  function empty(container, message) {
    $(container).innerHTML = '<p class="overview-empty">' + esc(message) + '</p>';
  }

  function renderTasks(data) {
    const tasks = data.items || [];
    const done = tasks.filter(task => task.status === 'done').length;
    metric('Todos', done + ' / ' + tasks.length, tasks.length ? '待完成 ' + (tasks.length - done) + ' 项' : '今日没有安排');
    if (!tasks.length) return empty('overviewTasks', '今天还没有布置作业。');
    $('overviewTasks').innerHTML = tasks.slice(0, 4).map(task => {
      const complete = task.status === 'done';
      const subject = subjectNames[task.subject] || task.subject || '综合';
      return `
        <div class="overview-list-row">
          <span class="overview-row-icon ${complete ? 'is-complete' : ''}">${icon('tasks')}</span>
          <div class="overview-row-copy"><strong>${esc(task.title)}</strong><small>${esc(subject)}${task.estimated_min ? ' · ' + Number(task.estimated_min) + ' 分钟' : ''}</small></div>
          <span class="overview-status ${complete ? 'is-complete' : ''}">${complete ? '已完成' : '待完成'}</span>
        </div>`;
    }).join('');
  }

  function renderReport(report) {
    const days = report.days || [];
    const total = Number(report.total_todos || 0);
    const done = Number(report.done_todos || 0);
    const mistakes = Number(report.unreviewed_mistakes || 0);
    const streak = Number(report.streak_days || 0);
    metric('Week', done + ' 项', total ? '完成率 ' + Number(report.completion_rate || 0) + '%' : '本周暂无作业');
    metric('Review', mistakes + ' 题', mistakes ? '查看复习计划' : '当前没有待巩固错题');
    metric('Stars', Number(report.stars_total || 0) + ' 颗', streak ? '连续打卡 ' + streak + ' 天' : '查看星星与心愿');
    $('overviewRange').textContent = report.from_date && report.through_date
      ? report.from_date.slice(5) + ' 至 ' + report.through_date.slice(5) : '最近 7 天';
    if (!days.length) return empty('overviewChart', '暂无作业记录。');

    const max = Math.max(1, ...days.map(day => Number(day.total) || 0));
    const scale = Math.max(4, Math.ceil(max / 4) * 4);
    const ticks = [scale, scale * .75, scale * .5, scale * .25, 0];
    $('overviewChart').innerHTML = `
      <div class="chart-legend"><span>已布置</span><span>已完成</span></div>
      <div class="chart-plot" style="--days:${days.length}">
        <div class="chart-scale" aria-hidden="true">${ticks.map(tick => '<span>' + tick + '</span>').join('')}</div>
        <div class="chart-grid" aria-hidden="true"></div>
        ${days.map(day => {
          const count = Number(day.total) || 0;
          const doneCount = Number(day.done) || 0;
          const date = esc(String(day.date).slice(5));
          const label = date + '，已布置 ' + count + ' 项，已完成 ' + doneCount + ' 项';
          return `<div class="chart-day" role="img" aria-label="${label}" title="${label}">
            <div class="chart-bars"><b style="--bar:${count / scale * 100}%"></b><b style="--bar:${doneCount / scale * 100}%"></b></div>
            <span>${date}</span>
          </div>`;
        }).join('')}
      </div>`;
  }

  function renderSystem(data) {
    const devices = data.devices || [];
    $('overviewDevices').innerHTML = devices.slice(0, 3).map(device => `
      <div class="overview-list-row">
        <span class="overview-row-icon">${icon('device')}</span>
        <div class="overview-row-copy"><strong>${esc(device.display_name || device.device_id)}</strong><small>${device.app_version_name ? '应用 ' + esc(device.app_version_name) : esc(device.model || 'LX04')}</small></div>
        <span class="overview-status ${device.online ? 'is-complete' : ''}">${device.online ? '在线' : '离线'}</span>
      </div>`).join('');
    if (!devices.length) empty('overviewDevices', '暂无音箱。设备连接后会显示在这里。');
    const ready = data.llm_ready ?? data.deepseek_ready;
    $('overviewModel').innerHTML = ready ? `
      <div class="overview-list-row">
        <span class="overview-row-icon">${icon('layers')}</span>
        <div class="overview-row-copy"><strong>${esc(data.llm_name || '默认服务')}</strong><small>${esc(data.llm_model || '')}</small></div>
        <span class="overview-status is-complete">已配置</span>
      </div>` : '<p class="overview-empty">在模型服务中添加 AI 模型后即可使用。</p>';
  }

  async function loadDashboard(clear = false) {
    const version = ++requestVersion;
    const date = todayStr();
    const dateLabel = $('overviewDate');
    dateLabel.dateTime = date;
    dateLabel.textContent = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'full' }).format(new Date());
    const error = $('overviewError');
    error.classList.add('hidden');
    const refresh = $('overviewRefresh');
    refresh.disabled = true;
    if (clear) {
      ['Todos', 'Week', 'Review', 'Stars'].forEach(key => metric(key, '—', '正在读取…'));
      ['Tasks', 'Chart', 'Devices', 'Model'].forEach(key => empty('overview' + key, '正在读取…'));
    }
    const work = [
      { read: api('/api/v1/todos?date=' + encodeURIComponent(date)), render: renderTasks,
        onError: () => { metric('Todos', '—', '暂不可用'); empty('overviewTasks', '今日作业读取失败。'); } },
      { read: api('/api/v1/admin/report/weekly'), render: renderReport,
        onError: () => {
          ['Week', 'Review', 'Stars'].forEach(key => metric(key, '—', '暂不可用'));
          empty('overviewChart', '学习记录读取失败。');
        } },
      { read: loadOverview(), render: renderSystem,
        onError: () => { empty('overviewDevices', '设备状态读取失败。'); empty('overviewModel', '模型状态读取失败。'); } },
    ];
    const results = await Promise.allSettled(work.map(item => item.read));
    if (version !== requestVersion) return;
    let failed = false;
    results.forEach((result, index) => {
      if (result.status === 'fulfilled' && result.value) work[index].render(result.value);
      else {
        failed = true;
        work[index].onError();
      }
    });
    error.textContent = failed ? '部分数据加载失败，可点击刷新重试。' : '';
    error.classList.toggle('hidden', !failed);
    refresh.disabled = false;
  }

  $('overviewRefresh').addEventListener('click', () => loadDashboard());
  document.addEventListener('console:navigate', event => {
    if (event.detail.page === 'overview') loadDashboard(true);
  });
  document.addEventListener('console:profile', () => {
    if ($('tab-overview').classList.contains('active')) loadDashboard(true);
  });
  document.addEventListener('console:logout', () => { requestVersion++; });
})();
