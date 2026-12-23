import { spawn, execSync } from 'node:child_process'
import { readFileSync, writeFileSync, readdirSync } from 'node:fs'
import { createHmac } from 'node:crypto'
import http from 'node:http'
import { mkdirSync, copyFileSync } from 'node:fs'

// make e2e builds the program and UI, then runs this in a scratch folder.
// It needs Node 22 or later and Chrome (set CHROME to its path if elsewhere).
// It uses ports 38401, 38403, 38455, 38460 and 38461 on this machine only.
const dir = process.env.E2E_DIR.replace(/\/?$/, '/')
const chromePath = process.env.CHROME || (process.platform === 'darwin' ? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' : 'google-chrome')
writeFileSync(dir + 'config.json', JSON.stringify({
  addr: '127.0.0.1:38401', db_path: 'sethu.db', ui_dir: process.env.UI_DIR,
  endpoints: [{ name: 'github', project: 'tools', handler: 'log', secret_env: 'SETHU_GITHUB_SECRET' }],
  jobs: [{ id: 'daily-check', project: 'tools', schedule: '0 9 * * *', missed_run: 'catch_up', handler: 'log' }],
}))
const base = 'http://127.0.0.1:38401'
const botToken = '123456:abcdefghijklmnopqrstuvwxyz'
const messages = []; let sentFile
const bot = http.createServer((req, res) => {
  const chunks = []
  req.on('data', c => chunks.push(c))
  req.on('end', () => {
    const body = Buffer.concat(chunks)
    if (req.url === `/bot${botToken}/sendMessage`) messages.push(JSON.parse(body).text)
    else if (req.url === `/bot${botToken}/sendDocument`) {
      const boundary = req.headers['content-type'].split('boundary=')[1]
      const start = body.indexOf('\r\n\r\n', body.indexOf('filename=')) + 4
      sentFile = body.subarray(start, body.indexOf('\r\n--' + boundary, start))
    }
    res.end('{"ok":true}')
  })
}).listen(38460, '127.0.0.1')
// A stand-in for one private GitHub repository.
const files = {}
const github = http.createServer((req, res) => {
  const chunks = []
  req.on('data', c => chunks.push(c))
  req.on('end', () => {
    const reply = (status, body) => { res.statusCode = status; res.end(JSON.stringify(body)) }
    if (req.url === '/repos/me/memory') return reply(200, { private: true, permissions: { push: true } })
    const name = req.url.split('/contents/')[1]
    if (req.method === 'GET') return files[name] ? reply(200, files[name]) : reply(404, {})
    const { content, sha } = JSON.parse(Buffer.concat(chunks))
    if (sha !== files[name]?.sha) return reply(409, {})
    files[name] = { content, sha: String(Number(sha || 0) + 1) }
    reply(200, { content: { sha: files[name].sha } })
  })
}).listen(38461, '127.0.0.1')
const server = spawn(dir + 'sethu', ['-config', 'config.json'], { cwd: dir, env: { ...process.env, SETHU_SCRIPT_EDITING: '1', SETHU_GITHUB_SECRET: 'e2e-secret', SETHU_TELEGRAM_API: 'http://127.0.0.1:38460', SETHU_GITHUB_API: 'http://127.0.0.1:38461' }, stdio: 'ignore' })
const chrome = spawn(chromePath,
  ['--headless=new', '--disable-gpu', '--no-proxy-server', '--remote-debugging-port=38455', `--user-data-dir=${dir}chrome`, 'about:blank'], { stdio: 'ignore' })
const sleep = ms => new Promise(r => setTimeout(r, ms))
const problems = []
let shot
try {
  let page
  for (let i = 0; i < 60 && !page; i++) {
    await sleep(250)
    page = await fetch('http://127.0.0.1:38455/json').then(r => r.json()).then(l => l.find(t => t.type === 'page')).catch(() => null)
  }
  const ws = new WebSocket(page.webSocketDebuggerUrl)
  await new Promise(r => ws.addEventListener('open', r))
  let id = 0
  const waiting = new Map()
  ws.addEventListener('message', e => {
    const m = JSON.parse(e.data)
    if (m.id) return waiting.get(m.id)(m)
    if (m.method === 'Runtime.exceptionThrown') problems.push('EXCEPTION ' + m.params.exceptionDetails.exception?.description)
    if (m.method === 'Log.entryAdded' && m.params.entry.level === 'error') problems.push(m.params.entry.text + ' ' + (m.params.entry.url || ''))
  })
  const send = (method, params = {}) => new Promise(r => { waiting.set(++id, r); ws.send(JSON.stringify({ id, method, params })) })
  const js = async expression => (await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })).result.result?.value
  const text = () => js('document.body.innerText')
  const see = async t => {
    for (let i = 0; i < 40; i++) { if ((await text()).includes(t)) return; await sleep(150) }
    throw new Error(`never saw "${t}". Page says: ${(await text()).slice(0, 900)}`)
  }
  const gone = async t => {
    for (let i = 0; i < 40; i++) { if (!(await text()).includes(t)) return; await sleep(150) }
    throw new Error(`"${t}" stayed`)
  }
  // click a button or link by its words; inside the open dialog first, else inside the card that mentions `near`.
  const click = async (label, near) => {
    for (let i = 0; i < 20; i++) {
      const ok = await js(`(()=>{const L=${JSON.stringify(label)},N=${JSON.stringify(near || '')};
        const roots=N?[...document.querySelectorAll('li.card')].filter(c=>c.innerText.includes(N)):[...document.querySelectorAll('dialog[open]'),document];
        for(const root of roots){const e=[...root.querySelectorAll('button,a,summary')].find(x=>(x.innerText.trim()===L||x.title===L||x.getAttribute('aria-label')===L)&&!x.disabled);if(e){e.click();return true}}return false})()`)
      if (ok) { await sleep(300); return }
      await sleep(150)
    }
    throw new Error(`nothing to click: ${label} ${near || ''}`)
  }
  // fill the field whose label starts with these words, as React expects.
  const fill = async (label, value) => {
    const ok = await js(`(()=>{const l=[...(document.querySelector('dialog[open]')||document).querySelectorAll('label')].find(x=>x.innerText.trim().startsWith(${JSON.stringify(label)}));
      const e=l?.querySelector('input,select,textarea');if(!e)return false;
      Object.getOwnPropertyDescriptor(e.constructor.prototype,'value').set.call(e,${JSON.stringify(value)});
      e.dispatchEvent(new Event(e.tagName==='SELECT'?'change':'input',{bubbles:true}));return true})()`)
    if (!ok) throw new Error('no field ' + label)
    await sleep(100)
  }
  const secret = () => js(`document.querySelector('dialog[open] pre').innerText`)
  shot = async name => writeFileSync(`${dir}${name}.png`, Buffer.from((await send('Page.captureScreenshot', { format: 'png' })).result.data, 'base64'))
  await send('Runtime.enable'); await send('Log.enable'); await send('Page.enable')
  await send('Browser.setDownloadBehavior', { behavior: 'allow', downloadPath: dir + 'dl' })
  await send('Emulation.setDeviceMetricsOverride', { width: 1000, height: 760, deviceScaleFactor: 1, mobile: false })
  const step = s => console.log('ok  ' + s)
  const deliver = async (path, headers) => (await fetch(base + path, { method: 'POST', body: '{"n":1}', headers })).status
  const expect = (what, got, want) => { if (got !== want) throw new Error(`${what}: ${got}, wanted ${want}`) }

  await send('Page.navigate', { url: base + '/' })
  await see('Owner key')
  const ownerKey = readFileSync(dir + 'owner.key', 'utf8').trim()
  await fill('Owner key', ownerKey); await click('Sign in'); await see('New project'); step('sign in')
  await click('Settings'); await click('Setup checklist'); await see('Set up Sethu'); await see('still in a file'); await shot('0-setup')
  await click('I have saved it: delete the file'); await see('The key file is gone'); step('setup: key file removed, steps listed')
  await click('Projects'); await see('New project')

  await click('New project'); await fill('Name', 'demo'); await fill('Description', 'first'); await click('Create'); await see('Nothing here')
  await click('Edit'); await fill('Description', 'second words'); await click('Save'); await see('second words'); step('project: create, edit')

  await click('Webhooks'); await click('New webhook'); await fill('Name', 'tg'); await fill('How the sender', 'telegram'); await click('Save')
  await see('Shown only once'); const tg = await secret(); await shot('1-secret'); await click('I have saved it')
  expect('telegram without header', await deliver('/hooks/tg', {}), 401)
  expect('telegram with header', await deliver('/hooks/tg', { 'X-Telegram-Bot-Api-Secret-Token': tg }), 202)
  await click('New webhook'); await fill('Name', 'gh'); await click('Save'); await see('Shown only once'); const gh = await secret(); await click('I have saved it')
  const sign = k => ({ 'X-Hub-Signature-256': 'sha256=' + createHmac('sha256', k).update('{"n":1}').digest('hex') })
  expect('signed', await deliver('/hooks/gh', sign(gh)), 202)
  await click('New secret', 'gh'); await click('Replace'); await see('Shown only once'); const gh2 = await secret(); await click('I have saved it')
  expect('old secret', await deliver('/hooks/gh', sign(gh)), 401); expect('new secret', await deliver('/hooks/gh', sign(gh2)), 202)
  await click('New webhook'); await fill('Name', 'bare'); await fill('How the sender', 'address'); await click('Save'); await see('Your secret address')
  const url = await secret(); await click('I have saved it'); expect('secret address', (await fetch(url, { method: 'POST', body: '{}' })).status, 202)
  await click('Edit', 'bare'); await fill('What to do', 'http_callback'); await fill('Address to send to', 'http://127.0.0.1:1/nowhere'); await click('Save'); await see('http://127.0.0.1:1/nowhere')
  await shot('2-webhooks')
  await click('Delete', 'bare'); await click('Delete'); await gone('nowhere'); step('webhooks: all three checks, new secret, edit, delete')
  await click('New webhook'); await fill('Start from', 'gh-release'); await click('Save'); await see('Content type: application/json'); await click('I have saved it'); await see('only when action is published')
  await click('Last delivery', 'releases'); await see('Nothing has arrived yet'); await click('Delete', 'releases'); await click('Delete'); await gone('only when'); step('webhooks: a GitHub preset with its steps')

  await click('Cron jobs'); await click('New job'); await fill('Name', 'nightly'); await fill('How often', 'custom'); await fill('Schedule', 'wrong'); await see('want 5 fields')
  await fill('How often', 'daily'); await fill('At', '02:30'); await fill('Time zone', 'Asia/Kolkata'); await see('Next runs'); await shot('3-job-form'); await click('Save'); await see('Every day at 02:30 (Asia/Kolkata)')
  await click('Pause', 'nightly'); await see('Paused'); await click('Resume', 'nightly'); await gone('Paused')
  await click('Edit', 'nightly'); await fill('How often', 'weekly'); await fill('On', '1'); await click('Save'); await see('Mondays at 02:30')
  await click('Duplicate', 'nightly'); await fill('Name', 'copy'); await click('Save'); await see('copy'); await click('Delete', 'copy'); await click('Delete'); await gone('copy')
  await click('Run now', 'nightly'); await see('Ran')
  await click('Delete', 'nightly'); await click('Delete'); await see('No cron jobs'); step('cron: preview, create, pause, edit, run, delete')
  await click('New job'); await fill('Name', 'status'); await fill('What to do', 'report'); await fill('It covers', 'week'); await click('Save'); await click('Run now', 'status'); await see('Server status'); await see('Last 7 days'); await shot('13-report')
  await click('Delete', 'status'); await click('Delete'); await see('No cron jobs'); step('cron: a status report, shown on run')
  await click('New job'); await fill('Name', 'up'); await fill('How often', 'minutes'); await fill('What to do', 'check'); await fill('Page to open', base + '/healthz'); await fill('It must contain', 'ok'); await click('Save'); await click('Run now', 'up'); await see('200 in')
  await click('Delete', 'up'); await click('Delete'); await see('No cron jobs'); step('cron: a page check')
  await click('Scripts'); await see('No scripts yet'); await click('New script'); await fill('Name', 'hello'); await fill('Script', '#!/bin/sh\necho hello-from-script\n'); await click('Save'); await see('not used'); await click('Test', 'hello'); await see('hello-from-script')
  await js(`location.hash='#/projects/demo/cron'`); await click('New job'); await fill('Name', 'scripted'); await fill('What to do', 'script'); await fill('Script', 'hello'); await click('Save'); await see('runs hello'); await click('Run now', 'scripted'); await see('hello-from-script'); await shot('15-script')
  await click('Delete', 'scripted'); await see('Also delete the script'); await js(`document.querySelector('dialog[open] input[type=checkbox]').click()`); await click('Delete'); await see('No cron jobs'); await click('Scripts'); await see('No scripts yet'); step('scripts: write, test, run from a job, delete with it')
  await js(`location.hash='#/projects/demo/cron'`); await see('No cron jobs')

  await click('Store'); await see('Nothing stored yet'); await click('New item'); await fill('Collection', 'sessions'); await fill('Key', 'user-1')
  await fill('Value', '{"name":"A"}'); await fill('Expires after', '3600'); await click('Save'); await see('user-1'); await see('expires ')
  await click('Edit', 'user-1'); await fill('Value', 'not json'); await click('Save'); await see('not valid JSON'); await fill('Value', '{"name":"B"}'); await fill('Expires after', '0'); await click('Save'); await see('kept')
  await click('New item'); await fill('Key', 'brief'); await fill('Value', '1'); await fill('Expires after', 'custom'); await fill('Seconds', '2'); await click('Save'); await see('brief')
  await sleep(2500); await click('Refresh'); await gone('brief'); step('store: create, edit, bad JSON refused, expiry')
  await shot('4-store')
  await click('Delete', 'user-1'); await click('Delete'); await gone('expires '); 
  await click('New item'); await fill('Collection', 'other'); await fill('Key', 'x'); await fill('Value', '1'); await click('Save'); await see('other')
  await click('Delete collection'); await click('Delete'); await see('Nothing stored yet'); step('store: delete item and collection')

  await click('Keys'); await click('Create secret'); await click('Continue'); await see('Shown only once'); await click('I have saved it'); await see('are signed'); step('keys: a signing secret')
  await click('New key'); await fill('Name', 'app'); await js(`[...document.querySelectorAll('dialog[open] label')].find(l=>l.innerText.startsWith('Read stored items')).querySelector('input').click()`); await click('Create'); await see('Shown only once'); const appKey = await secret(); await click('I have saved it')
  const store = () => fetch(base + '/api/v1/projects/demo/store', { headers: { 'X-API-Key': appKey } }).then(r => r.status)
  expect('project key', await store(), 200)
  await click('Delete', 'app'); await click('Delete'); await see('No keys yet'); expect('revoked key', await store(), 401); step('keys: create, use, revoke')

  await click('Activity'); await see('tg'); await fill('', '').catch(() => {})
  await click('Replay', 'tg'); await click('Delete', 'tg'); await see('Delete this entry?'); await click('Delete'); await sleep(600); step('activity: replay, delete')
  await shot('5-activity')

  // fields of the designer's nth row
  const row = async (n, label, value) => {
    const ok = await js(`(()=>{const c=document.querySelectorAll('li.card.field')[${n}];
      const l=[...c.querySelectorAll('label')].find(x=>x.innerText.trim().startsWith(${JSON.stringify(label)}));
      const e=l.querySelector('input,select');
      if(e.type==='checkbox'){e.click();return true}
      Object.getOwnPropertyDescriptor(e.constructor.prototype,'value').set.call(e,${JSON.stringify(value || '')});
      e.dispatchEvent(new Event(e.tagName==='SELECT'?'change':'input',{bubbles:true}));return true})()`)
    if (!ok) throw new Error('no row field ' + label)
    await sleep(80)
  }
  const inRow = label => js(`[...document.querySelectorAll('tbody button')].find(b=>b.title===${JSON.stringify(label)}).click()`).then(() => sleep(300))
  const pick = label => js(`[...document.querySelectorAll('fieldset label')].find(l=>l.innerText.startsWith(${JSON.stringify(label)})).querySelector('input').click()`).then(() => sleep(400))
  const table = (path, init) => fetch(base + path, init).then(r => r.status)

  await click('Tables'); await see('No tables yet'); await click('New table'); await fill('Name', 'posts'); await click('Create'); await see('Not published yet')
  await click('Add field'); await row(0, 'Name', 'title'); await row(0, 'Required'); await row(0, 'Search'); await row(0, 'Sort')
  await click('Add field'); await row(1, 'Name', 'state'); await row(1, 'Type', 'choice'); await row(1, 'Choices', 'draft, live'); await row(1, 'Default', 'draft'); await row(1, 'Filter')
  await click('Save draft'); await see('Draft saved'); await click('Publish…'); await see('Publish version 1?'); await click('Publish'); await see('Version 1 is live')
  await shot('9-designer'); step('table: design and publish')
  await click('Data'); await click('New row'); await fill('title', 'Hello'); await click('Save'); await see('Hello'); await see('draft')
  await inRow('Edit'); await fill('state', 'live'); await click('Save'); await see('live'); await shot('10-data')
  await click('New row'); await fill('title', 'Second'); await click('Save'); await see('Second'); await inRow('Delete'); await click('Delete'); await sleep(500); step('table: add, edit, delete rows')
  await click('REST API'); await see('/api/v1/demo/posts'); await see('From a server or script'); await shot('11-api')
  await click('Download OpenAPI description'); await see('Saved demo-openapi.json'); step('table: API page and description')
  await click('Fields and access'); await pick('Public'); await see('Access is now public')
  expect('anyone reads a public table', await table('/api/v1/demo/posts'), 200)
  expect('anyone cannot write it', await table('/api/v1/demo/posts', { method: 'POST', body: '{"title":"x"}' }), 401)
  await pick('Private'); await see('Access is now private'); expect('private again', await table('/api/v1/demo/posts'), 401); step('table: public and private')
  await click('Add field'); await row(2, 'Name', 'author'); await row(2, 'Required'); await click('Save draft'); await see('Draft saved')
  await click('Publish…'); await see('give it a default'); await click('Cancel')
  await row(2, 'Default', 'me'); await click('Save draft'); await see('Draft saved'); await click('Publish…'); await see('Adds author'); await click('Publish'); await see('Version 2 is live')
  await click('Retire'); await click('Retire'); await see('retired'); step('table: blocked publish, version 2, retire 1')
  await js(`location.hash='#/projects/demo/api'`); await see('Table: posts'); await see('/api/v2/demo/posts'); await see('Copy all as Markdown'); await shot('14-api-docs'); step('the API page lists the project')
  await js(`location.hash='#/projects/demo/tables/posts'`); await see('Version ')
  await click('Delete table'); await fill('Type', 'posts'); await click('Delete'); await see('No tables yet'); step('table: delete')

  await click('Cron jobs'); await click('New job'); await fill('How often', 'custom'); await click('Examples'); await click('0 9 * * 1-5'); await see('Next runs')
  await click('Cancel'); step('cron help fills the schedule')

  const look = async (query, hit) => { await js(`document.querySelector('.search input').focus()`); await sleep(400)
    await js(`(()=>{const e=document.querySelector('.search input');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(e,${JSON.stringify(query)});e.dispatchEvent(new Event('input',{bubbles:true}))})()`); await see(hit) }
  await look('bot tokn', 'Telegram'); await shot('18-search'); await js(`document.querySelector('.found button').click()`); await see('Bot token')
  expect('a slip still finds Telegram', await js('location.hash'), '#/connections/telegram')
  await look('export', 'Backup'); await look('agent', 'Sethu keys'); await look('qqqq', 'Nothing by that name'); await js(`document.querySelector('.search input').dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true}))`); await gone('Nothing by that name'); step('search finds screens and settings, a slip and all')
  await js(`location.hash='#/health'`); await see('Memory in use'); await see('Traffic'); await shot('6-health'); step('health page')
  // What is saved shows as words; its card's Edit brings the fields back.
  const edit = async title => { const find = `document.querySelector('section[aria-label="${title}"] .head button')`
    for (let i = 0; i < 40 && !await js(`!!${find}`); i++) await sleep(150)
    await js(`${find}.click()`); await sleep(300) }
  const saved = async () => { await see('Saved.'); await sleep(400) }
  await click('Settings'); await click('New key'); await fill('Name', 'agents'); await click('Create'); await see('Shown only once'); const sk = await secret(); await click('I have saved it'); await see('agents')
  expect('a Sethu key reaches no projects', await fetch(base + '/api/v1/projects', { headers: { 'X-API-Key': sk } }).then(r => r.status), 403); step('settings: a Sethu key')
  await edit('Limits'); await fill('Keep finished events', '14'); await click('Save'); await saved(); await see('14 days'); await click('Connections'); await see('Not set up'); await shot('12-connections'); await js(`location.hash='#/connections/ai'`); await see('Gemini API key'); await shot('12-ai'); await js(`location.hash='#/connections/signin'`); await see('Firebase project ID'); await fill('Firebase project ID', 'my-sites')
  await fill('Allowed websites', 'example.com\n*.example.com'); await click('Save'); await see('Saved.')
  const preflight = origin => fetch(base + '/api/v1/demo/posts', { method: 'OPTIONS', headers: { Origin: origin } }).then(r => r.headers.get('access-control-allow-origin'))
  expect('listed site', await preflight('https://tools.example.com'), 'https://tools.example.com'); expect('other site', await preflight('https://example.org'), null)
  step('settings: sign-in, websites and limits'); await js(`location.hash='#/settings'`); await see('API domain'); await shot('12-settings')
  await edit('API domain'); await fill('API domain', 'api.example.com'); await click('Save'); await saved()
  await js(`location.hash='#/projects/demo/api'`); await see('https://api.example.com/demo/store'); await js(`location.hash='#/settings'`); await edit('API domain'); await fill('API domain', ''); await click('Save'); await saved()
  step('settings: an API domain gives short addresses')
  await click('Connections'); await js(`location.hash='#/connections/telegram'`); await see('Bot token'); await fill('Bot token', botToken); await fill('Default chat', '-100123'); await click('Save'); await see('Saved, hidden'); await edit('Your bot'); await click('Find my chat number'); await see('Nothing yet'); await click('Cancel'); await shot('12-telegram'); await click('Send a test message'); await see('Sent. Look in Telegram')
  expect('test message', messages.at(-1), '#server\nSethu: Telegram is working.'); step('telegram: saved and tested')
  await fill('Your Telegram user ID', '42'); await click('Turn on'); await see('public https address'); step('telegram: commands need https')
  await js(`location.hash='#/projects/demo/cron'`); await click('New job'); await fill('Name', 'remind'); await fill('What to do', 'telegram'); await fill('Message', 'Drink water on {weekday} {oops}'); await click('Preview'); await see('Not filled: {oops}'); await fill('Message', 'Drink water '); await click('{project}'); await click('Preview'); await see('Drink water demo'); await fill('Message', 'Drink water'); await click('Save'); await see('remind')
  await click('Run now', 'remind'); for (let i = 0; i < 40 && messages.at(-1) !== '#demo\nDrink water'; i++) await sleep(150)
  expect('job message', messages.at(-1), '#demo\nDrink water'); step('telegram: a cron job sends its message')
  await click('Edit'); await fill('Telegram chat', '-100999:7'); await click('Save'); await sleep(500); await click('Edit'); await click('Send a test message'); await see('Sent to the saved chat'); await click('Cancel')
  step('telegram: a project has its own topic')
  await click('Settings'); await edit('Scheduled backup'); await fill('How often', 'weekly'); await fill('Passphrase', 'correct horse battery'); await click('Save'); await saved(); await click('Send now'); await see('Backup sent')
  writeFileSync(dir + 'sent.enc', sentFile)
  execSync(`SETHU_BACKUP_PASSPHRASE='correct horse battery' ./sethu backup decrypt --in sent.enc --out sent.tar.gz`, { cwd: dir })
  mkdirSync(dir + 'restored'); execSync('tar -xzf sent.tar.gz -C restored', { cwd: dir })
  writeFileSync(dir + 'restored/config.json', JSON.stringify({ addr: '127.0.0.1:38403', db_path: 'sethu.db' }))
  const second = spawn(dir + 'sethu', ['-config', 'config.json'], { cwd: dir + 'restored', stdio: 'ignore' })
  let restored = ''
  for (let i = 0; i < 40 && !restored.includes('demo'); i++) { await sleep(250); restored = await fetch('http://127.0.0.1:38403/api/v1/projects', { headers: { 'X-API-Key': ownerKey } }).then(r => r.text()).catch(() => '') }
  second.kill(); expect('restored server lists the project', restored.includes('demo'), true); step('backup: sent encrypted, decrypted, restored into a second server')
  await edit('Blocked addresses'); await fill('Addresses or ranges', '127.0.0.0/8'); await click('Save'); await saved()
  expect('the server itself is never blocked', await fetch(base + '/healthz').then(r => r.status), 200); step('blocked list saved')
  await edit('Blocked addresses'); await fill('Addresses or ranges', ''); await click('Save'); await sleep(500)
  await click('Download backup'); await see('Saved sethu-backup'); await sleep(800)
  const file = readdirSync(dir + 'dl').find(f => f.endsWith('.tar.gz')); const listed = execSync(`tar -tzf "${dir}dl/${file}"`).toString().trim().split('\n').sort().join(' ')
  step('settings: retention, backup holds ' + listed)
  await shot('7-settings')

  await click('Projects'); await click('demo\nsecond words').catch(async () => js(`location.hash='#/projects/demo'`)); await see('second words')
  await click('Edit'); await click('Delete project'); await fill('Type', 'demo'); await click('Delete'); await see('New project'); await gone('second words'); step('project: delete with everything in it')

  await click('Settings'); await click('Replace key'); await click('Replace'); await see('Shown only once'); const newKey = await secret(); await click('I have saved it')
  expect('old owner key', await fetch(base + '/api/v1/system', { headers: { 'X-API-Key': ownerKey } }).then(r => r.status), 401); step('owner key replaced')
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 760, deviceScaleFactor: 1, mobile: true })
  await js(`location.hash='#/health'`); await see('Memory in use'); await shot('8-phone')
  expect('sideways scroll on a phone', await js('document.documentElement.scrollWidth<=window.innerWidth'), true); step('fits a phone')
  await shot('16-topbar-phone')
  await click('Use the light theme'); await sleep(300)
  expect('theme', await js('document.documentElement.dataset.theme'), 'light'); await shot('17-topbar-light')
  await js(`location.hash = '#/scripts'`); await sleep(300)
  expect('help on scripts', await js(`document.querySelector('.bar-icons a').href`), 'https://sethu.eknath.dev/guides/scripts.html')
  await js(`location.hash = '#/settings'`); await sleep(300)
  expect('help on settings', await js(`document.querySelector('.bar-icons a').href`), 'https://sethu.eknath.dev/guides/')
  await click('Sign out'); await see('Owner key'); step('help, theme and sign-out at the top')

  // Artifacts: announcements, and a second step at sign-in.
  await send('Emulation.clearDeviceMetricsOverride')
  const key = newKey
  await fill('Owner key', key); await click('Sign in'); await see('Artifacts'); await click('Artifacts'); await see('Not added'); await shot('19-artifacts')
  await js(`location.hash='#/artifacts/announce'`); await see('The channel is'); await js(`document.querySelectorAll('input[name=kind]')[1].click()`); await see('Find my channel'); await click('Find my channel'); await see('Nothing yet'); await js(`document.querySelectorAll('input[name=kind]')[0].click()`); await sleep(200); await fill('Channel', '@sethu_news'); await click('Save'); await see('New post'); await see('Posts go to')
  await js(`(()=>{const e=document.querySelector('textarea');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(e,'Sethu has a new version');e.dispatchEvent(new Event('input',{bubbles:true}))})()`)
  await click('Save as template'); await fill('Name', 'Release'); await click('Save template'); await see('Release'); await click('Use'); await see('Template added above.')
  await click('Post'); await see('Post to @sethu_news?'); await click('Post'); await see('Posted.'); await see('owner'); await shot('20-announce')
  expect('announced', messages.at(-1), 'Sethu has a new version'); step('artifacts: a post reaches the channel')
  await click('Remove'); await see('Remove announcements?'); await click('Remove'); await see('The channel is'); await gone('Sethu has a new version'); step('artifacts: removing deletes what it stored')
  await js(`location.hash='#/artifacts/smriti'`); await see('Make its token on GitHub'); await fill('Repository address', 'https://github.com/me/memory'); await fill('Token', 'test-token'); await click('Save'); await see('No preferences yet.')
  await click('Use with AI'); await see('/api/v1/smriti/brief'); await click('Close')
  await click('Add'); await see('Remember something')
  await js(`(()=>{const e=document.querySelector('dialog[open] textarea');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(e,'Keep screens lean');e.dispatchEvent(new Event('input',{bubbles:true}))})()`)
  await click('Add'); await see('Keep screens lean'); await shot('21-smriti')
  expect('kept on GitHub', Buffer.from(files['preferences.json'].content, 'base64').toString().includes('Keep screens lean'), true)
  await click('Delete Keep screens lean'); await see('Delete this entry?'); await click('Delete'); await see('No preferences yet.'); step('artifacts: Smriti keeps and deletes a preference')
  await click('Remove Smriti'); await see('Remove Smriti?'); await click('Remove'); await see('Make its token on GitHub')
  const codeSent = () => messages.at(-1).match(/code: (\d{6})/)[1]
  await js(`location.hash='#/connections/telegram'`); await see('Default chat'); await edit('Your bot'); await fill('Default chat', '424242'); await click('Save'); await saved()
  await js(`location.hash='#/artifacts/signin-code'`); await click('Send me a code'); await see('Code from Telegram'); await fill('Code from Telegram', codeSent()); await click('Turn on'); await see('Signing in needs your owner key'); await shot('21-signin-code')
  expect('owner key alone', await fetch(base + '/api/v1/system', { headers: { 'X-API-Key': key } }).then(r => r.status), 401)
  await click('Sign out'); await see('Owner key'); await sleep(31000)
  await fill('Owner key', key); await click('Sign in'); await see('Code from Telegram'); await shot('22-code'); await fill('Code from Telegram', codeSent()); await click('Sign in'); await sleep(500); await js(`location.hash='#/settings'`); await see('Your owner key'); await see('Sethu 0.2.0-dev')
  await js(`location.hash='#/artifacts/signin-code'`); await click('Turn off'); await see('Turn off the sign-in code?'); await click('Turn off'); await see('Send me a code'); step('artifacts: sign-in code on, used and off')
} catch (failure) {
  console.log('FAIL ' + failure.message); process.exitCode = 1; await shot?.('fail')
} finally {
  console.log(problems.length ? 'BROWSER LOG:\n' + problems.join('\n') : 'no browser errors')
  server.kill(); chrome.kill(); bot.close(); github.close()
}
