#!/usr/bin/env node
// Real Chromium DOM tests. Uses an existing Playwright installation; never downloads dependencies.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import http from 'node:http';
import {createRequire} from 'node:module';
import {fileURLToPath, pathToFileURL} from 'node:url';
const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const require = createRequire(import.meta.url);
let playwright;
const candidates = [process.env.PLAYWRIGHT_MODULE];
try { candidates.push(require.resolve('playwright')); } catch (_) {}
const npx = path.join(os.homedir(), '.npm/_npx');
if (fs.existsSync(npx)) for (const dir of fs.readdirSync(npx)) candidates.push(path.join(npx, dir, 'node_modules/playwright/index.mjs'));
candidates.push(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright/index.mjs'));
for (const candidate of candidates.filter(Boolean)) if (fs.existsSync(candidate)) {playwright = await import(pathToFileURL(candidate).href); break;}
if (!playwright) throw new Error('Set PLAYWRIGHT_MODULE to an existing Playwright installation. This test does not install or download packages.');
let executable = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE;
const cache = path.join(os.homedir(), os.platform() === 'darwin' ? 'Library/Caches/ms-playwright' : '.cache/ms-playwright');
if (!executable && !fs.existsSync(playwright.chromium.executablePath()) && fs.existsSync(cache)) {
  for (const version of fs.readdirSync(cache).filter(value => /^chromium-\d+$/.test(value)).sort().reverse()) {
    const binary = path.join(cache, version, os.platform() === 'darwin' ? 'chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing' : 'chrome-linux64/chrome');
    if (fs.existsSync(binary)) {executable = binary; break;}
  }
}
const webRoot = path.join(root, 'server/web');
const server = http.createServer((req, res) => {
  const pathname = new URL(req.url, 'http://localhost').pathname;
  if (pathname === '/favicon.ico') {res.writeHead(204).end(); return;}
  const name = pathname === '/' ? 'index.html' : pathname.slice(1);
  if (!['index.html','app.js','todos-extra.js','textbooks.js','webdav.js','llm.js','overview.js','console.js','voice.js','voice-usage.js','server-update.js','admin-certificate.js','admin-mail.js','voice-cat.webp','style.css','icon.svg','icon-192.png','icon-512.png','manifest.webmanifest','sw.js'].includes(name)) {res.writeHead(404).end(); return;}
  const contentTypes = {'.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.webp':'image/webp','.png':'image/png','.webmanifest':'application/manifest+json'};
  res.writeHead(200, {'Content-Type': contentTypes[path.extname(name)] || 'text/html'});
  res.end(fs.readFileSync(path.join(webRoot, name)));
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
try {
  browser = await playwright.chromium.launch({headless: true, ...(executable ? {executablePath: executable} : {})});
  const context = await browser.newContext({viewport: {width: 1280, height: 900}});
  const page = await context.newPage();
  const errors = [], consoleErrors = [], requests = [], books = [], lessons = [];
  let capabilities = {pdf_import: true, text_extraction: true, ocr: true};
  let progress = {textbook_id: 1, page: 0, lesson_id: 0, updated_at_ms: 0};
  let extractMode = 'pdf_text', failSave = false, failPublish = true, rejectOlderProgress = false;
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => { if (message.type() === 'error') consoleErrors.push(message.text()); });
  page.on('dialog', dialog => dialog.accept());
  const json = (route, data, status = 200) => route.fulfill({status, contentType: 'application/json', body: JSON.stringify(data)});
  const fields = text => name => new RegExp(`name="${name}"\\r\\n\\r\\n([^\\r]+)`).exec(text)?.[1] || '';
  // A small valid blank one-page PDF for the embedded reader fixture.
  const objects = ['<< /Type /Catalog /Pages 2 0 R >>', '<< /Type /Pages /Count 1 /Kids [3 0 R] >>', '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << >> /Contents 4 0 R >>', '<< /Length 0 >>\nstream\n\nendstream'];
  let pdf = '%PDF-1.4\n', offsets = [0];
  objects.forEach((body, index) => {offsets.push(Buffer.byteLength(pdf)); pdf += `${index+1} 0 obj\n${body}\nendobj\n`;});
  const xref = Buffer.byteLength(pdf); pdf += `xref\n0 5\n0000000000 65535 f \n${offsets.slice(1).map(offset => `${String(offset).padStart(10,'0')} 00000 n \n`).join('')}trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
  await page.route('**/api/v1/**', async route => {
    const request = route.request(), url = new URL(request.url()), endpoint = url.pathname, method = request.method();
    let body; if (method !== 'GET' && !endpoint.endsWith('/import')) {try {body = request.postDataJSON();} catch (_) {}}
    requests.push({endpoint, method, body, raw: request.postData()});
    if (endpoint === '/api/v1/admin/auth/status') return json(route,{password_required:false,authenticated:true});
    if (endpoint === '/api/v1/admin/overview') return json(route,{devices_online:0,deepseek_ready:false,mistakes:[],chat_logs:[]});
    if (endpoint === '/api/v1/admin/settings') return json(route,{school_grade:'1',semester:'first',grade_level:'primary_low',grade_label:'一年级'});
    if (endpoint === '/api/v1/music/playlists') return json(route,{playlists:[]});
    if (endpoint === '/api/v1/admin/textbooks' && method === 'GET') return json(route,{items:books,capabilities});
    if (endpoint === '/api/v1/admin/textbooks/import') {
      const field = fields(request.postData());
      assert.equal(field('school_grade'),'1'); assert.equal(field('semester'),'second');
      books.push({id:1,title:field('title'),school_grade:1,semester:'second',subject:'chinese',publisher:field('publisher'),edition:field('edition'),isbn:'',source_url:'',sha256:'a'.repeat(64),size_bytes:Buffer.byteLength(pdf),page_count:12,confirmed:false,pdf_url:'/api/v1/textbooks/1/pdf',lesson_count:0});
      return json(route,books[0],201);
    }
    if (endpoint === '/api/v1/admin/textbooks/1' && method === 'GET') return json(route,{book:books[0],lessons,progress});
    if (endpoint === '/api/v1/admin/textbooks/1' && method === 'PATCH') {Object.assign(books[0],body); return json(route,books[0]);}
    if (endpoint === '/api/v1/textbooks/1/pdf') return route.fulfill({contentType:'application/pdf',body:Buffer.from(pdf)});
    if (endpoint === '/api/v1/textbooks/1/progress') {
      if (rejectOlderProgress) {progress = {...progress,page:9,updated_at_ms:body.updated_at_ms+1000,updated_at:new Date(body.updated_at_ms+1000).toISOString()};return json(route,{applied:false,progress});}
      progress = {...progress,...body,updated_at:new Date(body.updated_at_ms).toISOString()}; return json(route,{applied:true,progress});
    }
    if (endpoint === '/api/v1/admin/textbooks/1/extract') {
      const manual = extractMode === 'manual_required';
      return json(route,{method:extractMode,text:manual?'':'春天来了。\n<img src=x onerror="window.badTextbook=true">',warning:manual?'未提取到文字，请手工录入。':'提取结果需核对多音字和声调。',draft:{textbook_id:1,title:body.title,unit:body.unit,...body,body_text:'',characters:manual?[]:[{word:'春',pinyin:'chūn',note:'春天'}],words:manual?[]:[{word:'春天',pinyin:'chūn tiān',note:'<img src=x onerror="window.badTextbook=true">'}],status:'draft',revision:0,source_method:manual?'manual':'pdf_text'}});
    }
    if (/\/lessons(?:\/\d+)?$/.test(endpoint) && ['POST','PUT'].includes(method)) {
      if (failSave) return json(route,{error:'模拟保存断线'},503);
      const id = method === 'POST' ? lessons.length+1 : Number(endpoint.split('/').at(-1));
      const old = lessons.find(lesson => lesson.id === id);
      if (method === 'PUT') assert.equal(body.expected_revision,old.revision);
      const lesson = {...body,id,textbook_id:1,revision:(old?.revision||0)+1,status:'draft',word_list_id:0};
      if (old) {if(old.status==='published')books[0].lesson_count=Math.max(0,books[0].lesson_count-1);Object.assign(old,lesson);} else lessons.push(lesson);
      return json(route,lesson,method==='POST'?201:200);
    }
    if (/\/lessons\/\d+\/publish$/.test(endpoint)) {
      const id = Number(endpoint.split('/').at(-2)), lesson = lessons.find(value => value.id === id);
      assert.equal(body.confirmed,true); assert.equal(body.expected_revision,lesson.revision);
      if (failPublish) {failPublish=false;lesson.revision++;return json(route,{error:'草稿修订已变更，请重新读取教材后重试'},409);}
      lesson.status='published'; lesson.word_list_id=100+id; books[0].lesson_count++;
      return json(route,{lesson,word_list_id:lesson.word_list_id});
    }
    if (endpoint === '/api/v1/stars') return json(route,{total_stars:0,today_stars:0,streak_days:0});
    if (endpoint === '/api/v1/todos' && method === 'POST') return json(route,{id:50,...body},201);
    return json(route,{items:[],available:false});
  });
  const waitIdle = () => page.waitForFunction(() => !document.getElementById('tbRefresh').disabled);
  const statusHas = text => page.waitForFunction(text => document.getElementById('tbStatus').textContent.includes(text), text);
  const count = (endpoint,method='POST') => requests.filter(request => request.endpoint===endpoint && request.method===method).length;
  await page.goto(origin);
  assert.match(await page.title(),/LX04 家长控制台/);
  await page.locator('#appShell:not(.hidden)').waitFor();
  await page.locator('[data-tab="textbooks"]').click(); await waitIdle();
  assert.match(await page.locator('#tbShelf').innerText(),/书架还是空的/);
  assert.equal(await page.locator('#tbWorkspace').isVisible(),false);
  assert.equal(count('/api/v1/admin/textbooks/import'),0);
  await page.locator('#tbUploadFile').setInputFiles({name:'wrong.txt',mimeType:'text/plain',buffer:Buffer.from('bad')});
  await page.locator('#tbUploadButton').click(); await statusHas('请选择 PDF');
  assert.equal(count('/api/v1/admin/textbooks/import'),0);
  await page.evaluate(() => {const transfer=new DataTransfer();transfer.items.add(new File([new Uint8Array(50*1024*1024+1)],'too-big.pdf',{type:'application/pdf'}));document.getElementById('tbUploadFile').files=transfer.files;});
  await page.locator('#tbUploadButton').click(); await statusHas('不超过 50 MiB');
  assert.equal(count('/api/v1/admin/textbooks/import'),0);
  await page.locator('#tbUploadTitle').fill('语文一年级下册'); await page.locator('#tbUploadSemester').selectOption('second');
  await page.locator('#tbUploadFile').setInputFiles({name:'一年级下册.pdf',mimeType:'application/pdf',buffer:Buffer.from(pdf)});
  await page.locator('#tbUploadButton').click(); await statusHas('PDF 已上传'); await waitIdle();
  assert.equal(count('/api/v1/admin/textbooks/import'),1);
  assert.equal(await page.locator('#tbPublish').isDisabled(),true);
  assert.equal(await page.locator('#tbTaskArea').isVisible(),false);
  await page.locator('#tbConfirmBook').click(); await statusHas('勾选版本'); await waitIdle();
  assert.equal(count('/api/v1/admin/textbooks/1','PATCH'),0);
  await page.locator('#tbCopyrightPage').fill('3'); await page.locator('#tbShowCopyright').click();
  assert.match(await page.locator('#tbPdfReader').getAttribute('src'),/#page=3$/);
  assert.match(await page.locator('#tbPdfLink').getAttribute('href'),/^\/api\/v1\/textbooks\/1\/pdf#page=3$/);
  await page.locator('#tbShowCover').click(); assert.match(await page.locator('#tbPdfReader').getAttribute('src'),/#page=1$/);
  await page.locator('#tbPublisher').fill('家中教材出版社'); await page.locator('#tbEdition').fill('版权页确认版次');
  await page.locator('#tbConfirmVersion').check(); await page.locator('#tbConfirmBook').click(); await statusHas('教材版本已确认'); await waitIdle();
  assert.equal(books[0].confirmed,true); assert.equal(count('/api/v1/admin/textbooks/1','PATCH'),1);
  await page.locator('#tbReaderPage').fill('4'); await page.locator('#tbGoPage').click();
  await page.locator('#tbSaveProgress').click(); await statusHas('阅读位置已保存'); await waitIdle();
  const savedProgress = requests.find(request => request.endpoint.endsWith('/progress') && request.method==='PUT').body;
  assert.equal(savedProgress.page,4); assert(Math.abs(Date.now()-savedProgress.updated_at_ms)<10000);
  rejectOlderProgress=true; await page.locator('#tbSaveProgress').click(); await statusHas('保留较新的位置'); await waitIdle();
  assert.match(await page.locator('#tbProgress').innerText(),/第 9 页/);
  assert.match(await page.locator('#tbPdfReader').getAttribute('src'),/#page=4$/,'new remote progress should not jump the open preview');
  await page.locator('#tbLessonTitle').fill('春天'); await page.locator('#tbPageStart').fill('1'); await page.locator('#tbPageEnd').fill('6');
  await page.locator('#tbExtract').click(); await statusHas('单次最多提取 5');
  assert.equal(count('/api/v1/admin/textbooks/1/extract'),0);
  await page.locator('#tbPageStart').fill('3'); await page.locator('#tbPageEnd').fill('4');
  await page.locator('#tbExtract').click(); await statusHas('提取完成'); await waitIdle();
  assert.equal(count('/api/v1/admin/textbooks/1/extract'),1);
  assert.equal(count('/api/v1/admin/textbooks/1/lessons'),0,'extraction must not silently save or publish');
  await page.locator('#tbPreviewDraft').click(); await statusHas('当前内容预览已打开');
  assert.equal(await page.locator('#tbDraftPreview img').count(),0);
  assert.equal(await page.evaluate(() => window.badTextbook),undefined);
  await page.locator('#tbEditorMode').selectOption('json');
  assert.equal(JSON.parse(await page.locator('#tbItemsJson').inputValue()).characters[0].word,'春');
  await page.locator('#tbItemsJson').fill('{"characters":[{"word":"春天","pinyin":"chūn tiān"}],"words":[]}');
  await page.locator('#tbSaveDraft').click(); await statusHas('单个汉字');
  assert.equal(count('/api/v1/admin/textbooks/1/lessons'),0);
  await page.locator('#tbItemsJson').fill(JSON.stringify({characters:[{word:'了',pinyin:'le',note:'课文语境'}],words:[{word:'了解',pinyin:'liǎo jiě',note:'家长校对多音字'}]}));
  await page.locator('#tbEditorMode').selectOption('friendly');
  assert.match(await page.locator('#tbWords').inputValue(),/liǎo jiě/);
  await page.locator('#tbBodyText').fill('春天来了。'); await page.locator('#tbSaveDraft').click(); await statusHas('草稿已保存'); await waitIdle();
  assert.equal(lessons[0].characters[0].pinyin,'le'); assert.equal(lessons[0].words[0].pinyin,'liǎo jiě');
  assert.equal(lessons[0].page_start,3); assert.equal(lessons[0].page_end,4);
  assert.equal(lessons[0].status,'draft'); assert.equal(await page.locator('#tbPublish').isDisabled(),true);
  await page.locator('#tbPreviewDraft').click(); await page.locator('#tbPublishReview').check();
  assert.equal(await page.locator('#tbPublish').isEnabled(),true);
  await page.locator('#tbPublish').click(); await statusHas('草稿修订已变更'); await waitIdle();
  assert.equal(await page.locator('#tbBodyText').inputValue(),'春天来了。','conflict must preserve editable content');
  assert.equal(lessons[0].status,'draft');
  await page.locator('#tbReloadBook').click(); await waitIdle();
  await page.locator('[data-lesson-id="1"]').click();
  await page.locator('#tbPreviewDraft').click(); await page.locator('#tbPublishReview').check();
  await page.locator('#tbPublish').click(); await statusHas('课文练习已发布'); await waitIdle();
  assert.equal(lessons[0].status,'published'); assert.equal(await page.locator('#tbTaskArea').isVisible(),true);
  assert.match(await page.locator('#tbShelf').innerText(),/1 课已发布/,'shelf publication count must update immediately');
  await page.locator('#tbTaskDate').fill('2026-11-26'); await page.locator('#tbTaskForm button[type="submit"]').click();
  await statusHas('听写作业已下发'); await waitIdle();
  const task = requests.find(request => request.endpoint==='/api/v1/todos' && request.method==='POST').body;
  assert.equal(task.action_type,'chinese_dictation');
  assert.deepEqual(JSON.parse(task.action_payload),{list_id:101,school_grade:1,semester:'second',textbook_id:1,lesson_id:1});
  assert.equal(await page.locator('#sSemester').inputValue(),'first','assigning another volume must not change global semester');
  const evidence = process.env.TEXTBOOKS_SCREENSHOT_DIR || os.tmpdir();
  await page.locator('#tbLessonForm').scrollIntoViewIfNeeded(); await page.screenshot({path:path.join(evidence,'lx04-textbooks-desktop.png')});
  await page.locator('#tbBodyText').fill('修改后重新校对。');
  assert.equal(await page.locator('#tbTaskArea').isVisible(),false,'unsaved edits must hide the old publication action');
  failSave=true; await page.locator('#tbSaveDraft').click(); await statusHas('模拟保存断线'); await waitIdle();
  assert.equal(await page.locator('#tbBodyText').inputValue(),'修改后重新校对。');
  assert.equal(await page.locator('#tbSaveDraft').isEnabled(),true);
  failSave=false; await page.locator('#tbSaveDraft').click(); await statusHas('草稿已保存'); await waitIdle();
  assert.equal(lessons[0].status,'draft'); assert.equal(lessons[0].revision,3);
  assert.match(await page.locator('#tbShelf').innerText(),/0 课已发布/,'editing a publication must remove it from the active count');
  assert.equal(await page.locator('#tbTaskArea').isVisible(),false,'editing published content must require publication again');
  await page.locator('#tbNewLesson').click(); await page.locator('#tbLessonTitle').fill('扫描页手工课文');
  await page.locator('#tbPageStart').fill('7'); await page.locator('#tbPageEnd').fill('8'); extractMode='manual_required';
  await page.locator('#tbExtract').click(); await statusHas('需要手工录入'); await waitIdle();
  assert.equal(await page.locator('#tbBodyText').inputValue(),''); assert.equal(await page.locator('#tbCharacters').inputValue(),'');
  await page.locator('#tbSaveDraft').click(); await statusHas('草稿已保存'); await waitIdle();
  await page.locator('#tbPreviewDraft').click(); await page.locator('#tbPublishReview').check();
  const publications = count('/api/v1/admin/textbooks/1/lessons/2/publish');
  await page.locator('#tbPublish').click(); await statusHas('至少需要一个生字或词语');
  assert.equal(count('/api/v1/admin/textbooks/1/lessons/2/publish'),publications);
  capabilities={pdf_import:false,text_extraction:false,ocr:false}; await page.locator('#tbRefresh').click(); await waitIdle();
  assert.equal(await page.locator('#tbUploadButton').isDisabled(),true); assert.equal(await page.locator('#tbExtract').isDisabled(),true);
  await page.setViewportSize({width:390,height:844}); await page.evaluate(() => window.scrollTo(0,0));
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth+1),'mobile viewport must not overflow horizontally');
  await page.screenshot({path:path.join(evidence,'lx04-textbooks-mobile.png')});
  await page.locator('#navToggle').click();
  await page.locator('[data-tab="settings"]').click(); assert.equal(await page.locator('#tab-settings').getAttribute('class'),'panel active');
  assert.equal(await page.locator('#tab-textbooks').isVisible(),false,'existing tab delegation stays intact');
  assert.equal(count('/api/v1/admin/auth/status','GET'),1,'the combined scripts must retain one auth/init request');
  assert.deepEqual(errors,[],'actual page scripts must have no runtime errors');
  // The expected 409/503 response fixtures are intentionally visible in DevTools.
  const unexpectedConsole = consoleErrors.filter(value => !/Failed to load resource.*(?:409|503)/.test(value));
  assert.deepEqual(unexpectedConsole,[],'no unexpected console errors');
  console.log(`PASS: real Chromium DOM upload/version/PDF/progress/extraction/editor/draft/revision/publication/task flow; explicit publication guards, manual OCR fallback, recovery and 390px mobile layout. ${requests.length} API fixture requests. Screenshots: ${evidence}/lx04-textbooks-{desktop,mobile}.png`);
} finally {
  if (browser) await browser.close();
  await new Promise(resolve => server.close(resolve));
}
