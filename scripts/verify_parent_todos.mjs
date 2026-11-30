#!/usr/bin/env node
// Exercise the actual parent scripts with a small DOM adapter; no server required.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const html = fs.readFileSync(path.join(root, 'server/web/index.html'), 'utf8');
const main = fs.readFileSync(path.join(root, 'server/web/app.js'), 'utf8');
const extra = fs.readFileSync(path.join(root, 'server/web/todos-extra.js'), 'utf8');
const elements = new Map();
function element(id) {
  const classes = new Set();
  const listeners = new Map();
  return {
    id, value: '', checked: false, disabled: false, textContent: '', innerHTML: '', dataset: {},
    listeners, classList: {
      add: value => classes.add(value), remove: value => classes.delete(value),
      contains: value => classes.has(value),
      toggle(value, on) { if (on ?? !classes.has(value)) classes.add(value); else classes.delete(value); },
    },
    addEventListener(type, callback) { listeners.set(type, callback); },
    querySelector(selector) {
      if (id === 'bulkTodoForm' && selector === 'button[type="submit"]') return submitButton;
      throw new Error(`Unexpected selector ${id}: ${selector}`);
    },
    querySelectorAll() { return []; },
  };
}
for (const match of html.matchAll(/\bid="([^"]+)"/g)) {
  assert(!elements.has(match[1]), `duplicate DOM id: ${match[1]}`);
  elements.set(match[1], element(match[1]));
}
const submitButton = element('batch-submit');
const $ = id => { assert(elements.has(id), `missing DOM id: ${id}`); return elements.get(id); };
const messages = [];
const context = vm.createContext({
  document: { getElementById: $, querySelectorAll: () => [], hidden: false },
  setInterval: () => 1, setTimeout: () => 1, clearTimeout() {}, console,
  crypto: { randomUUID: (() => { let id = 0; return () => `test-request-${++id}`; })() },
});
context.window = context;
vm.runInContext(main, context, { filename: 'app.js' });
context.__messages = messages;
vm.runInContext('toast = message => __messages.push(message)', context);
context.__initCalls = 0;
vm.runInContext('init = () => { __initCalls++ }', context);
vm.runInContext(extra, context, { filename: 'todos-extra.js' });
assert.equal(context.__initCalls, 1, 'the combined page must initialize exactly once');
context.__loadTodos = async () => {};
vm.runInContext('loadTodos = () => __loadTodos()', context);
const submit = () => $('bulkTodoForm').listeners.get('submit')({ preventDefault() {} });
const history = () => vm.runInContext('loadTodoHistory()', context);
function api(callback) { context.__api = callback; vm.runInContext('api = (...args) => __api(...args)', context); }
function draft(text = ' 完成数学练习册第12页 \r\n\r\n 跳绳100下\n') {
  $('bulkTodoTitles').value = text;
  $('bulkTodoSubject').value = 'general'; $('bulkTodoMinutes').value = '15';
  $('bulkTodoDate').value = '2026-11-25'; $('bulkTodoAnnounce').checked = true;
}

draft();
$('bulkTodoTitles').listeners.get('input')();
assert.equal($('bulkTodoCount').textContent, '2 项');
const requests = [];
let fail = true;
api(async (url, opts) => {
  assert.equal(url, '/api/v1/todos/batch');
  requests.push(JSON.parse(opts.body));
  if (fail) throw new Error('连接断开');
  return { count: 2, replayed: true };
});
await submit();
assert.equal(submitButton.disabled, false);
assert.match($('bulkTodoStatus').textContent, /内容已保留/);
assert.match($('bulkTodoTitles').value, /跳绳100下/);
fail = false;
context.__loadTodos = async () => { throw new Error('refresh failed'); };
await submit();
assert.equal(requests.length, 2);
assert.equal(requests[0].request_id, requests[1].request_id, 'retry must reuse its receipt');
assert.deepEqual(requests[0].titles, ['完成数学练习册第12页', '跳绳100下']);
assert.equal($('bulkTodoTitles').value, '');
assert.match($('bulkTodoStatus').textContent, /已将 2 项作业下发/);
assert(messages.some(message => message.includes('不会重复添加')));
assert(messages.some(message => message.includes('清单已保存')));

