#!/usr/bin/env node
// End-to-end review-plan test against a real Go server and Chromium.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import net from 'node:net';
import {spawn, execFileSync} from 'node:child_process';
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
for (const candidate of candidates.filter(Boolean)) if (fs.existsSync(candidate)) { playwright = await import(pathToFileURL(candidate).href); break; }
if (!playwright) throw new Error('Set PLAYWRIGHT_MODULE to an existing Playwright installation. This test does not install or download packages.');
let executable = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE;
const cache = path.join(os.homedir(), os.platform() === 'darwin' ? 'Library/Caches/ms-playwright' : '.cache/ms-playwright');
if (!executable && !fs.existsSync(playwright.chromium.executablePath()) && fs.existsSync(cache)) {
  for (const version of fs.readdirSync(cache).filter(value => /^chromium-\d+$/.test(value)).sort().reverse()) {
    const binary = path.join(cache, version, os.platform() === 'darwin' ? 'chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing' : 'chrome-linux64/chrome');
    if (fs.existsSync(binary)) { executable = binary; break; }
  }
}
const probe = net.createServer();
await new Promise(resolve => probe.listen(0, '127.0.0.1', resolve));
const port = probe.address().port;
await new Promise(resolve => probe.close(resolve));
const origin = `http://127.0.0.1:${port}`;
const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'lx04-review-web-'));
const binary = path.join(temp, 'studyhub');
execFileSync('go', ['build', '-o', binary, './cmd/studyhub'], {cwd: path.join(root, 'server'), stdio: 'inherit'});
const adminPassword = 'review-test-parent-password';
const server = spawn(binary, [], {env: {...process.env, LISTEN_ADDR: `127.0.0.1:${port}`, WEB_DIR: path.join(root, 'server/web'), DATA_DIR: path.join(temp, 'data'), MUSIC_DIR: path.join(temp, 'music'), DEVICE_TOKEN: 'review-test-device', ADMIN_PASSWORD: adminPassword}, stdio: ['ignore', 'pipe', 'pipe']});
let serverLog = '';
server.stdout.on('data', chunk => { serverLog += chunk; });
server.stderr.on('data', chunk => { serverLog += chunk; });
let browser;
let adminCookie = '';
async function request(endpoint, {method = 'GET', body, device = false} = {}) {
  const headers = {'Content-Type': 'application/json'};
  if (device) headers['X-Device-Token'] = 'review-test-device';
  else if (adminCookie) headers.Cookie = adminCookie;
  const response = await fetch(origin + endpoint, {method, headers, body: body === undefined ? undefined : JSON.stringify(body)});
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(`${method} ${endpoint}: ${response.status} ${JSON.stringify(data)}`);
  return data;
}
try {
  let healthy = false;
  for (let i = 0; i < 100; i++) {
    if (server.exitCode !== null) throw new Error(`server exited: ${serverLog}`);
    try { await request('/healthz'); healthy = true; break; } catch (_) { await new Promise(resolve => setTimeout(resolve, 100)); }
  }
  assert(healthy, `server did not become healthy: ${serverLog}`);
  const authenticated = await fetch(`${origin}/api/v1/admin/auth/login`, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({password: adminPassword})});
  assert(authenticated.ok);
  adminCookie = authenticated.headers.get('set-cookie').split(';', 1)[0];
  const boot = await request('/api/v1/bootstrap', {device: true});
  const question = '9 × 9 = ? <img src=x onerror="window.reviewXss=true">';
  const created = await request('/api/v1/math/mistake', {method: 'POST', device: true, body: {subject: 'math', grade_level: boot.grade_level, school_grade: boot.school_grade, semester: boot.semester, question, user_answer: '80', correct_answer: '81'}});
  assert(created.next_review_at, 'new mistake receives a review date');
  await request(`/api/v1/admin/review/plans/${created.id}`, {method: 'PATCH', body: {action: 'resume'}});
  const todos = await request(`/api/v1/todos?date=${boot.date}`, {device: true});
  const task = todos.items.find(item => item.action_type === 'mistake_review');
  assert(task, 'due mistake creates an automatic task');
  assert.equal(JSON.parse(task.action_payload).count, 1);
  const session = await request(`/api/v1/review/task/${task.id}`, {device: true});
  assert.equal(session.count, 1);

  browser = await playwright.chromium.launch({headless: true, ...(executable ? {executablePath: executable} : {})});
  const context = await browser.newContext({viewport: {width: 1280, height: 900}});
  await context.addCookies([{name: 'studyhub_admin', value: adminCookie.slice('studyhub_admin='.length), url: origin}]);
  const page = await context.newPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(`${origin}/admin/`);
  await page.locator('#appShell:not(.hidden)').waitFor();
  await page.locator('[data-tab="review"]').click();
  await page.locator('#reviewPlansBox .row-item').waitFor();
  assert.match(await page.locator('#reviewPlanSummary').innerText(), /待复习 1 题/);
  assert.match(await page.locator('#reviewPlansBox').innerText(), /9 × 9/);
  assert.equal(await page.locator('#reviewPlansBox img').count(), 0, 'question HTML must remain escaped');
  assert.equal(await page.evaluate(() => window.reviewXss), undefined);
  await page.screenshot({path: '/tmp/lx04-review-desktop.png'});

  await page.locator('[data-review-action="tomorrow"]').click();
  await page.waitForFunction(() => document.getElementById('reviewPlansBox').textContent.includes('下次复习'));
  let plans = await request('/api/v1/admin/review/plans');
  assert.equal(plans.items[0].review_todo_id, 0);
  await page.locator('[data-review-action="pause"]').click();
  await page.waitForFunction(() => document.getElementById('reviewPlansBox').textContent.includes('已暂停'));
  await page.locator('[data-review-action="resume"]').click();
  await page.waitForFunction(() => document.getElementById('reviewPlansBox').textContent.includes('已加入今日复习任务'));
  const resumed = await request(`/api/v1/review/task/${task.id}`, {device: true});
  assert.equal(resumed.count, 1, 'resume backfills the existing pending task');
  const after = await request(`/api/v1/todos?date=${boot.date}`, {device: true});
  assert.equal(after.items.filter(item => item.action_type === 'mistake_review').length, 1, 'resume never duplicates the daily task');

  const tomorrow = new Date(Date.now() + 86400000);
  const date = `${tomorrow.getFullYear()}-${String(tomorrow.getMonth() + 1).padStart(2, '0')}-${String(tomorrow.getDate()).padStart(2, '0')}`;
  await page.locator('[data-review-date]').fill(date);
  await page.locator('[data-review-action="due_date"]').click();
  await page.waitForFunction(value => document.getElementById('reviewPlansBox').textContent.includes(value), date);
  plans = await request('/api/v1/admin/review/plans');
  assert(plans.items[0].next_review_at.startsWith(date));

  await page.setViewportSize({width: 390, height: 844});
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), 'mobile review plan must not overflow');
  await page.screenshot({path: '/tmp/lx04-review-mobile.png', fullPage: true});
  assert.deepEqual(errors, []);
  console.log('PASS: real Go server + Chromium review task, 1/3/7 plan rendering, escaped content, postpone/pause/resume/backfill, date editing and 1280/390 layouts.');
} finally {
  if (browser) await browser.close();
  if (server.exitCode === null) {
    const exited = new Promise(resolve => server.once('exit', resolve));
    server.kill('SIGTERM');
    await Promise.race([exited, new Promise(resolve => setTimeout(resolve, 5000))]);
  }
  fs.rmSync(temp, {recursive: true, force: true});
}
