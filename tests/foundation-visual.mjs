import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtemp, readFile, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const chrome = process.argv[2];
assert(chrome, 'Provide the path to a local Chrome executable');
const profile = await mkdtemp(join(tmpdir(), 'refline-foundation-browser-'));
const browser = spawn(chrome, [
  '--headless', '--disable-background-networking', '--disable-extensions',
  '--no-first-run', '--remote-debugging-port=0', '--remote-debugging-address=127.0.0.1',
  `--user-data-dir=${profile}`, 'about:blank',
], { windowsHide: true, stdio: 'ignore' });
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const deadline = setTimeout(() => { browser.kill(); process.exit(1); }, 120000);
let socket;
let id = 0;
const requests = new Map();
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const requestId = ++id;
  requests.set(requestId, { resolve, reject });
  socket.send(JSON.stringify({ id: requestId, method, params }));
});
const evaluate = async expression => {
  const result = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  assert(!result.exceptionDetails, 'Browser evaluation failed');
  return result.result.value;
};

try {
  let port;
  for (let attempt = 0; attempt < 100 && !port; attempt++) {
    try { port = Number((await readFile(join(profile, 'DevToolsActivePort'), 'utf8')).split('\n')[0]); }
    catch { await delay(100); }
  }
  assert(port, 'Chrome did not start');
  const tabs = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  socket = new WebSocket(tabs.find(tab => tab.type === 'page').webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = reject; });
  socket.onmessage = event => {
    const response = JSON.parse(event.data);
    const request = requests.get(response.id);
    if (!request) return;
    requests.delete(response.id);
    if (response.error) request.reject(Error(response.error.message));
    else request.resolve(response.result);
  };
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Page.navigate', { url: 'http://127.0.0.1:3100/' });
  for (let attempt = 0; attempt < 100; attempt++) {
    if (await evaluate('document.readyState === "complete" && !!document.querySelector(".foundation-panel") && document.fonts.size >= 5')) break;
    await delay(100);
  }
  assert(await evaluate('!!document.querySelector(".foundation-panel")'), 'Foundation page did not render');
  const fontGroups = await evaluate(`Promise.all([document.fonts.load('400 16px Inter','Refline'),document.fonts.load('400 16px "IBM Plex Sans Thai"','งานภาษาไทย')]).then(groups=>groups.map(group=>group.map(font=>({family:font.family,status:font.status}))))`);
  assert(fontGroups.every(group=>group.length>0&&group.every(font=>font.status==='loaded')), `Requested fonts: ${JSON.stringify(fontGroups)}`);
  console.log('PASS local Inter and IBM Plex Sans Thai');
  for (const theme of ['light', 'dark']) {
    await send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: theme }] });
    for (const width of [1280, 390, 360]) {
      await send('Emulation.setDeviceMetricsOverride', { width, height: 800, deviceScaleFactor: 1, mobile: false });
      await evaluate('new Promise(resolve => requestAnimationFrame(()=>requestAnimationFrame(resolve)))');
      assert.equal(await evaluate('getComputedStyle(document.documentElement).colorScheme'), theme);
      assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1 && [...document.querySelectorAll(".foundation-links a")].every(a=>a.getBoundingClientRect().height>=44)'));
      const shot = await send('Page.captureScreenshot', { format: 'png' });
      await writeFile(join(profile, `${width}-${theme}.png`), Buffer.from(shot.data, 'base64'));
      console.log(`PASS ${width}px ${theme} system preference, no overflow, touch targets`);
    }
  }
  await evaluate(`(()=>{document.documentElement.style.zoom='2';document.querySelector('.foundation-description').textContent='Developer workspace foundation with longer text and ภาษาไทย';return true})()`);
  assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
  console.log('PASS 200% CSS zoom and long text at 360px');
  await evaluate(`(()=>{document.documentElement.style.zoom='';document.activeElement.blur();return true})()`);
  for (let attempt = 0; attempt < 5; attempt++) {
    await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9 });
    await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9 });
    if (await evaluate('document.activeElement.matches(".foundation-links a")')) break;
  }
  const focus = await evaluate('({tag:document.activeElement.tagName,visible:document.activeElement.matches(":focus-visible"),outline:getComputedStyle(document.activeElement).outlineStyle,link:document.activeElement.matches(".foundation-links a")})');
  assert(focus.link && focus.visible && focus.outline !== 'none', JSON.stringify(focus));
  console.log('PASS keyboard focus visibility');
  console.log(`Screenshots: ${profile}`);
} finally {
  clearTimeout(deadline);
  socket?.close();
  browser.kill();
}