let calls = 0;
api(async () => { calls++; return { count: 1 }; });
for (const invalid of ['', Array(51).fill('作业').join('\n'), '字'.repeat(201)]) {
  draft(invalid); await submit();
}
draft('短任务'); $('bulkTodoMinutes').value = '1.5'; await submit();
assert.equal(calls, 0, 'invalid forms must not send requests');
draft('🌟'.repeat(200)); await submit();
assert.equal(calls, 1, 'Unicode length must match the backend code-point limit');

draft('原始作业');
let resolveRequest;
let inFlight = 0;
api(() => { inFlight++; return new Promise(resolve => { resolveRequest = resolve; }); });
const pending = submit();
assert.equal(submitButton.disabled, true);
await submit();
assert.equal(inFlight, 1, 'double submit must not send a second request');
$('bulkTodoTitles').value = '等待期间写的新作业';
resolveRequest({ count: 1 });
await pending;
assert.equal($('bulkTodoTitles').value, '等待期间写的新作业', 'success must retain a newer draft');
assert.equal(submitButton.disabled, false);

api(async url => {
  assert.equal(url, '/api/v1/admin/todo-completions');
  return {
    from_date: '2026-11-11', through_date: '2026-11-25',
    items: [
      { title: '<img src=x onerror=bad()>', subject: 'general', task_date: '2026-11-24', completed_at: '2026-11-25T08:01:02+08:00', legacy: false },
      { title: '旧版任务', subject: 'chinese', task_date: '2026-11-24', completed_at: '2026-11-24T18:20:00+08:00', legacy: true },
    ],
  };
});
await history();
assert.match($('todoHistoryList').innerHTML, /&lt;img src=x onerror=bad\(\)&gt;/);
assert(!$('todoHistoryList').innerHTML.includes('<img src=x'));
assert.match($('todoHistoryList').innerHTML, /旧记录：日期按作业日补全/);
assert.equal(($('todoHistoryList').innerHTML.match(/class="completion-day"/g) || []).length, 2);
assert.match($('todoHistoryStatus').textContent, /共 2 项/);
assert.equal($('refreshTodoHistory').disabled, false);
api(async () => ({ from_date: '2026-11-11', through_date: '2026-11-25', items: [] }));
await history(); assert.match($('todoHistoryList').innerHTML, /最近 15 天还没有完成记录/);
api(async () => { throw new Error('网络断开'); });
await history(); assert.match($('todoHistoryStatus').textContent, /读取失败：网络断开/);
assert.equal($('refreshTodoHistory').disabled, false);

// Exercise real settings and homework event handlers, including a profile change
// while the AI request is in flight. The content must retain its parsed year.
assert.match(html, /id="sGradeLabel"[^>]*readonly/);
context.__loadTodos = async () => {};
vm.runInContext('loadOverview = async () => {}', context);
let savedSettings = {grade_level: 'primary_low', grade_label: '小学三年级'};
api(async url => { assert.equal(url, '/api/v1/admin/settings'); return savedSettings; });
await vm.runInContext('loadSettings()', context);
assert.equal($('sSchoolGrade').value, '3', 'migrate actual year from legacy display label');
assert.equal($('sSemester').value, 'first', 'legacy settings default to upper semester');
assert.equal($('sGradeLevel').value, 'primary_low');
assert.equal($('wlSchoolGrade').value, '3');
assert.equal($('wlSemester').value, 'first');
assert($('wlLegacyGradeWrap').classList.contains('hidden'));
$('sSchoolGrade').value = '4'; $('sSemester').value = 'second';
$('sSchoolGrade').listeners.get('change')();
assert.equal($('sGradeLevel').value, 'primary_high');
assert.equal($('sGradeLabel').value, '四年级');
let settingsPayload;
api(async (url, opts) => {
  assert.equal(url, '/api/v1/admin/settings');
  if (opts?.method === 'PUT') { settingsPayload = JSON.parse(opts.body); savedSettings = settingsPayload; return {}; }
  return savedSettings;
});
await $('settingsForm').listeners.get('submit')({preventDefault() {}});
assert.equal(settingsPayload.school_grade, '4', 'settings values remain strings for the settings API');
assert.equal(settingsPayload.semester, 'second');
assert.equal(settingsPayload.grade_level, 'primary_high');
assert.equal(settingsPayload.grade_label, '四年级');
assert.equal($('sSemester').value, 'second');

