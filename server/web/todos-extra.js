// A custom checklist is one atomic, retry-safe request, independent of AI modules.
function customTodoTitles(text) {
  return text.split(/\r?\n/).map(line => line.trim()).filter(Boolean);
}
let pendingTodoBatch = null;
$('bulkTodoDate').value = todayStr();
$('bulkTodoTitles').addEventListener('input', () => {
  $('bulkTodoCount').textContent = `${customTodoTitles($('bulkTodoTitles').value).length} 项`;
});
$('bulkTodoForm').addEventListener('submit', async (event) => {
  event.preventDefault();
  const button = $('bulkTodoForm').querySelector('button[type="submit"]');
  if (button.disabled) return;
  const titles = customTodoTitles($('bulkTodoTitles').value);
  const minutes = Number($('bulkTodoMinutes').value);
  if (!titles.length || titles.length > 50) return toast('每次请填写 1～50 项作业，每行一项');
  const tooLong = titles.findIndex(title => [...title].length > 200);
  if (tooLong >= 0) return toast(`第 ${tooLong + 1} 项超过 200 个字，请精简一下`);
  if (!Number.isInteger(minutes) || minutes < 1 || minutes > 120) return toast('预计时长请填写 1～120 分钟');
  const draft = {
    task_date: $('bulkTodoDate').value || todayStr(), subject: $('bulkTodoSubject').value,
    estimated_min: minutes, announce_tts: $('bulkTodoAnnounce').checked, titles,
  };
  const fingerprint = JSON.stringify(draft);
  if (!pendingTodoBatch || pendingTodoBatch.fingerprint !== fingerprint) {
    const requestId = globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}`;
    pendingTodoBatch = { fingerprint, requestId };
  }
  button.disabled = true; $('bulkTodoStatus').textContent = '正在下发整份清单…';
  try {
    const result = await api('/api/v1/todos/batch', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...draft, request_id: pendingTodoBatch.requestId }),
    });
    const current = {
      task_date: $('bulkTodoDate').value || todayStr(), subject: $('bulkTodoSubject').value,
      estimated_min: Number($('bulkTodoMinutes').value), announce_tts: $('bulkTodoAnnounce').checked,
      titles: customTodoTitles($('bulkTodoTitles').value),
    };
    if (JSON.stringify(current) === fingerprint) {
      $('bulkTodoTitles').value = ''; $('bulkTodoCount').textContent = '0 项';
    }
    pendingTodoBatch = null; $('todoDate').value = draft.task_date;
    $('bulkTodoStatus').textContent = `已将 ${result.count} 项作业下发到 ${draft.task_date}。`;
    toast(result.replayed ? '这份清单已下发，不会重复添加' : `已下发 ${result.count} 项自定义作业`);
    try { await loadTodos(); } catch (_) { toast('清单已保存，列表稍后刷新即可'); }
  } catch (error) {
    $('bulkTodoStatus').textContent = `暂未确认下发成功：${error.message}。内容已保留，可直接重试。`;
  } finally { button.disabled = false; }
});

function completionTime(value) {
  const time = new Date(value);
  return Number.isFinite(time.getTime()) ? time.toLocaleString('zh-CN', { hour12: false }) : value;
}
let historyLoading = false;
async function loadTodoHistory() {
  if (historyLoading) return;
  historyLoading = true;
  const button = $('refreshTodoHistory'); button.disabled = true;
  $('todoHistoryStatus').textContent = '正在读取完成记录…';
  try {
    const data = await api('/api/v1/admin/todo-completions');
    const groups = new Map();
    for (const item of data.items || []) {
      const day = item.completed_at.slice(0, 10);
      if (!groups.has(day)) groups.set(day, []);
      groups.get(day).push(item);
    }
    const box = $('todoHistoryList');
    const openDays = new Set([...box.querySelectorAll('details[open]')].map(detail => detail.dataset.day));
    box.innerHTML = [...groups].map(([day, items], index) => `
      <details class="completion-day" data-day="${esc(day)}" ${openDays.has(day) || index === 0 ? 'open' : ''}>
        <summary>${esc(day)}　完成 ${items.length} 项</summary>
        <div class="completion-table-wrap"><table class="completion-table" role="table">
          <thead role="rowgroup"><tr role="row"><th scope="col">任务</th><th scope="col">作业日期</th><th scope="col">完成时间</th></tr></thead>
          <tbody role="rowgroup">${items.map(item => `<tr role="row"><td role="cell"><span class="tag">${esc(subjectNames[item.subject] || item.subject)}</span>${esc(item.title)}</td>
            <td role="cell"><span class="completion-field-label" aria-hidden="true">作业日期</span>${esc(item.task_date)}</td><td role="cell" class="task-completed-time"><span class="completion-field-label" aria-hidden="true">完成时间</span>${esc(completionTime(item.completed_at))}${item.legacy ? '<span class="legacy-time">旧记录：日期按作业日补全</span>' : ''}</td></tr>`).join('')}</tbody>
        </table></div>
      </details>`).join('') || '<p class="muted">最近 15 天还没有完成记录，孩子打卡后会出现在这里。</p>';
    $('todoHistoryStatus').textContent = `${data.from_date} 至 ${data.through_date}，共 ${(data.items || []).length} 项。`;
  } catch (error) { $('todoHistoryStatus').textContent = `完成记录读取失败：${error.message}，请稍后刷新。`; }
  finally { historyLoading = false; button.disabled = false; }
}
$('refreshTodoHistory').addEventListener('click', loadTodoHistory);
setInterval(() => {
  if (!document.hidden && $('tab-history').classList.contains('active') && !$('appShell').classList.contains('hidden')) loadTodoHistory();
}, 30000);

init();
