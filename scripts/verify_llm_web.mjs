#!/usr/bin/env node
// Real Chromium DOM tests. Uses an existing Playwright installation; never downloads dependencies.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import http from 'node:http';
import {EventEmitter, once} from 'node:events';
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
// Browser plugin not available. Real Chromium is used against isolated API fixtures.
// Flow: parent model tab -> create/edit/switch/test/balance -> correct persisted UI and usage.
const webRoot=path.join(root,'server/web');
const partialQuestion='生成一段后再打断';
const pendingQuestion='正文出现前就打断';
const interruptedStreams=new EventEmitter();
let finishWeatherReply;
const server=http.createServer((req,res)=>{
 const url=new URL(req.url,'http://localhost');
 if(req.method==='POST'&&url.pathname==='/api/v1/admin/llm/chat'){
  req.resume();
  const frame=(kind,data)=>`event: ${kind}\r\ndata: ${JSON.stringify(data)}\r\n\r\n`;
  res.writeHead(200,{'Content-Type':'text/event-stream'});
  const interruptMode=url.searchParams.get('interrupt');
  if(interruptMode){
   res.once('close',()=>interruptedStreams.emit(interruptMode));
   if(interruptMode==='partial')res.write(frame('delta',{text:'已经生成的一段'}));
   else res.flushHeaders();
   return;
  }
  const first=Buffer.from(frame('delta',{text:'模型整理'}));
  const split=first.indexOf(Buffer.from('模'))+1;
  res.write(first.subarray(0,split));
  setTimeout(()=>res.write(first.subarray(split)),20);
  finishWeatherReply=()=>setTimeout(()=>res.end(frame('delta',{text:'后的三天天气'})+frame('done',{
   answer_text:'模型整理后的三天天气',profile_name:'原有 DeepSeek',model:'deepseek-v4-flash',data_source:'open-meteo',
  })),150);
  return;
 }
 const name=url.pathname.slice(1)||'index.html';if(name==='favicon.ico'){res.writeHead(204).end();return;}if(!['index.html','app.js','todos-extra.js','textbooks.js','webdav.js','llm.js','overview.js','console.js','voice.js','style.css','icon.svg','manifest.webmanifest'].includes(name)){res.writeHead(404).end();return;}res.writeHead(200,{'Content-Type':name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':name.endsWith('.svg')?'image/svg+xml':name.endsWith('.webmanifest')?'application/manifest+json':'text/html'});res.end(fs.readFileSync(path.join(webRoot,name)));
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const origin=`http://127.0.0.1:${server.address().port}`;
let browser;
try{
 browser=await playwright.chromium.launch({headless:true,...(executable?{executablePath:executable}:{})});
 const page=await browser.newPage({viewport:{width:1360,height:1000}}),errors=[],requests=[];
 async function openNav(route) {
  if (await page.locator('#navToggle').isVisible()) await page.locator('#navToggle').click();
  await page.locator(`#mainTabs [data-route="${route}"]`).click();
 }
 async function channelAction(kind, id) {
  const menu = page.locator(`[data-llm-action-menu="${id}"]`);
  await menu.locator('summary').click();
  await menu.locator(`[data-llm-action="${kind}"]`).click();
 }
 async function openProbe(id) {
  await page.locator(`[data-llm-action="probe"][data-id="${id}"]`).click();
  await page.getByRole('dialog',{name:'渠道测速'}).waitFor();
 }
 let dialogsAccept=true,failConfig=true,failSave=true,holdNext=false,releaseSave=null,active=0,emptyUsage=false,failUsage=false,zeroTokensMode='',nextProfileId=7;
 let failProbeCatalog=false, failAvailability=false, extraProbeModels=[];
 const heldProbeResponses=new Map();
 const presets=[['deepseek','DeepSeek','https://api.deepseek.com/v1','deepseek-chat'],['qwen','通义千问','https://dashscope.aliyuncs.com/compatible-mode/v1','qwen-plus'],['kimi','Kimi','https://api.moonshot.cn/v1','kimi-k2.6'],['zhipu','智谱','https://open.bigmodel.cn/api/paas/v4','glm-4-flash'],['doubao','豆包','https://ark.cn-beijing.volces.com/api/v3',''],['siliconflow','硅基流动','https://api.siliconflow.cn/v1',''],['openai','OpenAI','https://api.openai.com/v1','gpt-4.1-mini'],['custom','自定义兼容接口','','']].map(([provider,name,base_url,model])=>({provider,name,base_url,model,balance_note:'额度与费用以官方控制台为准。',console_url:'https://example.com/billing'}));
 const profiles=[{id:0,name:'原有 DeepSeek',provider:'deepseek',base_url:'https://api.deepseek.com/v1',model:'deepseek-chat',api_key_set:true,balance_supported:true,console_url:'https://platform.deepseek.com/usage'}];
 const totals={calls:3,success_calls:1,failed_calls:1,cancelled_calls:1,unknown_usage_calls:2,prompt_tokens:10,completion_tokens:5,total_tokens:15,cached_tokens:3};
 const json=(route,data,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(data)});
 page.on('pageerror',err=>errors.push(err.message));page.on('dialog',dialog=>dialogsAccept?dialog.accept():dialog.dismiss());
 await page.route('**/api/v1/**',async route=>{
  const req=route.request(),url=new URL(req.url()),p=url.pathname,m=req.method();let body;try{body=req.postDataJSON();}catch(_){}
  requests.push({p,m,body,search:url.search});
  if(p==='/api/v1/admin/auth/status')return json(route,{authenticated:true,password_required:false});
  if(p==='/api/v1/admin/overview')return json(route,{devices_online:0,llm_ready:true,llm_name:'模型夹具',llm_model:'fixture',mistakes:[],chat_logs:[]});
  if(p==='/api/v1/admin/settings')return json(route,m==='PUT'?{ok:true}:{school_grade:'1',semester:'first',grade_level:'primary_low',grade_label:'一年级'});
  if(p==='/api/v1/stars')return json(route,{total_stars:0,today_stars:0,streak_days:0});
  if(p==='/api/v1/music/playlists')return json(route,{playlists:[]});
  if(p==='/api/v1/admin/llm')return failConfig?json(route,{error:'配置暂时断线'},503):json(route,{profiles,active_profile_id:active,presets});
  if(p==='/api/v1/admin/llm/usage'){
   if(failUsage)return json(route,{error:'用量暂时断线'},503);
   const days=Number(url.searchParams.get('days')),from=new Date(Date.parse('2026-11-26T00:00:00Z')-(days-1)*86400000).toISOString().slice(0,10);
   const zero=Object.fromEntries(Object.keys(totals).map(key=>[key,0]));const dataTotals=emptyUsage?zero:zeroTokensMode?{...zero,calls:3,success_calls:3,unknown_usage_calls:zeroTokensMode==='unknown'?3:zeroTokensMode==='mixed'?1:0}:totals;
   const selectedModel=url.searchParams.get('model')||'',dailyTotals=selectedModel?{...zero,calls:1,success_calls:1,prompt_tokens:2,completion_tokens:1,total_tokens:3}:dataTotals;
   return json(route,{days,timezone:'Asia/Shanghai',from,to:'2026-11-26',model:selectedModel,totals:dataTotals,daily_totals:dailyTotals,by_model:emptyUsage?[]:[{profile_id:0,provider:'deepseek',model:'a-model',...dataTotals},{profile_id:0,provider:'deepseek',model:'fixture <img src=x onerror=window.xss=1>',...dataTotals}],by_purpose:emptyUsage?[]:[{purpose:'ai_chat',...dataTotals}],by_profile:emptyUsage?[]:[{profile_id:0,provider:'deepseek',...dataTotals}],daily:emptyUsage?[]:[{day:'2026-11-26',...dailyTotals}]});
  }
  if(p==='/api/v1/admin/llm/models'){
   if(body.profile_id===8&&failProbeCatalog)return json(route,{error:'模型目录暂时不可用'},502);
   if(body.provider==='deepseek'){
    const models=[{id:'deepseek-flash',name:'DeepSeek-V4.1-Flash-1017',context_window:1048576},{id:'deepseek-v4-pro',name:'DeepSeek-V4-Pro-0813'}];
    models.push(...extraProbeModels.map(id=>({id})));
    return json(route,{items:models.map(model=>model.id),models,count:models.length,base_url:body.base_url});
   }
   return json(route,{items:['a-model','z-model'],count:2,base_url:body.base_url});
  }
  if(p==='/api/v1/admin/llm/profiles'&&m==='POST'){
   if(failSave)return json(route,{error:'模拟保存失败'},503);
   if(holdNext){holdNext=false;await new Promise(resolve=>{releaseSave=resolve;});}
   const item={...body,id:nextProfileId++,api_key_set:true,console_url:'https://example.com/billing'};delete item.api_key;profiles.push(item);return json(route,item,201);
  }
  if(/\/profiles\/\d+\/model$/.test(p)){
   const id=Number(p.split('/').at(-2)),profile=profiles.find(item=>item.id===id);profile.model=body.model;if(body.activate)active=id;return json(route,{ok:true,profile,activated:body.activate});
  }
  if(p==='/api/v1/admin/llm/active'){active=body.profile_id;return json(route,{ok:true});}
  if(/\/profiles\/\d+\/balance$/.test(p)){
   const id=Number(p.split('/').at(-2)),profile=profiles.find(item=>item.id===id);
   if(profile?.provider==='custom')return json(route,{supported:true,available:true,balances:[{currency:'credits',total_balance:'8.5',limit_balance:'10',used_balance:'1.5'}],note:'自定义额度接口实时返回'});
   return json(route,profile?.provider==='kimi'?{supported:true,available:false,balances:[{currency:'CNY',total_balance:'1.20',granted_balance:'5.00',topped_up_balance:'-3.80'}],note:'账户实时余额',console_url:'https://platform.kimi.com/console/account'}:id===0?{supported:true,balances:[{currency:'CNY',total_balance:'12.30',granted_balance:'2.10',topped_up_balance:'10.20'}],queried_at:'2026-11-26T04:00:00Z',note:'官方账户余额',console_url:'https://platform.deepseek.com/usage'}:{supported:false,balances:[],note:'该平台未提供可用余额查询接口。',console_url:'https://example.com/billing'});
  }
  if(p==='/api/v1/admin/llm/chat'&&m==='POST'){
   const question=body.messages.at(-1)?.content;
   if(question==='杭州最近3天的天气')return route.continue();
   if(question===partialQuestion||question===pendingQuestion){
    url.searchParams.set('interrupt',question===partialQuestion?'partial':'pending');
    return route.continue({url:url.href});
   }
   const answer=question==='插入的新问题'?'插入后的回复':question==='第二个插入问题'?'第二次插入后的回复':'试用回复 <img src=x onerror=window.xss=1>';
   return json(route,{answer_text:answer,source:'model',model:body.model||'fixture',profile_id:body.profile_id,profile_name:profiles.find(profile=>profile.id===body.profile_id)?.name});
  }
  if(p==='/api/v1/admin/llm/availability'){
   if(failAvailability)return json(route,{error:'可用性暂时断线'},503);
   const days=Number(url.searchParams.get('days')||7);
   const from=new Date(Date.parse('2026-11-26T00:00:00Z')-(days-1)*86400000).toISOString().slice(0,10);
   return json(route,{days,timezone:'Asia/Shanghai',from,to:'2026-11-26',items:[
    {profile_id:0,provider:'deepseek',model:'deepseek-chat',calls:0,success_calls:0,failed_calls:0,cancelled_calls:0,probe_calls:0},
    {profile_id:7,provider:'qwen',model:'qwen-plus',calls:5,success_calls:3,failed_calls:1,cancelled_calls:1,success_rate:0.75,last_success_at:'2026-11-26T12:00:00+08:00',last_failure_at:'2026-11-26T11:00:00+08:00',probe_calls:3,probe_success_calls:2,avg_probe_ms:400,last_probe_ms:410,last_probe_at:'2026-11-26T12:04:00+08:00'},
    {profile_id:0,provider:'deepseek',model:'fixture <img src=x onerror=window.xss=1>',calls:1,success_calls:0,failed_calls:0,cancelled_calls:1,probe_calls:0},
   ]});
  }
  if(p==='/api/v1/admin/llm/probe'&&m==='POST'){
   const heldResponse=heldProbeResponses.get(body.model);
   if(heldResponse&&!(await heldResponse))return route.abort().catch(()=>{});
   if(body.model==='z-model')return json(route,{error:'该模型暂时不可用（HTTP 502）'},502);
   const samples=[{ok:true,duration_ms:320,http_status:200,reply:'连接成功 <img src=x onerror=window.xss=1>'},{ok:true,duration_ms:410,http_status:200,reply:'连接成功'},{ok:false,duration_ms:900,http_status:502,error:'模型调用失败'}];
   return json(route,{profile_id:body.profile_id,profile_name:'夹具',model:body.model,samples:samples.slice(0,body.runs)});
  }
  if(p==='/api/v1/admin/llm/logs'){
   if(url.searchParams.get('status')==='error')return json(route,{days:7,timezone:'Asia/Shanghai',from:'2026-11-20',to:'2026-11-26',total:0,page:1,page_size:20,items:[]});
   return json(route,{days:Number(url.searchParams.get('days')||7),timezone:'Asia/Shanghai',from:'2026-11-20',to:'2026-11-26',total:1,page:1,page_size:20,items:[{id:1,started_at:'2026-11-26T12:00:00+08:00',profile_id:0,provider:'deepseek',model:'fixture <img src=x onerror=window.xss=1>',purpose:'ai_chat',status:'success',http_status:200,duration_ms:840,tokens_known:true,prompt_tokens:10,completion_tokens:5,total_tokens:15,cached_tokens:3}]});
  }
  if(/\/profiles\/\d+\/test$/.test(p))return json(route,{ok:true,answer_text:'连接成功 <img src=x onerror=window.xss=1>',model:'fixture'});
  if(/\/profiles\/\d+$/.test(p)){
   const id=Number(p.split('/').at(-1)),index=profiles.findIndex(item=>item.id===id);
   if(m==='DELETE'){profiles.splice(index,1);return json(route,{ok:true});}
   if(m==='PUT'){const item={...profiles[index],...body,api_key_set:true};delete item.api_key;profiles[index]=item;return json(route,item);}
  }
  return json(route,{items:[],available:false});
 });
 const status=async (id,text)=>page.waitForFunction(([id,text])=>document.getElementById(id).textContent.includes(text),[id,text]);
 const count=(p,m='POST')=>requests.filter(req=>req.p===p&&req.m===m).length;
 await page.goto(origin);await page.locator('#appShell:not(.hidden)').waitFor();assert.match(await page.title(),/LX04 家长控制台/);
 await openNav('llm');await status('llmProfiles','配置暂时断线');assert(await page.locator('#llmNew').isDisabled());
 failConfig=false;await page.locator('#llmProfiles [data-llm-retry]').click();await page.locator('[data-llm-profile="0"]').waitFor();
 await page.locator('#llmServiceSearch').fill('不存在的服务');await page.waitForFunction(()=>document.querySelector('[data-llm-profile="0"]')===null);await page.locator('#llmServiceSearch').fill('');await page.locator('[data-llm-profile="0"]').waitFor();
 await page.locator('#llmServiceFilter').selectOption('qwen');await page.waitForFunction(()=>document.querySelector('[data-llm-profile="0"]')===null);await page.locator('#llmServiceFilter').selectOption('');await page.locator('[data-llm-profile="0"]').waitFor();
 assert.equal(await page.locator('#mainTabs [aria-current=page]').getAttribute('data-route'),'llm');await openNav('llm/usage');await status('llmUsage','2 次未返回用量');assert.match(await page.locator('#llmUsage').innerText(),/合计不完整/);assert.equal(await page.locator('#llmUsage img').count(),0);await page.locator('#llmAvailability .llm-avail-row').first().waitFor();assert.match(await page.locator('#llmAvailability').innerText(),/尚未探测/);assert.match(await page.locator('#llmAvailability').innerText(),/75%/);assert.match(await page.locator('#llmAvailability').innerText(),/410/);assert.equal(await page.locator('#llmAvailability img').count(),0);
 // Chart changes use the already loaded summary, without another API request.
 await page.locator('#llmTrend [data-llm-day="2026-11-26"]').waitFor();assert.equal(await page.locator('#llmTrend [data-llm-day]').count(),7);
 const usageCount=()=>requests.filter(req=>req.p==='/api/v1/admin/llm/usage').length;const beforeChart=usageCount();
 const detailTabs=page.getByRole('tablist',{name:'用量维度'});
 const detailPanel=page.locator('#llmUsageDetailPanel');
 const availabilityRows=page.locator('#llmAvailability .llm-avail-row');
 await page.locator('[data-llm-usage-jump="llmUsageDetailsHeading"]').click();
 assert.equal(await page.evaluate(()=>document.activeElement.id),'llmUsageDetailsHeading');
 assert.equal(await detailPanel.getByRole('rowheader',{name:'a-model'}).count(),1);
 assert.equal(await detailPanel.locator('img').count(),0);
 await detailTabs.getByRole('tab',{name:'模型'}).press('ArrowRight');
 assert.equal(await detailTabs.getByRole('tab',{name:'功能'}).getAttribute('aria-selected'),'true');
 assert.match(await detailPanel.innerText(),/AI 老师/);
 await detailTabs.getByRole('tab',{name:'渠道'}).click();
 assert.match(await detailPanel.innerText(),/原有 DeepSeek/);
 await detailTabs.getByRole('tab',{name:'每日'}).click();
 assert.equal(await detailPanel.locator('tbody tr').count(),7);
 assert.match(await detailPanel.locator('tbody tr').first().innerText(),/2026-11-26/);
 assert.match(await detailPanel.locator('tbody tr').last().innerText(),/无调用/);
 await page.locator('[data-llm-usage-jump="llmAvailabilityHeading"]').click();
 assert.equal(await page.evaluate(()=>document.activeElement.id),'llmAvailabilityHeading');
 const availabilityFilters=page.locator('#llmAvailabilityFilters');
 await availabilityFilters.getByRole('button',{name:'有失败 1'}).click();
 assert.equal(await availabilityRows.count(),1);
 assert.match(await availabilityRows.first().innerText(),/75%[\s\S]*失败 1[\s\S]*取消 1[\s\S]*410 毫秒/);
 await availabilityFilters.getByRole('button',{name:'尚未探测 1'}).click();
 assert.equal(await availabilityRows.count(),1);
 assert.match(await availabilityRows.first().innerText(),/尚未探测/);
 await availabilityFilters.getByRole('button',{name:'全部 3'}).click();
 assert.match(await availabilityRows.last().innerText(),/仅取消/);
 assert.doesNotMatch(await availabilityRows.last().innerText(),/0%/);
 assert.equal(usageCount(),beforeChart);
 assert.match(await page.locator('#llmStatusChart [role=img]').getAttribute('aria-label'),/成功 1 次，失败 1 次，取消 1 次/);
 assert.match(await page.locator('#llmTokenChart').innerText(),/输入.*10/s);assert.match(await page.locator('#llmTokenChart').innerText(),/缓存命中.*3/s);
 const tokenWidths=await page.locator('#llmTokenChart .llm-token-stack > span').evaluateAll(elements=>elements.map(el=>parseFloat(el.style.width)));assert(Math.abs(tokenWidths.reduce((a,b)=>a+b,0)-100)<0.001,'cache is inside input, not added twice');
 await page.locator('[data-trend-metric=tokens]').click();assert.equal(await page.locator('[data-trend-metric=tokens]').getAttribute('aria-pressed'),'true');
 assert.equal(await page.locator('[data-llm-day="2026-11-26"] .llm-day-stack > span').count(),2);assert.match(await page.locator('[data-llm-day="2026-11-26"]').getAttribute('title'),/2 次未返回用量/);
 await page.locator('[data-llm-day="2026-11-20"]').click();await status('llmDayDetail','2026-11-20：0 次调用');await page.locator('[data-llm-day="2026-11-20"]').press('End');await status('llmDayDetail','2026-11-26：3 次调用');
 await page.locator('#llmDaySelect').selectOption('2026-11-25');await status('llmDayDetail','2026-11-25：0 次调用');assert.equal(await page.locator('[data-llm-day="2026-11-25"]').getAttribute('aria-pressed'),'true');
 await page.locator('[data-rank-metric=calls]').click();assert.equal(await page.locator('[data-rank-metric=calls]').getAttribute('aria-pressed'),'true');assert.equal(usageCount(),beforeChart);
 assert.equal(await page.locator('#llmUsage img').count(),0);assert.equal(await page.locator('.llm-chart-card').count(),5);
 emptyUsage=true;await page.locator('#llmUsageRefresh').click();await status('llmStatusChart','暂无调用');assert.equal(await page.locator('#llmStatusChart .llm-status-ring').count(),0);assert.equal(await page.locator('#llmTokenChart .llm-token-stack').count(),0);assert.equal(await page.locator('#llmTrend .llm-day-stack').evaluateAll(elements=>elements.some(el=>parseFloat(el.style.height)>0)),false);
 await detailTabs.getByRole('tab',{name:'模型'}).click();
 assert.match(await detailPanel.innerText(),/这个时段还没有调用记录/);
 await detailTabs.getByRole('tab',{name:'每日'}).click();
 emptyUsage=false;zeroTokensMode='known';await page.locator('#llmUsageRefresh').click();await status('llmTokenChart','平台返回的已知输入与输出均为 0 Token');assert.doesNotMatch(await page.locator('#llmTokenChart').innerText(),/未返回完整|统计不完整/);await page.locator('[data-trend-metric=tokens]').click();assert.match(await page.locator('.llm-chart-zero').innerText(),/已知输入与输出均为 0/);
 const dayTokens=detailPanel.locator('tbody tr').first().locator('td').nth(1);
 assert.equal(await dayTokens.innerText(),'0');
 zeroTokensMode='unknown';await page.locator('#llmUsageRefresh').click();await status('llmTokenChart','本时段调用均未返回完整 Token 用量');assert.equal(await page.locator('#llmTokenChart .llm-token-stack').count(),0);
 assert.equal(await dayTokens.innerText(),'—');
 zeroTokensMode='mixed';await page.locator('#llmUsageRefresh').click();await status('llmTokenChart','另有 1 次调用未返回完整用量');zeroTokensMode='';
 failUsage=true;await page.locator('#llmUsageRefresh').click();await status('llmUsage','用量暂时断线');failUsage=false;emptyUsage=false;await page.locator('#llmUsage [data-llm-retry]').click();await page.locator('#llmTrend').waitFor();await page.locator('[data-trend-metric=calls]').click();
 failAvailability=true;
 await page.locator('#llmUsageRefresh').click();
 await status('llmAvailability','可用性暂时断线');
 failAvailability=false;
 await page.locator('#llmAvailability [data-llm-retry]').click();
 await availabilityRows.first().waitFor();
 await openNav('llm');
 const inlineMenu=page.locator('[data-llm-model-menu="0"]');await inlineMenu.locator('summary').click();await page.locator('[data-llm-model-choice="0"][data-model="deepseek-v4-pro"]').waitFor();await page.screenshot({path:'/private/tmp/lx04-model-menu-open.png',fullPage:true});
 await inlineMenu.locator('[data-llm-model-search]').fill('v4-pro');assert.equal(await inlineMenu.locator('[data-llm-model-choice][data-model="deepseek-v4-pro"]').count(),1);await inlineMenu.locator('[data-llm-model-choice="0"][data-model="deepseek-v4-pro"]').click();await page.waitForFunction(()=>document.querySelector('[data-llm-model-menu="0"] summary').textContent.includes('deepseek-v4-pro'));assert.equal(profiles[0].model,'deepseek-v4-pro');assert.equal(profiles.length,1);
 await inlineMenu.locator('summary').click();await inlineMenu.locator('[data-llm-model-search]').fill('deepseek-v4-flash');await inlineMenu.locator('[data-llm-model-choice="0"][data-model="deepseek-v4-flash"]').click();await page.waitForFunction(()=>document.querySelector('[data-llm-model-menu="0"] summary').textContent.includes('deepseek-v4-flash'));assert.equal(profiles[0].model,'deepseek-v4-flash');assert.equal(profiles.length,1);assert(await inlineMenu.isVisible());
 await page.locator('#llmBrowse').click();assert.equal(await page.locator('#llmCatalogGrid .llm-catalog-item').count(),8);
 await page.locator('[data-catalog-provider="deepseek"]').click();assert(await page.locator('#llmCatalogKeyLabel').isHidden());await page.locator('#llmCatalogFetch').click();await status('llmCatalogStatus','平台返回 2 个模型');assert.equal(await page.locator('#llmCatalogModels .llm-catalog-model').count(),3);assert.match(await page.locator('#llmCatalogModels').innerText(),/DeepSeek-V4.1-Flash-1017/);assert.match(await page.locator('#llmCatalogModels').innerText(),/deepseek-v4-flash/);
 await page.locator('[data-catalog-use="deepseek-flash"]').click();await status('llmCatalogStatus','已切换到 deepseek-flash');assert.equal(profiles.length,1);assert.equal(profiles[0].model,'deepseek-flash');
 await page.locator('[data-catalog-use="deepseek-v4-pro"]').click();await status('llmCatalogStatus','已切换到 deepseek-v4-pro');assert.equal(profiles.length,1);assert.equal(profiles[0].model,'deepseek-v4-pro');assert.equal(active,0);
 await page.locator('#llmCatalogManualModel').fill('deepseek-v4-flash');await page.locator('#llmCatalogManualUse').click();await status('llmCatalogStatus','已切换到 deepseek-v4-flash');assert.equal(profiles[0].model,'deepseek-v4-flash');assert.equal(profiles.length,1);await page.locator('#llmCatalogClose').click();await page.locator('#llmCatalogBrowser').waitFor({state:'hidden'});
 await page.locator('#llmBrowse').click();await page.locator('[data-catalog-provider="qwen"]').click();assert(await page.locator('#llmCatalogKeyLabel').isVisible());await page.locator('#llmCatalogKey').fill('temporary-catalog-key');await page.locator('#llmCatalogFetch').click();await status('llmCatalogStatus','平台返回 2 个模型');assert.equal(profiles.length,1,'catalog browsing must not save a service');
 await page.locator('[data-catalog-use="a-model"]').click();assert(await page.locator('#llmEditor').isVisible());assert.equal(await page.locator('#llmProvider').inputValue(),'qwen');assert.equal(await page.locator('#llmModel').inputValue(),'a-model');assert.equal(await page.locator('#llmKey').inputValue(),'');await page.locator('#llmCancel').click();
 await page.locator('#llmNew').click();await page.locator('#llmProvider').selectOption('qwen');assert.equal(await page.locator('#llmBaseURL').inputValue(),'https://dashscope.aliyuncs.com/compatible-mode/v1');
 await page.locator('#llmName').fill('日常 <img src=x onerror=window.xss=1>');await page.locator('#llmKey').fill('fixture-not-a-real-key');await page.locator('#llmSave').click();await status('llmSaveStatus','模拟保存失败');assert.equal(await page.locator('#llmKey').inputValue(),'fixture-not-a-real-key');
 failSave=false;holdNext=true;await page.locator('#llmSave').click();await page.waitForFunction(()=>document.getElementById('llmSave').disabled);assert(await page.locator('#llmName').isDisabled());
 const before=count('/api/v1/admin/llm/profiles');const prevented=await page.evaluate(()=>[1,2].map(()=>{const event=new Event('submit',{bubbles:true,cancelable:true});document.getElementById('llmForm').dispatchEvent(event);return event.defaultPrevented;}));assert.deepEqual(prevented,[true,true]);assert.equal(count('/api/v1/admin/llm/profiles'),before);releaseSave();await page.locator('[data-llm-profile="7"]').waitFor();await page.locator('#llmEditor').waitFor({state:'hidden'});assert.equal(await page.locator('#llmProfiles img').count(),0);assert.equal(await page.locator('#llmKey').inputValue(),'');
 await page.locator('[data-llm-action=balance][data-id="7"]').click();await status('llmActionStatus','暂不支持直接查询');assert.match(await page.locator('#llmActionStatus').innerText(),/未提供可用余额/);assert.doesNotMatch(await page.locator('#llmActionStatus').innerText(),/可用余额：0/);assert.equal(await page.locator('#llmActionStatus a').getAttribute('rel'),'noopener noreferrer');
 await page.locator('[data-llm-action=edit][data-id="7"]').click();assert(await page.locator('#llmActionStatus').isHidden());assert.equal(await page.locator('#llmKey').inputValue(),'');await page.locator('#llmName').fill('尚未保存的草稿');assert.equal(await page.locator('#llmEditor:modal').count(),1);assert.equal(active,0);
 dialogsAccept=false;await page.locator('#llmEditorClose').press('Escape');assert(await page.locator('#llmEditor').isVisible());dialogsAccept=true;await page.locator('#llmCancel').click();assert(await page.locator('#llmEditor').isHidden());
 await channelAction('activate',7);await status('llmActionStatus','已切换');assert.equal(active,7);assert.equal(await page.locator('[data-llm-action=delete][data-id="7"]').count(),0);
 dialogsAccept=false;await page.locator('[data-llm-action=test][data-id="7"]').click();assert.equal(count('/api/v1/admin/llm/profiles/7/test'),0);dialogsAccept=true;await page.locator('[data-llm-action=test][data-id="7"]').click();await status('llmActionStatus','连接成功');assert.equal(await page.locator('#llmActionStatus img').count(),0);
 const activeBeforeProbe=requests.filter(req=>req.p==='/api/v1/admin/llm/active').length;
 await openProbe(7);await page.locator('#llmProbeClose').press('Escape');assert.equal(count('/api/v1/admin/llm/probe'),0);
 await openProbe(7);await page.locator('#llmProbeStart').click();await status('llmProbeStatus','成功 2 / 3 次');assert.match(await page.locator('#llmProbeResults').innerText(),/320/);assert.match(await page.locator('#llmProbeResults').innerText(),/900/);assert.equal(await page.locator('#llmProbeResults img').count(),0);const probeReq=requests.find(req=>req.p==='/api/v1/admin/llm/probe');assert.equal(probeReq.body.profile_id,7);assert.equal(probeReq.body.model,'qwen-plus');assert.equal(probeReq.body.runs,3);assert.equal(requests.filter(req=>req.p==='/api/v1/admin/llm/active').length,activeBeforeProbe);await page.locator('#llmProbeClose').click();assert.match(await page.locator('[data-llm-latency="7"]').innerText(),/900/);
 await page.locator('[data-llm-action=edit][data-id="7"]').click();await page.locator('#llmBaseURL').fill('https://different.example/v1');await page.locator('#llmSave').click();await status('llmSaveStatus','请重新输入');assert.equal(count('/api/v1/admin/llm/profiles/7','PUT'),0);await page.locator('#llmKey').fill('fixture-new-key');await page.locator('#llmSave').click();await status('llmActionStatus','配置已保存');
 await page.locator('[data-llm-action=edit][data-id="7"]').click();await page.locator('#llmProvider').selectOption('kimi');await page.locator('#llmKey').fill('fixture-kimi-key');await page.locator('#llmSave').click();await status('llmActionStatus','配置已保存');await page.locator('[data-llm-action=balance][data-id="7"]').click();await status('llmActionStatus','代金券余额：5.00');assert.match(await page.locator('#llmActionStatus').innerText(),/现金余额：-3.80/);assert.match(await page.locator('#llmActionStatus').innerText(),/平台当前标记为不可调用/);assert.doesNotMatch(await page.locator('#llmActionStatus').innerText(),/赠送额度余额|充值余额/);
 await page.locator('[data-llm-action=balance][data-id="0"]').click();await status('llmActionStatus','12.30');assert.match(await page.locator('#llmActionStatus').innerText(),/赠送额度余额：2.10/);await page.locator('[data-llm-action=edit][data-id="0"]').click();assert(await page.locator('#llmProvider').isDisabled());assert(await page.locator('#llmActionStatus').isHidden());await page.locator('#llmCancel').click();
 await openNav('llm/usage');await page.locator('#llmUsageDays').selectOption('30');await page.waitForFunction(()=>document.getElementById('llmUsageRefresh').disabled===false);assert(requests.some(req=>req.p.endsWith('/llm/usage')&&new URLSearchParams(req.search).get('days')==='30'));
 await openNav('llm');failConfig=true;await page.locator('#llmRefresh').click();await status('llmProfiles','配置暂时断线');await openNav('llm/usage');await page.locator('#llmUsageRefresh').click();await status('llmProfiles','配置暂时断线');failConfig=false;await openNav('llm');await page.locator('#llmProfiles [data-llm-retry]').click();await page.locator('[data-llm-profile="7"]').waitFor();
 await page.locator('[data-tab=settings]').click();await page.locator('#settingsSaveButton').click();await page.waitForFunction(()=>!document.getElementById('settingsSaveButton').disabled);const settingsWrite=requests.find(req=>req.p==='/api/v1/admin/settings'&&req.m==='PUT');assert(settingsWrite);assert(!Object.keys(settingsWrite.body).some(key=>key.startsWith('deepseek')));
 const layout=[];
 for(const width of [1360,768,390,320]){
  await page.setViewportSize({width,height:1000});await openNav('llm');
  const measurement=await page.evaluate(()=>({viewport:innerWidth,body:document.documentElement.scrollWidth,nav:document.getElementById('mainTabs').scrollWidth,navClient:document.getElementById('mainTabs').clientWidth}));assert(measurement.body<=width,JSON.stringify(measurement));assert(measurement.nav<=measurement.navClient,JSON.stringify(measurement));layout.push(measurement);
  await page.evaluate(()=>window.scrollTo(0,0));await page.screenshot({path:`/private/tmp/lx04-llm-ui-${width}.png`,fullPage:true});
 }
 await channelAction('activate',0);await status('llmActionStatus','已切换');dialogsAccept=false;await channelAction('delete',7);assert.equal(profiles.length,2);dialogsAccept=true;await channelAction('delete',7);await status('llmActionStatus','已删除');assert.equal(profiles.length,1);
 await page.locator('#llmNew').click();await page.locator('#llmProvider').selectOption('custom');await page.locator('#llmName').fill('自有 OpenAI 兼容代理');await page.locator('#llmBaseURL').fill('https://custom.example/v1');await page.locator('#llmKey').fill('custom-secret');
 assert(await page.locator('#llmCustomBalance').isVisible());await page.locator('#llmFetchModels').click();await status('llmModelsStatus','已获取 2 个模型');assert.equal(await page.locator('#llmModel').inputValue(),'a-model');assert.equal(await page.locator('#llmModelOptions option').count(),2);
 await page.locator('#llmCustomBalance summary').click();await page.locator('#llmBalanceURL').fill('/billing');await page.locator('#llmBalanceRemainingPath').fill('data.remaining');await page.locator('#llmBalanceTotalPath').fill('data.limit');await page.locator('#llmBalanceUsedPath').fill('data.used');await page.locator('#llmBalanceUnit').fill('credits');await page.locator('#llmSave').click();await page.locator('[data-llm-profile="8"]').waitFor();
 const customProfile=profiles.find(profile=>profile.id===8);assert.equal(customProfile.balance_remaining_path,'data.remaining');assert.equal(customProfile.balance_total_path,'data.limit');assert.equal(customProfile.balance_used_path,'data.used');
 await page.locator('[data-llm-action=balance][data-id="8"]').click();await status('llmActionStatus','可用余额：8.5');assert.match(await page.locator('#llmActionStatus').innerText(),/总额度：10/);assert.match(await page.locator('#llmActionStatus').innerText(),/已用额度：1.5/);
 const standbyModel=page.locator('[data-llm-model-menu="8"]');await standbyModel.locator('summary').click();await standbyModel.locator('[data-model="z-model"]').click();await page.waitForFunction(()=>document.querySelector('[data-llm-model-menu="8"] summary').textContent.includes('z-model'));assert.equal(active,0,'changing a standby default does not select it for the device');
 await page.locator('#llmServiceStatus').selectOption('active');assert.equal(await page.locator('[data-llm-profile="8"]').count(),0);await page.locator('#llmServiceStatus').selectOption('ready');await page.locator('[data-llm-profile="8"]').waitFor();
 await channelAction('try',8);assert.equal(await page.locator('#llmChatProfile').inputValue(),'8');assert.equal(await page.locator('#llmChatModel').inputValue(),'z-model');const activeWritesBefore=requests.filter(req=>req.p==='/api/v1/admin/llm/active').length;await page.locator('#llmChatProfile').selectOption('8');await page.locator('#llmChatModel').selectOption('__manual__');await page.locator('#llmChatModelManual').fill('other-model');await page.locator('#llmChatInput').fill('你好 <img src=x onerror=window.xss=1>');await page.locator('#llmChatSend').click();await status('llmChatLog','试用回复');assert.equal(await page.locator('#llmChatLog img').count(),0);assert.equal(count('/api/v1/admin/llm/chat'),1);const chatReq=requests.find(req=>req.p==='/api/v1/admin/llm/chat');assert.equal(chatReq.body.profile_id,8);assert.equal(chatReq.body.model,'other-model');assert.equal(requests.filter(req=>req.p==='/api/v1/admin/llm/active').length,activeWritesBefore);assert.match(await page.locator('#llmChatStatus').innerText(),/other-model/);const chatFit=await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth);assert(chatFit);assert.equal(await page.locator('#llmChatProbe').count(),0);
 await openNav('llm');
 await page.setViewportSize({width:1360,height:1000});
 await page.locator('#llmServiceStatus').selectOption('');
 const probeRequests=()=>requests.filter(req=>req.p==='/api/v1/admin/llm/probe').map(req=>req.body);
 const probeDialog=page.getByRole('dialog',{name:'渠道测速'});
 const probeStart=probeDialog.getByRole('button',{name:'开始测速'});
 const probeModel=probeDialog.getByRole('combobox',{name:'模型',exact:true});
 const probeRuns=probeDialog.getByRole('combobox',{name:'每个模型的测试次数'});
 await openProbe(0);
 await status('llmProbeCatalogStatus','供应商返回 2 个模型');
 assert.equal(await probeModel.locator('option[value="deepseek-flash"]').textContent(),'DeepSeek-V4.1-Flash-1017 · deepseek-flash');
 await probeModel.selectOption('deepseek-v4-pro');
 assert.equal(await probeModel.inputValue(),'deepseek-v4-pro');
 await page.screenshot({path:'/private/tmp/lx04-probe-desktop.png'});
 await page.locator('#llmProbeClose').click();

 failProbeCatalog=true;
 await openProbe(8);
 await status('llmProbeCatalogStatus','模型目录暂时不可用');
 await probeDialog.getByRole('radio',{name:'全部模型'}).check();
 assert(await probeStart.isDisabled());
 failProbeCatalog=false;
 await probeDialog.getByRole('button',{name:'刷新模型'}).click();
 await status('llmProbeCatalogStatus','供应商返回 2 个模型');
 assert(await probeStart.isEnabled());
 assert.equal(await probeRuns.inputValue(),'1');
 assert(await probeModel.isHidden());
 const batchStart=probeRequests().length;
 await probeStart.click();
 await status('llmProbeStatus','已完成 2 / 2 个模型 · 1 个可用');
 assert.deepEqual(probeRequests().slice(batchStart).sort((a,b)=>a.model.localeCompare(b.model)),[
  {profile_id:8,model:'a-model',runs:1},
  {profile_id:8,model:'z-model',runs:1},
 ]);
 assert.match(await page.locator('#llmProbeResults').innerText(),/320 毫秒/);
 assert.match(await page.locator('#llmProbeResults').innerText(),/该模型暂时不可用/);
 assert.equal(await page.locator('#llmProbeResults img').count(),0);
 await page.setViewportSize({width:390,height:844});
 assert(await probeDialog.evaluate(el=>el.scrollWidth<=el.clientWidth+1&&el.getBoundingClientRect().height<innerHeight));
 await page.screenshot({path:'/private/tmp/lx04-probe-mobile.png'});

 // Start three requests together, refill one slot, and cancel the remaining work.
 await page.locator('#llmProbeClose').click();
 extraProbeModels=['zz-probe-held','zz-probe-next','zz-probe-remaining'];
 const initialModels=['deepseek-flash','deepseek-v4-pro','zz-probe-held'];
 const nextModel='zz-probe-next';
 const releases=new Map();
 for(const model of [...initialModels,nextModel]){
  heldProbeResponses.set(model,new Promise(resolve=>releases.set(model,resolve)));
 }
 const waitForProbe=model=>page.waitForRequest(req=>req.url().endsWith('/llm/probe')&&req.postDataJSON().model===model);
 await openProbe(0);
 await status('llmProbeCatalogStatus','供应商返回 5 个模型');
 await probeDialog.getByRole('radio',{name:'全部模型'}).check();
 assert.match(await page.locator('#llmProbeHint').innerText(),/同时测试最多 3 个模型/);
 const cancelStart=probeRequests().length;
 await Promise.all([...initialModels.map(waitForProbe),probeStart.click()]);
 await status('llmProbeStatus','已完成 0 / 5 个模型');
 assert.deepEqual(probeRequests().slice(cancelStart).map(body=>body.model).sort(),initialModels);
 const refill=waitForProbe(nextModel);
 releases.get(initialModels[0])(true);
 await refill;
 await status('llmProbeStatus','已完成 1 / 5 个模型');
 const stop=probeDialog.getByRole('button',{name:'停止测速'});
 await stop.click();
 await status('llmProbeStatus','已停止 · 已完成 1 / 5 个模型');
 assert.equal(await page.locator('.llm-probe-model-result').count(),1);
 for(const release of releases.values())release(false);
 heldProbeResponses.clear();
 extraProbeModels=[];
 assert.deepEqual(probeRequests().slice(cancelStart).sort((a,b)=>a.model.localeCompare(b.model)),
  [...initialModels,nextModel].map(model=>({profile_id:0,model,runs:1})));
 await page.locator('#llmProbeClose').click();

 await openProbe(8);
 await probeModel.selectOption('');
 await probeDialog.getByRole('textbox',{name:'模型 ID',exact:true}).fill('other-model');
 await probeRuns.selectOption('1');
 await probeStart.click();
 await page.locator('.llm-probe-sample').first().waitFor();
 assert.equal(probeRequests().filter(body=>body.model==='other-model'&&body.profile_id===8&&body.runs===1).length,1);
 assert.equal(requests.filter(req=>req.p==='/api/v1/admin/llm/active').length,activeWritesBefore);
 assert(await probeDialog.evaluate(el=>el.scrollWidth<=el.clientWidth+1));
 await page.locator('#llmProbeClose').click();
 await page.setViewportSize({width:1360,height:1000});
 await openNav('llm/chat');
 await page.locator('#llmChatProfile').selectOption('0');await page.locator('#llmChatInput').fill('第二个渠道');await page.locator('#llmChatSend').click();await status('llmChatLog','试用回复');assert.equal(requests.filter(req=>req.p==='/api/v1/admin/llm/chat').at(-1).body.messages.length,1,'switching channels does not send a previous transcript');
 const replyDurations=page.locator('#llmChatLog .llm-chat-msg.assistant .llm-chat-duration');
 const firstDuration=await replyDurations.first().innerText();
 assert.match(firstDuration,/^首字耗时 ([\d.]+ (?:毫秒|秒)) · 总耗时 \1$/);
 await page.locator('#llmChatInput').fill('杭州最近3天的天气');
 await page.locator('#llmChatSend').click();
 const weatherMessage=page.locator('#llmChatLog .llm-chat-msg.assistant').last();
 await status('llmChatLog','模型整理');
 assert.equal(await weatherMessage.locator('p').innerText(),'模型整理');
 assert.equal(await page.locator('#llmChatSend').isDisabled(),true);
 const firstTextTime=await replyDurations.last().innerText();
 assert.match(firstTextTime,/^首字耗时 [\d.]+ (毫秒|秒)$/);
 assert.equal(requests.filter(req=>req.p==='/api/v1/admin/llm/chat').at(-1).body.stream,true);
 finishWeatherReply();
 await status('llmChatLog','模型整理后的三天天气');
 assert.match(await weatherMessage.innerText(),/deepseek-v4-flash · 数据来自 Open-Meteo/);
 assert.equal(await replyDurations.count(),2);
 assert.equal(await replyDurations.first().innerText(),firstDuration);
 const weatherDuration=await replyDurations.last().innerText();
 assert(weatherDuration.startsWith(`${firstTextTime} · 总耗时 `));
 const [,firstValue,firstUnit,totalValue,totalUnit]=weatherDuration.match(/^首字耗时 ([\d.]+) (毫秒|秒) · 总耗时 ([\d.]+) (毫秒|秒)$/);
 assert(Number(totalValue)*(totalUnit==='秒'?1000:1)>Number(firstValue)*(firstUnit==='秒'?1000:1));
 assert.equal(await page.locator('#llmChatLog .llm-chat-msg.user .llm-chat-duration').count(),0);
 assert.match(await page.locator('#llmChatStatus').innerText(),/由 .*deepseek-v4-flash 回复/);

 await page.locator('#llmChatClear').click();
 const chatInput=page.locator('#llmChatInput');
 const chatSend=page.getByRole('button',{name:'发送',exact:true});
 const interruptChat=page.getByRole('button',{name:'打断并发送',exact:true});
 const chatRequests=()=>requests.filter(req=>req.p==='/api/v1/admin/llm/chat');
 await chatInput.fill(partialQuestion);
 await chatSend.click();
 await status('llmChatLog','已经生成的一段');
 assert(await chatInput.evaluate(input=>input===document.activeElement));
 assert(await interruptChat.isDisabled());
 const beforeInterrupt=chatRequests().length;
 await chatInput.fill('插入的新问题');
 await chatInput.press('Enter');
 assert.equal(await chatInput.inputValue(),'插入的新问题');
 assert.equal(chatRequests().length,beforeInterrupt);
 assert.doesNotMatch(await page.locator('#llmChatLog').innerText(),/已打断/);
 await Promise.all([once(interruptedStreams,'partial',{signal:AbortSignal.timeout(5000)}),interruptChat.click()]);
 await status('llmChatLog','插入后的回复');
 const priorReply=page.locator('#llmChatLog .llm-chat-msg.assistant').first();
 assert.equal(await priorReply.locator('p').innerText(),'已经生成的一段');
 assert.match(await priorReply.locator('.llm-chat-duration').innerText(),/^首字耗时 .+ · 已打断$/);
 const insertedMessages=[{role:'user',content:partialQuestion},{role:'assistant',content:'已经生成的一段'},{role:'user',content:'插入的新问题'}];
 assert.deepEqual(chatRequests().at(-1).body.messages,insertedMessages);
 assert.equal(chatRequests().length,beforeInterrupt+1);
 assert(await chatSend.isEnabled());

 await chatInput.fill(pendingQuestion);
 await Promise.all([
  page.waitForResponse(res=>res.request().method()==='POST'&&new URL(res.url()).pathname==='/api/v1/admin/llm/chat'&&res.request().postDataJSON().messages.at(-1).content===pendingQuestion),
  chatSend.click(),
 ]);
 await chatInput.fill('第二个插入问题');
 await Promise.all([once(interruptedStreams,'pending',{signal:AbortSignal.timeout(5000)}),interruptChat.click()]);
 await status('llmChatLog','第二次插入后的回复');
 const unansweredQuestion=page.locator('#llmChatLog .llm-chat-msg.user').filter({hasText:pendingQuestion});
 assert.equal(await unansweredQuestion.locator('.llm-chat-duration').innerText(),'已打断');
 assert.deepEqual(chatRequests().at(-1).body.messages,[...insertedMessages,{role:'assistant',content:'插入后的回复'},{role:'user',content:'第二个插入问题'}]);
 assert(await interruptChat.isHidden());
 await openNav('llm/logs');await page.locator('.llm-log-row').waitFor();assert.match(await page.locator('#llmLogs').innerText(),/2026-11-26 12:00/);assert.match(await page.locator('#llmLogs').innerText(),/840 毫秒/);assert.equal(await page.locator('#llmLogs img').count(),0);const logsFit=await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth);assert(logsFit);await page.locator('#llmLogStatus').selectOption('error');await status('llmLogs','没有调用记录');await page.locator('#llmLogReset').click();await page.locator('.llm-log-row').waitFor();
 await openNav('llm/usage');await page.locator('#llmTrendModel').selectOption('a-model');await page.waitForFunction(()=>[...document.querySelectorAll('.llm-chart-footnote')].some(el=>el.textContent.includes('共 1 次调用')));assert(requests.some(req=>req.p.endsWith('/llm/usage')&&new URLSearchParams(req.search).get('model')==='a-model'));const availFit=await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth);assert(availFit);
 assert.match(await page.locator('#llmUsageDetailsScope').innerText(),/趋势模型 · a-model/);
 assert.equal(await detailPanel.locator('tbody tr').count(),10);
 const beforePage=usageCount();
 await detailPanel.getByRole('button',{name:'下一页'}).click();
 assert.match(await detailPanel.locator('tbody tr').first().innerText(),/2026-11-16/);
 assert.equal(usageCount(),beforePage);
 await detailPanel.getByRole('button',{name:'上一页'}).click();
 assert.match(await detailPanel.locator('tbody tr').first().innerText(),/2026-11-26/);
 const detailSection=page.getByRole('region',{name:'用量明细'});
 const availabilitySection=page.getByRole('region',{name:'可用性',exact:true});
 await detailTabs.getByRole('tab',{name:'渠道'}).click();
 assert.equal(await page.locator('#llmUsageDetailsScope').innerText(),'全部模型');
 await detailSection.screenshot({path:'/private/tmp/lx04-usage-details-desktop.png'});
 await page.setViewportSize({width:390,height:844});
 await availabilityFilters.getByRole('button',{name:'有失败 1'}).click();
 for(const width of [768,390,320]){
  await page.setViewportSize({width,height:844});
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  for(const section of [detailSection,availabilitySection]){
   assert(await section.evaluate(el=>el.scrollWidth<=el.clientWidth+1));
  }
 }
 await page.setViewportSize({width:390,height:844});
 await availabilitySection.screenshot({path:'/private/tmp/lx04-usage-availability-mobile.png'});
 await page.setViewportSize({width:1360,height:1000});
 await openNav('llm');
 assert.deepEqual(errors,[]);assert.equal(await page.evaluate(()=>window.xss),undefined);
 const result={passed:true,browser:'Chromium fixture suite',url:origin,layout,requests:requests.length,errors,checks:['five realusagecharts','dayclickandkeyboarddetails','callTokentoggle','modelranktoggle','chartinteractionsnoHTTP','cacheincludedininput','trueemptycharts','knownzeroDistinctFromUnknownAndMixed','chartfailureandretry','configread failure retry','all8platforms','create validation','saveerror preservesdraftkey','pending doublesubmit1write','safeHTML','switchactive','dirtydraftguard','cancelconfirmation','testconfirmationcountsusage','balanceDSgranted/topup','balanceKimivoucher/cashandunavailable','unsupportednonzero','clearstalestatusonedit','endpointchangeforceskey','legacyproviderlocked','1/7/30usage','unknownusageexplicit','settingsomitsdeepseek','deleteconfirmationandactiveguard']};fs.writeFileSync('/private/tmp/lx04-llm-ui-result.json',JSON.stringify(result,null,2));console.log(JSON.stringify(result));
}finally{if(browser)await browser.close();await new Promise(resolve=>server.close(resolve));}
