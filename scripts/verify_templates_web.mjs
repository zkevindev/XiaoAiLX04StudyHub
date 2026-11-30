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
  if (!['index.html','app.js','todos-extra.js','textbooks.js','webdav.js','llm.js','overview.js','console.js','voice.js','style.css','icon.svg','manifest.webmanifest'].includes(name)) {res.writeHead(404).end(); return;}
  res.writeHead(200, {'Content-Type': name.endsWith('.js') ? 'text/javascript' : name.endsWith('.css') ? 'text/css' : name.endsWith('.svg') ? 'image/svg+xml' : name.endsWith('.webmanifest') ? 'application/manifest+json' : 'text/html'});
  res.end(fs.readFileSync(path.join(webRoot, name)));
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
try {
 browser=await playwright.chromium.launch({headless:true,...(executable?{executablePath:executable}:{})});
 const context=await browser.newContext({viewport:{width:1280,height:900}}), page=await context.newPage();
 const errors=[],requests=[];let dialogAnswer=false,failSave=true,holdSave=null,holdNext=false,failTemplatesOnce=false,failSettings=true,failPoems=false,failStories=false,failStars=false,failApply=false,holdTodo=false,releaseTodo=null;
 const cnRaw=String.raw`{ "list_id":41, "school_grade":1, "semester":"second", "textbook_id":8, "lesson_id":6, "custom":{"serial":9007199254740993123,"quoted":"comma, brace } [ \" quote"} }`;
 const mathRaw=String.raw`{"count":10,"difficulty":"standard","source":"ai","extension":{"serial":9007199254740993123,"values":[1,{"text":"a,b}"}]}}`;
 const focusRaw=String.raw`{"minutes":20,"mode":"quiet","extra":[{"number":9007199254740993123}]}`;
 const templates=[{id:11,name:'晚间 <img src=x onerror="window.templateXss=true">',items:[
  {title:'教材听写',subject:'chinese',action_type:'chinese_dictation',action_payload:cnRaw,estimated_min:10},
  {title:'数学口算',subject:'math',action_type:'math_quiz',action_payload:mathRaw,estimated_min:10},
  {title:'专注阅读',subject:'focus',action_type:'focus_timer',action_payload:focusRaw,estimated_min:20},
  {title:'稍后删除',subject:'general',action_type:'plain',action_payload:'{"unchanged":true}',estimated_min:15}]},
  {id:12,name:'周末模板',items:[{title:'整理书桌',subject:'general',action_type:'plain',action_payload:'{}',estimated_min:10}]}];
 let settings={school_grade:'1',semester:'first',grade_level:'primary_low',grade_label:'一年级'};
 const lists=[{id:41,title:'下册教材词表',subject:'chinese',school_grade:1,semester:'second',is_active:true},{id:42,title:'上册 & <生字>',subject:'chinese',school_grade:1,semester:'first',is_active:true},{id:43,title:'英语词卡',subject:'english',school_grade:1,semester:'first',is_active:true},{id:44,title:'二年级词表',subject:'chinese',school_grade:2,semester:'first',is_active:true},{id:45,title:'已停用教材表',subject:'chinese',school_grade:1,semester:'first',is_active:false},{id:46,title:'一年级全年表',subject:'chinese',school_grade:1,semester:'all',is_active:true},{id:47,title:'旧版通用表',subject:'chinese',school_grade:-1,semester:'all',grade_level:'primary_low',is_active:true}];
 const todos=[{id:91,title:'已下发的旧任务',subject:'general',action_type:'plain',estimated_min:10,status:'pending'}];
 page.on('pageerror',error=>errors.push(error.message));page.on('dialog',dialog=>dialogAnswer?dialog.accept():dialog.dismiss());
 const json=(route,data,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(data)});
 await page.route('**/api/v1/**',async route=>{
  const request=route.request(),url=new URL(request.url()),endpoint=url.pathname,method=request.method();let body;try{body=request.postDataJSON();}catch(_){}
  requests.push({endpoint,search:url.search,method,body});
  if(endpoint==='/api/v1/admin/auth/status')return json(route,{password_required:false,authenticated:true});
  if(endpoint==='/api/v1/admin/overview')return json(route,{devices_online:0,deepseek_ready:true,mistakes:[{subject:'chinese',question:'读音练习'}],chat_logs:[]});
  if(endpoint==='/api/v1/admin/settings'){
   if(method==='PUT'){settings={...settings,...body};return json(route,{ok:true});}
   if(failSettings)return json(route,{error:'设置读取模拟失败'},503);return json(route,settings);
  }
  if(endpoint==='/api/v1/admin/wordlists')return json(route,{items:lists});
  if(endpoint==='/api/v1/admin/templates'&&method==='GET') {if(failTemplatesOnce){failTemplatesOnce=false;return json(route,{error:'列表刷新断线'},503);}return json(route,{items:templates});}
  if(endpoint==='/api/v1/admin/templates'&&method==='POST'){const value={id:13,...body};templates.push(value);return json(route,value,201);}
  if(/^\/api\/v1\/admin\/templates\/\d+$/.test(endpoint)&&method==='PUT'){
   if(failSave)return json(route,{error:'保存模拟断线'},503);
   if(holdNext){holdNext=false;await new Promise(resolve=>{holdSave=resolve;});}
   const template=templates.find(value=>value.id===Number(endpoint.split('/').at(-1)));Object.assign(template,body);return json(route,template);
  }
  if(endpoint==='/api/v1/todos/apply-template'){
   if(failApply)return json(route,{error:'原教材课文已改为草稿，请编辑模板'},400);
   const template=templates.find(value=>value.id===body.template_id);for(const item of template.items)todos.push({id:100+todos.length,...item,status:'pending'});return json(route,{items:todos.slice(1)});
  }
  if(endpoint==='/api/v1/todos'&&method==='POST'){if(holdTodo)await new Promise(resolve=>{releaseTodo=resolve;});const value={id:200,...body,status:'pending'};todos.push(value);return json(route,value,201);}
  if(endpoint==='/api/v1/todos')return json(route,{items:todos});
  if(endpoint==='/api/v1/poems') {assert.equal(url.searchParams.get('scope'),'all');if(failPoems)return json(route,{error:'古诗读取断线'},503);return json(route,{items:[{id:7,title:'旧版家长自建诗',author:'家长',school_grade:-1,grade_level:'primary_low',content:'自编句子。'},{id:-9,title:'内置选读防御夹具',author:'内置',school_grade:1,semester:'first',content:'不显示删除按钮。'}]});}
  if(endpoint==='/api/v1/stories'){if(failStories)return json(route,{error:'故事读取断线'},503);return json(route,{items:[]});}
  if(endpoint==='/api/v1/stars'){if(failStars)return json(route,{error:'星星读取断线'},503);return json(route,{total_stars:0,today_stars:0,streak_days:0});}
  if(endpoint==='/api/v1/music/playlists')return json(route,{playlists:[{name:"Kids' Songs",tracks:[{name:"don't worry 100% 喜欢",playlist:"Kids' Songs",filename:"don't worry 100% 喜欢.mp3",size:1024,stream_url:'/api/v1/music/fixture'}]}]});
  if(endpoint.startsWith('/api/v1/admin/music/')&&method==='DELETE')return json(route,{ok:true});
  if(endpoint==='/api/v1/admin/ai/parse-homework')return json(route,{todos:[],chinese_words:[{word:'春',pinyin:'chūn'}]});
  if(endpoint==='/api/v1/admin/textbooks')return json(route,{items:[],capabilities:{pdf_import:true,text_extraction:true,ocr:false}});
  return json(route,{items:[],available:false});
 });
 const statusHas=text=>page.waitForFunction(text=>document.getElementById('templateEditorStatus').textContent.includes(text),text);
 const count=(endpoint,method='PUT')=>requests.filter(request=>request.endpoint===endpoint&&request.method===method).length;
 const edit=async id=>page.locator(`#templateList button[onclick="editTpl(${id})"]`).click();
 const row=index=>page.locator('#templateRows .template-task').nth(index);
 const field=(index,name)=>row(index).locator(`[data-template-field="${name}"]`);
 const save=async()=>{await page.locator('#templateSave').click();};
 await page.goto(origin);await page.locator('#appShell:not(.hidden)').waitFor();
 await page.waitForFunction(()=>document.getElementById('settingsLoadStatus').textContent.includes('读取失败'));
 assert.equal(await page.locator('#settingsSaveButton').isDisabled(),true,'initial defaults cannot overwrite unread settings');
 failSettings=false;await page.locator('[data-tab="settings"]').click();await page.locator('#settingsLoadStatus button').click();
 await page.waitForFunction(()=>!document.getElementById('settingsSaveButton').disabled);
 await page.locator('[data-tab="todos"]').click();
 assert.equal(await page.locator('#dsStatus').innerText(),'已配置');assert.match(await page.locator('#mistakesBox').innerText(),/语文/);
 assert.equal(await page.locator('#templateList img').count(),0);assert.equal(await page.evaluate(()=>window.templateXss),undefined);
 assert.equal(await page.locator('#applyTplBtn').innerText(),'选择作业模板');await page.locator('#applyTplBtn').click();assert.equal(count('/api/v1/todos/apply-template','POST'),0,'multiple templates require an explicit row selection');
 await edit(11);assert.equal(await page.locator('#templateRows .template-task').count(),4);
 await page.locator('#templateName').fill('晚间清单 & <新版>');await field(0,'title').fill('语文 "课文" & <朗读>');await field(0,'estimated_min').fill('17');
 await row(3).getByRole('button',{name:'删除任务 4',exact:true}).click();await page.locator('#templateAddTask').click();await field(3,'title').fill('纸质阅读');
 await row(3).getByRole('button',{name:'任务 4 上移',exact:true}).click();await row(2).getByRole('button',{name:'任务 3 上移',exact:true}).click();
 assert.equal(await field(1,'title').inputValue(),'纸质阅读');
 await save();await statusHas('保存模拟断线');assert.equal(await page.locator('#templateEditor').isVisible(),true);assert.equal(await field(0,'title').inputValue(),'语文 "课文" & <朗读>');
 assert.equal(templates[0].name.startsWith('晚间 <img'),true);assert.equal(todos.length,1);
 failSave=false;holdNext=true;const saving=page.locator('#templateSave').click();await page.waitForFunction(()=>document.getElementById('templateEditorFields').disabled);await saving;
 const before=count('/api/v1/admin/templates/11');await page.evaluate(()=>document.getElementById('templateForm').dispatchEvent(new Event('submit',{bubbles:true,cancelable:true})));assert.equal(count('/api/v1/admin/templates/11'),before,'double save blocked');
 holdSave();await page.locator('#templateEditor.hidden').waitFor({state:'attached'});
 assert.equal(templates[0].id,11);assert.equal(templates[0].name,'晚间清单 & <新版>');assert.equal(templates[0].items[0].action_payload,cnRaw,'untouched textbook metadata string stays byte-for-byte');
 assert.equal(templates[0].items[2].action_payload,mathRaw);assert.equal(templates[0].items[3].action_payload,focusRaw);assert.equal(todos[0].title,'已下发的旧任务');
 await page.locator('#templateList button[onclick="applyTpl(11)"]').click();await page.waitForFunction(()=>document.getElementById('todoList').textContent.includes('纸质阅读'));
 assert.deepEqual(todos.slice(1).map(item=>item.title),['语文 "课文" & <朗读>','纸质阅读','数学口算','专注阅读']);
 await edit(11);await field(2,'count').fill('30');await field(2,'difficulty').selectOption('hard');await field(2,'source').selectOption('standard');await field(3,'minutes').fill('25');
 await save();await page.locator('#templateEditor.hidden').waitFor({state:'attached'});
 assert.match(templates[0].items[2].action_payload,/"serial":9007199254740993123/,'editing a known math key must retain unknown integer precision');assert.equal(JSON.parse(templates[0].items[2].action_payload).count,30);assert.equal(JSON.parse(templates[0].items[3].action_payload).minutes,25);assert.match(templates[0].items[3].action_payload,/9007199254740993123/);
 await edit(11);const wordOptions=await field(0,'list_id').innerText();assert(!wordOptions.includes('二年级词表'));assert(!wordOptions.includes('已停用教材表'));assert(wordOptions.includes('旧版通用表'));
 await field(0,'list_id').selectOption('42');await save();await page.locator('#templateEditor.hidden').waitFor({state:'attached'});let payload=JSON.parse(templates[0].items[0].action_payload);assert.equal(payload.list_id,42);assert.equal(payload.semester,'first');assert.equal(payload.textbook_id,undefined);assert.equal(payload.lesson_id,undefined);assert.match(templates[0].items[0].action_payload,/9007199254740993123/);
 await edit(11);await field(0,'list_id').selectOption('');await save();await page.locator('#templateEditor.hidden').waitFor({state:'attached'});payload=JSON.parse(templates[0].items[0].action_payload);for(const key of ['list_id','school_grade','semester','textbook_id','lesson_id'])assert.equal(payload[key],undefined,'default wordlist must use current profile');
 await edit(11);await page.locator('#templateName').fill('不要丢失的草稿');dialogAnswer=false;await edit(12);assert.equal(await page.locator('#templateName').inputValue(),'不要丢失的草稿');dialogAnswer=true;await edit(12);assert.equal(await page.locator('#templateName').inputValue(),'周末模板');await page.locator('#templateCancel').click();assert.equal(await page.locator('#templateEditor').isVisible(),false);
 await edit(11);await page.locator('#templateName').fill('取消的改名');await page.locator('#templateCancel').click();assert.equal(templates[0].name,'晚间清单 & <新版>');
 await page.locator('#newTemplateBtn').click();await page.locator('#templateName').fill('新模板');await row(0).getByRole('button',{name:'删除任务 1',exact:true}).click();await save();await statusHas('1—50 项');assert.equal(count('/api/v1/admin/templates','POST'),0);
 await page.locator('#templateAddTask').click();await field(0,'title').fill('新任务');await page.evaluate(()=>{for(let i=0;i<60;i++)document.getElementById('templateAddTask').click();});assert.equal(await page.locator('#templateRows .template-task').count(),50);assert.equal(await page.locator('#templateAddTask').isDisabled(),true);
 await page.locator('#templateCancel').click();await page.locator('#newTemplateBtn').click();await page.locator('#templateName').fill('周末新模板');await field(0,'title').fill('整理书包');await save();await page.locator('#templateEditor.hidden').waitFor({state:'attached'});assert.equal(templates.at(-1).id,13);
 await edit(12);await field(0,'title').fill('保存后刷新失败仍已保存');failTemplatesOnce=true;await save();await page.locator('#templateEditor.hidden').waitFor({state:'attached'});await page.waitForFunction(()=>document.getElementById('templateFeedback').textContent.includes('已保存'));assert.equal(templates[1].items[0].title,'保存后刷新失败仍已保存');await page.locator('#templateList .load-error button').click();await page.locator('#templateList button[onclick="editTpl(11)"]').waitFor();
 failApply=true;await page.locator('#templateList button[onclick="applyTpl(11)"]').click();await page.waitForFunction(()=>document.getElementById('toast').textContent.includes('原教材课文已改为草稿'));
 await page.locator('[data-tab="wordlists"]').click();assert.match(await page.locator('#poemsBox').innerText(),/旧版家长自建诗/);assert.match(await page.locator('#poemsBox').innerText(),/未细分/);assert.equal(await page.locator('#poemsBox button[onclick="deletePoem(-9)"]').count(),0);assert.equal(await page.locator('#poemsBox button[onclick="deletePoem(7)"]').count(),1);
 await page.evaluate(()=>deletePoem(-9));assert.equal(requests.some(request=>request.endpoint.endsWith('/poems/-9')),false);
 failPoems=true;await page.evaluate(()=>loadPoems());assert.match(await page.locator('#poemsBox').innerText(),/读取失败/);failPoems=false;await page.locator('#poemsBox .load-error button').click();await page.locator('#poemsBox button[onclick="deletePoem(7)"]').waitFor();
 await page.locator('[data-tab="music"]').click();failStories=true;await page.evaluate(()=>loadStories());assert.match(await page.locator('#storiesBox').innerText(),/读取失败/);failStories=false;await page.locator('#storiesBox .load-error button').click();
 await page.locator('#musicBox [data-delete-file]').click();await page.waitForFunction(()=>document.getElementById('toast').textContent.includes('已删除音频'));const deletion=requests.find(request=>request.endpoint.startsWith('/api/v1/admin/music/')&&request.method==='DELETE');assert(deletion);assert.match(decodeURIComponent(deletion.endpoint),/Kids' Songs\/don't worry 100% 喜欢\.mp3$/);
 await page.locator('[data-tab="stars"]').click();failStars=true;await page.evaluate(()=>loadStars());assert.match(await page.locator('#starLogsBox').innerText(),/读取失败/);failStars=false;await page.locator('#starLogsBox .load-error button').click();
 await page.locator('[data-tab="todos"]').click();
 await page.locator('[data-tab="settings"]').click();await page.locator('#sSchoolGrade').selectOption('2');await page.locator('[data-tab="todos"]').click();await page.locator('#tAction').selectOption('chinese_dictation');
 const ordinaryOptions=await page.locator('#tWordList').innerText();assert(ordinaryOptions.includes('上册 & <生字>'));assert(!ordinaryOptions.includes('二年级词表'));assert(!ordinaryOptions.includes('下册教材词表'));assert(!ordinaryOptions.includes('已停用教材表'));
 await page.locator('#aiHwRaw').fill('听写春字');await page.locator('#aiHwParseBtn').click();await page.waitForFunction(()=>!document.getElementById('aiHwParseBtn').disabled);
 assert.equal(requests.find(request=>request.endpoint==='/api/v1/admin/ai/parse-homework').body.school_grade,1,'AI uses saved grade rather than unsaved select');
 await page.locator('[data-tab="settings"]').click();await page.locator('#settingsSaveButton').click();await page.waitForFunction(()=>document.getElementById('toast').textContent.includes('设置已保存'));
 await page.locator('[data-tab="todos"]').click();await page.locator('#aiHwApplyBtn').click();await page.waitForFunction(()=>document.getElementById('toast').textContent.includes('年级或学期已更改'));assert.equal(count('/api/v1/admin/wordlists','POST'),0,'a stale AI parse cannot be relabeled or applied across saved profiles');
 await page.locator('#tTitle').fill('双提交只创建一次');await page.locator('#tAction').selectOption('plain');
 const submitButton=page.locator('#todoForm button[type="submit"]');await submitButton.evaluate(button=>button.removeAttribute('type'));
 const originalUrl=page.url();holdTodo=true;
 const prevented=await page.evaluate(()=>{const form=document.getElementById('todoForm');const events=[new Event('submit',{bubbles:true,cancelable:true}),new Event('submit',{bubbles:true,cancelable:true})];for(const event of events)form.dispatchEvent(event);return events.map(event=>event.defaultPrevented);});
 assert.deepEqual(prevented,[true,true],'every submit, including a pending duplicate, must prevent browser navigation');
 await page.waitForFunction(()=>document.querySelector('#todoForm button:not([type])').disabled);
 for(let i=0;i<100&&!releaseTodo;i++)await new Promise(resolve=>setTimeout(resolve,10));assert(releaseTodo);
 assert.equal(count('/api/v1/todos','POST'),1);releaseTodo();await page.waitForFunction(()=>!document.querySelector('#todoForm button:not([type])').disabled);assert.equal(page.url(),originalUrl);
 await edit(11);await page.locator('#templateEditorHeading').scrollIntoViewIfNeeded();await page.screenshot({path:path.join(os.tmpdir(),'lx04-templates-desktop.png')});await page.setViewportSize({width:390,height:844});await page.locator('#templateEditorHeading').scrollIntoViewIfNeeded();assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));await page.screenshot({path:path.join(os.tmpdir(),'lx04-templates-mobile.png')});
 assert.deepEqual(errors,[]);assert.equal(count('/api/v1/admin/auth/status','GET'),1);
 console.log(`PASS: real Chromium template editing/add/delete/order/cancel/pending/error/save/apply; raw JSON and edited-key bigint preservation; textbook/default scope; poem admin management; failed-load retry; quote-safe music deletion; settings read-before-write; 1280/390 layout. ${requests.length} fixture requests.`);
}finally{if(browser)await browser.close();await new Promise(resolve=>server.close(resolve));}
