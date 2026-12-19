import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtemp, readFile, mkdir, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

const chrome = process.argv[2] || 'C:/Program Files/Google/Chrome/Application/chrome.exe';
const output = resolve(process.argv[3] || 'docs/mockups/evidence');
const profile = await mkdtemp(join(tmpdir(), 'refline-visual-'));
const url = pathToFileURL(resolve('docs/mockups/index.html')).href;
const browser = spawn(chrome, [
  '--headless', '--disable-background-networking', '--disable-extensions',
  '--no-first-run', '--remote-debugging-port=0', '--remote-debugging-address=127.0.0.1',
  '--user-data-dir=' + profile, 'about:blank',
], { windowsHide: true, stdio: 'ignore' });
let ws;
let seq = 0;
const pending = new Map();
const exceptions = [];
let acceptDialog = false;
let dialogs = 0;
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++seq;
  pending.set(id, { resolve, reject });
  ws.send(JSON.stringify({ id, method, params }));
});
const evaluate = async expression => {
  const result = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  assert(!result.exceptionDetails, result.exceptionDetails?.exception?.description);
  return result.result.value;
};
const check = async (label, expr) => {
  assert.equal(await evaluate(expr), true, label);
  console.log('PASS ' + label);
};
const screen = async name => {
  const result = await send('Page.captureScreenshot', { format: 'png' });
  await writeFile(join(output, name + '.png'), Buffer.from(result.data, 'base64'));
};
const setSize = async (width, height, factor = 1) => {
  await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: factor, mobile: false });
  await evaluate('new Promise(resolve => requestAnimationFrame(()=>requestAnimationFrame(resolve)))');
};
const change = (id, value) => evaluate(`(()=>{const e=document.getElementById(${JSON.stringify(id)});e.value=${JSON.stringify(value)};e.dispatchEvent(new Event('input',{bubbles:true}));e.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
const click = selector => evaluate(`document.querySelector(${JSON.stringify(selector)}).click();true`);
const noOverflow = 'document.documentElement.scrollWidth <= innerWidth + 1';
try {
  await mkdir(output, { recursive: true });
  let port;
  for (let i = 0; i < 100; i++) {
    try { port = Number((await readFile(join(profile, 'DevToolsActivePort'), 'utf8')).split('\n')[0]); break; }
    catch { if (browser.exitCode !== null) throw Error('Chrome exited before DevTools started'); await delay(100); }
  }
  assert(port, 'Chrome debugging port unavailable');
  const tabs = await (await fetch('http://127.0.0.1:' + port + '/json/list')).json();
  ws = new WebSocket(tabs.find(tab => tab.type === 'page').webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
  ws.onmessage = event => {
    const message = JSON.parse(event.data);
    if (message.id) {
      const item = pending.get(message.id);
      if (item) { pending.delete(message.id); message.error ? item.reject(Error(message.error.message)) : item.resolve(message.result); }
    }
    if (message.method === 'Runtime.exceptionThrown') exceptions.push(message.params.exceptionDetails.text);
    if (message.method === 'Page.javascriptDialogOpening') { dialogs++; void send('Page.handleJavaScriptDialog', { accept: acceptDialog }); }
  };
  await send('Page.enable');
  await send('Runtime.enable');
  await setSize(1586,992);
  await send('Page.navigate', { url });
  for (let i=0;i<100;i++) { if(await evaluate('!!document.querySelector(".card")')) break; await delay(50); }
  await check('sample task board rendered', 'document.querySelectorAll(".card").length===8');
  await check('Local Inter and IBM Plex Sans Thai loaded', `Promise.all([document.fonts.load('400 14px Inter','Refline'),document.fonts.load('400 14px "IBM Plex Sans Thai"','งานภาษาไทย')]).then(fonts=>fonts.every(group=>group.length>0&&group.every(font=>font.status==='loaded')))`);
  await send('DOM.enable');
  await send('CSS.enable');
  await evaluate(`(()=>{const probe=document.createElement('p');probe.id='fontProbe';probe.textContent='Refline งานภาษาไทย';document.body.append(probe);return true})()`);
  await evaluate('document.fonts.ready.then(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))))');
  const root = (await send('DOM.getDocument')).root.nodeId;
  const probe = (await send('DOM.querySelector', { nodeId: root, selector: '#fontProbe' })).nodeId;
  const renderedFonts = (await send('CSS.getPlatformFontsForNode', { nodeId: probe })).fonts;
  assert(renderedFonts.some(font => font.familyName.includes('Inter') && font.isCustomFont && font.glyphCount>0),'Inter glyphs rendered: '+JSON.stringify(renderedFonts));
  assert(renderedFonts.some(font => font.familyName.includes('IBM Plex Sans Thai') && font.isCustomFont && font.glyphCount>0),'IBM Plex Sans Thai glyphs rendered: '+JSON.stringify(renderedFonts));
  console.log('PASS Latin and Thai glyphs rendered using local requested fonts');
  await evaluate('document.querySelector("#fontProbe").remove();true');
  await check('Reference desktop starts with selected task and inline detail','document.querySelector("[data-task-id=\\"24\\"]").classList.contains("selected") && !document.querySelector("#detail").hidden && getComputedStyle(document.querySelector("#detail")).position!=="fixed" && document.querySelector("#boardRegion").getBoundingClientRect().right<=document.querySelector("#detail").getBoundingClientRect().left+1');
  await check('Reference board has three columns with 3, 3 and 2 tasks','[...document.querySelectorAll(".column .count")].map(node=>node.textContent).join(",")==="3,3,2"');
  await check('Suggested branch preview matches naming policy','document.querySelector("#detail .branch-node.target code").textContent==="feature/024-google-auth" && document.querySelector("#detail .branchbox").textContent.includes("Suggested")');
  await check('Local Refline mark rendered','document.querySelector(".brand-mark").complete && document.querySelector(".brand-mark").naturalWidth>0');
  await screen('1586-dark-reference');
  await change('theme','light');
  await check('Light theme card and text switch immediately','getComputedStyle(document.querySelector(".card")).backgroundColor==="rgb(255, 255, 255)" && getComputedStyle(document.querySelector(".card")).color==="rgb(24, 24, 27)"');
  await screen('1586-light-reference');
  await click('#detail [aria-label="Edit base branch"]');
  await check('Branch preview opens modal with selected base and suggested name','document.querySelector("#branchDialog").open && document.activeElement.id==="branchBase" && document.querySelector("#branchBase").value==="main" && document.querySelector("#branchName").value==="feature/024-google-auth"');
  await click('[data-close="branchDialog"]');
  await click('#detail [aria-label="Edit priority"]');
  await check('Detail property editing uses modal','document.querySelector("#taskDialog").open && document.activeElement.name==="priority"');
  await click('[data-close="taskDialog"]');
  await evaluate('document.querySelector("#search").focus();true');
  await setSize(390,900);
  await check('Desktop to mobile with detail open transfers keyboard focus','document.activeElement.id==="closeDetail" && document.querySelector("#boardRegion").inert');
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});
  await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});
  await check('Tab stays within mobile detail after resize','document.querySelector("#detail").contains(document.activeElement)');
  await setSize(1586,992);
  await click('#closeDetail');
  await click('#toggleSidebar');
  await check('Sidebar toggle collapses navigation','document.querySelector(".app").classList.contains("sidebar-collapsed")');
  await click('#toggleSidebar');
  await click('[data-add-status="done"]');
  await check('Column add task presets status','document.querySelector("#taskDialog").open && document.querySelector("#taskForm [name=status]").value==="done"');
  await click('[data-close="taskDialog"]');
  await change('sort','priority');
  await check('Priority sorting within column','document.querySelector(".column[data-status=\\"todo\\"] .card").dataset.taskId==="26"');
  await change('sort','default');
  await change('priorityFilter','High');
  await check('Priority filter limits cards','document.querySelectorAll(".card").length===3');
  await change('priorityFilter','');
  for (const width of [1280, 390, 360]) {
    await setSize(width, 900);
    for (const theme of ['light','dark']) {
      await change('theme',theme);
      await check(width+'px '+theme+' board no horizontal overflow',noOverflow);
      await check(width+'px '+theme+' visible cards', '[...document.querySelectorAll(".card")].some(x=>x.getClientRects().length>0)');
      await screen(width+'-'+theme+'-board');
      await click('#newTask');
      await check(width+'px '+theme+' task dialog fits', 'document.querySelector("#taskDialog").open && document.querySelector("#taskDialog").scrollWidth<=document.querySelector("#taskDialog").clientWidth+1');
      if(width===390) await screen(width+'-'+theme+'-task');
      await click('[data-close="taskDialog"]');
    }
    if(width<768) {
      await click('.mobile-nav summary');
      await check(width+'px mobile navigation', 'document.querySelector(".mobile-nav").open && document.querySelector(".mobile-nav nav").getClientRects().length>0');
      await click('.mobile-nav summary');
    }
    await change('mobileStatus','in_progress');
    await click('[data-task-id="24"]');
    await check(width+'px detail visible and no overflow', '!document.querySelector("#detail").hidden && '+noOverflow);
    if(width<768) await check(width+'px full-screen detail isolates background', 'document.querySelector("#detail").getBoundingClientRect().height===innerHeight && document.querySelector("#boardRegion").inert');
    await screen(width+'-dark-detail');
    await click('#openBranch');
    await check(width+'px branch dialog fits', 'document.querySelector("#branchDialog").open && document.querySelector("#branchDialog").getBoundingClientRect().width <= innerWidth + 1');
    await screen(width+'-dark-branch');
    await change('theme','light');
    await check(width+'px light branch dialog fits', 'document.querySelector("#branchDialog").open && document.querySelector("#branchDialog").scrollWidth<=document.querySelector("#branchDialog").clientWidth+1');
    if(width===390) await screen(width+'-light-branch');
    await change('theme','dark');
    await click('[data-close="branchDialog"]');
    await click('#closeDetail');
    await check(width+'px close detail returns focus','document.activeElement.dataset.taskId==="24"');
    await check(width+'px close detail restores board access','!document.querySelector("#boardRegion").inert');
    await change('mobileStatus','todo');
  }
  await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:'dark'}]});
  await change('theme','system');
  await check('System dark','getComputedStyle(document.documentElement).colorScheme==="dark"');
  await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:'light'}]});
  await check('System light','getComputedStyle(document.documentElement).colorScheme==="light"');
  await setSize(390,900);
  await change('theme','dark');
  await click('.preview-control summary');
  await click('#openInvite');
  await check('Mobile invitation modal fits viewport','document.querySelector("#inviteDialog").open && document.querySelector("#inviteDialog").scrollWidth<=document.querySelector("#inviteDialog").clientWidth+1');
  await screen('390-dark-invite');
  await evaluate('document.querySelector("#inviteForm input[name=username]").value="sample-user";true');
  await click('#inviteForm button.primary');
  await check('Invitation requires repository selection','document.querySelector("#inviteDialog").open && document.querySelector("#inviteError").textContent.includes("Select at least one")');
  await click('#inviteForm input[type=checkbox]');
  await evaluate('(()=>{const form=document.querySelector("#inviteForm");const first=form.elements["permission-codeend-studio/api-service"];first.value="push";form.querySelectorAll("input[name=repositories]")[1].click();return true;})()');
  await check('Each invitation repository has independent selected permission','document.querySelector("#inviteForm").elements["permission-codeend-studio/api-service"].value==="push" && document.querySelector("#inviteForm").elements["permission-codeend-studio/web-app"].value==="pull"');
  await check('Repository validation message clears after correction','document.querySelector("#inviteError").textContent===""');
  await screen('390-dark-invite');
  await click('#inviteForm button.primary');
  await check('Invitation is simulated, includes requested permissions and remains pending','!document.querySelector("#inviteDialog").open && document.querySelector("#inviteMessage").textContent.includes("api-service: Write (push), web-app: Read (pull)") && document.querySelector("#inviteMessage").textContent.includes("pending (simulated)")');
  await change('theme','light');
  await setSize(1280,900);
  await click('#openInvite');
  await screen('1280-light-invite');
  await click('#inviteForm input[type=checkbox]');
  await click('[data-close="inviteDialog"]');
  await check('Dirty invite checks preserve unsaved repository selection','document.querySelector("#inviteDialog").open && document.querySelector("#inviteForm input[type=checkbox]").checked');
  acceptDialog=true;
  await click('[data-close="inviteDialog"]');
  await check('Invite discard closes dialog','!document.querySelector("#inviteDialog").open');
  acceptDialog=false;
  await click('.preview-control summary');
  await click('#newTask');
  await evaluate('document.querySelector("#taskForm [name=title]").value="Unsaved input";true');
  await click('[data-close="taskDialog"]');
  await check('Cancel keeps dirty task when discard declined','document.querySelector("#taskDialog").open && document.querySelector("#taskForm [name=title]").value==="Unsaved input"');
  acceptDialog = true;
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
  await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
  await check('Escape confirms dirty task discard','!document.querySelector("#taskDialog").open');
  assert(dialogs>=2);
  await click('#newTask');
  await evaluate('document.querySelector("#taskForm [name=title]").value="Long task "+ "x".repeat(145);true');
  await screen('1280-light-task');
  await click('#taskForm button.primary');
  await check('Task saved','document.querySelectorAll(".card").length===9');
  await click('[data-task-id="30"]');
  await check('Long title detail wraps without horizontal overflow','document.querySelector("#detail").scrollWidth<=document.querySelector("#detail").clientWidth+1');
  await click('#closeDetail');
  await click('[data-task-id="24"]');
  await click('#editTask');
  await evaluate('document.querySelector("#taskForm [name=title]").value="Renamed OAuth task";true');
  await click('#taskForm button.primary');
  await check('Edit save restores focus and updates title','document.activeElement.id==="editTask" && document.querySelector("#detail h2").textContent==="Renamed OAuth task"');
  await click('#openBranch');
  await click('#generate');
  await check('Sample name populated','document.querySelector("#branchName").value.startsWith("feature/024-")');
  await click('#branchForm button.primary');
  await check('Explicit confirmation shown','document.querySelector("#confirmDialog").open');
  await click('[data-close="confirmDialog"]');
  await check('Cancel branch confirmation preserves name','document.querySelector("#branchDialog").open && document.querySelector("#branchName").value.startsWith("feature/024-") && document.activeElement.id==="branchName"');
  await click('#branchForm button.primary');
  await click('#confirmForm button.primary');
  await check('Fake branch outcome shown','document.querySelector("#detail .branchbox").textContent.includes("Created · simulated")');
  await click('#closeDetail');
  await click('#listView');
  await check('List mode selected','document.querySelector("#listView").getAttribute("aria-pressed")==="true"');
  await click('#boardView');
  await change('search','no matches');
  await check('Search empty result','document.querySelectorAll(".card").length===0');
  await change('search','');
  for(const state of ['loading','empty','error']) {
    await change('state',state);
    await check(state+' state', 'document.querySelector("#boardMessage").textContent.length>0 && document.querySelectorAll(".card").length===0');
  }
  await click('#retry');
  await check('Error retry restores board','document.querySelectorAll(".card").length===9');
  // At 200% page zoom the CSS viewport is half the physical viewport.
  for (const [width,height] of [[640,450],[195,450],[180,450]]) {
    await setSize(width,height,2);
    await check(width*2+'px at 200% effective zoom board no overflow',noOverflow);
    await click('#newTask');
    await check(width*2+'px at 200% effective zoom form no overflow','document.querySelector("#taskDialog").scrollWidth <= document.querySelector("#taskDialog").clientWidth+1');
    await click('[data-close="taskDialog"]');
  }
  // Double computed font sizes independently of the viewport to exercise text-only zoom.
  await evaluate(`(()=>{const nodes=[...document.body.querySelectorAll('*')];const sizes=nodes.map(node=>parseFloat(getComputedStyle(node).fontSize));nodes.forEach((node,i)=>node.style.fontSize=sizes[i]*2+'px');return true;})()`);
  for (const width of [1280,390,360]) {
    await setSize(width,900);
    await check(width+'px 200% text size board no overflow',noOverflow);
    await click('#newTask');
    await check(width+'px 200% text size form no overflow','document.querySelector("#taskDialog").scrollWidth<=document.querySelector("#taskDialog").clientWidth+1');
    await click('[data-close="taskDialog"]');
  }
  assert.deepEqual(exceptions,[],'runtime exceptions');
  console.log('PASS no JavaScript exceptions');
} finally {
  if (ws) ws.close();
  browser.kill();
}

