// Lightweight SPA event-flow regressions, run with:
// node --test internal/server/web_test.cjs
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const script = fs.readFileSync(path.join(__dirname, 'web/index.html'), 'utf8').match(/<script>([\s\S]*?)<\/script>/)[1];
const flush = () => new Promise(setImmediate);

async function app() {
  class Element {
    constructor() {
      this.value = ''; this.textContent = ''; this.innerHTML = ''; this.disabled = false;
      this.style = {}; this.dataset = {}; this.children = []; this.events = {};
      const classes = new Set();
      this.classList = {toggle: (c, on) => on ? classes.add(c) : classes.delete(c), contains: c => classes.has(c), add: c => classes.add(c), remove: c => classes.delete(c)};
    }
    addEventListener(name, fn) { this.events[name] = fn; }
    appendChild(el) { this.children.push(el); if (!this.value && el.value) this.value = el.value; }
    querySelector() { return new Element(); }
    querySelectorAll() { return []; }
    focus() {}
    click() { return this.events.click?.({target: this, preventDefault(){}}); }
  }
  const elements = new Map(), requests = [], sockets = [], fixtures = new Map();
  const $ = id => { if (!elements.has(id)) elements.set(id, new Element()); return elements.get(id); };
  const context = {
    document: {getElementById: $, querySelectorAll: () => [], createElement: () => new Element()},
    location: {protocol: 'http:', host: 'example.invalid'},
    setTimeout: () => 1, clearTimeout: () => {}, confirm: () => true,
    fetch: async (url, opts) => {
      requests.push({url, opts});
      const data = fixtures.has(url) ? fixtures.get(url) : url === '/api/agents' ? [{key:'demo', name:'Demo'}]
        : url.endsWith('/vision') ? {vision:true} : url === '/api/agents/demo' ? {config:{}}
        : url === '/api/providers' ? [] : {};
      return {ok:true, json:async()=>data};
    },
    WebSocket: class {
      static OPEN = 1;
      constructor() { this.readyState=1; this.sent=[]; sockets.push(this); }
      send(data) {this.sent.push(JSON.parse(data));}
    },
  };
  context.window=context;
  vm.runInNewContext(script, context);
  await flush();
  return {$, requests, sockets, context, fixtures};
}

test('initial vision status enables attach and reconnect unlocks chat', async () => {
  const {$, sockets} = await app();
  assert.equal($('attach').disabled, false);
  $('input').value='hello'; $('send').click();
  assert.equal($('send').disabled, true);
  assert.ok(sockets[0].sent[0].id);
  sockets[0].onclose();
  assert.equal($('send').disabled, false);
  assert.equal($('input').disabled, false);
  assert.equal($('chat-cancel').style.display, 'none');
});

test('Stop targets current turn and late events do not unlock a newer turn', async () => {
  const {$, sockets} = await app();
  $('input').value='hello'; $('send').click();
  const socket=sockets[0], id=socket.sent[0].id;
  $('chat-cancel').click();
  assert.equal(socket.sent[1].kind, 'cancel');
  assert.equal(socket.sent[1].id, id);
  socket.onmessage({data:JSON.stringify({id,kind:'cancelled'})});
  assert.equal($('send').disabled,false);
  $('input').value='next'; $('send').click();
  socket.onmessage({data:JSON.stringify({id,kind:'done'})});
  assert.equal($('send').disabled,true);
});

test('successful provider save reports success', async () => {
  const {$} = await app();
  $('pf-name').value='provider'; $('pf-baseurl').value='http://example.invalid/v1'; $('pf-model').value='model';
  $('pf-save').click(); await flush();
  assert.equal($('toast').textContent,'Provider saved');
});

test('MCP endpoint quotes remain inside the title attribute', async () => {
  const {$, context, fixtures} = await app();
  fixtures.set('/api/mcp-servers',[{id:'test',name:'test',transport:'http',url:'http://example.invalid/" onmouseover="injected',connected:false}]);
  context.showPage('mcp'); await flush();
  const html=$('mcp-tbody').children[0].innerHTML;
  assert.ok(html.includes('&quot; onmouseover=&quot;injected'));
  assert.ok(!html.includes('" onmouseover="'));
});

test('Huma details are displayed by API actions', async () => {
  const {$, context} = await app();
  context.fetch=async()=>({ok:false,statusText:'Bad Request',json:async()=>({detail:'Provider URL is invalid'})});
  $('pf-name').value='provider'; $('pf-baseurl').value='invalid'; $('pf-model').value='model';
  $('pf-save').click(); await flush();
  assert.equal($('toast').textContent,'Save failed: Provider URL is invalid');
});

test('LLM reset uses the capability-preserving endpoint', async () => {
  const {$, context, fixtures, requests} = await app();
  fixtures.set('/api/agents/demo', {key:'demo', name:'Demo', files:[], config:{
    model:'pinned', enabled_builtin_tools:[], enabled_skills:['review'],
    enabled_tools:['mcp_test_echo'], enabled_commands:['kubectl']
  }});
  context.showPage('agents'); await flush();
  $('agents-grid').children[0].click(); await flush();
  $('cf-reset').click(); await flush();
  const reset = requests.find(r => r.opts?.method === 'PUT');
  assert.equal(reset.url, '/api/agents/demo/llm-config');
  assert.deepEqual(JSON.parse(reset.opts.body), {});
});

