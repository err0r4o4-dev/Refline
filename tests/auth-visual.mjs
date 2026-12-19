import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { randomBytes } from 'node:crypto';
import { mkdtemp,readFile,writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join,resolve } from 'node:path';

const chrome=process.argv[2];
assert(chrome,'Provide local Chrome path');
const origin='http://127.0.0.1:3100';
const token=randomBytes(32).toString('base64url');
const csrf=randomBytes(32).toString('base64url');
const profile={user:{id:'019abc00-0000-7000-8000-000000000001',github_id:'123',username:'Title',avatar_url:null},csrf_token:csrf,theme:'system'};
const items=[];
const fixture=createServer(async (req,res)=>{
  const reply=(status,data)=>{res.writeHead(status,{'Content-Type':'application/json','Cache-Control':'private, no-store'});res.end(JSON.stringify(data));};
  if (!req.headers.cookie?.split(';').some(cookie=>cookie.trim()===`refline_session=${token}`)) return reply(401,{code:'authentication_required',message:'Authentication required',request_id:'fixture'});
  const path=new URL(req.url,'http://localhost').pathname;
  if (req.method==='GET' && path==='/api/v1/me') return reply(200,profile);
  if (req.method==='GET' && path==='/api/v1/workspaces') return reply(200,{items,next_cursor:null});
  if (req.method==='GET' && path===`/api/v1/workspaces/${items[0]?.id}`) return reply(200,items[0]);
  if (req.headers.origin!==origin || req.headers['x-csrf-token']!==csrf) return reply(403,{message:'Invalid CSRF'});
  let body='';for await(const chunk of req)body+=chunk;
  const input=JSON.parse(body||'{}');
  if (req.method==='POST' && path==='/api/v1/workspaces') {const item={...input,id:'019abc00-0000-7000-8000-000000000002',role:'owner',branch_template:'{type}/{task_number}-{slug}',created_at:'2026-12-20T00:00:00Z'};items.push(item);return reply(201,item);}
  if (req.method==='PATCH' && path==='/api/v1/me') {profile.theme=input.theme;return reply(200,profile);}
  return reply(404,{message:'Not found'});
});
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const output=await mkdtemp(join(tmpdir(),'refline-auth-visual-'));
let next,browser,socket;
let id=0;
const requests=new Map();
const send=(method,params={})=>new Promise((resolve,reject)=>{const requestId=++id;requests.set(requestId,{resolve,reject});socket.send(JSON.stringify({id:requestId,method,params}));});
const evaluate=async expression=>{const result=await send('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});assert(!result.exceptionDetails,'Browser evaluation failed');return result.result.value;};
const waitFor=async expression=>{for(let i=0;i<100;i++){if(await evaluate(expression))return;await delay(100);}throw Error('Browser condition timed out: '+expression);};
const screenshot=async name=>{const image=await send('Page.captureScreenshot',{format:'png'});await writeFile(join(output,name+'.png'),Buffer.from(image.data,'base64'));};
const size=async width=>{await send('Emulation.setDeviceMetricsOverride',{width,height:800,deviceScaleFactor:1,mobile:false});await evaluate('new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))');};
const deadline=setTimeout(()=>{next?.kill();browser?.kill();fixture.close();process.exit(1);},180000);
try {
  await new Promise((done,fail)=>{fixture.once('error',fail);fixture.listen(8100,'127.0.0.1',done);});
  next=spawn(process.execPath,['node_modules/next/dist/bin/next','start','--hostname','127.0.0.1','--port','3100'],{cwd:resolve('frontend'),env:{...process.env,APP_ORIGIN:origin,API_INTERNAL_URL:'http://127.0.0.1:8100',NEXT_TELEMETRY_DISABLED:'1'},windowsHide:true,stdio:'ignore'});
  for(let i=0;i<100;i++){try{if((await fetch(origin+'/login')).ok)break;}catch{}if(next.exitCode!==null)throw Error('Next exited');await delay(200);}
  browser=spawn(chrome,['--headless','--disable-background-networking','--disable-extensions','--no-first-run','--remote-debugging-port=0','--remote-debugging-address=127.0.0.1',`--user-data-dir=${output}`,'about:blank'],{windowsHide:true,stdio:'ignore'});
  let port;for(let i=0;i<100&&!port;i++){try{port=Number((await readFile(join(output,'DevToolsActivePort'),'utf8')).split('\n')[0]);}catch{await delay(100);}}
  assert(port,'Chrome did not start');const tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json();socket=new WebSocket(tabs.find(tab=>tab.type==='page').webSocketDebuggerUrl);
  await new Promise((done,fail)=>{socket.onopen=done;socket.onerror=fail;});socket.onmessage=event=>{const msg=JSON.parse(event.data);const entry=requests.get(msg.id);if(!entry)return;requests.delete(msg.id);msg.error?entry.reject(Error(msg.error.message)):entry.resolve(msg.result);};
  await send('Page.enable');await send('Runtime.enable');await send('Network.enable');
  await send('Page.navigate',{url:origin+'/workspaces'});await waitFor('location.pathname==="/login" && !!document.querySelector("#login-title")');
  for(const width of [1280,390,360]){await size(width);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));await screenshot(`login-${width}`);}
  for(const code of ['oauth_denied','oauth_expired','oauth_failed']){await send('Page.navigate',{url:`${origin}/login?error=${code}`});await waitFor(`location.search==="?error=${code}" && !!document.querySelector('.form-error[role=alert]')`);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));}
  await screenshot('login-error-360');
  console.log('PASS login error messages at narrow width');
  console.log('PASS unauthenticated protected route and login desktop/mobile');
  await send('Network.setCookie',{name:'refline_session',value:token,url:origin,httpOnly:true,sameSite:'Lax'});
  await send('Page.navigate',{url:origin+'/workspaces'});await waitFor('document.body.innerText.includes("No workspaces yet")');
  for(const theme of ['light','dark']){await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:theme}]});await waitFor(`getComputedStyle(document.documentElement).colorScheme===${JSON.stringify(theme)}`);for(const width of [1280,390,360]){await size(width);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));await screenshot(`workspaces-${width}-${theme}`);}}
  console.log('PASS workspace empty state light/dark system and responsive widths');
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="New workspace").click();true');await waitFor('document.querySelector("dialog").open');
  assert(await evaluate('document.activeElement.id==="workspace-name"'));await screenshot('create-mobile');
  for(let i=0;i<6;i++){await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});assert(await evaluate('document.querySelector("dialog").contains(document.activeElement) || document.activeElement===document.body'));}
  assert(await evaluate('!document.querySelector(".workspace-header").contains(document.activeElement)'));
  console.log('PASS modal keyboard navigation stays away from background controls');
  await evaluate('document.querySelector("dialog button[type=submit]").click();true');await waitFor('document.body.innerText.includes("Enter a workspace name")');
  for(const [selector,value] of [['#workspace-name','CodeEnd Studio'],['#workspace-slug','codeend-studio']]){await evaluate(`document.querySelector(${JSON.stringify(selector)}).focus();true`);await send('Input.insertText',{text:value});}
  await evaluate('document.querySelector("dialog button[type=submit]").click();true');await waitFor('document.body.innerText.includes("CodeEnd Studio") && !document.querySelector("dialog").open');
  assert.equal(items.length,1);assert(await evaluate('document.activeElement.textContent==="New workspace"'));console.log('PASS modal validation, authenticated create via same-origin proxy, focus return');
  await evaluate(`(()=>{const theme=document.querySelector('select[aria-label="Theme"]');theme.value='light';theme.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);await waitFor('getComputedStyle(document.documentElement).colorScheme==="light"');assert.equal(profile.theme,'light');console.log('PASS explicit theme preference persisted');
  await evaluate(`(()=>{document.querySelector('.workspace-card h2').textContent='Workspace '+ 'รายละเอียดภาษาไทย'.repeat(5);document.documentElement.style.zoom='2';return true})()`);
  const overflow=await evaluate(`({width:innerWidth,scroll:document.documentElement.scrollWidth,elements:[...document.querySelectorAll('main *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1).map(e=>({tag:e.tagName,className:e.className,right:e.getBoundingClientRect().right}))})`);
  assert(overflow.scroll<=overflow.width+1,JSON.stringify(overflow));console.log('PASS 200% CSS zoom narrow width');
  console.log(`Screenshots: ${output}`);
} finally {clearTimeout(deadline);socket?.close();browser?.kill();next?.kill();fixture.close();}
