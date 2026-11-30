// Parent-only textbook preparation. Publication is always an explicit action.
(() => {
  'use strict';
  const byId = id => document.getElementById(id);
  const pane = byId('tab-textbooks');
  if (!pane) return;
  const state = {books: [], book: null, lessons: [], lesson: null, progress: null, capabilities: null, busy: false, dirty: false, metaDirty: false, mode: 'friendly', preview: '', page: 1, sequence: 0, webdavPDF: null};
  const status = message => { byId('tbStatus').textContent = message; };
  const gradeNames = ['学龄前', '一年级', '二年级', '三年级', '四年级', '五年级', '六年级', '初一', '初二', '初三'];
  const bookTermLabel = book => {
    const g = gradeNames[Number(book?.school_grade || 1)] || '一年级';
    const t = book?.semester === 'second' ? '下册' : '上册';
    const subj = book?.subject === 'english' ? ' · 英语' : ' · 语文';
    return `${g}${t}${subj}`;
  };
  const positive = value => Number.isSafeInteger(Number(value)) && Number(value) > 0;
  const jsonOptions = (method, body) => ({method, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});
  const pdfUrl = (id, page) => `/api/v1/textbooks/${id}/pdf#page=${page}`;
  const titleText = value => String(value || '').trim();
  const today = () => typeof todayStr === 'function' ? todayStr() : new Date().toISOString().slice(0, 10);
  byId('tbTaskDate').value = today();

  function updateControls() {
    pane.querySelectorAll('button, input, select, textarea').forEach(control => { control.disabled = state.busy; });
    if (state.busy) return;
    byId('tbUploadButton').disabled = state.capabilities?.pdf_import === false;
    byId('tbPrevious').disabled = !state.book || state.page <= 1;
    byId('tbNext').disabled = !state.book || state.page >= state.book.page_count;
    byId('tbResumeReading').disabled = !state.progress || !positive(state.progress.page);
    byId('tbExtract').disabled = state.capabilities?.text_extraction === false && state.capabilities?.ocr === false;
    const saved = state.lesson && positive(state.lesson.id) && !state.dirty;
    const published = saved && state.book?.confirmed && !state.metaDirty && state.lesson.status === 'published' && positive(state.lesson.word_list_id);
    const ready = saved && !published && state.book?.confirmed && !state.metaDirty && state.preview && byId('tbPublishReview').checked;
    byId('tbPublish').disabled = !ready;
    byId('tbPublish').textContent = published ? '这篇课文已发布' : '明确发布这篇课文';
    byId('tbPublishHint').textContent = published ? '下方可下发听写作业；修改课文后需重新保存、核对和发布。' : !state.book?.confirmed || state.metaDirty ? '先保存并确认教材版本。' : !saved ? '先保存当前草稿。' : !state.preview ? '预览当前内容后，再勾选校对确认。' : !byId('tbPublishReview').checked ? '核对后请勾选发布确认。' : '点击发布后，这课练习才会同步给孩子。';
    byId('tbTaskArea').classList.toggle('hidden', !published);
    byId('tbAssignTask').disabled = !published;
  }
  async function run(message, operation) {
    if (state.busy) return;
    state.busy = true; updateControls(); status(message);
    try { await operation(); }
    catch (error) { status(`未完成：${error.message}。当前编辑内容已保留；如修订已变更，请刷新教材后重新核对。`); }
    finally { state.busy = false; updateControls(); }
  }
  function renderShelf() {
    const term = byId('tbShelfSemester').value;
    const gradeFilter = byId('tbShelfGrade') ? byId('tbShelfGrade').value : 'all';
    const subjFilter = byId('tbShelfSubject') ? byId('tbShelfSubject').value : 'all';
    const books = state.books.filter(book =>
      (term === 'all' || book.semester === term)
      && (gradeFilter === 'all' || String(book.school_grade) === gradeFilter)
      && (subjFilter === 'all' || (book.subject || 'chinese') === subjFilter)
    );
    byId('tbShelf').innerHTML = books.map(book => `
      <button type="button" class="btn" data-book-id="${Number(book.id)}" style="text-align:left;margin-bottom:8px">
        <span class="row-title">${esc(book.title)}</span><span class="tag" style="margin-left:8px">${bookTermLabel(book)}</span>
        <span class="row-sub" style="display:block">${esc([book.publisher, book.edition].filter(Boolean).join(' · ') || '版本待填写')} · ${Number(book.page_count)} 页 · ${book.confirmed ? '版本已确认' : '待核对版本'} · ${Number(book.lesson_count || 0)} 课已发布</span>
      </button>`).join('') || `<p class="muted">${state.books.length ? '当前筛选条件下还没有上传教材，可切换筛选或右侧上传。' : '书架还是空的。请主动选择家里使用的语文或英语上/下册 PDF 上传；系统不会自动预加载或下载教材。'}</p>`;
  }
  async function fetchShelf() {
    const result = await api('/api/v1/admin/textbooks');
    state.books = Array.isArray(result.items) ? result.items : [];
    state.capabilities = result.capabilities || {};
    byId('tbCapabilities').textContent = state.capabilities.pdf_import === false ? '服务器暂缺 PDF 解析工具，当前无法导入新文件。' : state.capabilities.ocr ? '文字层提取和本地中文 OCR 可用。' : state.capabilities.text_extraction ? '可提取文字层；扫描图片页请手工录入，当前未启用中文 OCR。' : '目前仅支持手工整理课文与生字词。';
    renderShelf();
  }
  function discardEdits() {
    return !state.dirty && !state.metaDirty || window.confirm('当前有未保存的编辑。确认放弃这些编辑并切换吗？');
  }
  function renderBook() {
    const book = state.book;
    byId('tbWorkspace').classList.remove('hidden');
    byId('tbBookHeading').textContent = `${book.title} · ${bookTermLabel(book)}`;
    byId('tbBookSummary').textContent = `${book.page_count} 页 · ${(Number(book.size_bytes || 0) / 1024 / 1024).toFixed(1)} MiB`;
    byId('tbBookTitle').value = book.title || ''; byId('tbPublisher').value = book.publisher || '';
    byId('tbEdition').value = book.edition || ''; byId('tbIsbn').value = book.isbn || ''; byId('tbSourceUrl').value = book.source_url || '';
    byId('tbConfirmVersion').checked = !!book.confirmed;
    byId('tbConfirmed').textContent = book.confirmed ? '版本已确认' : '尚未确认版本';
    byId('tbPageCount').textContent = `/ ${book.page_count} 页`;
    for (const id of ['tbReaderPage', 'tbCopyrightPage', 'tbPageStart', 'tbPageEnd']) byId(id).max = book.page_count;
    byId('tbCopyrightPage').value = Math.min(2, book.page_count);
    state.metaDirty = false;
    renderProgress(); renderLessons();
  }
  function renderLessons() {
    byId('tbLessons').innerHTML = state.lessons.map(lesson => `
      <button type="button" class="btn" data-lesson-id="${Number(lesson.id)}" style="text-align:left;margin-bottom:8px">
        <span class="row-title">${esc(lesson.title || '未命名课文')}</span><span class="row-sub" style="display:block">PDF 第 ${Number(lesson.page_start)}—${Number(lesson.page_end)} 页 · ${lesson.status === 'published' ? '已发布' : '未发布草稿'} · 修订 ${Number(lesson.revision)}</span>
      </button>`).join('') || '<p class="muted">这本教材还没有整理课文。可选择页码提取文字，或手工新建草稿。</p>';
  }
  function renderProgress() {
    const p = state.progress;
    byId('tbProgress').textContent = p && positive(p.page) ? `已记录阅读位置：PDF 第 ${p.page} 页${p.updated_at ? ' · ' + new Date(p.updated_at).toLocaleString('zh-CN') : ''}` : '暂无阅读位置记录。';
  }
  function showPage(value) {
    if (!state.book) return;
    const page = Number(value);
    if (!Number.isInteger(page) || page < 1 || page > state.book.page_count) throw new Error(`PDF 页码应为 1—${state.book.page_count}`);
    state.page = page; byId('tbReaderPage').value = page;
    const url = pdfUrl(state.book.id, page);
    byId('tbPdfReader').src = url; byId('tbPdfLink').href = url;
    updateControls();
  }
  async function openBook(id) {
    const sequence = ++state.sequence;
    const detail = await api(`/api/v1/admin/textbooks/${id}`);
    if (sequence !== state.sequence) return;
    if (!detail.book || Number(detail.book.id) !== id || !positive(detail.book.page_count)) throw new Error('教材资料不完整');
    state.book = detail.book; state.lessons = detail.lessons || []; state.progress = detail.progress || null;
    renderBook(); showPage(state.progress && positive(state.progress.page) ? Math.min(state.progress.page, state.book.page_count) : 1);
    fillLesson(null); status('请先查看封面与版权页、确认版本，再整理需要练习的课文。');
  }
  function itemLines(items) { return (items || []).map(item => [item.word || '', item.pinyin || '', item.note || ''].join(' | ')).join('\n'); }
  function fillLesson(lesson) {
    state.lesson = lesson ? {...lesson} : null; state.dirty = false; state.preview = ''; state.mode = 'friendly';
    const value = lesson || {page_start: state.page, page_end: state.page, characters: [], words: []};
    byId('tbLessonTitle').value = value.title || ''; byId('tbLessonUnit').value = value.unit || '';
    byId('tbPageStart').value = value.page_start || state.page; byId('tbPageEnd').value = value.page_end || state.page;
    byId('tbPrintedPages').value = value.printed_page_label || ''; byId('tbBodyText').value = value.body_text || '';
    byId('tbCharacters').value = itemLines(value.characters); byId('tbWords').value = itemLines(value.words);
    byId('tbItemsJson').value = JSON.stringify({characters: value.characters || [], words: value.words || []}, null, 2);
    byId('tbEditorMode').value = 'friendly'; byId('tbFriendlyEditor').classList.remove('hidden'); byId('tbJsonEditor').classList.add('hidden');
    byId('tbPublishReview').checked = false; byId('tbDraftPreview').classList.add('hidden');
    byId('tbExtractWarning').textContent = '';
    byId('tbLessonHeading').textContent = lesson ? lesson.title : '新建课文草稿';
    byId('tbDraftStatus').textContent = lesson ? `${lesson.status === 'published' ? '已发布，编辑后需重新发布' : '草稿，仅家长可见'} · 修订 ${lesson.revision}` : '尚未保存，仅本页编辑';
    byId('tbTaskTitle').value = lesson ? [...`${lesson.title} · 教材生字词听写`].slice(0, 200).join('') : '';
    updateControls();
  }
  function markDirty() {
    state.dirty = true; state.preview = ''; byId('tbPublishReview').checked = false;
    byId('tbDraftPreview').classList.add('hidden'); byId('tbDraftStatus').textContent = '当前有未保存的修改。'; updateControls();
  }
  function readItems() {
    let result;
    if (state.mode === 'json') {
      try { result = JSON.parse(byId('tbItemsJson').value); } catch (_) { throw new Error('生字词 JSON 格式不正确，请检查引号、逗号和方括号'); }
      if (!result || typeof result !== 'object' || Array.isArray(result)) throw new Error('JSON 应包含 characters 和 words 两个数组');
    } else {
      const lines = id => byId(id).value.split(/\r?\n/).map(line => line.trim()).filter(Boolean).map(line => {
        const values = line.split('|').map(value => value.trim()); return {word: values[0] || '', pinyin: values[1] || '', note: values.slice(2).join(' | ')};
      });
      result = {characters: lines('tbCharacters'), words: lines('tbWords')};
    }
    const isEnglish = state.book?.subject === 'english';
    const normalize = (items, characters) => {
      if (!Array.isArray(items) || items.length > 100) throw new Error(`${characters ? '生字' : '词语'}应为最多 100 项的数组`);
      return items.map((item, index) => {
        if (!item || typeof item !== 'object' || typeof item.word !== 'string') throw new Error(`第 ${index + 1} 项需要 word、pinyin、note 字段`);
        const word = item.word.trim(); const size = [...word].length;
        if (isEnglish) {
          if (size < 1 || size > 60) throw new Error(`第 ${index + 1} 项英语词条应为 1—60 个字符`);
        } else {
          if (!/^\p{Script=Han}+$/u.test(word) || (characters ? size !== 1 : size < 1 || size > 16)) throw new Error(`${characters ? '生字' : '词语'}第 ${index + 1} 项应为${characters ? '单个汉字' : '1—16 个汉字'}`);
        }
        if (item.pinyin != null && typeof item.pinyin !== 'string' || item.note != null && typeof item.note !== 'string') throw new Error('拼音/音标和备注需要使用文本');
        const pinyin = (item.pinyin || '').trim(), note = (item.note || '').trim();
        if ([...pinyin].length > 200 || [...note].length > 300) throw new Error('每项拼音/音标最多 200 字、备注最多 300 字');
        return {word, pinyin, note};
      });
    };
    return {characters: normalize(result.characters, true), words: normalize(result.words, false)};
  }
  function pageRange(extract = false) {
    const start = Number(byId('tbPageStart').value), end = Number(byId('tbPageEnd').value);
    if (!state.book || !Number.isInteger(start) || !Number.isInteger(end) || start < 1 || end < start || end > state.book.page_count) throw new Error('请填写教材范围内有效的 PDF 起始页、结束页');
    if (extract && end - start + 1 > 5) throw new Error('单次最多提取 5 个 PDF 页面，请缩小范围');
    return {page_start: start, page_end: end};
  }
  function draftPayload() {
    const title = titleText(byId('tbLessonTitle').value), body = byId('tbBodyText').value;
    if (!title || [...title].length > 120) throw new Error('请填写 1—120 字的课文标题');
    if ([...body].length > 10000) throw new Error('课文正文最多 10000 字');
    return {title, unit: titleText(byId('tbLessonUnit').value), ...pageRange(), printed_page_label: titleText(byId('tbPrintedPages').value), body_text: body, ...readItems(), source_method: state.lesson?.source_method || 'manual'};
  }
  function upsertLesson(lesson) {
    const index = state.lessons.findIndex(value => Number(value.id) === Number(lesson.id));
    if (index < 0) state.lessons.push(lesson); else state.lessons[index] = lesson;
    state.lessons.sort((a, b) => a.page_start - b.page_start || a.id - b.id); renderLessons();
    const publishedCount = state.lessons.filter(value => value.status === 'published' && positive(value.word_list_id)).length;
    state.book.lesson_count = publishedCount;
    const book = state.books.find(value => Number(value.id) === Number(state.book.id));
    if (book) book.lesson_count = publishedCount;
    renderShelf();
  }
  function previewDraft() {
    const value = draftPayload();
    const items = (label, list) => `<h4 style="margin:12px 0 6px">${label}（${list.length} 项）</h4><div style="display:flex;gap:18px;flex-wrap:wrap">${list.map(item => `<div><ruby style="font-size:22px">${esc(item.word)}<rt style="font-size:12px">${esc(item.pinyin)}</rt></ruby>${item.note ? `<p class="muted">${esc(item.note)}</p>` : ''}</div>`).join('') || '<span class="muted">暂未填写</span>'}</div>`;
    byId('tbDraftPreview').innerHTML = `<h3>${esc(value.title)}</h3><p class="muted">PDF 第 ${value.page_start}—${value.page_end} 页${value.printed_page_label ? ' · 课本 ' + esc(value.printed_page_label) : ''} · 当前内容预览，未自动发布</p><p style="white-space:pre-wrap;margin-top:12px">${esc(value.body_text)}</p>${items('生字', value.characters)}${items('词语', value.words)}`;
    byId('tbDraftPreview').classList.remove('hidden'); state.preview = JSON.stringify(value); updateControls();
  }
  async function saveMetadata(confirm) {
    const title = titleText(byId('tbBookTitle').value);
    if (!title || [...title].length > 120) throw new Error('请填写 1—120 字的教材名称');
    if (confirm && !byId('tbConfirmVersion').checked) throw new Error('请先查看封面版权页，并勾选版本核对确认');
    const book = await api(`/api/v1/admin/textbooks/${state.book.id}`, jsonOptions('PATCH', {title, publisher: titleText(byId('tbPublisher').value), edition: titleText(byId('tbEdition').value), isbn: titleText(byId('tbIsbn').value), source_url: titleText(byId('tbSourceUrl').value), confirmed: confirm ? true : state.metaDirty ? false : !!state.book.confirmed}));
    state.book = book; renderBook(); const index = state.books.findIndex(value => value.id === book.id); if (index >= 0) state.books[index] = book; renderShelf();
    status(confirm ? '教材版本已确认。整理课文、保存草稿后仍需单独发布。' : '教材资料已保存；请核对版本后确认。');
  }

  function selectWebDAVPDF(item) {
    state.webdavPDF = item;
    const fileInput = byId('tbUploadFile');
    const selection = byId('tbWebDAVSelection');
    if (item) fileInput.value = '';
    fileInput.required = !item;
    fileInput.closest('label').hidden = !!item;
    selection.hidden = !item;
    selection.textContent = item ? `已选择 WebDAV 文件：${item.name}` : '';
    byId('tbClearWebDAV').hidden = !item;
    byId('tbUploadButton').textContent = item ? '导入为待确认教材' : '上传为待确认教材';
  }
  const webdavBrowser = webdavDirectory.browser(byId('tbBrowseWebDAV'), byId('tbWebDAVBrowser'), 'textbooks', item => [
    webdavDirectory.button('选择 PDF', () => {
      selectWebDAVPDF(item);
      webdavBrowser.close(true);
    }),
  ]);
  byId('tbClearWebDAV').addEventListener('click', () => {
    selectWebDAVPDF(null);
    byId('tbUploadFile').focus();
  });
  document.addEventListener('console:navigate', event => {
    if (event.detail.page === 'textbooks') run('正在读取教材书架…', async () => { await fetchShelf(); status('请选择教材，或导入家里正在使用的 PDF。'); });
    else { webdavBrowser.close(); selectWebDAVPDF(null); }
  });
  document.addEventListener('console:logout', () => { webdavBrowser.close(); selectWebDAVPDF(null); });
  byId('tbRefresh').addEventListener('click', () => run('正在刷新书架…', async () => { await fetchShelf(); status('教材书架已刷新。'); }));
  byId('tbShelfSemester').addEventListener('change', renderShelf);
  byId('tbShelfGrade')?.addEventListener('change', renderShelf);
  byId('tbShelfSubject')?.addEventListener('change', renderShelf);
  byId('tbReloadBook').addEventListener('click', () => { if (state.book && discardEdits()) run('正在重新读取教材…', () => openBook(Number(state.book.id))); });
  byId('tbShelf').addEventListener('click', event => {
    const button = event.target.closest('[data-book-id]'); if (!button || state.busy || !positive(button.dataset.bookId) || !discardEdits()) return;
    run('正在打开教材…', () => openBook(Number(button.dataset.bookId)));
  });
  byId('tbUploadForm').addEventListener('submit', event => {
    event.preventDefault(); if (state.busy) return;
    const source = state.webdavPDF;
    const file = source || byId('tbUploadFile').files[0], title = titleText(byId('tbUploadTitle').value), semester = byId('tbUploadSemester').value;
    const schoolGrade = byId('tbUploadGrade') ? byId('tbUploadGrade').value : '1';
    const subject = byId('tbUploadSubject') ? byId('tbUploadSubject').value : 'chinese';
    if (!file || !/\.pdf$/i.test(file.name) || file.type && file.type !== 'application/pdf') return status('请选择 PDF 文件。');
    if ((!source && file.size <= 0) || file.size > 50 * 1024 * 1024) return status('PDF 必须为非空文件，且不超过 50 MiB；页数最多 200 页，由服务器检查。');
    if (!title || [...title].length > 120 || !['first', 'second'].includes(semester)) return status('请填写教材名称并选择上册或下册。');
    if (!discardEdits()) return;
    run(source ? '正在从 WebDAV 导入并检查 PDF，请稍候…' : '正在上传并检查 PDF，请稍候…', async () => {
      const metadata = {title, school_grade: Number(schoolGrade), semester, subject,
        publisher: titleText(byId('tbUploadPublisher').value), edition: titleText(byId('tbUploadEdition').value)};
      let book;
      if (source) {
        book = await api('/api/v1/admin/webdav/textbooks/import', jsonOptions('POST', {...metadata, path: source.path}));
      } else {
        const form = new FormData();
        form.append('file', file);
        for (const [key, value] of Object.entries(metadata)) form.append(key, value);
        book = await api('/api/v1/admin/textbooks/import', {method: 'POST', body: form});
      }
      if (!positive(book.id)) throw new Error('服务器未返回有效教材编号');
      selectWebDAVPDF(null);
      byId('tbUploadFile').value = ''; await fetchShelf(); await openBook(Number(book.id));
      status(source ? 'PDF 已从 WebDAV 导入。请查看封面和版权页，确认教材版本。' : 'PDF 已上传，尚未提供给孩子。请查看封面和版权页，确认教材版本。');
    });
  });
  byId('tbMetadataForm').addEventListener('submit', event => { event.preventDefault(); if (state.book) run('正在保存教材资料…', () => saveMetadata(false)); });
  byId('tbConfirmBook').addEventListener('click', () => { if (state.book) run('正在确认教材版本…', () => saveMetadata(true)); });
  for (const id of ['tbBookTitle', 'tbPublisher', 'tbEdition', 'tbIsbn', 'tbSourceUrl']) byId(id).addEventListener('input', () => { state.metaDirty = true; byId('tbConfirmVersion').checked = false; updateControls(); });
  function navigate(value) { try { showPage(value); status('预览位置已切换；如需更新阅读记录，请点击“记录上方 PDF 页码”。'); } catch (error) { status(error.message); } }
  byId('tbShowCover').addEventListener('click', () => navigate(1));
  byId('tbShowCopyright').addEventListener('click', () => navigate(byId('tbCopyrightPage').value));
  byId('tbGoPage').addEventListener('click', () => navigate(byId('tbReaderPage').value));
  byId('tbPrevious').addEventListener('click', () => navigate(state.page - 1)); byId('tbNext').addEventListener('click', () => navigate(state.page + 1));
  byId('tbResumeReading').addEventListener('click', () => { if (state.progress) navigate(state.progress.page); });
  byId('tbSaveProgress').addEventListener('click', () => {
    if (!state.book) return;
    const page = Number(byId('tbReaderPage').value), at = Date.now();
    if (!Number.isInteger(page) || page < 1 || page > state.book.page_count) return status('请填写有效的 PDF 阅读页码。');
    run('正在记录阅读位置…', async () => {
      const result = await api(`/api/v1/textbooks/${state.book.id}/progress`, jsonOptions('PUT', {page, lesson_id: 0, updated_at_ms: at}));
      state.progress = result.progress; renderProgress(); status(result.applied ? '阅读位置已保存。' : '已有更新的阅读记录，保留较新的位置。');
    });
  });
  byId('tbLessons').addEventListener('click', event => {
    const button = event.target.closest('[data-lesson-id]'); if (!button || state.busy || !discardEdits()) return;
    const lesson = state.lessons.find(value => Number(value.id) === Number(button.dataset.lessonId)); if (lesson) { fillLesson(lesson); navigate(lesson.page_start); }
  });
  byId('tbNewLesson').addEventListener('click', () => { if (!state.busy && discardEdits()) { fillLesson(null); status('已新建空白草稿，可提取选定页或手工录入。'); } });
  for (const id of ['tbLessonTitle', 'tbLessonUnit', 'tbPageStart', 'tbPageEnd', 'tbPrintedPages', 'tbBodyText', 'tbCharacters', 'tbWords', 'tbItemsJson']) byId(id).addEventListener('input', markDirty);
  byId('tbEditorMode').addEventListener('change', () => {
    const next = byId('tbEditorMode').value;
    try { const items = readItems(); byId('tbCharacters').value = itemLines(items.characters); byId('tbWords').value = itemLines(items.words); byId('tbItemsJson').value = JSON.stringify(items, null, 2); state.mode = next; byId('tbFriendlyEditor').classList.toggle('hidden', next === 'json'); byId('tbJsonEditor').classList.toggle('hidden', next !== 'json'); }
    catch (error) { byId('tbEditorMode').value = state.mode; status(error.message); }
  });
  byId('tbExtract').addEventListener('click', () => {
    let range; try { range = pageRange(true); } catch (error) { return status(error.message); }
    if (state.dirty && !window.confirm('提取结果会替换当前课文、生字和词语的编辑内容，确认继续吗？')) return;
    const bookId = state.book.id, original = state.lesson;
    run('正在提取选定页面；扫描页 OCR 可能需要一些时间…', async () => {
      const result = await api(`/api/v1/admin/textbooks/${bookId}/extract`, jsonOptions('POST', {...range, title: titleText(byId('tbLessonTitle').value), unit: titleText(byId('tbLessonUnit').value)}));
      const draft = {...(result.draft || {}), ...range}; if (original) { draft.id = original.id; draft.revision = original.revision; }
      draft.title = draft.title || titleText(byId('tbLessonTitle').value); draft.unit = draft.unit || titleText(byId('tbLessonUnit').value);
      draft.body_text = result.text || draft.body_text || ''; draft.source_method = result.method === 'manual_required' ? 'manual' : draft.source_method || result.method || 'manual';
      fillLesson(draft); markDirty(); const warning = result.warning || (result.method === 'manual_required' ? '没有提取到可用文字，请手工录入；没有生成虚构课文。' : '文字、生字词与拼音均需人工校对，尚未保存或发布。');
      byId('tbExtractWarning').textContent = warning; status(result.method === 'manual_required' ? '需要手工录入，空白草稿已准备好。' : '提取完成，请校对并保存草稿。');
    });
  });
  byId('tbLessonForm').addEventListener('submit', event => {
    event.preventDefault(); let payload; try { payload = draftPayload(); } catch (error) { return status(error.message); }
    const lesson = state.lesson, existing = lesson && positive(lesson.id);
    if (existing) payload.expected_revision = lesson.revision;
    run('正在保存未发布草稿…', async () => {
      const saved = await api(`/api/v1/admin/textbooks/${state.book.id}/lessons${existing ? '/' + lesson.id : ''}`, jsonOptions(existing ? 'PUT' : 'POST', payload));
      upsertLesson(saved); fillLesson(saved); status('草稿已保存，仅家长可见。预览、校对后再明确发布。');
    });
  });
  byId('tbPreviewDraft').addEventListener('click', () => { try { previewDraft(); status('当前内容预览已打开；预览本身不会发布。'); } catch (error) { status(error.message); } });
  byId('tbPublishReview').addEventListener('change', updateControls);
  byId('tbPublish').addEventListener('click', () => {
    let payload; try { payload = draftPayload(); } catch (error) { return status(error.message); }
    if (!state.book?.confirmed || state.metaDirty || !state.lesson?.id || state.dirty || state.preview !== JSON.stringify(payload) || !byId('tbPublishReview').checked) return status('请先确认教材版本、保存并预览草稿，再勾选校对确认。');
    if (!payload.characters.length && !payload.words.length) return status('发布至少需要一个生字或词语，空白草稿可以保留但不能发布。');
    run('正在发布已核对的课文练习…', async () => {
      const result = await api(`/api/v1/admin/textbooks/${state.book.id}/lessons/${state.lesson.id}/publish`, jsonOptions('POST', {confirmed: true, expected_revision: state.lesson.revision}));
      const lesson = {...result.lesson, word_list_id: result.word_list_id || result.lesson.word_list_id};
      upsertLesson(lesson); fillLesson(lesson); status('课文练习已发布，孩子现在可以使用。需要听写打卡时，可继续下发这课的作业。');
      if (typeof loadWordLists === 'function') { try { await loadWordLists(); } catch (_) { /* Publication is already committed. */ } }
    });
  });
  byId('tbTaskForm').addEventListener('submit', event => {
    event.preventDefault(); const lesson = state.lesson;
    if (!state.book?.confirmed || state.metaDirty || !lesson || lesson.status !== 'published' || !positive(lesson.word_list_id) || state.dirty) return status('请先发布当前课文，再下发作业。');
    const title = titleText(byId('tbTaskTitle').value), date = byId('tbTaskDate').value, minutes = Number(byId('tbTaskMinutes').value);
    if (!title || [...title].length > 200 || !/^\d{4}-\d{2}-\d{2}$/.test(date) || !Number.isInteger(minutes) || minutes < 1 || minutes > 120) return status('请检查作业标题、日期和 1—120 分钟的预计时长。');
    run('正在下发这课的听写作业…', async () => {
      const bookSubj = state.book.subject === 'english' ? 'english' : 'chinese';
      const actionType = bookSubj === 'english' ? 'english_words' : 'chinese_dictation';
      const bookGrade = Number(state.book.school_grade) || 1;
      await api('/api/v1/todos', jsonOptions('POST', {task_date: date, title, subject: bookSubj, action_type: actionType, action_payload: JSON.stringify({list_id: lesson.word_list_id, school_grade: bookGrade, semester: state.book.semester, textbook_id: state.book.id, lesson_id: lesson.id}), estimated_min: minutes, announce_tts: byId('tbTaskAnnounce').checked}));
      status('这课的听写作业已下发，可在“每日作业”查看。');
      if (byId('todoDate')) byId('todoDate').value = date;
      if (typeof loadTodos === 'function') { try { await loadTodos(); } catch (_) { /* The task was saved; retain the success state. */ } }
    });
  });
  updateControls();
})();
