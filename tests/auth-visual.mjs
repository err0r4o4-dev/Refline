import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { randomBytes } from 'node:crypto';
import { mkdtemp,readFile,writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join,resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

const chrome=process.argv[2];
assert(chrome,'Provide local Chrome path');
const frontendPort=Number(process.env.REFLINE_VISUAL_FRONTEND_PORT??3100);
const apiPort=Number(process.env.REFLINE_VISUAL_API_PORT??8100);
const origin=`http://127.0.0.1:${frontendPort}`;
const token=randomBytes(32).toString('base64url');
const csrf=randomBytes(32).toString('base64url');
const profile={user:{id:'019abc00-0000-7000-8000-000000000001',github_id:'123',username:'Title',avatar_url:null},csrf_token:csrf,theme:'system'};
const items=[];
const repositories=[];
const invitations=[];
const activity=[];
const tasks=[];
const operations=[];
const branchKeys=new Map();
let taskRequests=0,taskConflict=false,tasksIncomplete=false,branchRequests=0,mergeReads=0;
let overviewBranches,overviewTasks,overviewActivity,overviewMembers,overviewRemote;
let profileUnavailable=false,workspacesExpired=false;
let availableRequests=0, remoteBranchRequests=0, invitationKey;
const candidate={github_repo_id:'42',github_installation_id:'12',owner_name:'refline-fixture',repo_name:'long-repository-name-for-responsive-layout-verification',default_branch:'main',html_url:'https://github.com/refline-fixture/example'};
const fixture=createServer(async (req,res)=>{
  const reply=(status,data)=>{res.writeHead(status,{'Content-Type':'application/json','Cache-Control':'private, no-store'});res.end(JSON.stringify(data));};
  if (!req.headers.cookie?.split(';').some(cookie=>cookie.trim()===`refline_session=${token}`)) return reply(401,{code:'authentication_required',message:'Authentication required',request_id:'fixture'});
  const path=new URL(req.url,'http://localhost').pathname;
  if (req.method==='GET' && path==='/api/v1/me') return profileUnavailable?reply(503,{message:'Unavailable'}):reply(200,profile);
  if (req.method==='GET' && path==='/api/v1/workspaces') return workspacesExpired?reply(401,{message:'Authentication required'}):reply(200,{items,next_cursor:null});
  if (req.method==='GET' && path==='/api/v1/workspaces/github/repositories') return reply(200,{items:[candidate],next_cursor:null});
  if (req.method==='GET' && path==='/api/v1/workspaces/github/installation-url') return reply(200,{url:'https://github.com/apps/refline-fixture/installations/new'});
  if (req.method==='GET' && path===`/api/v1/workspaces/${items[0]?.id}`) return reply(200,items[0]);
  if (req.method==='GET' && path==='/api/v1/invitations') return reply(200,{items:[],next_cursor:null});
  const workspacePath=`/api/v1/workspaces/${items[0]?.id}`;
  if (req.method==='GET' && path===`${workspacePath}/repositories`) return reply(200,{items:repositories,next_cursor:null});
  if (req.method==='GET' && path===`${workspacePath}/repositories/available`) {
    if(availableRequests++===0){await new Promise(resolve=>setTimeout(resolve,350));return reply(502,{message:'GitHub is unavailable. Try again later'});}
    return reply(200,{items:repositories.length?[]:[candidate],next_cursor:null});
  }
  if (req.method==='GET' && path===`${workspacePath}/github/installation-url`) return reply(200,{url:'https://github.com/apps/refline-fixture/installations/new'});
  if (req.method==='GET' && path===`${workspacePath}/members`) return reply(200,{items:overviewMembers??[{workspace_id:items[0].id,role:'owner',user:profile.user,joined_at:'2026-12-20T00:00:00Z'}],next_cursor:null});
  if (req.method==='GET' && path===`${workspacePath}/invitations`) return reply(200,{items:invitations,next_cursor:null});
  if (req.method==='GET' && path===`${workspacePath}/activity`) return reply(200,{items:overviewActivity??activity,next_cursor:null});
  if (req.method==='GET' && path===`${workspacePath}/notifications`) return reply(200,{items:[{provider:'discord',enabled:false,events:[],disabled_reason:'gone'}]});
  if(req.method==='GET' && path===`${workspacePath}/branches`)return reply(200,{items:overviewBranches??operations,next_cursor:null});
  if(req.method==='GET' && path===`/api/v1/tasks/${tasks[0]?.id}/branches`)return reply(200,{items:operations,next_cursor:null});
  if(req.method==='GET' && /^\/api\/v1\/branches\/[^/]+\/merge$/.test(path)){
    const branch=operations.find(item=>path.includes(item.id));mergeReads++;
    if(branch)return reply(200,{branch,action:null,head_sha:'0123456789abcdef0123456789abcdef01234567',mergeability:'none',methods:[],checks:null,changes:{commits:[{sha:'0123456789abcdef0123456789abcdef01234567',title:'Add sign-in',author:'Title'}],files:[{path:'src/'+'long-'.repeat(20)+'name.ts',status:'added',additions:120,deletions:4},{path:'src/login.ts',status:'modified',additions:3,deletions:9}],total_commits:1,total_files:2,files_truncated:false}});
  }
  if(req.method==='GET' && path.startsWith('/api/v1/branches/')){const operation=operations.find(item=>path.endsWith(item.id));if(operation)return reply(200,operation);}
  if (req.method==='GET' && path===`/api/v1/repositories/${repositories[0]?.id}/remote-branches`) {
    if(overviewRemote){
      const query=new URL(req.url,'http://localhost').searchParams;
      const match=query.get('q');
      if(match)return reply(200,{items:overviewRemote.filter(branch=>branch.name.includes(match)),next_cursor:null});
      const next=query.get('cursor');
      return reply(200,{items:next?overviewRemote.slice(3):overviewRemote.slice(0,3),next_cursor:next?null:'next'});
    }
    if(remoteBranchRequests++===0){await new Promise(resolve=>setTimeout(resolve,350));return reply(502,{message:'Base branches unavailable'});}
    return reply(200,{items:[{name:'main',sha:'1234567890abcdef',protected:true},{name:'feature/001-'+'long-'.repeat(20)+'slug',sha:'abcdef1234567890',protected:false}],next_cursor:null});
  }
  if (req.method==='GET' && path===`${workspacePath}/tasks`) {
    if(overviewTasks)return reply(200,{items:overviewTasks,next_cursor:null});
    if(taskRequests++===0){await new Promise(resolve=>setTimeout(resolve,350));return reply(502,{message:'Tasks unavailable'});}
    const query=new URL(req.url,'http://localhost').searchParams;
    const shown=tasks.filter(task=>!task.archived_at&&(!query.get('repository_id')||task.repository_id===query.get('repository_id'))&&(!query.get('q')||task.title.toLowerCase().includes(query.get('q').toLowerCase()))&&(!query.get('assigned_to_me')||task.assignee_ids.includes(profile.user.id)));
    return reply(200,{items:shown,next_cursor:null,incomplete:tasksIncomplete});
  }
  if (req.headers.origin!==origin || req.headers['x-csrf-token']!==csrf) return reply(403,{message:'Invalid CSRF'});
  let body='';for await(const chunk of req)body+=chunk;
  const input=JSON.parse(body||'{}');
  if (req.method==='POST' && path==='/api/v1/workspaces') {const item={...input,id:'019abc00-0000-7000-8000-000000000002',role:'owner',branch_template:'{type}/{task_number}-{slug}',created_at:'2026-12-20T00:00:00Z'};items.push(item);return reply(201,item);}
  if (req.method==='POST' && path===`${workspacePath}/repositories`) {
    assert.equal(input.github_repo_id,candidate.github_repo_id);assert.equal(input.github_installation_id,candidate.github_installation_id);
    const item={...candidate,id:'019abc00-0000-7000-8000-000000000003',workspace_id:items[0].id,state:'active'};
    repositories.push(item);
    activity.push({id:'019abc00-0000-7000-8000-000000000004',workspace_id:items[0].id,actor_id:profile.user.id,action:'repository.connected',resource_type:'repository',resource_id:item.id,outcome:'success',metadata:{repository:`${item.owner_name}/${item.repo_name}`},created_at:'2026-12-20T00:00:00Z'});
    return reply(201,item);
  }
  if (req.method==='POST' && path===`${workspacePath}/invitations`) {
    assert(req.headers['idempotency-key']);assert.equal(input.repositories[0].permission,'pull');
    if(invitationKey){assert.equal(req.headers['idempotency-key'],invitationKey);invitations[0].repositories[0].state='granted';return reply(201,invitations[0]);}
    invitationKey=req.headers['idempotency-key'];
    const item={id:'019abc00-0000-7000-8000-000000000005',workspace_id:items[0].id,github_username:input.github_username,role:input.role,status:'pending',repositories:input.repositories.map(item=>({repository_id:item.repository_id,requested_permission:item.permission,state:'pending'})),created_at:'2026-12-20T00:00:00Z',expires_at:'2026-12-27T00:00:00Z'};
    invitations.push(item);return reply(201,item);
  }
  if (req.method==='PATCH' && path==='/api/v1/me') {profile.theme=input.theme;return reply(200,profile);}
  if(req.method==='POST'&&path===`${workspacePath}/tasks`){const item={...input,repository_state:'active',id:'019abc00-0000-7000-8000-000000000011',workspace_id:items[0].id,display_id:'REF-001',task_number:1,position:'1024',version:1,created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',archived_at:null};tasks.push(item);return reply(201,item);}
  if(req.method==='POST'&&path===`/api/v1/tasks/${tasks[0]?.id}/branch-suggestions`){
    assert.equal(input.repository_id,repositories[0].id);assert.equal(input.base_branch,'main');
    await new Promise(resolve=>setTimeout(resolve,350));
    if(branchRequests++===0)return reply(502,{message:'AI unavailable. Enter a branch name manually.'});
    return reply(201,{id:'019abc00-0000-7000-8000-000000000012',task_id:tasks[0].id,repository_id:input.repository_id,base_branch:input.base_branch,branch_name:'feature/001-'+ 'long-'.repeat(20)+'slug',model:'LLM-Model',created_at:'2026-12-20T00:00:00Z'});
  }
  if(req.method==='POST'&&path===`/api/v1/tasks/${tasks[0]?.id}/branches`){
    const key=req.headers['idempotency-key'];assert(key);assert.equal(input.repository_id,repositories[0].id);assert.equal(input.base_branch,'main');
    if(branchKeys.has(key))return reply(202,branchKeys.get(key));
    const created=operations.length>0;
    const item={...input,id:`019abc00-0000-7000-8000-00000000002${operations.length}`,workspace_id:items[0].id,task_id:tasks[0].id,base_sha:'0123456789abcdef0123456789abcdef01234567',status:created?'created':'unknown',remote_sha:created?'0123456789abcdef0123456789abcdef01234567':null,html_url:created?`https://github.com/refline-fixture/example/tree/${input.branch_name}`:null,error_code:created?null:'github_outcome_unknown',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z'};
    operations.push(item);branchKeys.set(key,item);await new Promise(resolve=>setTimeout(resolve,350));return reply(created?201:202,item);
  }
  if(req.method==='PATCH'&&path===`/api/v1/tasks/${tasks[0]?.id}`){
    const task=tasks[0];assert.equal(input.version,task.version);
    if(taskConflict){taskConflict=false;task.version++;return reply(409,{message:'Task changed. Refresh and try again'});}
    if(task.repository_state!=='active')assert.deepEqual(Object.keys(input).sort(),['repository_id','version']);
    Object.assign(task,input,{version:task.version+1,...(input.repository_id?{repository_state:'active'}:{})});return reply(200,task);
  }
  if(req.method==='DELETE'&&path===`/api/v1/tasks/${tasks[0]?.id}`){tasks[0].archived_at='2026-12-20T00:00:00Z';res.writeHead(204);return res.end();}
  return reply(404,{message:'Not found'});
});
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const output=await mkdtemp(join(tmpdir(),'refline-auth-visual-'));
let next,browser,socket;
let id=0;
const requests=new Map();
const receive=message=>{const entry=requests.get(message.id);if(!entry)return;requests.delete(message.id);message.error?entry.reject(Error(message.error.message)):entry.resolve(message.result);};
const send=(method,params={})=>new Promise((resolve,reject)=>{
  const requestId=++id;
  const timeout=setTimeout(()=>{requests.delete(requestId);reject(Error(`Browser command timed out: ${method}`));},10000);
  requests.set(requestId,{resolve:value=>{clearTimeout(timeout);resolve(value);},reject:error=>{clearTimeout(timeout);reject(error);}});
  socket.send(JSON.stringify({id:requestId,method,params}));
});
const evaluate=async expression=>{const result=await send('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});assert(!result.exceptionDetails,'Browser evaluation failed');return result.result.value;};
const waitFor=async expression=>{for(let i=0;i<100;i++){if(await evaluate(`Boolean(${expression})`))return;await delay(100);}throw Error('Browser condition timed out: '+expression);};
// The UI applies a preference before the API stores it, so wait on the fixture itself.
const persisted=async theme=>{for(let i=0;i<100&&profile.theme!==theme;i++)await delay(100);assert.equal(profile.theme,theme);};
const screenshot=async name=>{const image=await send('Page.captureScreenshot',{format:'png'});await writeFile(join(output,name+'.png'),Buffer.from(image.data,'base64'));};
const size=async width=>{await send('Emulation.setDeviceMetricsOverride',{width,height:800,deviceScaleFactor:1,mobile:false});await send('Emulation.setTouchEmulationEnabled',{enabled:width<=390,maxTouchPoints:1});await evaluate('new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))');};
function overviewLayout(selectors){
  return `(()=>{
    const [flow,map,axis,row,scope,lower]=${JSON.stringify(selectors)}.map(selector=>document.querySelector(selector));
    const css=(element,pseudo)=>getComputedStyle(element,pseudo);
    return {
      flow:css(flow.querySelector('a'),'::before').height,
      mapBorder:css(map).borderTopWidth,
      axis:css(axis).display,
      rowHeight:Math.round(row.getBoundingClientRect().height),
      scopeBorder:css(scope).borderTopWidth,
      lowerColumns:css(lower).gridTemplateColumns.split(' ').length,
    };
  })()`;
}
// Every workspace page starts its heading at the same distance from the edges.
const checkPageEdges=async (name,width)=>{
  const edges=await evaluate(`(()=>{const main=document.querySelector('.hub-main'),heading=document.querySelector('.workspace-heading').getBoundingClientRect(),area=main.getBoundingClientRect();return [heading.left-area.left,area.left+main.clientWidth-heading.right,heading.top-document.querySelector('.topbar').getBoundingClientRect().bottom].map(Math.round)})()`);
  // Mirrors --page-edge-x (sides) and --page-edge (top) in globals.css.
  const [side,top]=width<768?[16,16]:[36,28];
  assert.deepEqual(edges,[side,side,top],`${name} page edges at ${width}`);
};
const checkDialogSizes=async name=>{
  assert(await evaluate('getComputedStyle(document.body).overflowY==="hidden"'));
  for(const theme of ['light','dark']){
    await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:theme}]});
    await waitFor(`getComputedStyle(document.documentElement).colorScheme===${JSON.stringify(theme)}`);
    for(const width of [1280,390,360]){await size(width);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1 && document.querySelector("dialog").scrollWidth<=document.querySelector("dialog").clientWidth+1'));await screenshot(`${name}-${width}-${theme}`);}
  }
  await evaluate('document.documentElement.style.zoom="2";true');
  const zoomed=await evaluate(`(()=>{const dialog=document.querySelector('dialog');return {width:innerWidth,scroll:document.documentElement.scrollWidth,dialogWidth:dialog.clientWidth,dialogScroll:dialog.scrollWidth,overflow:[...dialog.querySelectorAll('*')].filter(item=>item.scrollWidth>item.clientWidth+1).map(item=>({tag:item.tagName,className:item.className,width:item.clientWidth,scroll:item.scrollWidth}))}})()`);
  assert(zoomed.scroll<=zoomed.width+1 && zoomed.dialogScroll<=zoomed.dialogWidth+1,JSON.stringify(zoomed));
  await screenshot(`${name}-zoom-360`);
  await evaluate('document.documentElement.style.zoom="1";true');
};
const deadline=setTimeout(()=>{next?.kill();browser?.kill();fixture.close();process.exit(1);},180000);
try {
  await new Promise((done,fail)=>{fixture.once('error',fail);fixture.listen(apiPort,'127.0.0.1',done);});
  next=spawn(process.execPath,['node_modules/next/dist/bin/next','start','--hostname','127.0.0.1','--port',String(frontendPort)],{cwd:resolve('frontend'),env:{...process.env,APP_ORIGIN:origin,API_INTERNAL_URL:`http://127.0.0.1:${apiPort}`,NEXT_TELEMETRY_DISABLED:'1'},windowsHide:true,stdio:'ignore'});
  let ready=false;
  for(let i=0;i<100&&!ready;i++){try{ready=(await fetch(origin+'/login',{signal:AbortSignal.timeout(1000)})).ok;}catch{}if(next.exitCode!==null)throw Error('Next exited');if(!ready)await delay(200);}
  assert(ready,'Next did not start');
  const browserArgs=['--headless','--disable-background-networking','--disable-extensions','--no-first-run',`--user-data-dir=${output}`,'about:blank'];
  browser=spawn(chrome,[...browserArgs,'--remote-debugging-port=0','--remote-debugging-address=127.0.0.1'],{windowsHide:true,stdio:'ignore'});
  // Chrome can create the port file before writing it, so wait whenever there is no port yet.
  let port;for(let i=0;i<300&&!port;i++){if(browser.exitCode!==null)throw Error(`Browser exited (${browser.exitCode})`);try{port=Number((await readFile(join(output,'DevToolsActivePort'),'utf8')).split('\n')[0]);}catch{}if(!port)await delay(100);}
  assert(port,'Chrome did not start');const tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`,{signal:AbortSignal.timeout(3000)})).json();socket=new WebSocket(tabs.find(tab=>tab.type==='page').webSocketDebuggerUrl);
  await new Promise((done,fail)=>{socket.onopen=done;socket.onerror=fail;});socket.onmessage=event=>receive(JSON.parse(event.data));
  await send('Page.enable');await send('Runtime.enable');await send('Network.enable');
  const reference=pathToFileURL(resolve('docs/mockups/overview-board.html')).href;
  await send('Page.navigate',{url:reference+'#overview'});
  await waitFor('!!document.querySelector("#page-overview .map-row")');
  await evaluate('document.fonts.ready.then(()=>true)');
  const demo=await evaluate('({tasks, events, names, first:from, last:now, day:today})');
  const overviewReference=new Map();
  for(const width of [1280,390,360]){
    await size(width);
    await delay(200);
    overviewReference.set(width,await evaluate(overviewLayout(['#flow','section[aria-labelledby="map-title"]','.map-axis','.map-row','.section-head .segment','.lower'])));
    await screenshot(`reference-overview-${width}`);
  }
  await send('Page.navigate',{url:origin+'/workspaces'});await waitFor('location.pathname==="/login" && !!document.querySelector("#login-title")');
  assert.equal(await evaluate('document.querySelector("#login-title").textContent'),'From task to branch.');
  for(const width of [1280,390,360]){await size(width);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));await screenshot(`login-${width}`);}
  for(const code of ['oauth_denied','oauth_expired','oauth_failed']){await send('Page.navigate',{url:`${origin}/login?error=${code}`});await waitFor(`location.search==="?error=${code}" && !!document.querySelector('.form-error[role=alert]')`);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));}
  await screenshot('login-error-360');
  await send('Network.setCookie',{name:'refline-locale',url:origin,value:'th'});
  await send('Page.reload');
  await waitFor('document.documentElement.lang==="th" && !!document.querySelector(".sign-in-panel [role=alert]")');
  await evaluate('document.documentElement.style.zoom="2";true');
  assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
  await screenshot('login-error-360-th-zoom');
  await send('Network.deleteCookies',{name:'refline-locale',url:origin});
  console.log('PASS login error messages at narrow width');
  console.log('PASS unauthenticated protected route and login desktop/mobile');
  await send('Network.setCookie',{name:'refline_session',value:token,url:origin,httpOnly:true,sameSite:'Lax'});
  await send('Page.navigate',{url:origin+'/workspaces'});await waitFor('document.body.innerText.includes("No workspaces yet")');
  for(const theme of ['light','dark']){
    await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:theme}]});
    await waitFor(`getComputedStyle(document.documentElement).colorScheme===${JSON.stringify(theme)}`);
    for(const width of [1280,390,360]){
      await size(width);
      assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
      assert(await evaluate('(()=>{const controls=[...document.querySelectorAll(".workspace-header-actions button")];return controls.length===3&&controls.every(button=>{const box=button.getBoundingClientRect();return box.width>0&&box.left>=0&&box.right<=innerWidth+1})})()'));
      await screenshot(`workspaces-${width}-${theme}`);
    }
  }
  console.log('PASS workspace empty state light/dark system and responsive widths');
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="New workspace").click();true');await waitFor('document.querySelector("dialog")?.open');
  assert(await evaluate('document.activeElement.id==="workspace-name"'));await screenshot('create-mobile');
  for(let i=0;i<6;i++){await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Tab',code:'Tab',windowsVirtualKeyCode:9});assert(await evaluate('document.querySelector("dialog").contains(document.activeElement) || document.activeElement===document.body'));}
  assert(await evaluate('!document.querySelector(".workspace-header").contains(document.activeElement)'));
  console.log('PASS modal keyboard navigation stays away from background controls');
  await evaluate('document.querySelector("dialog button[type=submit]").click();true');await waitFor('document.body.innerText.includes("Enter a workspace name")');
  await evaluate('document.querySelector("#workspace-name").focus();true');await send('Input.insertText',{text:'CodeEnd Studio'});
  await waitFor('document.querySelector("#workspace-repository option[value=\\"42\\"]")');
  await evaluate('(()=>{const select=document.querySelector("#workspace-repository");select.value="42";select.dispatchEvent(new Event("change",{bubbles:true}));return true})()');
  assert(await evaluate('!document.querySelector("#workspace-slug, #workspace-prefix")'));
  await checkDialogSizes('create');
  await evaluate('document.querySelector("dialog button[type=submit]").click();true');await waitFor('document.body.innerText.includes("CodeEnd Studio") && !document.querySelector("dialog")?.open');
  assert.equal(items.length,1);assert.match(items[0].slug,/^codeend-studio-[a-f0-9]{16}$/);assert.equal(items[0].task_prefix,'CS');assert(await evaluate('document.activeElement.textContent==="New workspace"'));
  for(const width of [1280,390,360]){await size(width);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));await screenshot(`workspaces-list-${width}`);}
  console.log('PASS modal validation, authenticated create via same-origin proxy, focus return');
  await evaluate('document.querySelector(\'.workspace-header-actions button[title="Switch between light and dark"]\').click();true');await waitFor('getComputedStyle(document.documentElement).colorScheme==="light"');await persisted('light');console.log('PASS explicit theme preference persisted');
  await evaluate(`(()=>{document.querySelector('.workspace-card h3 a').textContent='Workspace '+ 'รายละเอียดภาษาไทย'.repeat(5);document.documentElement.style.zoom='2';return true})()`);
  await screenshot('workspaces-zoom-360');
  const overflow=await evaluate(`({width:innerWidth,scroll:document.documentElement.scrollWidth,elements:[...document.querySelectorAll('main *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1).map(e=>({tag:e.tagName,className:e.className,right:e.getBoundingClientRect().right}))})`);
  assert(overflow.scroll<=overflow.width+1,JSON.stringify(overflow));console.log('PASS 200% CSS zoom narrow width');
  assert(await evaluate('[...document.querySelectorAll(".workspace-header-actions button")].every(button=>button.getBoundingClientRect().right<=innerWidth+1)'));
  await evaluate('document.documentElement.style.zoom="1";true');
  const sectionPath=`${origin}/workspaces/${items[0].id}`;
  await send('Page.navigate',{url:sectionPath+'/settings'});
  await waitFor('!!document.querySelector(\'input[name="theme"][value="system"]\')');
  await evaluate('document.querySelector(\'input[name="theme"][value="system"]\').click();true');
  await waitFor('document.querySelector(\'input[name="theme"][value="system"]\')?.checked');
  await persisted('system');
  await send('Page.navigate',{url:sectionPath+'/repositories'});
  await waitFor('location.pathname.endsWith("/settings") && location.search==="?tab=integrations"');
  await waitFor('document.body.innerText.includes("No repositories to show")');
  assert(await evaluate('!document.querySelector("nav a[href$=\\"/repositories\\"]")'));
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="Connect repository").click();true');
  await waitFor('document.querySelector("dialog")?.textContent.includes("Loading repositories")');
  await waitFor('document.querySelector("dialog")?.textContent.includes("GitHub is unavailable")');
  await screenshot('connect-error-360');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Retry").click();true');
  await waitFor('document.querySelector("dialog")?.open && !!document.querySelector("dialog button[aria-label^=Connect]")');
  await checkDialogSizes('connect');
  await evaluate('document.querySelector("dialog button[aria-label^=Connect]").click();true');
  await waitFor('document.body.innerText.includes("Connected") && document.body.innerText.includes("No repositories are available")');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Done").click();true');
  assert.equal(repositories.length,1);
  await waitFor('!document.querySelector("dialog[open]") && document.querySelector("#repositories-title")?.textContent==="Repository"');
  assert(await evaluate('![...document.querySelectorAll("button")].some(button=>["Connect repository","Reconnect repository"].includes(button.textContent)) && !document.querySelector("input[aria-label=\\"Search repositories\\"]")'));
  await send('Page.navigate',{url:sectionPath+'/members'});
  await waitFor('!!document.querySelector("#members-tab-invites")');
  await evaluate('document.querySelector("#members-tab-invites").click();true');
  await waitFor('document.body.innerText.includes("No invitations yet")');
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="Invite member").click();true');
  await waitFor('document.querySelector("dialog")?.open && !!document.querySelector("select[id^=access-]")');
  await checkDialogSizes('invite');
  await evaluate('document.querySelector("#invite-username").focus();true');
  await send('Input.insertText',{text:'fixture-dev'});
  await evaluate('(()=>{const select=document.querySelector("select[id^=access-]");select.value="pull";select.dispatchEvent(new Event("change",{bubbles:true}));return true})()');
  await evaluate('document.querySelector("dialog button[type=submit]").click();true');
  await waitFor('document.querySelector("dialog")?.textContent.includes("Invitation created") && document.querySelector("dialog")?.textContent.includes("Waiting for GitHub")');
  assert.equal(invitations.length,1);
  await screenshot('invitation-result-360');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Refresh invitation").click();true');
  await waitFor('document.querySelector("dialog")?.textContent.includes("Access confirmed")');
  assert.equal(invitations.length,1);
  await send('Page.navigate',{url:sectionPath+'/activity'});
  await waitFor('document.body.innerText.includes("connected a repository")');
  assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
  await screenshot('activity-360');
  console.log('PASS repository and invitation dialogs, loading/error/recovery, light/dark, 200% zoom and activity (1280/390/360 CSS pixels)');
  await send('Page.navigate',{url:sectionPath+'/board'});
  await waitFor('document.body.innerText.includes("Tasks unavailable")');
  assert(await evaluate('!document.querySelector(".sidebar-repository")'));
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="Retry").click();true');
  await waitFor('document.body.innerText.includes("No tasks found")');
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="New task").click();true');
  await waitFor('!!document.querySelector("#task-title")');
  await checkDialogSizes('task-create');
  const taskTitle='Implement database integrity and tenant isolation '+ 'รายละเอียดภาษาไทย'.repeat(5);
  await evaluate('document.querySelector("#task-title").focus();true');await send('Input.insertText',{text:taskTitle});
  await evaluate(`(()=>{const select=document.querySelector('#task-type');select.value='feature';select.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
  await evaluate('document.querySelector("dialog button[type=submit]").click();true');
  await waitFor('!document.querySelector("dialog") && !!document.querySelector(".task-card")');
  assert.equal(tasks.length,1);assert.equal(tasks[0].assignee_ids[0],profile.user.id);assert.equal(tasks[0].repository_id,repositories[0].id);
  for(const theme of ['light','dark']){
    await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:theme}]});
    await waitFor(`getComputedStyle(document.documentElement).colorScheme===${JSON.stringify(theme)}`);
    for(const width of [1280,390,360]){await size(width);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));await checkPageEdges('board',width);await screenshot(`task-board-${width}-${theme}`);}
  }
  await evaluate('document.documentElement.style.zoom="2";true');
  const boardZoom=await evaluate(`({width:innerWidth,scroll:document.documentElement.scrollWidth,elements:[...document.querySelectorAll('.hub *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1).map(e=>e.className)})`);
  assert(boardZoom.scroll<=boardZoom.width+1,JSON.stringify(boardZoom));
  const searchZoom=await evaluate(`Object.fromEntries(['.topbar','.breadcrumb','.topbar-actions','.topbar-actions .search-box','.topbar-actions .search-box input'].map(selector=>{const element=document.querySelector(selector),style=getComputedStyle(element);return [selector,{width:element.clientWidth,flex:style.flex,minWidth:style.minWidth,container:style.containerType}]}))`);
  assert(searchZoom['.topbar-actions .search-box input'].width>=80,`Search control is too narrow at 200% zoom: ${JSON.stringify(searchZoom)}`);
  await screenshot('task-board-zoom-360');
  await evaluate('document.documentElement.style.zoom="1";true');
  assert(await evaluate(`getComputedStyle(document.querySelector('.sidebar')).display==='none'`));
  await evaluate('document.querySelector(".menu-toggle").focus();document.querySelector(".menu-toggle").click();true');
  await waitFor(`document.querySelector('dialog[aria-label="Menu"]')?.open`);
  assert(await evaluate(`[...document.querySelectorAll('.nav-drawer nav a')].every(a=>a.getBoundingClientRect().height>=44)`));
  await checkDialogSizes('menu');
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
  await waitFor('!document.querySelector("dialog") && document.activeElement.classList.contains("menu-toggle")');
  await evaluate('[...document.querySelectorAll(".status-tabs button")][1].click();true');
  await waitFor(`getComputedStyle(document.querySelector('section[aria-label="To do"]')).display==='none' && getComputedStyle(document.querySelector('section[aria-label="In progress"]')).display!=='none'`);
  await evaluate('[...document.querySelectorAll(".status-tabs button")][0].click();true');
  await size(1280);
  await evaluate('document.querySelector(".sidebar-toggle").click();true');
  const sidebarWidth='document.querySelector(".sidebar").getBoundingClientRect().width';
  await waitFor(`document.querySelector(".sidebar[data-collapsed]") && ${sidebarWidth}===56`);
  // Every section, the switcher and Sign out keep their names in the rail.
  assert.deepEqual(await evaluate('[...document.querySelectorAll(".sidebar [data-label]")].filter(item=>item.getBoundingClientRect().height<28).length'),0);
  await evaluate('document.querySelector(".sidebar .workspace-switcher-trigger").click();true');
  await waitFor('!document.querySelector(".sidebar .workspace-switcher-panel").hidden');
  await delay(250); // The list grows while it opens.
  assert.deepEqual(await evaluate('(()=>{const panel=document.querySelector(".sidebar .workspace-switcher-panel"),list=panel.getBoundingClientRect();return {gap:Math.round(list.left-document.querySelector(".sidebar .workspace-switcher-trigger").getBoundingClientRect().right),width:Math.round(list.width),above:panel.contains(document.elementFromPoint(list.right-8,list.top+20))}})()'),{gap:8,width:240,above:true},'The switcher list must open beside its icon, above the page');
  await screenshot('sidebar-rail-switcher-1280');
  await evaluate('document.querySelector(".sidebar .workspace-switcher-trigger").click();true');
  // The server renders the width from the cookie, so the first frame after a reload is already narrow.
  const watch=await send('Page.addScriptToEvaluateOnNewDocument',{source:'(function first(){const bar=document.querySelector(".sidebar");if(bar)window.firstSidebarWidth=bar.getBoundingClientRect().width;else requestAnimationFrame(first);})()'});
  await send('Page.reload');
  await waitFor('window.firstSidebarWidth!==undefined && !!document.querySelector(".task-card")');
  assert.equal(await evaluate('window.firstSidebarWidth'),56);
  await send('Page.removeScriptToEvaluateOnNewDocument',{identifier:watch.identifier});
  // Tab from the page's first control shows the tooltip.
  await evaluate('document.querySelector(".sidebar-nav a").focus();true');
  for(const type of ['keyDown','keyUp'])await send('Input.dispatchKeyEvent',{type,key:'Tab',code:'Tab',windowsVirtualKeyCode:9});
  await waitFor('getComputedStyle(document.activeElement,"::after").opacity==="1" && document.activeElement.dataset.label==="My tasks"');
  await screenshot('sidebar-rail-tooltip-1280');
  await evaluate('document.querySelector(".sidebar-toggle").click();true');
  await waitFor(`!document.querySelector(".sidebar[data-collapsed]") && ${sidebarWidth}===204`);
  await size(360);
  console.log('PASS workspace shell, menu dialog, status tabs, sidebar toggle and board at 200% zoom');
  await evaluate('document.querySelector(".task-title-button").click();true');
  await waitFor('document.querySelector(".task-details-dialog")?.open');
  await screenshot('task-detail-360');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Create branch").click();true');
  await waitFor('!!document.querySelector("#branch-name")');
  await waitFor('document.querySelector("dialog")?.innerText.includes("Base branches unavailable")');
  assert(await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent.trim()==="Generate")?.disabled'));
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Retry").click();true');
  await waitFor('document.querySelector("#branch-base")?.value==="main"');
  assert(await evaluate('document.querySelector("#branch-base").options.length>2'));
  await evaluate('(()=>{const base=document.querySelector("#branch-base");base.selectedIndex=2;base.dispatchEvent(new Event("change",{bubbles:true}));return true;})()');
  assert(await evaluate('document.querySelector("#branch-base").value!=="main"'));
  await evaluate('(()=>{const base=document.querySelector("#branch-base");base.value="main";base.dispatchEvent(new Event("change",{bubbles:true}));return true;})()');
  await checkDialogSizes('branch-name-empty');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent.trim()==="Generate").click();true');
  await waitFor('document.querySelector("dialog")?.innerText.includes("Generating…")');
  await waitFor('document.querySelector("dialog")?.innerText.includes("AI unavailable")');
  await evaluate('document.querySelector("#branch-name").focus();document.querySelector("#branch-name").select();true');await send('Input.insertText',{text:'fix/001-manual'});
  assert(await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Create branch")?.disabled===false'));
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent.trim()==="Generate").click();true');
  await waitFor('document.querySelector("#branch-name")?.value.startsWith("feature/001-long")');
  await checkDialogSizes('branch-name-generated');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent.trim()==="Generate").click();true');
  await waitFor('[...document.querySelectorAll("dialog button")].some(b=>b.textContent.trim()==="Generate"&&!b.disabled)');
  assert.equal(branchRequests,3);
  assert.equal(operations.length,0);
  await checkDialogSizes('branch-confirmation');
  await evaluate('(()=>{const button=[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Create branch");button.click();button.click();return true;})()');
  await waitFor('document.querySelector("dialog")?.innerText.includes("Outcome unknown")');
  assert.equal(operations.length,1);
  assert(await evaluate('!document.querySelector("dialog .branch-command")'));
  await checkDialogSizes('branch-outcome-unknown');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Check status").click();true');
  await waitFor('document.querySelector("dialog")?.innerText.includes("Check status")');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Close").click();true');
  await waitFor('document.querySelector(".task-details-dialog")?.open');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Create branch").click();true');
  await waitFor('document.querySelector("#branch-base")?.value==="main"');
  await evaluate('document.querySelector("#branch-name").focus();document.querySelector("#branch-name").select();true');await send('Input.insertText',{text:'fix/001-manual'});
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Create branch").click();true');
  await waitFor('document.querySelector("dialog .branch-command")?.innerText.includes("git switch fix/001-manual")');
  assert.equal(operations.length,2);
  await checkDialogSizes('branch-created');
  const redraw='getComputedStyle(document.querySelector("dialog .branch-art-form [data-draw]")).animationName';
  await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:'dark'},{name:'prefers-reduced-motion',value:'reduce'}]});
  assert.equal(await evaluate(redraw),'none');
  await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:'dark'},{name:'prefers-reduced-motion',value:'no-preference'}]});
  assert.equal(await evaluate(redraw),'branch-draw');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Close").click();true');
  await waitFor('document.querySelector(".task-details-dialog")?.querySelectorAll(".branch-operation").length===2');
  // One of the two branches exists on GitHub, so its changes load by themselves and its actions stay at the bottom.
  await waitFor('document.querySelector(".detail-changes")?.innerText.includes("2 files")');
  assert(await evaluate(`(()=>{const foot=document.querySelector('.task-details-dialog .detail-foot').getBoundingClientRect();return foot.height>0&&foot.bottom<=innerHeight+1})()`),'The actions of the branch must stay visible');
  assert.equal(mergeReads,1);
  console.log('PASS branch suggestion error, manual input, generation, regeneration and responsive modal');
  await evaluate('document.documentElement.style.zoom="2";true');
  assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1 && document.querySelector("dialog").scrollWidth<=document.querySelector("dialog").clientWidth+1'));
  await evaluate('document.documentElement.style.zoom="1";true');
  await size(1280);
  await waitFor('!!document.querySelector("aside.task-detail")');
  assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
  await screenshot('task-detail-1280');
  await evaluate('[...document.querySelectorAll(".detail-top button")].find(b=>b.textContent==="Open full view").click();true');
  await waitFor('!!document.querySelector(".task-page") && !document.querySelector("aside.task-detail")');
  assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
  await screenshot('task-full-1280');
  await evaluate('document.querySelector(".back-link").click();true');
  await waitFor('!!document.querySelector("aside.task-detail")');
  await size(360);
  await waitFor('document.querySelector(".task-details-dialog")?.open');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Close").click();true');
  await evaluate(`(()=>{const select=document.querySelector('select[aria-label="Status of REF-001"]');select.value='in_progress';select.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
  await waitFor(`!!document.querySelector('section[aria-label="In progress"] .task-card')`);
  assert.equal(tasks[0].status,'in_progress');
  await size(1280);
  await evaluate(`(()=>{const dataTransfer=new DataTransfer();document.querySelector('.task-card').dispatchEvent(new DragEvent('dragstart',{bubbles:true,dataTransfer}));return true})()`);
  await evaluate(`(()=>{document.querySelector('section[aria-label="Done"]').dispatchEvent(new DragEvent('drop',{bubbles:true,dataTransfer:new DataTransfer()}));return true})()`);
  await waitFor(`!!document.querySelector('section[aria-label="Done"] .task-card')`);
  assert.equal(tasks[0].status,'done');
  await evaluate(`(()=>{const select=document.querySelector('select[aria-label="Status of REF-001"]');select.value='in_progress';select.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
  await waitFor(`!!document.querySelector('section[aria-label="In progress"] .task-card')`);
  await size(360);
  taskConflict=true;
  await evaluate(`(()=>{const select=document.querySelector('select[aria-label="Status of REF-001"]');select.value='done';select.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
  await waitFor('document.body.innerText.includes("Task changed. Refresh and try again")');
  await waitFor(`document.querySelector('select[aria-label="Status of REF-001"]').value==='in_progress'`);
  tasksIncomplete=true;
  await send('Page.reload');
  await waitFor('document.body.innerText.includes("Some repositories could not be checked on GitHub") && !!document.querySelector(".task-card")');
  assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
  await screenshot('task-incomplete-360');
  tasksIncomplete=false;
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="Try again").click();true');
  await waitFor('!document.body.innerText.includes("Some repositories could not be checked on GitHub") && !!document.querySelector(".task-card")');
  console.log('PASS incomplete task list notice and retry');
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="List").click();true');
  await waitFor('!!document.querySelector(".task-list .task-card")');
  await evaluate('document.querySelector("input[type=search]").focus();true');await send('Input.insertText',{text:'unmatched'});
  await waitFor('document.body.innerText.includes("No tasks found")');
  await evaluate('document.querySelector(".filter-toggle").click();true');
  await evaluate('[...document.querySelectorAll("button")].find(b=>b.textContent==="Clear filters").click();true');
  await waitFor('!!document.querySelector(".task-card")');
  // Render the same task sample through the real API client for comparable Overview screenshots.
  const sampleNow=Date.now();
  const sampleTime=day=>new Date(sampleNow-(demo.last-day)/(demo.last-demo.first)*14*86_400_000).toISOString();
  const sampleDue=day=>{
    if(!day)return null;
    const date=new Date(sampleNow);
    date.setDate(date.getDate()+day-demo.day);
    return [date.getFullYear(),String(date.getMonth()+1).padStart(2,'0'),String(date.getDate()).padStart(2,'0')].join('-');
  };
  const live=operations.find(operation=>operation.status==='created');
  overviewTasks=demo.tasks.map((task,index)=>({...tasks[0],
    id:`019abc00-0000-7000-8000-0000000001${String(index).padStart(2,'0')}`,display_id:task.id,
    title:task.title,status:task.status,due_date:sampleDue(task.due),merge_checks:task.ci??null,
  }));
  overviewBranches=demo.tasks.flatMap((task,index)=>task.branch?[{...live,
    id:`019abc00-0000-7000-8000-0000000002${String(index).padStart(2,'0')}`,
    task_id:overviewTasks[index].id,branch_name:task.branch,created_at:sampleTime(task.start),
    pull_request:task.pr?{number:task.pr,state:task.merged?'merged':'open',merged_at:task.merged?sampleTime(task.merged):null}:null,
  }]:[]);
  const overviewCount=overviewBranches.length;
  const openOverviewCount=overviewBranches.filter(branch=>branch.pull_request?.state!=='merged').length;
  overviewMembers=Object.entries(demo.names).map(([initials,username],index)=>({
    workspace_id:items[0].id,role:'member',joined_at:sampleTime(demo.first),
    user:{id:`019abc00-0000-7000-8000-00000000030${index}`,github_id:String(index+1),username,avatar_url:null,initials},
  }));
  overviewActivity=demo.events.filter(event=>event.kind==='branches').slice(0,4).map((event,index)=>({
    id:`019abc00-0000-7000-8000-00000000040${index}`,workspace_id:items[0].id,resource_type:'branch',
    actor_id:overviewMembers.find(member=>member.user.initials===event.who)?.user.id??null,
    action:event.text,outcome:event.node==='failed'?'failure':'success',metadata:{},
    created_at:new Date(sampleNow-parseInt(event.ago,10)*(event.ago.endsWith('h')?3_600_000:86_400_000)).toISOString(),
  }));
  const fixtureRepositoryName=repositories[0].repo_name;
  repositories[0].repo_name='api-service';
  for(const [section,ready,query=''] of [['overview','.map-row'],['my-tasks','.task-card'],['activity','.activity-item'],['settings','.repository-grid li','?tab=integrations'],['branches','.branch-group article'],['members','.member-rows li'],['settings','#settings-name']]){
    const name=query?'settings-integrations':section;
    await send('Page.navigate',{url:`${sectionPath}/${section}${query}`});await waitFor(`location.pathname.endsWith('/${section}') && !!document.querySelector(${JSON.stringify(ready)})`);
    if(section==='my-tasks')assert(await evaluate('!document.querySelector(".task-row .task-repository")'));
    if(section==='overview'){
      for(const width of [1280,390,360]){
        await size(width);
        const layout=await evaluate(overviewLayout(['.stats','.map-panel','.map-axis','.map-row','.map-scope','.overview-grid']));
        assert.deepEqual(layout,overviewReference.get(width),`Overview layout differs from overview-board.html at ${width}px`);
      }
      await size(1024);
      await waitFor(`document.querySelectorAll(".map-row").length===${overviewCount}`);
      await screenshot('overview-1024-sidebar');
      await evaluate('document.querySelector(".sidebar-toggle").click();true');
      await waitFor('document.querySelector(".sidebar[data-collapsed]") && !!document.querySelector(".map-lines")');
      await screenshot('overview-1024-rail');
      await evaluate('document.querySelector(".sidebar-toggle").click();true');
      await waitFor('!document.querySelector(".sidebar[data-collapsed]")');
      await evaluate('[...document.querySelectorAll(".map-scope button")].find(button=>button.textContent==="Open only").click();true');
      await waitFor(`document.querySelectorAll(".map-row").length===${openOverviewCount}`);
      await evaluate('document.querySelector(".map-scope button:first-child").click();true');
      await waitFor(`document.querySelectorAll(".map-row").length===${overviewCount}`);
      await size(390);
      await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value:'reduce'}]});
      assert(await evaluate('getComputedStyle(document.querySelector(".map-row .branch-glyph")).display!=="none"'));
      const locale={name:'refline-locale',url:origin};
      await send('Network.setCookie',{...locale,value:'th'});
      await send('Page.reload');
      await waitFor(`document.documentElement.lang==="th" && document.querySelectorAll(".map-row").length===${overviewCount}`);
      assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
      await screenshot('overview-390-th-reduced-motion');
      await send('Network.deleteCookies',locale);
      const splitName='fix/test-split';
      overviewBranches.push({...live,id:'019abc00-0000-7000-8000-000000000299',branch_name:splitName,base_branch:'develop',created_at:new Date().toISOString(),pull_request:null});
      await send('Page.reload');
      await waitFor(`document.documentElement.lang==="en" && document.querySelectorAll(".map-row").length===${overviewCount}`);
      overviewRemote=['main','develop','chore/'+'unlinked-'.repeat(15),overviewBranches[0].branch_name,splitName].map(name=>({name,sha:'abcdef1234567890',protected:false,author:null}));
      await evaluate('document.querySelector(".map-scope button:last-child").focus();true');
      await send('Input.dispatchKeyEvent',{type:'keyDown',key:' ',code:'Space',text:' ',windowsVirtualKeyCode:32});
      await send('Input.dispatchKeyEvent',{type:'keyUp',key:' ',code:'Space',windowsVirtualKeyCode:32});
      await waitFor('document.querySelector(".map-scope button:last-child").getAttribute("aria-pressed")==="true"');
      await waitFor('document.querySelectorAll(".all-branch-row").length===3');
      await evaluate('document.querySelector(".map-panel .load-more").click();true');
      await waitFor('document.querySelectorAll(".all-branch-row").length===5 && !!document.querySelector("[data-connection=fork]")');
      assert(await evaluate(`(()=>{
        const base=document.querySelector('[data-branch="develop"]');
        const lane=document.querySelector('[data-branch="${splitName}"]');
        const start=lane.getPointAtLength(0);
        const end=lane.getPointAtLength(lane.getTotalLength());
        return lane.dataset.connection==='fork' && start.y===base.getPointAtLength(0).y && end.y>start.y;
      })()`));
      for(const theme of ['light','dark']){
        await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:theme},{name:'prefers-reduced-motion',value:'reduce'}]});
        await waitFor(`getComputedStyle(document.documentElement).colorScheme===${JSON.stringify(theme)}`);
        for(const width of [1280,390,360]){
          await size(width);
          assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1 && document.querySelector(".all-branch-lines").getBoundingClientRect().width>0'),`All branches layout fails at ${width}`);
          await screenshot(`overview-all-branches-${width}-${theme}`);
        }
      }
      await evaluate('document.documentElement.style.zoom="2";true');
      assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1 && document.querySelector(".all-branch-lines").getBoundingClientRect().width>0'));
      await screenshot('overview-all-branches-zoom-360');
      await evaluate('document.documentElement.style.zoom="1";true');
      const searchBranch=`(value=>{const field=document.querySelector('.all-branch-search input');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(field,value);field.dispatchEvent(new Event('input',{bubbles:true}));return true;})`;
      await evaluate(`${searchBranch}('no-matching-branch')`);
      await waitFor('document.querySelector(".map-panel").innerText.includes("Try another search.")');
      await evaluate(`${searchBranch}(${JSON.stringify(splitName)})`);
      await waitFor('document.querySelectorAll(".all-branch-row").length===2 && document.querySelector(".all-branch-row").innerText.includes("Recorded base")');
      await evaluate(`${searchBranch}('develop')`);
      await waitFor('document.querySelectorAll(".all-branch-row").length===1 && document.querySelector(".all-branch-label code").textContent==="develop"');
      await evaluate('document.querySelector(".map-scope button:first-child").click();true');
      await waitFor(`document.querySelectorAll(".map-row").length===${overviewCount}`);
      overviewRemote=undefined;
      console.log('PASS All branches keyboard, pagination, search, empty results, light/dark and 200% zoom (1280/390/360 CSS pixels)');
      overviewBranches=undefined;
      overviewTasks=undefined;
      overviewActivity=undefined;
      overviewMembers=undefined;
      repositories[0].repo_name=fixtureRepositoryName;
    }
    for(const theme of ['light','dark']){
      await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value:theme}]});
      await waitFor(`getComputedStyle(document.documentElement).colorScheme===${JSON.stringify(theme)}`);
      await delay(200);
      for(const width of [1280,390,360]){await size(width);assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'),`${name} overflows at ${width}`);await checkPageEdges(name,width);await screenshot(`${name}-${width}-${theme}`);}
    }
    await evaluate('document.documentElement.style.zoom="2";true');
    const zoomed=await evaluate(`({width:innerWidth,scroll:document.documentElement.scrollWidth,elements:[...document.querySelectorAll('.hub-main *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1).map(e=>e.className)})`);
    assert(zoomed.scroll<=zoomed.width+1,section+JSON.stringify(zoomed));
    await screenshot(`${name}-zoom-360`);
    await evaluate('document.documentElement.style.zoom="1";true');
    if(section==='settings'&&!query){
      await evaluate('document.querySelector("#settings-tab-notifications").click();true');
      await waitFor('document.querySelector("#discord-url") && document.body.innerText.includes("Notifications were turned off because the webhook or its channel no longer exists.")');
      assert(await evaluate('document.body.innerText.includes("everyone in the channel can read them")'));
      for(const width of [1280,390,360]){
        await size(width);
        assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
        await screenshot(`settings-notifications-${width}`);
      }
    }
  }
  console.log('PASS overview, my tasks, activity, settings integrations, branches, members and general settings at 1280/390/360, light/dark and 200% zoom');
  const destination={...repositories[0],id:'019abc00-0000-7000-8000-000000000099',repo_name:'destination'};
  repositories.push(destination);repositories[0].state='disconnected';tasks[0].repository_state='disconnected';
  await send('Page.navigate',{url:sectionPath+'/my-tasks?repository='+repositories[0].id});await waitFor('!!document.querySelector(".task-card")');
  assert(await evaluate(`(()=>{const card=document.querySelector('.task-card');return card.innerText.includes('Repository disconnected')&&!card.draggable&&!card.querySelector('select')})()`));
  await evaluate('document.querySelector(".task-title-button").click();true');await waitFor('document.querySelector(".task-details-dialog")?.open');
  assert(await evaluate(`(()=>{const text=[...document.querySelectorAll('.task-details-dialog button')].map(b=>b.textContent);return text.includes('Move to another repository')&&!text.includes('Edit task')&&!text.includes('Archive')})()`));
  await screenshot('task-inactive-detail-360');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Move to another repository").click();true');
  await waitFor('!!document.querySelector("#move-task-repo")');
  // Crossing the detail breakpoint must not reopen the details above another dialog.
  const onlyDialog=title=>evaluate(`(()=>{const open=[...document.querySelectorAll('dialog[open]')];return open.length===1&&open[0].getAttribute('aria-label')===${JSON.stringify(title)}})()`);
  for(const width of [1280,360]){await size(width);await delay(100);assert(await onlyDialog('Move REF-001'),`Move dialog is covered at ${width}`);}
  await checkDialogSizes('task-move');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Cancel").click();true');
  await waitFor('document.querySelector(".task-details-dialog")?.open && document.querySelector(".task-details-dialog").contains(document.activeElement)');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Move to another repository").click();true');
  await waitFor('!!document.querySelector("#move-task-repo")');
  const chooseDestination=`(()=>{const select=document.querySelector('#move-task-repo');select.value=${JSON.stringify(destination.id)};select.dispatchEvent(new Event('change',{bubbles:true}));return true})()`;
  taskConflict=true;
  await evaluate(chooseDestination);
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Move task").click();true');
  await waitFor('!document.querySelector("#move-task-repo") && document.querySelector(".task-details-dialog")?.innerText.includes("Review the refreshed task before moving it")');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Move to another repository").click();true');
  await waitFor('!!document.querySelector("#move-task-repo")');
  await evaluate(chooseDestination);
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Move task").click();true');
  await waitFor(`!document.querySelector('#move-task-repo') && !!document.querySelector('select[aria-label="Status of REF-001"]')`);
  assert.equal(tasks[0].repository_id,destination.id);
  await waitFor(`new URLSearchParams(location.search).get('repository')===${JSON.stringify(destination.id)}`);
  assert(await evaluate('!document.querySelector(".task-row .task-repository")'));
  console.log('PASS read-only task in a disconnected repository and move to an active repository');
  await send('Page.navigate',{url:sectionPath+'/my-tasks'});await waitFor('!!document.querySelector(".task-card")');
  await evaluate('document.querySelector(".task-title-button").click();true');await waitFor('document.querySelector(".task-details-dialog")?.open');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Edit task").click();true');
  await waitFor('!!document.querySelector("#task-title")');
  for(const width of [1280,360]){await size(width);await delay(100);assert(await onlyDialog('Edit REF-001'),`Edit dialog is covered at ${width}`);}
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Cancel").click();true');
  await waitFor('document.querySelector(".task-details-dialog")?.open');
  await evaluate('[...document.querySelectorAll("dialog button")].find(b=>b.textContent==="Archive").click();true');
  await waitFor(`document.querySelector('dialog[aria-label="Archive task"]')?.open`);
  await evaluate(`document.querySelector('dialog[aria-label="Archive task"] .danger-button').click();true`);
  await waitFor('document.body.innerText.includes("No tasks found")');assert(tasks[0].archived_at);
  console.log('PASS task board, modal, status, conflict refresh, List, Search, My tasks, archive, Light/Dark/System, 1280/390/360 and 200% zoom');
  await size(360);
  const fallback=async (path,title)=>{
    await send('Page.navigate',{url:origin+path});
    await waitFor(`document.querySelector(".foundation h1")?.textContent===${JSON.stringify(title)}`);
    await evaluate('document.documentElement.style.zoom="2";true');
    assert(await evaluate('document.documentElement.scrollWidth<=innerWidth+1'));
    assert(await evaluate('document.querySelector(".foundation .primary-button").getBoundingClientRect().bottom<=innerHeight+1'));
    await screenshot(`fallback-${title.toLowerCase().replaceAll(' ','-')}-360`);
  };
  await fallback('/unknown-page','Page not found');
  profileUnavailable=true;
  await fallback('/workspaces','Unable to load your workspace');
  profileUnavailable=false;
  workspacesExpired=true;
  await fallback('/workspaces','Session expired');
  console.log('PASS not found, unavailable and expired full-page states at 360px and 200% zoom');
  console.log(`Screenshots: ${output}`);
} finally {clearTimeout(deadline);socket?.close();browser?.kill();next?.kill();fixture.close();}