test('Reports page lists the selected agent\'s reports with escaped names', async () => {
  const {$, context, fixtures} = await app();
  const name = '<img src=x onerror=alert(1)>.md';
  fixtures.set('/api/agents/demo/reports', {keep:5, reports:[{
    name, size:16845, modified:'2026-11-19T10:02:00Z',
    url:'/reports/demo/' + encodeURIComponent(name), raw_url:'/api/agents/demo/reports/' + encodeURIComponent(name),
  }]});
  context.showPage('reports'); await flush();
  assert.equal($('rep-agent').value, 'demo');
  const html = $('rep-list').innerHTML;
  assert.ok(html.includes('href="/reports/demo/' + encodeURIComponent(name) + '"'));
  assert.ok(html.includes('&lt;img src=x onerror=alert(1)&gt;.md'));
  assert.ok(!html.includes('<img'));
  assert.ok(html.includes('Only the latest 5 reports are kept'));

  fixtures.set('/api/agents/demo/reports', {keep:0, reports:[]});
  $('rep-refresh').click(); await flush();
  assert.ok($('rep-list').innerHTML.includes('All reports are kept'));
});

test('Skills page supports select-all (filtered) bulk delete and viewing/editing SKILL.md', async () => {
  const {$, context, fixtures, requests} = await app();
  fixtures.set('/api/skills', [
    {key:'castai', name:'castai', description:'Cast AI workflow', files:[]},
    {key:'k8s-a', name:'k8s-a', description:'K8s pods', files:[]},
    {key:'k8s-b', name:'k8s-b', description:'K8s events', files:['extra.txt']},
  ]);
  fixtures.set('/api/skills/castai', {
    key:'castai', name:'castai', description:'Cast AI workflow', files:[],
    content:'---\nname: castai\ndescription: Cast AI workflow\n---\n\n# Cast AI </textarea><img src=x>',
  });
  context.showPage('skills'); await flush();

  assert.equal($('skills-delete-selected').disabled, true);
  assert.equal($('skills-select-all').disabled, false);

  // Filter to k8s skills only, then Select All + Delete selected: must NOT delete hidden castai.
  $('skill-search').value = 'k8s';
  $('skill-search').events.input();
  $('skills-select-all').checked = true;
  $('skills-select-all').events.change({target: $('skills-select-all')});
  assert.equal($('skills-delete-selected').disabled, false);
  assert.equal($('skills-delete-selected').textContent, 'Delete selected (2)');

  $('skills-delete-selected').click(); await flush();
  const deleted = requests.filter(r => r.opts?.method === 'DELETE').map(r => r.url).sort();
  assert.deepEqual(deleted, ['/api/skills/k8s-a', '/api/skills/k8s-b']);

  // Reset filter and open castai in the wide skill editor via the Edit button.
  $('skill-search').value = '';
  $('skill-search').events.input();
  const castaiRow = $('skills-tbody').children[0];
  const editBtn = castaiRow.children[4].children[0];
  editBtn.click(); await flush();

  assert.equal($('modal').classList.contains('wide'), true);
  assert.equal($('se-content').value, '---\nname: castai\ndescription: Cast AI workflow\n---\n\n# Cast AI </textarea><img src=x>');
  assert.ok(!$('modal-body').innerHTML.includes('<img src=x>'));

  // Edit content and save via PUT /api/skills/castai.
  $('se-content').value = '---\nname: castai\ndescription: Updated\n---\n\n# Updated';
  $('se-save').click(); await flush();
  const put = requests.find(r => r.opts?.method === 'PUT' && r.url === '/api/skills/castai');
  assert.ok(put);
  assert.deepEqual(JSON.parse(put.opts.body), {content: '---\nname: castai\ndescription: Updated\n---\n\n# Updated'});
});

test('Agent Files editor and System Prompt tab display token estimates', async () => {
  const {$, context, fixtures} = await app();
  fixtures.set('/api/agents/demo', {
    key:'demo', name:'Demo', config:{},
    files:[{name:'AGENTS.md', exists:true, content:'hello world!'}],
  });
  fixtures.set('/api/agents/demo/files/AGENTS.md', {name:'AGENTS.md', content:'hello world!'});
  fixtures.set('/api/agents/demo/prompt', {prompt:'You are demo agent. Follow instructions carefully.'});

  context.showPage('agents'); await flush();
  $('agents-grid').children[0].click(); await flush();

  // Initial load shows token + char count for AGENTS.md (12 chars -> est 3 tokens).
  assert.equal($('file-tokens').textContent, 'est 3 tokens · 12 chars');

  // Typing updates #file-tokens live; saving keeps the saved confirmation with token estimate.
  $('file-area').value = 'a'.repeat(40);
  $('file-area').events.input();
  assert.equal($('file-tokens').textContent, 'est 10 tokens · 40 chars');

  $('file-save').click(); await flush();
  assert.equal($('file-saved').textContent, 'Saved ✓ (est 10 tokens)');

  // System Prompt tab shows token + char count for the full prompt (50 chars -> est 13 tokens).
  $('sp-refresh').click(); await flush();
  assert.equal($('sp-tokens').style.display, '');
  assert.equal($('sp-tokens').textContent, 'est 13 tokens · 50 chars');
});