$('wlSchoolGrade').value = '-1'; $('wlSchoolGrade').listeners.get('change')();
assert(!$('wlLegacyGradeWrap').classList.contains('hidden'));
assert.equal($('wlSemester').value, 'all', 'old unclassified lists stay explicitly unclassified');
$('wlSchoolGrade').value = '2'; $('wlSemester').value = 'second'; $('wlSchoolGrade').listeners.get('change')();
assert.equal($('wlGrade').value, 'primary_low');
assert($('wlLegacyGradeWrap').classList.contains('hidden'));
$('wlSubject').value = 'chinese'; $('wlTitle').value = '二下生字'; $('wlRaw').value = '春天 | chūn tiān | 春天来了';
let listPayload;
api(async (url, opts) => {
  assert.equal(url, '/api/v1/admin/wordlists');
  if (opts?.method === 'POST') {listPayload = JSON.parse(opts.body); return {id: 40};}
  return {items: []};
});
await $('wlForm').listeners.get('submit')({preventDefault() {}});
assert.equal(listPayload.school_grade, 2);
assert.equal(listPayload.semester, 'second');
assert.equal(listPayload.grade_level, 'primary_low');
assert.equal(listPayload.items[0].pinyin, 'chūn tiān');

savedSettings = {school_grade: '1', semester: 'first', grade_level: 'primary_low', grade_label: '一年级'};
api(async url => {assert.equal(url, '/api/v1/admin/settings'); return savedSettings;});
await vm.runInContext('loadSettings()', context);
$('sSchoolGrade').value = '1'; $('sSemester').value = 'first'; $('sSchoolGrade').listeners.get('change')();
$('aiHwRaw').value = '明天听写小鸟，读 apple';
let parsePayload, resolveParse;
api((url, opts) => {
  assert.equal(url, '/api/v1/admin/ai/parse-homework'); parsePayload = JSON.parse(opts.body);
  return new Promise(resolve => {resolveParse = resolve;});
});
const parsing = $('aiHwParseBtn').listeners.get('click')();
assert.equal(parsePayload.school_grade, 1);
assert.equal(parsePayload.semester, 'first');
assert.equal(parsePayload.grade_level, 'primary_low');
// A later settings selection must not relabel an already requested generation.
$('sSchoolGrade').value = '6'; $('sSemester').value = 'second'; $('sSchoolGrade').listeners.get('change')();
resolveParse({
  todos: [{title: '听写小鸟', subject: 'chinese', action_type: 'chinese_dictation'}, {title: '读 apple', subject: 'english', action_type: 'english_words'}],
  chinese_words: [{word: '小鸟', pinyin: 'xiǎo niǎo'}], english_words: [{word: 'apple', meaning: '苹果'}],
});
await parsing;
const appliedLists = [], appliedTodos = [];
api(async (url, opts) => {
  if (url === '/api/v1/admin/wordlists' && opts?.method === 'POST') {
    appliedLists.push(JSON.parse(opts.body)); return {id: 40 + appliedLists.length};
  }
  if (url === '/api/v1/admin/wordlists') return {items: []};
  if (url === '/api/v1/todos') {appliedTodos.push(JSON.parse(opts.body)); return {id: 80 + appliedTodos.length};}
  throw new Error(`Unexpected request: ${url}`);
});
await $('aiHwApplyBtn').listeners.get('click')();
assert.equal(appliedLists.length, 2, 'the handler must still create both language wordlists');
for (const list of appliedLists) {
  assert.equal(list.school_grade, 1, 'AI result retains the year at parse time');
  assert.equal(list.semester, 'first', 'AI result retains the semester at parse time');
  assert.equal(list.grade_level, 'primary_low');
}
assert.equal(appliedTodos.length, 2);
assert.equal(JSON.parse(appliedTodos[0].action_payload).list_id, 41);
assert.equal(JSON.parse(appliedTodos[1].action_payload).list_id, 42);
assert.equal($('aiHwRaw').value, '');

$('pmTitle').value = '春晓'; $('pmAuthor').value = '孟浩然'; $('pmContent').value = '春眠不觉晓';
let poemPayload;
api(async (url, opts) => {
  if (url === '/api/v1/admin/poems') {poemPayload = JSON.parse(opts.body); return {id: 90};}
  assert.equal(url, '/api/v1/poems?scope=all'); return {items: []};
});
await $('poemForm').listeners.get('submit')({preventDefault() {}});
assert.equal(poemPayload.school_grade, 6);
assert.equal(poemPayload.semester, 'second');
assert.equal(poemPayload.grade_level, 'primary_high');

console.log('PASS: parent initialization, batch retry/concurrency, completion history, actual-year settings migration/save, semester wordlists, frozen AI parse/apply profile and poem publishing');
