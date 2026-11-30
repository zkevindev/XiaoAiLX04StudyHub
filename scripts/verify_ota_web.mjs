#!/usr/bin/env node
// Real Go server + Chromium OTA release-center integration test.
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
if (!playwright) throw new Error('Set PLAYWRIGHT_MODULE to an existing Playwright installation.');
let executable = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE;
const cache = path.join(os.homedir(), os.platform() === 'darwin' ? 'Library/Caches/ms-playwright' : '.cache/ms-playwright');
if (!executable && !fs.existsSync(playwright.chromium.executablePath()) && fs.existsSync(cache)) {
  for (const version of fs.readdirSync(cache).filter(value => /^chromium-\d+$/.test(value)).sort().reverse()) {
    const binary = path.join(cache, version, os.platform() === 'darwin' ? 'chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing' : 'chrome-linux64/chrome');
    if (fs.existsSync(binary)) { executable = binary; break; }
  }
}
const probe = net.createServer(); await new Promise(resolve => probe.listen(0, '127.0.0.1', resolve));
const port = probe.address().port; await new Promise(resolve => probe.close(resolve));
const origin = `http://127.0.0.1:${port}`;
const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'lx04-ota-web-'));
const binary = path.join(temp, 'studyhub');
execFileSync('go', ['build', '-o', binary, './cmd/studyhub'], {cwd: path.join(root, 'server'), stdio: 'inherit'});
const adminPassword = 'ota-test-parent-password';
const server = spawn(binary, [], {env: {...process.env, LISTEN_ADDR: `127.0.0.1:${port}`, WEB_DIR: path.join(root, 'server/web'), DATA_DIR: path.join(temp, 'data'), MUSIC_DIR: path.join(temp, 'music'), DEVICE_TOKEN: 'ota-test-device', ADMIN_PASSWORD: adminPassword}, stdio: ['ignore', 'pipe', 'pipe']});
let serverLog = ''; server.stdout.on('data', chunk => {serverLog += chunk;}); server.stderr.on('data', chunk => {serverLog += chunk;});
let browser;
let adminCookie = '';
async function request(endpoint, {method = 'GET', body, device} = {}) {
  const headers = {'Content-Type': 'application/json'};
  if (device) {headers['X-Device-Token'] = 'ota-test-device'; headers['X-Device-Id'] = device;}
  else if (adminCookie) headers.Cookie = adminCookie;
  const response = await fetch(origin + endpoint, {method, headers, body: body === undefined ? undefined : JSON.stringify(body)});
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(`${method} ${endpoint}: ${response.status} ${JSON.stringify(data)}`);
  return data;
}
async function upload(code, name, channel, bytes) {
  const form = new FormData(); form.append('version_code', String(code)); form.append('version_name', name); form.append('channel', channel); form.append('notes', `release ${name}`); form.append('file', new Blob([bytes]), 'update.apk');
  const response = await fetch(`${origin}/api/v1/admin/ota/upload`, {method: 'POST', body: form, headers: {Cookie: adminCookie}});
  if (!response.ok) throw new Error(`upload ${code}: ${response.status} ${await response.text()}`);
}
try {
  let healthy = false;
  for (let i = 0; i < 100; i++) {try {await request('/healthz'); healthy = true; break;} catch (_) {await new Promise(resolve => setTimeout(resolve, 100));}}
  assert(healthy, serverLog);
  const authenticated = await fetch(`${origin}/api/v1/admin/auth/login`, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({password: adminPassword})});
  assert(authenticated.ok);
  adminCookie = authenticated.headers.get('set-cookie').split(';', 1)[0];
  await upload(2, '1.1.0', 'stable', new TextEncoder().encode('stable-two'));
  await upload(3, '1.2.0-test', 'test', new TextEncoder().encode('test-three'));
  assert.equal((await request('/api/v1/ota/latest', {device: 'stable-device'})).version_code, 2);
  assert.equal((await request('/api/v1/ota/latest', {device: 'candidate-device'})).version_code, 2);
  await request('/api/v1/admin/devices/candidate-device/ota-channel', {method: 'PATCH', body: {channel: 'test'}});
  assert.equal((await request('/api/v1/ota/latest', {device: 'candidate-device'})).version_code, 3);

  browser = await playwright.chromium.launch({headless: true, ...(executable ? {executablePath: executable} : {})});
  const context = await browser.newContext({viewport: {width: 1280, height: 900}}), page = await context.newPage();
  await context.addCookies([{name: 'studyhub_admin', value: adminCookie.slice('studyhub_admin='.length), url: origin}]);
  const errors = []; page.on('pageerror', error => errors.push(error.message));
  await page.goto(`${origin}/admin/`); await page.locator('#appShell:not(.hidden)').waitFor();
  await page.locator('#mainTabs [data-route="settings/ota"]').click();
  await page.waitForFunction(() => document.querySelectorAll('#otaReleasesBox .row-item').length === 2);
  assert.match(await page.locator('#otaStatusBox').innerText(), /稳定版：v1.1.0/); assert.match(await page.locator('#otaStatusBox').innerText(), /测试版：v1.2.0-test/);
  await page.locator('[data-ota-promote="stable"][data-ota-code="3"]').click();
  await page.waitForFunction(() => document.getElementById('otaStatusBox').textContent.includes('稳定版：v1.2.0-test'));
  await page.locator('[data-ota-promote="stable"][data-ota-code="2"]').click();
  await page.waitForFunction(() => document.getElementById('otaStatusBox').textContent.includes('稳定版：v1.1.0'));
  assert.equal((await request('/api/v1/ota/latest', {device: 'candidate-device'})).version_code, 3, 'stable rollback leaves test channel unchanged');

  await page.locator('#otaCode').fill('4'); await page.locator('#otaName').fill('1.3.0-test'); await page.locator('#otaChannel').selectOption('test'); await page.locator('#otaNotes').fill('弱网续传 <测试>');
  await page.locator('#otaFile').setInputFiles({name: 'update.apk', mimeType: 'application/vnd.android.package-archive', buffer: Buffer.from('new-four')});
  await page.locator('#otaForm button[type="submit"]').click();
  await page.waitForFunction(() => document.querySelectorAll('#otaReleasesBox .row-item').length === 3);
  assert.match(await page.locator('#otaReleasesBox').innerText(), /弱网续传 <测试>/); assert.equal(await page.locator('#otaReleasesBox img').count(), 0);
  await page.screenshot({path: '/tmp/lx04-ota-desktop.png'});

  await page.locator('#mainTabs [data-route="settings/devices"]').click();
  await page.locator('[data-dev-ota-channel="candidate-device"]').selectOption('stable');
  await page.waitForFunction(() => document.getElementById('devicesList').textContent.includes('更新通道：稳定'));
  assert.equal((await request('/api/v1/ota/latest', {device: 'candidate-device'})).version_code, 2);
  await page.waitForFunction(() => !document.querySelector('[data-dev-ota-channel="candidate-device"]').disabled);
  await page.locator('[data-dev-ota-channel="candidate-device"]').selectOption('test');
  await page.waitForFunction(() => document.getElementById('devicesList').textContent.includes('更新通道：测试'));
  let candidateCode = 0;
  for (let i = 0; i < 50 && candidateCode !== 4; i++) {candidateCode = (await request('/api/v1/ota/latest', {device: 'candidate-device'})).version_code; if (candidateCode !== 4) await new Promise(resolve => setTimeout(resolve, 100));}
  assert.equal(candidateCode, 4);
  assert.equal((await request('/api/v1/ota/latest', {device: 'stable-device'})).version_code, 2);
  await request('/api/v1/ota/status', {method: 'POST', device: 'candidate-device', body: {status: 'downloading', progress: 45, target_code: 4, message: '下载中'}});
  await page.locator('#refreshDevicesBtn').click(); await page.waitForFunction(() => document.getElementById('devicesList').textContent.includes('45%'));
  await page.setViewportSize({width: 390, height: 844}); assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
  await page.screenshot({path: '/tmp/lx04-ota-mobile.png', fullPage: true});
  assert.deepEqual(errors, []);
  console.log('PASS: real Go server + Chromium OTA stable/test releases, rollback, upload, per-device channel, progress and 1280/390 layouts.');
} finally {
  if (browser) await browser.close();
  if (server.exitCode === null) {const exited = new Promise(resolve => server.once('exit', resolve)); server.kill('SIGTERM'); await Promise.race([exited, new Promise(resolve => setTimeout(resolve, 5000))]);}
  fs.rmSync(temp, {recursive: true, force: true});
}
