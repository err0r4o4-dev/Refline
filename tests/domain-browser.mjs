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
  const requests=new Map(),branchPosts=[],pullPosts=[],deletePosts=[],restorePosts=[],pageReads=[];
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
      const {request,type}=message.params;
      if(type==='Document'||request.url===`${origin}/api/v1/me`||'RSC' in request.headers||new URL(request.url).searchParams.has('_rsc'))pageReads.push(request.url);
      if(request.method==='POST'&&request.url.startsWith(`${origin}/api/v1/tasks/`)&&new URL(request.url).pathname.endsWith('/branches'))branchPosts.push(request.url);
      if(request.method==='POST'&&/\/api\/v1\/branches\/[^/]+\/(pull-request|merge)$/.test(new URL(request.url).pathname))pullPosts.push(request.url);
      if(request.method==='POST'&&/\/api\/v1\/branches\/[^/]+\/delete$/.test(new URL(request.url).pathname))deletePosts.push(request.url);
      if(request.method==='POST'&&/\/api\/v1\/branches\/[^/]+\/restore$/.test(new URL(request.url).pathname))restorePosts.push(request.url);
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
  const detailStatus="document.querySelector('[aria-label=\"Task status\"]')?.value";
  // After a merge: running CI waits, failed CI needs a confirmed move, and passed CI moves the task by itself.
  async function settleTask(title) {
    const card=`${titleButton(title)}?.closest('.task-card')`;
    const cardHas=text=>waitFor(`!!${card}?.innerText.includes(${JSON.stringify(text)})`);
    const mergedTab="[...document.querySelectorAll('.status-tabs button')][2].click();true";
    const move=`${card}.querySelector('.task-merge button')`;
    await navigate(`${workspace}/board`);
    await cardHas('Awaiting CI');
    assert.ok(await evaluate(`!${move}&&getComputedStyle(${card}.querySelector('.task-merge .button-spinner')).animationName==='loading-spin'`),'waiting CI shows a moving indicator and no button');
    await delay(250);await shot('merged-waiting');
    await ci('failed');
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await navigate(`${workspace}/board`);
      await waitFor(`!!${card}`);
      if(mobile)await evaluate(mergedTab);
      await cardHas(locale==='en'?'CI failed':'CI ไม่ผ่าน');
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: board overflows`);
        await shot(`merged-board-${name}-${locale}-${theme}`);
      }
      await evaluate(`${move}.click();true`);
      await waitFor(`!!${openDialog}`);await delay(250);
      assert.ok(await evaluate(fits),`${name} ${locale}: confirmation overflows`);
      await shot(`merged-confirm-${name}-${locale}`);
      await press('Escape',27);
      await waitFor(`!${openDialog}`);
    }
    await size(1280,800,false);await setLocale('en');
    await navigate(`${workspace}/board`);
    await cardHas('CI failed');
    await checkMotion(`${move}.click()`,'.workspace-dialog');
    await evaluate(`${move}.focus();true`);
    await press('Enter',13,'\r');
    await dialogSays('CI failed for the merged code of');
    assert.equal(await evaluate('document.activeElement.textContent.trim()'),'Cancel','the confirmation must open on Cancel');
    await press('Escape',27);
    await waitFor(`!${openDialog}`);
    assert.ok(await evaluate(`document.activeElement===${move}`),'focus must return to the button');
    await evaluate(`${move}.click();true`);
    await click('Move to Completed');
    await openTask(title);
    await waitFor(`!${openDialog}&&${detailStatus}==='done'`);
    // Back in Merged, a passed run moves the task without any click.
    // The menu shows the old status until the API has answered.
    await evaluate(`(()=>{const field=document.querySelector('[aria-label="Task status"]');field.value='merged';field.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
    await waitFor(`${detailStatus}==='merged'&&document.querySelector('.detail-properties .task-merge')?.innerText.includes('CI failed')`);
    await shot('merged-details');
    await ci('passed');
    for(let i=0;i<45&&await evaluate(detailStatus)!=='done';i++)await delay(1000);
    assert.equal(await evaluate(detailStatus),'done','passed CI must move the task to Completed');
    await delay(250);await shot('merged-auto-done');
    await ci('running');
    await navigate(`${workspace}/board`);await openTask(title);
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
    await waitFor('document.querySelector("#pull-request-body")?.value.includes("Summary of changes")');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must enter the merge dialog');
    await shot('merge-open-pull-request');
    await press('Escape',27);
    await waitFor(`!${openDialog}`);
    assert.ok(await evaluate(`document.activeElement===${button('Merge')}`),'focus must return to the button that opened the dialog');
    await click('Merge');
    await click('Open pull request');
    await dialogSays('There are no conflicts with main.');
    await dialogSays('CI passed.');
    await waitFor('document.querySelector("#merge-commit-title")?.value.includes("Browser domain updated")');
    await waitFor('document.querySelector("#merge-commit-message")?.value.includes("Summary of changes")');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must stay in the dialog when its content changes');
    assert.equal(pullPosts.length,1);
    await shot('merge-clean');
    await login('viewer');
    await board();
    await waitFor(`!!(${button('View changes')})`);
    assert.ok(await evaluate(`!(${button('Merge')})`),'Viewer must not be offered a merge');
    await click('View changes');
    await dialogSays('There are no conflicts with main.');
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
      assert.ok((await evaluate(commands)).endsWith('git switch fix/REF-002.2-browser\ngit merge origin/main'),'conflict guidance names both branches');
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
    await dialogSays('There are no conflicts with main.');
    await dialogSays('CI is still running.');
    assert.ok(await evaluate(`getComputedStyle(${openDialog}.querySelector('.merge-check-state .button-spinner')).animationName==='loading-spin'`),'running CI shows a moving indicator');
    await delay(250);
    await shot('merge-ci-running');
    await ci('failed');
    // No click: the dialog follows running CI by itself.
    await delay(10000);
    await dialogSays('CI failed: 1 of 2 checks. Merging is still permitted.');
    // CI of the merge commit is still running when the task shows it.
    await ci('running');
    const merge=button('Merge into main');await waitFor(`!!(${merge})`);
    await evaluate(`(()=>{const target=${merge};target.click();target.click();return true})()`);
    await dialogSays('Merged into main.');
    assert.equal(pullPosts.length,2,'Double click must submit exactly one merge');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must stay in the dialog after a merge');
    await shot('merge-merged');
    await dialogSays('The task is in Merged. It will move to Completed when CI passes.');
    assert.ok(await evaluate(`!(${button('Move task to Completed')})`),'running CI must not offer the move to Completed');
    await press('Escape',27);
    await waitFor(`!${openDialog}&&${detailStatus}==='merged'`);
    await settleTask(title);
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
  const layouts=[['1280',1280,800,false],['390',390,844,true],['360',360,740,true]];
  const setLocale=value=>send('Network.setCookie',{name:'refline-locale',value,url:origin});
  const setTheme=theme=>evaluate(`(()=>{const root=document.documentElement;root.dataset.theme=${JSON.stringify(theme)};root.style.colorScheme=${JSON.stringify(theme)};return true})()`);
  // Properties that animate inside the element while the action runs and shortly after.
  const animated=(action,inside)=>evaluate(`(async()=>{const seen=new Set();${action};const end=performance.now()+500;while(performance.now()<end){for(const item of document.getAnimations())if(item.transitionProperty&&item.effect.target.closest(${JSON.stringify(inside)}))seen.add(item.transitionProperty);await new Promise(requestAnimationFrame);}return [...seen]})()`);
  async function checkMotion(action,inside) {
    const seen={};
    for(const value of ['reduce','no-preference']) {
      await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value}]});
      seen[value]=await animated(action,inside);
      await press('Escape',27);
      await waitFor(`!document.querySelector(${JSON.stringify(inside)})`);
    }
    assert.ok(seen.reduce.includes('opacity')&&!seen.reduce.includes('translate')&&!seen.reduce.includes('scale'),`reduced motion animates ${seen.reduce}`);
    assert.ok(seen['no-preference'].includes('opacity')&&seen['no-preference'].includes('translate'),`motion animates ${seen['no-preference']}`);
  }
  // The Owner limits merging with the keyboard. The Member then reads the reason in the merge dialog.
  async function branchRules(title) {
    const panel="document.querySelector('.branch-rules')";
    const right=start=>`[...document.querySelectorAll('.branch-rules .rule-right')].find(item=>item.getAttribute('aria-label')?.startsWith(${JSON.stringify(start)}))`;
    const openTab=async()=>{
      await navigate(`${workspace}/settings`);
      await waitFor("!!document.querySelector('#settings-tab-rules')");
      await evaluate("document.querySelector('#settings-tab-rules').click();true");
      await waitFor(`!!${panel}?.querySelector('tbody tr')`);
    };
    const reach=async target=>{for(let i=0;i<40&&!await evaluate(`document.activeElement===(${target})`);i++)await press('Tab',9);assert.ok(await evaluate(`document.activeElement===(${target})`),`Tab must reach ${target}`);};
    const radio=value=>`${openDialog}.querySelector('input[type=radio][value=${value}]')`;
    async function setMerge(from,key,code,to,shown) {
      const cell=right('Merge into, main:');
      await openTab();
      await waitFor(`(${cell})?.getAttribute('aria-label')===${JSON.stringify(from.label)}`);
      await reach(cell);
      await press('Enter',13,'\r');
      await waitFor(`!!${openDialog}`);
      assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must enter the rights dialog');
      await reach(radio(from.role));
      for(let i=0;i<2;i++)await press(key,code);
      assert.ok(await evaluate(`${radio(to)}.checked`),'the arrow keys must change the role');
      await reach(button('Apply'));
      await press('Enter',13,'\r');
      await waitFor(`!${openDialog}&&(${cell})?.getAttribute('aria-label')===${JSON.stringify(shown)}`);
      assert.ok(await evaluate(`document.activeElement===(${cell})`),'focus must return to the right');
      await reach(button('Save changes'));
      await press('Enter',13,'\r');
      await waitFor("document.querySelector('.toast-region')?.innerText.includes('Branch rules saved')");
      await waitFor(`[...${panel}.querySelectorAll('button')].find(item=>item.textContent.trim()==='Save changes')?.disabled`);
    }
    const everyone={role:'member',label:'Merge into, main: Owner, Admin and Member'},onlyOwner={role:'owner',label:'Merge into, main: Owner'};
    await login('browserdev');
    await openTab();
    await waitFor(`${panel}.innerText.includes('Only the owner can change these rules.')`);
    assert.ok(await evaluate(`!${panel}.querySelector('button,select')`),'a Member reads the rules without controls');
    await shot('rules-member');
    await login('owner');
    await setMerge(everyone,'ArrowDown',40,'owner',onlyOwner.label);
    for(const [name,width,height,mobile] of [...layouts,['768',768,900,false]])for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await openTab();
      await waitFor(`${panel}.innerText.includes(${JSON.stringify(locale==='en'?'GitHub has no rule for this branch.':'GitHub ไม่มีกฎสำหรับ branch นี้')})`);
      assert.ok(await evaluate(`[...${panel}.querySelectorAll('button,select')].every(item=>{const box=item.getBoundingClientRect();return box.left>=0&&box.right<=window.innerWidth})`),`${name} ${locale}: rule controls are cut off`);
      assert.ok(await evaluate(`[...${panel}.querySelectorAll('.rule-right')].every(item=>item.getBoundingClientRect().height<=64)`),`${name} ${locale}: rights are squeezed into narrow columns`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: branch rules overflow`);
        await shot(`rules-${name}-${locale}-${theme}`);
      }
      await evaluate(`${panel}.querySelector('tbody .rule-right').click();true`);
      await waitFor(`!!${openDialog}?.querySelector('.rule-people input')`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: rights dialog overflows`);
        await shot(`rules-dialog-${name}-${locale}-${theme}`);
      }
      await press('Escape',27);
      await waitFor(`!${openDialog}`);
    }
    await size(1280,800,false);await setLocale('en');
    await openTab();
    await checkMotion(`(${right('Merge into, main:')}).click()`,'.workspace-dialog');
    await login('browserdev');
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await navigate(`${workspace}/board`);
      if(mobile)await evaluate("document.querySelector('.status-tabs button').click();true");
      await openTask(title);
      await click('Merge');
      await dialogSays(locale==='en'?'You cannot merge into main. Allowed: Owner.':'คุณ merge เข้า main ไม่ได้ ผู้ที่ทำได้: ');
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: refused merge overflows`);
        await shot(`rules-denied-${name}-${locale}-${theme}`);
      }
    }
    assert.equal(pullPosts.length,0);
    await size(1280,800,false);await setLocale('en');
    await login('owner');
    await setMerge(onlyOwner,'ArrowUp',38,'member',everyone.label);
    await login('browserdev');
    await navigate(`${workspace}/board`);await openTask(title);
  }
  // Commits that were pushed after the merge move the task back and get their own pull request.
  async function mergeAgain(title) {
    const response=await fetch(`${fixtureOrigin}/push?branch=fix/REF-002.2-browser`,{method:'POST',signal:AbortSignal.timeout(5000)});
    assert.equal(response.status,204);
    const notice="document.querySelector('.unmerged-commits')";
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      const state=locale==='en'?'New commits':'มี commit ใหม่';
      for(const [page,text] of [['branches',state],['overview',state],['activity',locale==='en'?'back to In progress after new commits':'กลับไปยังกำลังดำเนินการหลังมี commit ใหม่']]) {
        await navigate(`${workspace}/${page}`);
        await waitFor(`document.querySelector('main')?.innerText.includes(${JSON.stringify(text)})`);
        for(const theme of ['light','dark']) {
          await setTheme(theme);await delay(250);
          assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: ${page} with new commits overflows`);
          await shot(`reopened-${page}-${name}-${locale}-${theme}`);
        }
      }
      await navigate(`${workspace}/board`);
      if(mobile)await evaluate("[...document.querySelectorAll('.status-tabs button')][1].click();true");
      await waitFor(`${titleButton(title)}?.closest('.task-card')?.querySelector('.branch-state')?.innerText===${JSON.stringify(state)}`);
      await delay(250);await shot(`reopened-board-${name}-${locale}`);
      await openTask(title);
      await waitFor(`document.querySelector('[aria-label="${locale==='en'?'Task status':'สถานะงาน'}"]')?.value==='in_progress'`);
      await waitFor(`!!${notice}?.innerText.includes(${JSON.stringify(locale==='en'?'1 new commit has not been merged.':'มี commit ใหม่ 1 รายการที่ยังไม่ได้ merge')})`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await evaluate(`(${notice}.scrollIntoView({block:'center'}),true)`);await delay(250);
        assert.ok(await evaluate(`${fits}&&${notice}.scrollWidth<=${notice}.clientWidth`),`${name} ${locale} ${theme}: new commits overflow`);
        await shot(`merge-again-card-${name}-${locale}-${theme}`);
      }
    }
    await size(1280,800,false);await setLocale('en');
    await navigate(`${workspace}/board`);await openTask(title);
    const again=button('Open new pull request');await waitFor(`!!(${again})`);
    for(const value of ['reduce','no-preference']) {
      await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value}]});
      await navigate(`${workspace}/board`);await waitFor(`!!(${titleButton(title)})`);
      const seen=await animated(`${titleButton(title)}.click()`,'.unmerged-commits');
      await waitFor(`!!(${again})`);
      assert.ok(seen.includes('opacity')&&seen.includes('translate')===(value==='no-preference'),`${value}: new commits animate ${seen}`);
    }
    await evaluate(`(${again}).focus();true`);
    await press('Enter',13,'\r');
    await dialogSays('this branch has new commits');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must enter the merge dialog');
    assert.ok(await evaluate(`!(${button('Delete branch')})&&!(${button('Move task to Completed')})`),'unfinished work must not look finished');
    await delay(250);await shot('merge-again-dialog');
    const posts=pullPosts.length;
    await click('Open pull request');
    await dialogSays('There are no conflicts with main.');
    await click('Merge into main');
    await dialogSays('Merged into main.');
    assert.equal(pullPosts.length,posts+2);
    await press('Escape',27);
    await waitFor(`!${openDialog}&&!${notice}`);
    // The second merge finishes the task like the first one.
    await waitFor(`${detailStatus}==='merged'`);
    await ci('passed');
    for(let i=0;i<45&&await evaluate(detailStatus)!=='done';i++)await delay(1000);
    assert.equal(await evaluate(detailStatus),'done','CI of the second merge must finish the task again');
    await ci('running');
  }
  // The merged branch is deleted from its card, after every refusal to do so by accident.
  async function deleteBranch(title) {
    const card="[...document.querySelectorAll('.branch-operation')].find(item=>item.innerText.includes('fix/REF-002.2-browser'))";
    const target=`[...(${card})?.querySelectorAll('button')??[]].find(item=>['Delete branch','ลบ branch'].includes(item.textContent.trim()))`;
    const danger=`${openDialog}?.querySelector('.danger-button')`;
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await navigate(`${workspace}/board`);
      if(mobile)await evaluate("[...document.querySelectorAll('.status-tabs button')].at(-1).click();true");
      await openTask(title);
      await waitFor(`!!(${target})`);
      await evaluate(`(${target}).click();true`);
      await waitFor(`!!(${danger})`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: delete dialog overflows`);
        await shot(`delete-branch-${name}-${locale}-${theme}`);
      }
    }
    await size(1280,800,false);await setLocale('en');
    await navigate(`${workspace}/board`);await openTask(title);
    await waitFor(`!!(${target})`);
    await checkMotion(`(${target}).click()`,'.merge-dialog');
    await evaluate(`(${target}).focus();true`);
    await press('Enter',13,'\r');
    await waitFor(`!!(${danger})`);
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)&&document.activeElement!==${danger}`),'the dialog must open on a safe control');
    await press('Escape',27);
    await waitFor(`!${openDialog}`);
    assert.ok(await evaluate(`document.activeElement===${target}`),'focus must return to the delete button');
    assert.equal(deletePosts.length,0,'Opening the dialog must not delete');
    await evaluate(`(${target}).click();true`);
    await waitFor(`!!(${danger})`);
    await evaluate(`(()=>{const target=${danger};target.click();target.click();return true})()`);
    await dialogSays('The branch has been deleted on GitHub.');
    assert.equal(deletePosts.length,1,'Double click must submit exactly one deletion');
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must stay in the dialog after a deletion');
    await shot('delete-branch-deleted');
    await click('Done');
    await waitFor(`!${openDialog}&&(${card})?.innerText.includes('Deleted')&&!(${target})`);
    await shot('delete-branch-card');
  }
  // The Branches page deletes too, but not a branch that a GitHub rule protects.
  async function branchesPage(title) {
    const ahead=async value=>assert.equal((await fetch(`${fixtureOrigin}/ahead?value=${value}`,{method:'POST',signal:AbortSignal.timeout(5000)})).status,204);
    const created=await evaluate(`(async()=>{
      const read=async path=>(await fetch('/api/v1/'+path)).json();
      const {csrf_token}=await read('me');
      const task=(await read('workspaces/${workspaceId}/tasks')).items.find(item=>item.title===${JSON.stringify(title)});
      const codes=[];
      for(const branch_name of ['fix/005-page','fix/006-guarded'])codes.push((await fetch('/api/v1/tasks/'+task.id+'/branches',{method:'POST',headers:{'Content-Type':'application/json','X-CSRF-Token':csrf_token,'Idempotency-Key':crypto.randomUUID()},body:JSON.stringify({repository_id:task.repository_id,base_branch:'main',branch_name})})).status);
      return codes.join();
    })()`);
    assert.equal(created,'201,201');
    const cardOf=name=>`[...document.querySelectorAll('.branch-operation')].find(item=>item.innerText.includes('${name}'))`;
    const targetOf=name=>`[...(${cardOf(name)})?.querySelectorAll('button')??[]].find(item=>['Delete branch','ลบ branch'].includes(item.textContent.trim()))`;
    const guarded=targetOf('fix/006-guarded'),target=targetOf('fix/005-page');
    const openCreated=async button=>{
      await navigate(`${workspace}/branches`);
      await waitFor("!!document.querySelector('#branches-tab-refline')");
      await evaluate("document.querySelector('#branches-tab-refline').click();true");
      await waitFor(`!!(${button})`);
    };
    const openPage=()=>openCreated(`(${target})&&(${guarded})?.disabled`);
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await openPage();
      assert.ok(await evaluate(`(${cardOf('fix/006-guarded')}).innerText.includes('${locale==='en'?'Protected':'ได้รับการป้องกัน'}')&&!!document.getElementById((${guarded}).getAttribute('aria-describedby'))?.innerText&&!(${target}).disabled`),`${name} ${locale}: only the protected branch is blocked, with a reason`);
      await evaluate(`(${cardOf('fix/006-guarded')}).scrollIntoView({block:'start'});true`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: branches page overflows`);
        await shot(`branches-page-${name}-${locale}-${theme}`);
      }
    }
    await size(1280,800,false);await setLocale('en');await ahead(0);
    await openPage();
    await checkMotion(`(${target}).click()`,'.merge-dialog');
    const before=deletePosts.length;
    await evaluate(`(${target}).focus();true`);
    await press('Enter',13,'\r');
    await dialogSays('All of its commits are already in main.');
    await press('Escape',27);
    await waitFor(`!${openDialog}`);
    assert.ok(await evaluate(`document.activeElement===${target}`),'focus must return to the delete button');
    assert.equal(deletePosts.length,before,'Opening the dialog must not delete');
    await evaluate(`(${target}).click();true`);
    await dialogSays('All of its commits are already in main.');
    await evaluate(`(()=>{const target=${openDialog}.querySelector('.danger-button');target.click();target.click();return true})()`);
    await dialogSays('The branch has been deleted on GitHub.');
    assert.equal(deletePosts.length,before+1,'Double click must submit exactly one deletion');
    await click('Done');
    await waitFor(`!${openDialog}&&(${cardOf('fix/005-page')})?.innerText.includes('Deleted')&&!(${target})`);
    await shot('branches-page-deleted');
    const recover=`[...(${cardOf('fix/005-page')})?.querySelectorAll('button')??[]].find(item=>['Restore branch','กู้คืน branch'].includes(item.textContent.trim()))`;
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await openCreated(recover);
      await evaluate(`(${recover}).scrollIntoView({block:'center'});(${recover}).click();true`);
      await waitFor(`!!${openDialog}?.innerText.includes('fix/005-page')`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: restore dialog overflows`);
        await shot(`restore-dialog-${name}-${locale}-${theme}`);
      }
      await press('Escape',27);
      await waitFor(`!${openDialog}`);
    }
    await size(1280,800,false);await setLocale('en');
    await openCreated(recover);
    await checkMotion(`(${recover}).click()`,'.merge-dialog');
    await evaluate(`(${recover}).focus();true`);
    await press('Enter',13,'\r');
    await dialogSays('This will recreate the branch on GitHub');
    await press('Escape',27);
    await waitFor(`!${openDialog}`);
    assert.ok(await evaluate(`document.activeElement===${recover}`),'focus must return to the restore button');
    assert.equal(restorePosts.length,0,'Opening the dialog must not restore');
    await evaluate(`(${recover}).click();true`);
    await dialogSays('This will recreate the branch on GitHub');
    await evaluate(`(()=>{const target=${openDialog}.querySelector('[type=submit]');target.click();target.click();return true})()`);
    await dialogSays('The branch has been restored on GitHub.');
    assert.equal(restorePosts.length,1,'Double click must submit exactly one restore');
    await shot('restore-dialog-done');
    await click('Done');
    await waitFor(`!${openDialog}&&(${cardOf('fix/005-page')})?.innerText.includes('No commits yet')&&!!(${target})&&!(${recover})`);
    await ahead(1);
  }
  // A branch with unmerged commits needs its typed name. An empty one does not.
  async function discardBranches(title) {
    const ahead=async value=>assert.equal((await fetch(`${fixtureOrigin}/ahead?value=${value}`,{method:'POST',signal:AbortSignal.timeout(5000)})).status,204);
    const created=await evaluate(`(async()=>{
      const read=async path=>(await fetch('/api/v1/'+path)).json();
      const {csrf_token}=await read('me');
      const task=(await read('workspaces/${workspaceId}/tasks')).items.find(item=>item.title===${JSON.stringify(title)});
      const codes=[];
      for(const branch_name of ['fix/003-discard','fix/004-empty'])codes.push((await fetch('/api/v1/tasks/'+task.id+'/branches',{method:'POST',headers:{'Content-Type':'application/json','X-CSRF-Token':csrf_token,'Idempotency-Key':crypto.randomUUID()},body:JSON.stringify({repository_id:task.repository_id,base_branch:'main',branch_name})})).status);
      return codes.join();
    })()`);
    assert.equal(created,'201,201');
    const cardOf=name=>`[...document.querySelectorAll('.branch-operation')].find(item=>item.innerText.includes('${name}'))`;
    const targetOf=name=>`[...(${cardOf(name)})?.querySelectorAll('button')??[]].find(item=>['Delete branch','ลบ branch'].includes(item.textContent.trim()))`;
    const danger=`${openDialog}?.querySelector('.danger-button')`,field='#delete-branch-name',target=targetOf('fix/003-discard');
    const before=deletePosts.length;
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await navigate(`${workspace}/board`);
      if(mobile)await evaluate("[...document.querySelectorAll('.status-tabs button')].at(-1).click();true");
      await openTask(title);
      await waitFor(`!!(${target})`);
      await evaluate(`(${target}).click();true`);
      await waitFor(`!!${openDialog}?.querySelector('${field}')`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: discard dialog overflows`);
        await shot(`discard-branch-${name}-${locale}-${theme}`);
      }
    }
    await size(1280,800,false);await setLocale('en');
    await navigate(`${workspace}/board`);await openTask(title);
    await waitFor(`!!(${target})`);
    await checkMotion(`(${target}).click()`,'.merge-dialog');
    await evaluate(`(${target}).focus();true`);
    await press('Enter',13,'\r');
    await waitFor(`!!${openDialog}?.querySelector('${field}')`);
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must stay in the dialog when the commits arrive');
    await dialogSays('1 commit is not in main.');await dialogSays('Add login');
    await fill(field,'fix/003');
    await press('Enter',13,'\r');
    assert.ok(await evaluate(`(${danger}).disabled`),'a partial name must not enable the deletion');
    assert.equal(deletePosts.length,before,'a partial name must not delete');
    await fill(field,'fix/003-discard');
    await waitFor(`!(${danger}).disabled`);
    await press('Enter',13,'\r');
    await dialogSays('The branch has been deleted on GitHub.');await dialogSays('Last commit:');
    assert.equal(deletePosts.length,before+1);
    assert.ok(await evaluate(`${openDialog}.contains(document.activeElement)`),'focus must stay in the dialog after a deletion');
    await delay(250);await shot('discard-branch-deleted');
    await click('Done');
    await waitFor(`!${openDialog}&&(${cardOf('fix/003-discard')})?.innerText.includes('Deleted')&&!(${target})`);
    await ahead(0);
    await evaluate(`(${targetOf('fix/004-empty')}).click();true`);
    await dialogSays('All of its commits are already in main.');
    assert.ok(await evaluate(`!${openDialog}.querySelector('${field}')`),'an empty branch needs no typed name');
    await delay(250);await shot('discard-branch-empty');
    await evaluate(`(()=>{const target=${danger};target.click();target.click();return true})()`);
    await dialogSays('The branch has been deleted on GitHub.');
    assert.equal(deletePosts.length,before+2,'Double click must submit exactly one deletion');
    await click('Done');
    await ahead(1);
  }
  async function notificationSettings() {
    const hook=`https://hooks.slack.com/services/T${'1'.repeat(9)}/B${'2'.repeat(9)}/${'f'.repeat(24)}`;
    const openTab=async()=>{
      await navigate(`${workspace}/settings`);
      await waitFor("!!document.querySelector('#settings-tab-notifications')");
      await evaluate("document.querySelector('#settings-tab-notifications').click();true");
    };
    await openTab();
    await waitFor("document.body.innerText.includes('Only owners and admins may change these settings.')");
    assert.ok(await evaluate("!document.querySelector('#slack-url')"),'a member must not see the channel forms');
    await login('owner');
    await openTab();
    const slack="document.querySelector('form[aria-labelledby=\"slack-title\"]')";
    await waitFor(`!!${slack}`);
    assert.equal(await evaluate(`${slack}.querySelectorAll('fieldset input:checked').length`),0,'every event starts off');
    await fill('#slack-url',hook);
    await evaluate(`${slack}.querySelector('fieldset input').click();true`);
    await click('Save changes',slack);
    await waitFor(`document.body.innerText.includes('The Slack settings have been saved')`);
    assert.ok(await evaluate(`document.querySelector('#slack-url').value===''&&!document.documentElement.outerHTML.includes(${JSON.stringify(hook)})`),'the saved URL must not stay in the page');
    await click('Send test message',slack);
    await waitFor(`document.body.innerText.includes('A test message has been sent to Slack')`);
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await openTab();
      await waitFor(`!!${slack}`);
      for(const theme of ['light','dark']) {
        await setTheme(theme);await delay(250);
        assert.ok(await evaluate(fits),`${name} ${locale} ${theme}: notification settings overflow`);
        await evaluate(`${slack}.scrollIntoView({block:'end'});true`);
        await shot(`notifications-${name}-${locale}-${theme}`);
      }
    }
    await size(1280,800,false);await setLocale('en');
    await openTab();
    await waitFor(`!!${slack}&&!!(${button('Remove',slack)})`);
    await checkMotion(button('Remove',slack)+'.click()','.workspace-dialog');
    await click('Remove',slack);
    await dialogSays('Refline will delete the saved URL');
    await shot('notifications-remove');
    await click('Remove');
    await waitFor(`!${openDialog}&&document.body.innerText.includes('Slack has been removed')&&${slack}.innerText.includes('Not connected')`);
    await login('browserdev');
  }
  // An owner moves a manual workspace to GitHub-managed membership: preview, dismiss twice, then apply.
  async function optInGitHubManagement() {
    const optIn=`/workspaces/${optInWorkspaceId}`;
    const dialog="document.querySelector('dialog[open]')";
    const open=async()=>{
      await navigate(`${optIn}/members`);
      await click('Manage membership with GitHub');
      await waitFor(`!!${dialog}&&${dialog}.innerText.includes('Will lose access')`);
    };
    await login('owner');
    for(const [name,width,height,mobile] of [['desktop-1280',1280,800,false],['mobile-390',390,844,true],['mobile-360',360,740,true]]) {
      await send('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile});
      await navigate(`${optIn}/members`);
      await waitFor(`!!(${button('Manage membership with GitHub')})`);
      assert.ok(await evaluate(`!!(${button('Manage membership with GitHub')})&&!/Synchronizing members|Members have been synchronized/.test(document.body.innerText)`),`${name}: a manual workspace offers opt-in and never synchronizes`);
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
        await waitFor(`!${dialog}&&document.body.innerText.includes('Members have been synchronized.')&&!(${button('Manage membership with GitHub')})`);
        assert.ok(await evaluate(`document.body.innerText.includes('Invite member')`),'Hybrid invitation controls must remain available after opt-in');
        await shot(`${name}-members-managed`);
      }
    }
    await send('Emulation.setDeviceMetricsOverride',{width:1280,height:800,deviceScaleFactor:1,mobile:false});
  }
  // The URL holds the search and filters: reload, links, Back, the sidebar, the language and sign-in all keep to it.
  // Another user opens these pages, because they use up the merge check limit that later steps of browserdev need.
  // Finds an archived task, reads it and returns it to the board, then archives it again.
  async function restoreArchived(title) {
    const row=`${titleButton(title)}?.closest('.archived-row')`;
    const restore=scope=>`[...(${scope}?.querySelectorAll('button')??[])].find(button=>button.getAttribute('aria-label')?.startsWith('Restore REF-'))`;
    const openArchive=async()=>{await click('Archived');await waitFor(`!!${row}`);};
    await login('viewer');
    await navigate(`${workspace}/board`);
    await openArchive();
    assert.ok(await evaluate(`!${restore(row)}`),'Viewer must not see Restore');

    await login('owner');
    await navigate(`${workspace}/board`);
    await openArchive();
    await fill('.search-box input','no such task');
    await waitFor("document.body.innerText.includes('No matching archived tasks')");
    await fill('.search-box input','domain updated');
    await waitFor(`!!${row}`);
    await openTask(title);
    await waitFor("document.querySelector('.task-detail')?.innerText.includes('This task is archived and read-only.')");
    assert.ok(await evaluate("!document.querySelector('.task-detail select')"),'archived details must be read-only');
    for(const name of ['Edit task','Archive','Create branch','Move to another repository','Delete branch'])assert.ok(await evaluate(`!(${button(name,"document.querySelector('.task-detail')")})`),`${name} must not be offered`);
    await delay(250);await shot('archived-details');
    await evaluate("document.querySelector('.task-detail .detail-top button:last-child').click();true");

    await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-reduced-motion',value:'reduce'}]});
    for(const [name,width,height,mobile] of layouts)for(const locale of ['en','th']) {
      await size(width,height,mobile);await setLocale(locale);
      await navigate(`${workspace}/board`);
      await click(locale==='en'?'Archived':'คลังงาน');
      await waitFor(`!!${row}`);
      assert.ok(await evaluate(fits),`archive overflows at ${name} ${locale}`);
      assert.ok(await evaluate(`[...document.querySelectorAll('.task-view-toggle button'),...${row}.querySelectorAll('.secondary-button')].every(item=>item.scrollWidth<=item.clientWidth&&item.getBoundingClientRect().right<=window.innerWidth)`),`archive controls are cut off at ${name} ${locale}`);
      if(mobile)assert.ok(await evaluate(`${row}.querySelector('.secondary-button').getBoundingClientRect().height>=40`),`Restore is too small at ${name}`);
      assert.deepEqual(await evaluate(`document.getAnimations().filter(item=>item.animationName!=='loading-spin'&&item.effect?.getKeyframes().some(frame=>['transform','translate','scale'].some(name=>name in frame))).length`),0,'reduced motion must not move anything');
      await shot(`archived-${name}-${locale}`);
    }
    await size(1280,800,false);await setLocale('en');
    await send('Emulation.setEmulatedMedia',{features:[]});

    await navigate(`${workspace}/board`);
    await openArchive();
    const others=await evaluate("document.querySelectorAll('.archived-row').length")-1;
    await evaluate(`${restore(row)}.focus();true`);
    await press('Enter',13,'\r');
    await waitFor("/REF-\\d+ has been restored to /.test(document.querySelector('.toast-region')?.innerText??'')");
    await waitFor(`!(${titleButton(title)})`);
    await waitFor(others?"document.activeElement?.classList.contains('task-title-button')":"document.activeElement?.id==='tasks-title'");
    await navigate(`${workspace}/board`);
    await openTask(title);
    await click('Archive');
    await waitFor('document.querySelector(\'dialog[aria-label="Archive task"]\')?.open');
    await evaluate('document.querySelector(\'dialog[aria-label="Archive task"] .danger-button\').click();true');
    await waitFor(`!(${titleButton(title)})`);
  }
  // Reads the archive of My Tasks and cancels a deletion. The API scenario deletes the task afterwards.
  async function deleteArchived(title) {
    const row=`${titleButton(title)}?.closest('.archived-row')`,remove=`${row}?.querySelector('[data-tone="danger"]')`;
    const dialog='document.querySelector(\'dialog[aria-label="Delete task permanently"]\')';
    await login('browserdev');
    await navigate(`${workspace}/board`);
    await click('Archived');await waitFor(`!!${row}`);
    assert.ok(await evaluate(`!${remove}`),'Member must not see Delete');
    await login('owner');
    await navigate(`${workspace}/my-tasks`);
    assert.deepEqual(await evaluate("[...document.querySelectorAll('.task-view-toggle button')].map(item=>item.textContent)"),['List','Archived']);
    await click('Archived');
    await waitFor("document.querySelector('.archived-row')||document.body.innerText.includes('No matching archived tasks')");
    await navigate(`${workspace}/board`);
    await click('Archived');await waitFor(`!!${row}`);
    await evaluate(`${remove}.focus();true`);
    await press('Enter',13,'\r');
    await waitFor(`${dialog}?.open`);
    assert.equal(await evaluate('document.activeElement.textContent'),'Cancel','the safe action must have the focus');
    await delay(250);await shot('delete-archived');
    await press('Enter',13,'\r');
    await waitFor(`!${dialog}`);
    assert.ok(await evaluate(`document.activeElement===${remove}`),'focus must return to Delete');
  }
  async function filtersInURL(title) {
    const board=`${workspace}/board`;
    const field=index=>`document.querySelector('#task-filters label:nth-of-type(${index}) select')`;
    const search="document.querySelector('.search-box input')";
    const query=()=>evaluate('Object.fromEntries(new URLSearchParams(location.search))');
    const listed=`!!(${titleButton(title)})`;
    const open=async path=>{
      await evaluate('window.previousPage=true');
      await send('Page.navigate',{url:`${origin}${path}`});
      await waitFor("!window.previousPage&&document.readyState==='complete'");
    };
    // Selects a value and reports every value that the control shows while Next.js applies the new URL.
    const choose=(index,value)=>evaluate(`(async()=>{const field=${field(index)};const set=Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'value').set;set.call(field,${JSON.stringify(value)});field.dispatchEvent(new Event('change',{bubbles:true}));const seen=new Set();const end=performance.now()+600;while(performance.now()<end){seen.add(field.value);await new Promise(requestAnimationFrame);}return [...seen]})()`);
    const shows=async(q,status,priority)=>waitFor(`${search}?.value===${JSON.stringify(q)}&&${field(1)}?.value===${JSON.stringify(status)}&&${field(2)}?.value===${JSON.stringify(priority)}`);

    await login('owner');
    await open(`${workspace}/overview`);
    const section=name=>`document.querySelector('.sidebar-nav a[href*="/${name}"]')`;
    await waitFor(`!!${section('board')}`);
    await evaluate(`${section('board')}.click();true`);
    await waitFor(`location.pathname===${JSON.stringify(board)}&&${listed}`);
    await delay(1000);
    pageReads.length=0;
    const entries=await evaluate('history.length');
    assert.deepEqual(await choose(1,'todo'),['todo'],'the status must not flash its old value');
    assert.deepEqual(await choose(2,'medium'),['medium'],'the priority must not flash its old value');
    const assignee=await evaluate(`[...${field(3)}.options].find(option=>option.text==='browserdev').value`);
    assert.deepEqual(await choose(3,assignee),[assignee],'the assignee must not flash its old value');
    await fill('.search-box input','updated');
    await waitFor("new URLSearchParams(location.search).get('q')==='updated'");
    await delay(1000);
    assert.deepEqual(pageReads,[],'a filter must not load the page or the profile again');
    assert.equal(await evaluate('history.length'),entries,'a filter must not add a history entry');
    const filtered={repository:repositoryId,q:'updated',status:'todo',priority:'medium',assignee};
    assert.deepEqual(await query(),filtered);
    await waitFor(listed);
    await shot('filters-board');

    await evaluate('history.back();true');
    await waitFor(`location.pathname==='${workspace}/overview'`);
    await evaluate('history.forward();true');
    await shows('updated','todo','medium');await waitFor(listed);
    const link=await evaluate('location.pathname+location.search');
    await open(link);
    await shows('updated','todo','medium');await waitFor(listed);
    await waitFor(`${field(3)}?.value===${JSON.stringify(assignee)}`);

    // The server renders the page again after a language change.
    await openTask(title);
    await waitFor(`${detailStatus}==='todo'`);
    pageReads.length=0;
    await evaluate("document.querySelector('.locale-toggle').click();true");
    await waitFor("document.querySelector('#tasks-title')?.textContent!=='Project board'");
    for(let i=0;i<50&&!pageReads.length;i++)await delay(100);
    assert.ok(pageReads.length,'a language change renders the page on the server');
    await delay(1000);
    assert.ok(await evaluate("!!document.querySelector('.task-detail')"),'the open task must stay open');
    assert.deepEqual(await query(),filtered);
    await evaluate("document.querySelector('.locale-toggle').click();true");
    await waitFor("document.querySelector('#tasks-title')?.textContent==='Project board'");

    // A click elsewhere while the search is still being typed.
    await fill('.search-box input','late');
    await evaluate(`${section('board')}.focus();${section('board')}.click();true`);
    await shows('','','');
    await delay(1000);
    await shows('','','');
    assert.deepEqual(await query(),{repository:repositoryId},'a sidebar click must clear the filters');
    // The same link again, before Next.js has shown the new filter. The URL ends where it began.
    await evaluate(`(()=>{const field=${field(2)};field.value='low';field.dispatchEvent(new Event('change',{bubbles:true}));${section('board')}.click();return true})()`);
    await delay(1000);
    await shows('','','');
    assert.deepEqual(await query(),{repository:repositoryId});

    // Thai text on My Tasks, which ignores the assignee.
    const thai=`${workspace}/my-tasks?${new URLSearchParams({q:'งาน ทดสอบ',priority:'high',assignee:repositoryId,utm_source:'x'})}`;
    await open(thai);
    await shows('งาน ทดสอบ','','high');
    assert.ok(await evaluate(`!(${listed})`));

    // Sign-in returns to the link.
    const signIn=async(name,path)=>{
      loginName=name;
      await send('Network.clearBrowserCookies');
      await open(path);
      assert.equal(await evaluate('location.pathname'),'/login');
      await click('Continue with GitHub');
      await waitFor(`location.pathname===${JSON.stringify(path.split('?')[0])}&&document.readyState==='complete'`);
      loginName='';
    };
    await signIn('owner',thai);
    await shows('งาน ทดสอบ','','high');
    assert.deepEqual(await query(),{q:'งาน ทดสอบ',priority:'high'});
    await signIn('owner',link);
    await shows('updated','todo','medium');await waitFor(listed);
    assert.deepEqual(await query(),filtered);
    const taskId=await evaluate(`(${titleButton(title)}).id.replace('task-','')`);
    await signIn('owner',`${board}?task=${taskId}`);
    await waitFor(`!!document.querySelector('.task-detail')&&${detailStatus}==='todo'`);
    // An expired session on the page offers a sign-in that comes back.
    await open(link);await waitFor(listed);
    await send('Network.clearBrowserCookies');
    await choose(2,'low');
    await waitFor("!!document.querySelector('.request-error a')");
    const again=await evaluate("new URL(document.querySelector('.request-error a').href).searchParams.get('return_to')");
    assert.equal(new URL(again,origin).searchParams.get('priority'),'low');
    await open('/login?return_to=https%3A%2F%2Fattacker.invalid');
    assert.equal(await evaluate("document.querySelector('input[name=return_to]').value"),'/workspaces');
    await signIn('outsider',link);
    await waitFor("!!document.querySelector('.request-error')");
    assert.ok(await evaluate(`!document.body.innerText.includes(${JSON.stringify(title)})&&!document.querySelector('.task-card')`),'a person without access must not see workspace data');

    await login('owner');
    for(const [name,width,height,mobile] of layouts) {
      await size(width,height,mobile);
      await open(board);
      await waitFor("!!document.querySelector('.filter-toggle')");
      await evaluate("document.querySelector('.filter-toggle').focus();true");
      await press('Enter',13,'\r');
      await waitFor("!document.querySelector('#task-filters').hidden");
      for(let i=0;i<10&&!await evaluate(`document.activeElement===${field(2)}`);i++)await press('Tab',9);
      await press('ArrowDown',40);
      await waitFor("new URLSearchParams(location.search).get('priority')==='urgent'");
      await delay(500);
      assert.ok(await evaluate(`document.activeElement===${field(2)}&&${field(2)}.value==='urgent'`),`${name}: focus must stay on the filter`);
      assert.ok(await evaluate(fits),`${name}: filters overflow`);
      await shot(`filters-${name}`);
    }
    await size(1280,800,false);
    await login('browserdev');
    await navigate(board);await openTask(title);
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
    assert.ok(await evaluate(`!/Synchronizing members|Members have been synchronized/.test(document.body.innerText)&&!(${button('Sync members')})&&!(${button('Retry synchronization')})`),'a current roster is neither re-imported nor offered a manual sync');
    await login('browserdev');
    await waitFor('!!document.querySelector(".workspace-card")');
    await navigate(`${workspace}/board`);
    await click('New task');
    await fill('#task-title','Browser domain task');
    await evaluate('document.querySelector("#task-type input[value=fix]").click();true');
    await click('Create task');
    await openTask('Browser domain task');
    await click('Edit task');
    await fill('#task-title','Browser domain updated');
    await click('Save changes');
    await waitFor(`!!(${titleButton('Browser domain updated')})`);
    await filtersInURL('Browser domain updated');
    await click('Create branch');
    await waitFor('document.querySelector("#branch-base")?.value==="main"');
    assert.ok(await evaluate('!document.querySelector("#branch-repository")&&/^Repository: .+[/].+/.test(document.querySelector("#branch-base-help")?.textContent??"")'),'Task must use its bound repository');
    await waitFor('document.querySelector("#branch-name")?.value==="fix/REF-002-"');
    await click('Generate name');
    await waitFor('document.querySelector("#branch-name")?.value==="fix/REF-002-login"');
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
    await waitFor('document.querySelector("#branch-base")?.value==="main"&&document.querySelector("#branch-name")?.value==="fix/REF-002.2-"');
    await fill('#branch-name','fix/REF-002.2-browser');
    await click('Create branch');
    await waitFor('document.querySelector("dialog .branch-command")?.innerText.includes("git switch fix/REF-002.2-browser")');
    assert.equal(branchPosts.length,2);
    await click('Close');
    await branchRules('Browser domain updated');
    await mergeBranch('Browser domain updated');
    await mergeAgain('Browser domain updated');
    await deleteBranch('Browser domain updated');
    await discardBranches('Browser domain updated');
    await branchesPage('Browser domain updated');
    await notificationSettings();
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
    await restoreArchived('Browser domain updated');
    await deleteArchived('Browser domain updated');
    if(optInWorkspaceId) await optInGitHubManagement();
    console.log('PASS browser UI through real Next.js, Go and PostgreSQL: login, GitHub member synchronization, task create/edit/archive/restore, AI suggestion, reviewed branch, pull request, conflict, merge, another merge after new commits, branch deletion with and without unmerged commits, deletion from the Branches page, restoring and a protected branch, notification settings, duplicate click, uncertain result, branch rules and viewer denial');
  } finally {
    try {await send('Browser.close');} finally {socket.close();}
  }
}
