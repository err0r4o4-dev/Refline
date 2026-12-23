import assert from 'node:assert/strict';
import { mkdir,readFile,writeFile } from 'node:fs/promises';
import { join } from 'node:path';

const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));

// Chrome is started and reaped by the Go fixture. Only the fake OAuth
// authorization redirect is intercepted; all local API calls reach Next.js.
export async function runDomainBrowser({origin,profile,workspaceId,repositoryId,optInWorkspaceId,fixtureOrigin,screenshotDir}) {
  let port;
  for(let i=0;i<100&&!port;i++) {
    try {port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]);}
    catch {await delay(100);}
  }
  assert.ok(port,'Chrome debug port unavailable');
  const tabs=await (await fetch(`http://127.0.0.1:${port}/json/list`,{signal:AbortSignal.timeout(3000)})).json();
  const socket=new WebSocket(tabs.find(tab=>tab.type==='page').webSocketDebuggerUrl);
  await new Promise((resolve,reject)=>{socket.onopen=resolve;socket.onerror=reject;});
  let id=0,loginName='',interceptError;
  const requests=new Map(),branchPosts=[],pullPosts=[];
  const send=(method,params={})=>new Promise((resolve,reject)=>{
    const requestId=++id;
    const timer=setTimeout(()=>{requests.delete(requestId);reject(Error(`Browser command timed out: ${method}`));},10000);
    requests.set(requestId,{resolve:value=>{clearTimeout(timer);resolve(value);},reject:error=>{clearTimeout(timer);reject(error);}});
    socket.send(JSON.stringify({id:requestId,method,params}));
  });
  async function intercept({requestId,request}) {
    const url=new URL(request.url);
    if(url.origin===origin) return send('Fetch.continueRequest',{requestId});
    if(url.origin==='https://github.com'&&url.pathname==='/login/oauth/authorize'&&loginName) {
      const state=url.searchParams.get('state');assert.ok(state,'Missing OAuth state');
      const callback=`${origin}/api/v1/auth/github/callback?code=${encodeURIComponent(loginName)}&state=${encodeURIComponent(state)}`;
      return send('Fetch.fulfillRequest',{requestId,responseCode:302,responseHeaders:[{name:'Location',value:callback}]});
    }
    return send('Fetch.failRequest',{requestId,errorReason:'BlockedByClient'});
  }
  socket.onmessage=event=>{
    const message=JSON.parse(event.data);
    const entry=requests.get(message.id);
    if(entry){requests.delete(message.id);message.error?entry.reject(Error(message.error.message)):entry.resolve(message.result);}
    if(message.method==='Fetch.requestPaused')intercept(message.params).catch(error=>{
      // Chrome drops a paused request that was cancelled meanwhile (navigation, abort); answering it then is harmless.
      if(!/Invalid InterceptionId/.test(error.message))interceptError=error;
    });
    if(message.method==='Network.requestWillBeSent') {
      const {request}=message.params;
      if(request.method==='POST'&&request.url.startsWith(`${origin}/api/v1/tasks/`)&&new URL(request.url).pathname.endsWith('/branches'))branchPosts.push(request.url);
      if(request.method==='POST'&&/\/api\/v1\/branches\/[^/]+\/(pull-request|merge)$/.test(new URL(request.url).pathname))pullPosts.push(request.url);
    }
  };
  const evaluate=async expression=>{
    if(interceptError)throw interceptError;
    const result=await send('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});
    assert.ok(!result.exceptionDetails,'Browser evaluation failed');return result.result.value;
  };
  const waitFor=async expression=>{
    for(let i=0;i<100;i++){if(await evaluate(expression))return;await delay(100);}
    throw Error(`Browser condition timed out: ${expression}`);
  };
  const navigate=async path=>{
    await send('Page.navigate',{url:`${origin}${path}`});
    await waitFor(`location.pathname===${JSON.stringify(path)} && document.readyState==='complete'`);
  };
  const activeScope="(document.querySelector('dialog[open]')??document)";
  const button=(text,scope=activeScope)=>`[...${scope}.querySelectorAll('button')].find(button=>button.textContent.trim()===${JSON.stringify(text)}&&!button.disabled)`;
  async function click(text,scope=activeScope) {
    const target=button(text,scope);await waitFor(`!!(${target})`);
    await evaluate(`(${target}).click();true`);
  }
  async function fill(selector,value) {
    await waitFor(`!!document.querySelector(${JSON.stringify(selector)})`);
    await evaluate(`(()=>{const field=document.querySelector(${JSON.stringify(selector)});field.focus();field.select();return true})()`);
    await send('Input.insertText',{text:value});
  }
  async function select(selector,value) {
    await waitFor(`[...(document.querySelector(${JSON.stringify(selector)})?.options??[])].some(option=>option.value===${JSON.stringify(value)})`);
    assert.ok(await evaluate(`(()=>{const field=document.querySelector(${JSON.stringify(selector)});field.value=${JSON.stringify(value)};field.dispatchEvent(new Event('change',{bubbles:true}));return field.value===${JSON.stringify(value)}})()`));
  }
  const workspace=`/workspaces/${workspaceId}`;
  async function login(name) {
    loginName=name;
    await send('Network.clearBrowserCookies');
    await navigate('/login');
    await click('Continue with GitHub');
    await waitFor(`location.pathname==='/workspaces' && !!document.querySelector('.workspace-header')`);
    loginName='';
  }
  const titleButton=title=>`[...document.querySelectorAll('.task-title-button')].find(button=>button.textContent.trim()===${JSON.stringify(title)})`;
  async function openTask(title) {
    const target=titleButton(title);await waitFor(`!!(${target})`);await evaluate(`(${target}).click();true`);
  }
  const shot=async name=>{
    if(!screenshotDir)return;
    await mkdir(screenshotDir,{recursive:true});
    const {data}=await send('Page.captureScreenshot',{format:'png'});
    await writeFile(join(screenshotDir,`${name}.png`),Buffer.from(data,'base64'));
  };
  const openDialog="document.querySelector('dialog[open]')";
  const fits=`document.documentElement.scrollWidth<=window.innerWidth&&(()=>{const box=${openDialog}?.getBoundingClientRect();return !box||(box.left>=0&&box.right<=window.innerWidth&&${openDialog}.scrollWidth<=${openDialog}.clientWidth)})()`;
  const size=(width,height,mobile)=>send('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile});
  const press=async(key,code,text)=>{for(const type of ['keyDown','keyUp'])await send('Input.dispatchKeyEvent',{type,key,code:key,windowsVirtualKeyCode:code,...(text&&type==='keyDown'?{text}:{})});};
  const dialogSays=text=>waitFor(`!!${openDialog}?.innerText.includes(${JSON.stringify(text)})`);
  async function mergeable(value) {
    const response=await fetch(`${fixtureOrigin}/mergeable?value=${value}`,{method:'POST',signal:AbortSignal.timeout(5000)});
    assert.equal(response.status,204);
  }
  async function ci(state) {
    const response=await fetch(`${fixtureOrigin}/checks?state=${state}`,{method:'POST',signal:AbortSignal.timeout(5000)});
    assert.equal(response.status,204);
  }
  // One branch from its first pull request, through a conflict, to a merge that finishes the task.
  async function mergeBranch(title) {
    const board=async()=>{await navigate(`${workspace}/board`);await openTask(title);};
    const commands=`${openDialog}.querySelector('.branch-command')?.innerText`;
    // Use the keyboard here, because a scripted click does not move focus.
    await waitFor(`!!(${button('Merge')})`);
    await evaluate(`(${button('Merge')}).focus();true`);
    await press('Enter',13,'\r');
    await waitFor('document.querySelector("#pull-request-title")?.value.endsWith("Browser domain updated")');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must enter the merge dialog');
    await shot('merge-open-pull-request');
    await press('Escape',27);
    await waitFor(`!${openDialog}`);
    assert.ok(await evaluate(`document.activeElement===${button('Merge')}`),'focus must return to the button that opened the dialog');
    await click('Merge');
    await click('Open pull request');
    await dialogSays('No conflicts with main.');
    await dialogSays('CI passed.');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must stay in the dialog when its content changes');
    assert.equal(pullPosts.length,1);
    await shot('merge-clean');
    await login('viewer');
    await board();
    await waitFor(`!!(${button('View changes')})`);
    assert.ok(await evaluate(`!(${button('Merge')})`),'Viewer must not be offered a merge');
    await click('View changes');
    await dialogSays('No conflicts with main.');
    assert.ok(await evaluate(`!(${button('Merge into main')})&&!document.querySelector('#merge-method')`),'Viewer must not have merge controls');
    await login('browserdev');
    await mergeable(false);
    await ci('failed');
    for(const [name,width,height,mobile] of [['1280',1280,800,false],['390',390,844,true],['360',360,740,true]])for(const locale of ['en','th'])for(const theme of ['light','dark']) {
      await size(width,height,mobile);
      await send('Network.setCookie',{name:'refline-locale',value:locale,url:origin});
      await navigate(`${workspace}/board`);
      if(mobile)await evaluate("document.querySelector('.status-tabs button').click();true");
      await openTask(title);
      await click('Merge');
      await waitFor(`!!${openDialog}?.querySelector('.merge-conflict')`);
      await evaluate(`document.documentElement.dataset.theme=${JSON.stringify(theme)};true`);
      await delay(250);
      assert.ok((await evaluate(commands)).endsWith('git switch fix/002-browser\ngit merge origin/main'),'conflict guidance names both branches');
      assert.equal(await evaluate(`${openDialog}.querySelector('.merge-checks a')?.innerText`),'lint',`${name} ${locale} ${theme}: the failed check is listed`);
      assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: merge dialog overflows`);
      await shot(`merge-conflict-${name}-${locale}-${theme}`);
    }
    await size(1280,800,false);
    await send('Network.setCookie',{name:'refline-locale',value:'en',url:origin});
    // Records which properties animate while the dialog opens and shows its content.
    const motion=async()=>{
      await board();
      await waitFor(`!!(${button('Merge')})`);
      return evaluate(`(async()=>{const seen=new Set();${button('Merge')}.click();const end=performance.now()+700;while(performance.now()<end){for(const item of document.getAnimations())if(item.transitionProperty&&item.effect.target.closest('.merge-dialog'))seen.add(item.transitionProperty);await new Promise(requestAnimationFrame);}return [...seen]})()`);
    };
    await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value:'reduce'}]});
    const reduced=await motion();
    assert.ok(reduced.includes('opacity')&&!reduced.includes('translate')&&!reduced.includes('scale'),`reduced motion animates ${reduced}`);
    await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value:'no-preference'}]});
    const full=await motion();
    assert.ok(full.includes('opacity')&&full.includes('translate'),`motion animates ${full}`);
    assert.ok(await evaluate(`[...${openDialog}.querySelectorAll('button')].find(item=>item.textContent.trim()==='Merge into main').disabled`),'a conflict must block the merge');
    await mergeable(true);
    await ci('running');
    assert.ok(await evaluate(`!(${button('Check again')})`),'the dialog updates without a button');
    // No click: the dialog notices a resolved conflict by itself.
    await delay(10000);
    await dialogSays('No conflicts with main.');
    await dialogSays('CI is still running.');
    assert.ok(await evaluate(`getComputedStyle(${openDialog}.querySelector('.merge-check-state .button-spinner')).animationName==='loading-spin'`),'running CI shows a moving indicator');
    await delay(250);
    await shot('merge-ci-running');
    await ci('failed');
    // No click: the dialog follows running CI by itself.
    await delay(10000);
    await dialogSays('CI failed: 1 of 2. You can still merge.');
    // CI of the merge commit is still running when the task shows it.
    await ci('running');
    const merge=button('Merge into main');await waitFor(`!!(${merge})`);
    await evaluate(`(()=>{const target=${merge};target.click();target.click();return true})()`);
    await dialogSays('Merged into main.');
    assert.equal(pullPosts.length,2,'Double click must submit exactly one merge');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must stay in the dialog after a merge');
    await shot('merge-merged');
    await click('Move task to Done');
    await waitFor(`!${openDialog}&&document.querySelector('[aria-label="Task status"]')?.value==='done'`);
    const card="[...document.querySelectorAll('.branch-operation')].find(item=>item.innerText.includes('Merged'))";
    const cardSays=text=>waitFor(`(${card})?.innerText.includes(${JSON.stringify(text)})`);
    await cardSays('CI on main after the merge');await cardSays('CI is still running.');
    assert.ok(await evaluate(`!(${card}).innerText.includes('git switch')&&!(${card}).innerText.includes('Copy switch command')`),'a merged branch shows no git commands');
    assert.ok(await evaluate(`getComputedStyle((${card}).querySelector('.merge-check-state .button-spinner')).animationName==='loading-spin'`),'running CI shows a moving indicator on the card');
    await evaluate(`((${card}).scrollIntoView({block:'center'}),true)`);await delay(250);
    await shot('merge-task-done');
    await ci('passed');
    // No click: the card follows running CI by itself.
    await delay(10000);
    await cardSays('CI passed.');
    await delay(250);
    await shot('merge-task-ci-passed');
  }
  // An owner moves a manual workspace to GitHub-managed membership: preview, dismiss twice, then apply.
  async function optInGitHubManagement() {
    const optIn=`/workspaces/${optInWorkspaceId}`;
    const dialog="document.querySelector('dialog[open]')";
    const open=async()=>{
      await navigate(`${optIn}/members`);
      await click('Use GitHub for membership');
      await waitFor(`!!${dialog}&&${dialog}.innerText.includes('Lose access')`);
    };
    await login('owner');
    for(const [name,width,height,mobile] of [['desktop-1280',1280,800,false],['mobile-390',390,844,true],['mobile-360',360,740,true]]) {
      await send('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile});
      await navigate(`${optIn}/members`);
      await waitFor(`!!(${button('Use GitHub for membership')})`);
      assert.ok(await evaluate(`!!(${button('Use GitHub for membership')})&&!/Syncing members|Members synchronized/.test(document.body.innerText)`),`${name}: a manual workspace offers opt-in and never synchronizes`);
      assert.ok(await evaluate(fits),`${name}: members page overflows horizontally`);
      await shot(`${name}-members-manual`);
      await open();
      assert.ok(await evaluate(`${dialog}.innerText.includes('outsider')`),`${name}: preview must name the member who loses access`);
      assert.ok(await evaluate(`${dialog}.contains(document.activeElement)`),`${name}: focus must stay inside the dialog`);
      assert.ok(await evaluate(fits),`${name}: dialog overflows horizontally`);
      await shot(`${name}-dialog`);
      if(name==='desktop-1280') {
        await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
        await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
        await waitFor(`!${dialog}`);
      } else if(name==='mobile-390') {
        await click('Cancel');
        await waitFor(`!${dialog}`);
      } else {
        await click('Enable GitHub membership');
        await waitFor(`!${dialog}&&document.body.innerText.includes('Members synchronized.')&&!(${button('Use GitHub for membership')})`);
        assert.ok(await evaluate(`!document.body.innerText.includes('Invite member')`),'Manual invitation controls must disappear after opt-in');
        await shot(`${name}-members-managed`);
      }
    }
    await send('Emulation.setDeviceMetricsOverride',{width:1280,height:800,deviceScaleFactor:1,mobile:false});
  }
  try {
    await send('Page.enable');await send('Runtime.enable');await send('Network.enable');
    await send('Fetch.enable',{patterns:[{urlPattern:'*',requestStage:'Request'}]});
    await send('Emulation.setDeviceMetricsOverride',{width:1280,height:800,deviceScaleFactor:1,mobile:false});
    await login('owner');
    await navigate(`${workspace}/members`);
    // The roster was imported moments ago by the HTTP phase, so opening the page needs no button press and the
    // server skips the import quietly. The import itself is covered above, after the opt-in.
    await waitFor('document.body.innerText.includes("browserdev")');
    assert.ok(await evaluate(`!/Syncing members|Members synchronized/.test(document.body.innerText)&&!(${button('Sync members')})&&!(${button('Try sync again')})`),'a current roster is neither re-imported nor offered a manual sync');
    await login('browserdev');
    await waitFor('!!document.querySelector(".workspace-card")');
    await navigate(`${workspace}/board`);
    await click('New task');
    await fill('#task-title','Browser domain task');
    await select('#task-type','fix');
    await click('Create task');
    await openTask('Browser domain task');
    await click('Edit task');
    await fill('#task-title','Browser domain updated');
    await click('Save changes');
    await waitFor(`!!(${titleButton('Browser domain updated')})`);
    await click('Create branch');
    await waitFor('document.querySelector("#branch-base")?.value==="main"');
    assert.equal(await evaluate('document.querySelector("#branch-repository")?.value'),repositoryId,'Task must use its bound repository');
    await click('Generate');
    await waitFor('document.querySelector("#branch-name")?.value==="fix/002-login"');
    assert.equal(branchPosts.length,0,'Generation and preview must not submit a branch');
    const confirm=button('Create branch');await waitFor(`!!(${confirm})`);
    await evaluate(`(()=>{const target=${confirm};target.click();target.click();return true})()`);
    await waitFor('document.querySelector("dialog")?.innerText.includes("Outcome unknown")');
    assert.equal(branchPosts.length,1,'Double click must submit exactly one request');
    assert.ok(await evaluate('!document.querySelector("dialog .branch-command")'));
    await click('Check status');
    await waitFor('document.querySelector("dialog")?.innerText.includes("GitHub reports that the ref exists")');
    await click('Close');
    await click('Create branch');
    await waitFor('document.querySelector("#branch-base")?.value==="main"');
    await fill('#branch-name','fix/002-browser');
    await click('Create branch');
    await waitFor('document.querySelector("dialog .branch-command")?.innerText.includes("git switch fix/002-browser")');
    assert.equal(branchPosts.length,2);
    await click('Close');
    await mergeBranch('Browser domain updated');
    await login('viewer');
    await navigate(`${workspace}/board`);
    await openTask('Browser domain updated');
    assert.ok(await evaluate(`!(${button('New task')}) && !(${button('Create branch')}) && !(${button('Edit task')})`),'Viewer must not see write controls');
    await login('browserdev');
    await navigate(`${workspace}/board`);
    await openTask('Browser domain updated');
    await click('Archive');
    await waitFor('document.querySelector(\'dialog[aria-label="Archive task"]\')?.open');
    await evaluate('document.querySelector(\'dialog[aria-label="Archive task"] .danger-button\').click();true');
    await waitFor(`!(${titleButton('Browser domain updated')})`);
    if(optInWorkspaceId) await optInGitHubManagement();
    console.log('PASS browser UI through real Next.js, Go and PostgreSQL: login, GitHub member synchronization, task create/edit/archive, AI suggestion, reviewed branch, pull request, conflict, merge, duplicate click, uncertain result and viewer denial');
  } finally {
    try {await send('Browser.close');} finally {socket.close();}
  }
}
