import assert from 'node:assert/strict';
import { createHmac, randomUUID } from 'node:crypto';
import { contract } from '../tools/openapi/runtime-contract.mjs';
import { runDomainBrowser } from './domain-browser.mjs';

const [apiOrigin, origin, profile, legacyOrigin] = process.argv.slice(2);
for (const value of [apiOrigin,origin]) {
  const url = new URL(value);
  assert.equal(url.hostname,'127.0.0.1','Fixture servers must be local');
  assert.equal(url.protocol,'http:');
}
const seen = new Set();
let exchanges = 0;

function browser() {
  const cookies = new Map();
  let csrf;
  return {
    async request(method,path,status,{body,key,headers:extra={},direct=false}={}) {
      const headers = new Headers(extra);
      if (cookies.size) headers.set('cookie',[...cookies.values()].join('; '));
      if (method !== 'GET') {headers.set('origin',origin);if(csrf)headers.set('X-CSRF-Token',csrf);}
      if (key) headers.set('Idempotency-Key',key);
      if (body !== undefined) headers.set('Content-Type','application/json');
      const operation=contract.request(method,path,headers,body);
      const response=await fetch(`${direct?apiOrigin:origin}/api/v1${path}`,{method,headers,body:body===undefined?undefined:JSON.stringify(body),redirect:'manual',signal:AbortSignal.timeout(15000)});
      if (Array.isArray(status)) assert.ok(status.includes(response.status),`${operation.operationId}: unexpected HTTP status ${response.status}`);
      else assert.equal(response.status,status,`${operation.operationId}: HTTP status`);
      const raw=await response.text();
      const result=raw?JSON.parse(raw):undefined;
      contract.response(operation,response.status,response.headers,result);
      seen.add(operation.operationId);exchanges++;
      for (const cookie of response.headers.getSetCookie()) {
        const value=cookie.split(';',1)[0],name=value.split('=',1)[0];
        if (value.endsWith('=') || /Max-Age=0/i.test(cookie)) cookies.delete(name);
        else cookies.set(name,value);
      }
      if (result?.csrf_token) csrf=result.csrf_token;
      return {result,status:response.status,location:response.headers.get('location')};
    },
    async login(name,destination) {
      const begin=await this.request('GET',`/auth/github${destination?`?${new URLSearchParams({return_to:destination})}`:''}`,302);
      const redirect=new URL(begin.location);
      assert.equal(redirect.origin,'https://github.com');
      assert.equal(redirect.pathname,'/login/oauth/authorize');
      const state=redirect.searchParams.get('state');
      assert.ok(state);
      const callback=await this.request('GET',`/auth/github/callback?code=${encodeURIComponent(name)}&state=${encodeURIComponent(state)}`,302);
      assert.equal(callback.location,destination??'/workspaces');
      return (await this.request('GET','/me',200)).result;
    }
  };
}

{
  let ready=false;
  for (let i=0;i<100 && !ready;i++) {
    try {ready=(await fetch(`${origin}/api/v1/health/live`,{signal:AbortSignal.timeout(1000)})).ok;} catch {}
    if(!ready)await new Promise(resolve=>setTimeout(resolve,200));
  }
  assert.ok(ready,'Next.js did not become ready');
  const owner=browser(),dev=browser(),viewer=browser(),outsider=browser();
  await owner.request('GET','/health/live',200);
  await owner.request('GET','/health/ready',200);
  await owner.request('GET','/me',401);
  await owner.login('owner');
  const devProfile=await dev.login('dev');
  const viewerProfile=await viewer.login('viewer');
  const outsiderProfile=await outsider.login('outsider');
  await owner.request('PATCH','/me',200,{body:{theme:'dark'}});
  await owner.request('GET','/workspaces/github/installation-url',200);
  const available=(await owner.request('GET','/workspaces/github/repositories',200)).result;
  assert.equal(available.items.length,2);
  const candidate=available.items.find(item=>item.github_repo_id==='101');
  const createBody={name:'Domain fixture',slug:'domain-fixture',github_repo_id:candidate.github_repo_id,github_installation_id:candidate.github_installation_id};
  await dev.request('POST','/workspaces',403,{body:{...createBody,slug:'denied-fixture'}});
  const space=(await owner.request('POST','/workspaces',201,{body:createBody})).result;
  assert.equal(space.github_managed,true);
  const base=`/workspaces/${space.id}`;
  await browser().login('owner',`${base}/board?q=%E0%B8%87%E0%B8%B2%E0%B8%99&status=todo`);
  await owner.request('GET','/workspaces',200);
  const devSpaces=(await dev.request('GET','/workspaces',200)).result;
  assert.equal(devSpaces.items.find(item=>item.id===space.id).role,'member');
  const viewerSpaces=(await viewer.request('GET','/workspaces',200)).result;
  assert.equal(viewerSpaces.items.find(item=>item.id===space.id).role,'viewer');
  assert.equal((await outsider.request('GET','/workspaces',200)).result.items.length,0);
  await owner.request('GET',base,200);
  await owner.request('PATCH',base,200,{body:{name:'Domain updated'}});
  await outsider.request('GET',base,404);
  await owner.request('GET',`${base}/github/installation-url`,200);
  const remaining=(await owner.request('GET',`${base}/repositories/available`,200)).result;
  assert.equal(remaining.items.length,0);
  const secondCandidate=available.items.find(item=>item.github_repo_id!=='101');
  const extra=await owner.request('POST',`${base}/repositories`,409,{body:{github_repo_id:secondCandidate.github_repo_id,github_installation_id:secondCandidate.github_installation_id}});
  assert.equal(extra.result.code,'workspace_repository_bound');
  const connected=(await owner.request('GET',`${base}/repositories`,200)).result;
  assert.equal(connected.items.length,1);
  const repo=connected.items.find(item=>item.github_repo_id==='101');
  const repoPath=`/repositories/${repo.id}`;
  await owner.request('GET',repoPath,200);
  const branches=(await owner.request('GET',`${repoPath}/remote-branches`,200)).result;
  assert.ok(branches.items.some(branch=>branch.name==='main'));
  const guarded=(await owner.request('GET',`${repoPath}/remote-branches?protected=true`,200)).result;
  assert.ok(guarded.items.length>0&&guarded.items.every(branch=>branch.protected));
  await dev.request('POST',`${base}/github-management`,403,{body:{apply:false}});
  await owner.request('POST',`${base}/members/sync`,200);
  await owner.request('POST',`${base}/github-management`,409,{body:{apply:false}});
  const roster=(await owner.request('GET',`${base}/members`,200)).result;
  assert.ok(roster.items.some(item=>item.user.username==='browserdev'&&item.has_signed_in===false));
  await dev.request('POST',`${base}/invitations`,403,{key:randomUUID(),body:{github_username:'outsider',role:'viewer',repositories:[{repository_id:repo.id,permission:'pull'}]}});
  const createdInvitation=(await owner.request('POST',`${base}/invitations`,201,{key:randomUUID(),body:{github_username:'outsider',role:'viewer',repositories:[{repository_id:repo.id,permission:'pull'}]}})).result;
  assert.equal(createdInvitation.status,'pending');
  const revokedInvitation=(await owner.request('DELETE',`${base}/invitations/${createdInvitation.id}`,200)).result;
  assert.equal(revokedInvitation.status,'revoked');
  await owner.request('GET',`${base}/invitations`,200);
  assert.equal((await dev.request('GET','/invitations',200)).result.items.length,0);
  const missingInvitation='019abc00-0000-7000-8000-000000000099';
  await outsider.request('POST',`/invitations/${missingInvitation}/accept`,404);
  await owner.request('DELETE',`${base}/invitations/${missingInvitation}`,404);
  await dev.request('PATCH',`${base}/members/${viewerProfile.user.id}`,403,{body:{role:'member'}});
  const promotedViewer=(await owner.request('PATCH',`${base}/members/${viewerProfile.user.id}`,200,{body:{role:'member'}})).result;
  assert.equal(promotedViewer.role,'member');
  const restoredViewer=(await owner.request('PATCH',`${base}/members/${viewerProfile.user.id}`,200,{body:{role:'viewer'}})).result;
  assert.equal(restoredViewer.role,'viewer');
  const taskInput={repository_id:repo.id,title:'Fix login',task_type:'feature',assignee_ids:[devProfile.user.id],due_date:'2026-12-31'};
  await viewer.request('POST',`${base}/tasks`,403,{body:taskInput});
  const task=(await dev.request('POST',`${base}/tasks`,201,{body:taskInput})).result;
  const taskPath=`/tasks/${task.id}`;
  await viewer.request('GET',taskPath,200);
  await outsider.request('GET',taskPath,404);
  await dev.request('GET',`${base}/tasks?limit=1`,200);
  const updated=(await dev.request('PATCH',taskPath,200,{body:{version:task.version,status:'in_progress'}})).result;
  assert.equal(updated.status,'in_progress');
  await dev.request('PATCH',taskPath,409,{body:{version:task.version,title:'Stale edit'}});
  const suggestionInput={repository_id:repo.id,base_branch:'main',type:'fix'};
  await viewer.request('POST',`${taskPath}/branch-suggestions`,403,{body:suggestionInput});
  const suggestion=(await dev.request('POST',`${taskPath}/branch-suggestions`,201,{body:suggestionInput})).result;
  assert.equal(suggestion.branch_name,'fix/REF-001-login');
  assert.equal((await viewer.request('GET',`${taskPath}/branch-name`,200)).result.prefix,'feature/REF-001-');
  await outsider.request('GET',`${taskPath}/branch-name`,404);
  await dev.request('POST',`${taskPath}/branch-suggestions`,502,{body:suggestionInput});
  await dev.request('POST',`${taskPath}/branch-suggestions`,502,{body:suggestionInput});
  const create={repository_id:repo.id,base_branch:'main',branch_name:suggestion.branch_name,suggestion_id:suggestion.id};
  await viewer.request('POST',`${taskPath}/branches`,403,{body:create,key:randomUUID()});
  await dev.request('POST',`${taskPath}/branches`,400,{body:{repository_id:repo.id,base_branch:'main',branch_name:'fix//invalid'},key:randomUUID()});
  // The Owner limits the base branch to Owner and Admin, then names the Member. The refused request must not use up its key.
  const rulesPath=`${repoPath}/branch-rules`,key=randomUUID();
  const everyone={role:'member',people:[]},ownBase=people=>({version:0,default:{base:everyone,merge:everyone,delete:everyone},branches:[{name:'main',base:{role:'admin',people},merge:everyone,delete:everyone}]});
  const unset=(await dev.request('GET',rulesPath,200)).result;
  assert.equal(unset.version,0);assert.equal(unset.editable,false);assert.deepEqual(unset.branches,[]);
  await viewer.request('GET',rulesPath,200);
  await outsider.request('GET',rulesPath,404);
  for(const [person,status] of [[dev,403],[viewer,403],[outsider,404]])await person.request('PUT',rulesPath,status,{body:ownBase([])});
  const limited=(await owner.request('PUT',rulesPath,200,{body:ownBase([])})).result;
  assert.equal(limited.version,1);assert.equal(limited.editable,true);
  assert.equal((await owner.request('GET',`${rulesPath}?github=true`,200)).result.branches[0].github,'none');
  assert.equal((await owner.request('PUT',rulesPath,409,{body:ownBase([])})).result.code,'version_conflict');
  assert.equal((await dev.request('POST',`${taskPath}/branches`,403,{body:create,key})).result.code,'branch_rule_denied');
  assert.equal((await owner.request('PUT',rulesPath,409,{body:{...ownBase(['019abc00-0000-7000-8000-000000000099']),version:1}})).result.code,'branch_rule_person');
  const named=(await owner.request('PUT',rulesPath,200,{body:{...ownBase([devProfile.user.id]),version:1}})).result;
  assert.equal(named.version,2);assert.deepEqual(named.branches[0].base.people.map(person=>person.id),[devProfile.user.id]);
  assert.equal((await dev.request('GET',rulesPath,200)).result.branches[0].base.allowed,true);
  const first=(await dev.request('POST',`${taskPath}/branches`,202,{body:create,key})).result;
  assert.equal(first.status,'unknown');assert.equal(first.html_url,null);
  const again=(await dev.request('POST',`${taskPath}/branches`,202,{body:create,key})).result;
  assert.equal(again.id,first.id);
  const observed=(await dev.request('GET',`/branches/${first.id}`,200)).result;
  assert.equal(observed.error_code,'ref_present_unconfirmed');
  await dev.request('POST',`${taskPath}/branches`,409,{body:{...create,branch_name:'fix/001-other'},key});
  const manual={repository_id:repo.id,base_branch:'main',branch_name:'fix/999-manual'};
  const manualKey=randomUUID();
  const duplicates=await Promise.all([
    dev.request('POST',`${taskPath}/branches`,[200,201,202],{body:manual,key:manualKey}),
    dev.request('POST',`${taskPath}/branches`,[200,201,202],{body:manual,key:manualKey})
  ]);
  assert.equal(duplicates.filter(item=>item.status===201).length,1);
  assert.equal(duplicates[0].result.id,duplicates[1].result.id);
  const created=(await dev.request('GET',`/branches/${duplicates[0].result.id}`,200)).result;
  assert.equal(created.status,'created');assert.equal(created.branch_name,manual.branch_name);assert.ok(created.remote_sha);
  const replay=(await dev.request('POST',`${taskPath}/branches`,200,{body:manual,key:manualKey})).result;
  assert.equal(replay.id,created.id);
  const linked=(await dev.request('GET',`${taskPath}/branches`,200)).result;
  assert.equal(linked.items.length,2);
  assert.equal(created.pull_request,null);assert.equal(created.has_commits,false);assert.equal(created.has_new_commits,false);
  const mergePath=`/branches/${created.id}/merge`,openPath=`/branches/${created.id}/pull-request`;
  const before=(await viewer.request('GET',mergePath,200)).result;
  assert.equal(before.mergeability,'none');assert.equal(before.checks,null);assert.equal(before.changes.total_commits,1);
  const openBody='Task: REF-001\nBranch: fix/REF-001-login -> main\n\nSummary of changes (1 commit, 1 file):\n- Add login';
  await viewer.request('POST',openPath,403,{body:{title:'Login',body:openBody},key:randomUUID()});
  await dev.request('POST',openPath,400,{body:{title:' ',body:openBody},key:randomUUID()});
  await dev.request('POST',openPath,400,{body:{title:'REF-001 Fix login',body:' '},key:randomUUID()});
  const openKey=randomUUID();
  const opened=(await dev.request('POST',openPath,201,{body:{title:'REF-001 Fix login',body:openBody},key:openKey})).result;
  assert.equal(opened.branch.pull_request.state,'open');
  await dev.request('POST',openPath,200,{body:{title:'REF-001 Fix login',body:openBody},key:openKey});
  const reviewed=(await dev.request('GET',mergePath,200)).result;
  assert.equal(reviewed.mergeability,'clean');assert.deepEqual(reviewed.methods,['merge','squash']);
  assert.equal(reviewed.pull_request_title,'REF-001 Fix login');
  assert.deepEqual(reviewed.checks,{state:'passed',denied:false,total:1,items:[{name:'build',state:'passed',url:null,provider:null}]});
  const polled=(await dev.request('GET',`${mergePath}?changes=false`,200)).result;
  assert.equal(polled.changes,null);assert.equal(polled.checks,null);
  const mergeTitle='REF-001 Fix login (#1)';
  await viewer.request('POST',mergePath,403,{body:{method:'merge',head_sha:reviewed.head_sha,commit_title:mergeTitle,commit_message:openBody},key:randomUUID()});
  await dev.request('POST',mergePath,400,{body:{method:'merge',head_sha:reviewed.head_sha},key:randomUUID()});
  await dev.request('POST',mergePath,400,{body:{method:'rebase',head_sha:reviewed.head_sha,commit_title:mergeTitle,commit_message:openBody},key:randomUUID()});
  const moved=(await dev.request('POST',mergePath,409,{body:{method:'merge',head_sha:'f'.repeat(40),commit_title:mergeTitle,commit_message:openBody},key:randomUUID()})).result;
  assert.equal(moved.code,'head_changed');
  const channels=`${base}/notifications`,hook=`https://discord.com/api/webhooks/${'1'.repeat(18)}/${'f'.repeat(24)}`;
  for(const [person,status] of [[dev,403],[viewer,403],[outsider,404]])await person.request('GET',channels,status);
  assert.deepEqual((await owner.request('GET',channels,200)).result.items,[]);
  await dev.request('PUT',`${channels}/discord`,403,{body:{url:hook,events:['merged'],enabled:true}});
  await owner.request('PUT',`${channels}/discord`,404,{body:{events:['merged'],enabled:true}});
  await owner.request('PUT',`${channels}/slack`,400,{body:{url:hook,events:['merged'],enabled:true}});
  const connectedChat=await owner.request('PUT',`${channels}/discord`,200,{body:{url:hook,events:['merged'],enabled:true}});
  assert.ok(!JSON.stringify(connectedChat.result).includes('webhooks'),'the saved URL must not be returned');
  assert.equal((await owner.request('POST',`${channels}/discord/test`,200)).result.result,'sent');
  const deletePath=`/branches/${created.id}/delete`,deleteBody={head_sha:reviewed.head_sha};
  assert.equal((await dev.request('POST',deletePath,409,{body:deleteBody,key:randomUUID()})).result.code,'branch_in_use');
  // Commits are discarded only with the typed name, and a deleted branch releases its name.
  for(let round=0;round<2;round++) {
    const discarded=(await dev.request('POST',`${taskPath}/branches`,201,{body:{...manual,branch_name:'fix/998-discard'},key:randomUUID()})).result;
    const seenHead=(await dev.request('GET',`/branches/${discarded.id}/merge`,200)).result.head_sha,discardPath=`/branches/${discarded.id}/delete`;
    assert.equal((await dev.request('POST',discardPath,409,{body:{head_sha:seenHead},key:randomUUID()})).result.code,'unmerged_commits');
    assert.equal((await dev.request('POST',discardPath,409,{body:{head_sha:'f'.repeat(40),confirm_name:'fix/998-discard'},key:randomUUID()})).result.code,'branch_changed');
    const gone=(await dev.request('POST',discardPath,200,{body:{head_sha:seenHead,confirm_name:'fix/998-discard'},key:randomUUID()})).result;
    assert.equal(gone.action.status,'succeeded');assert.ok(gone.branch.deleted_at);
  }
  const mergeKey=randomUUID(),mergeBody={method:'squash',head_sha:reviewed.head_sha,commit_title:mergeTitle,commit_message:openBody};
  const merged=(await dev.request('POST',mergePath,200,{body:mergeBody,key:mergeKey})).result;
  assert.equal(merged.action.status,'succeeded');assert.equal(merged.branch.pull_request.state,'merged');
  assert.equal(merged.branch.pull_request.merged_by,devProfile.user.id);
  assert.equal((await dev.request('POST',mergePath,200,{body:mergeBody,key:mergeKey})).result.action.id,merged.action.id);
  const waiting=(await dev.request('GET',taskPath,200)).result;
  assert.equal(waiting.status,'merged');assert.equal(waiting.merge_checks,'waiting');
  await viewer.request('POST',`${base}/merge-checks`,403);
  await outsider.request('POST',`${base}/merge-checks`,404);
  assert.equal((await dev.request('POST',`${base}/merge-checks`,200)).result.changed,true);
  const settled=(await dev.request('GET',taskPath,200)).result;
  assert.equal(settled.status,'done');assert.equal(settled.merge_checks,'passed');
  const finished=(await dev.request('GET',mergePath,200)).result;
  assert.equal(finished.changes,null);assert.deepEqual(finished.checks,reviewed.checks);
  await viewer.request('POST',deletePath,403,{body:deleteBody,key:randomUUID()});
  const deleteKey=randomUUID();
  const deleted=(await dev.request('POST',deletePath,200,{body:deleteBody,key:deleteKey})).result;
  assert.equal(deleted.action.status,'succeeded');assert.ok(deleted.branch.deleted_at);assert.equal(deleted.branch.html_url,null);
  assert.equal((await dev.request('POST',deletePath,200,{body:deleteBody,key:deleteKey})).result.action.id,deleted.action.id);
  // The merge stays recorded when the branch comes back.
  const restorePath=`/branches/${created.id}/restore`,restoreBody={head_sha:deleted.branch.restorable_sha},restoreKey=randomUUID();
  assert.equal(restoreBody.head_sha,reviewed.head_sha);
  await viewer.request('POST',restorePath,403,{body:restoreBody,key:randomUUID()});
  assert.equal((await dev.request('POST',restorePath,409,{body:{head_sha:'f'.repeat(40)},key:randomUUID()})).result.code,'branch_changed');
  const restored=(await dev.request('POST',restorePath,200,{body:restoreBody,key:restoreKey})).result;
  assert.equal(restored.action.kind,'restore');assert.equal(restored.action.status,'succeeded');
  assert.equal(restored.branch.deleted_at,null);assert.equal(restored.branch.restorable_sha,null);assert.equal(restored.branch.pull_request.state,'merged');
  assert.equal((await dev.request('POST',restorePath,200,{body:restoreBody,key:restoreKey})).result.action.id,restored.action.id);
  assert.equal((await dev.request('POST',restorePath,409,{body:restoreBody,key:randomUUID()})).result.code,'branch_not_deleted');
  await owner.request('DELETE',`${channels}/discord`,204);
  assert.deepEqual((await owner.request('GET',channels,200)).result.items,[]);
  assert.ok((await owner.request('GET',`${base}/branches?status=created`,200)).result.items.every(branch=>branch.task_archived===false));
  await owner.request('GET',`${base}/activity?resource_type=branch`,200);
  // A second workspace is returned to manual membership so the browser can opt it into GitHub management.
  const optIn=(await owner.request('POST','/workspaces',201,{body:{name:'Opt-in fixture',slug:'opt-in-fixture',github_repo_id:secondCandidate.github_repo_id,github_installation_id:secondCandidate.github_installation_id}})).result;
  const legacy=await fetch(`${legacyOrigin}/legacy-workspace?workspace=${optIn.id}&member=${outsiderProfile.user.id}`,{method:'POST',signal:AbortSignal.timeout(5000)});
  assert.equal(legacy.status,204,'Fixture could not restore manual membership');
  const second=(await owner.request('GET',`/workspaces/${optIn.id}/repositories`,200)).result.items[0];
  await owner.request('POST',`${base}/tasks`,404,{body:{repository_id:second.id,title:'Cross-workspace repository',task_type:'feature'}});
  await owner.request('DELETE',`/repositories/${second.id}`,200);
  const reconnectable=(await owner.request('GET',`/workspaces/${optIn.id}/repositories/available`,200)).result;
  assert.deepEqual(reconnectable.items.map(item=>item.github_repo_id),[secondCandidate.github_repo_id]);
  const reconnected=(await owner.request('POST',`/workspaces/${optIn.id}/repositories`,201,{body:{github_repo_id:secondCandidate.github_repo_id,github_installation_id:secondCandidate.github_installation_id}})).result;
  assert.equal(reconnected.id,second.id);
  // The read-only preview is validated against the documented 200 schema (the browser step does not validate bodies).
  const optInPreview=(await owner.request('POST',`/workspaces/${optIn.id}/github-management`,200,{body:{apply:false}})).result;
  assert.equal(optInPreview.applied,false);
  assert.ok(optInPreview.removed.some(item=>item.username==='outsider'),'Preview must name the member GitHub does not know');
  // The browser signs in as another Member, who needs the base branch too.
  const reopened=(await owner.request('PUT',rulesPath,200,{body:{version:2,default:{base:everyone,merge:everyone,delete:everyone},branches:[{name:'main',base:everyone,merge:everyone,delete:everyone}]}})).result;
  assert.equal(reopened.version,3);
  await runDomainBrowser({origin,profile,workspaceId:space.id,repositoryId:repo.id,optInWorkspaceId:optIn.id,fixtureOrigin:legacyOrigin,screenshotDir:process.env.REFLINE_E2E_SCREENSHOTS});
  await dev.request('DELETE',`${taskPath}?version=${settled.version}`,204);
  const archivedList=(await dev.request('GET',`${base}/tasks?archived=true`,200)).result;
  const archivedTask=archivedList.items.find(item=>taskPath.endsWith(item.id));
  assert.ok(archivedTask?.archived_at,'An archived task must be listed as archived');
  assert.ok(!(await dev.request('GET',`${base}/tasks`,200)).result.items.some(item=>item.id===archivedTask.id));
  await viewer.request('POST',`${taskPath}/restore`,403,{body:{version:archivedTask.version}});
  const restoredTask=(await dev.request('POST',`${taskPath}/restore`,200,{body:{version:archivedTask.version}})).result;
  assert.equal(restoredTask.archived_at,null);assert.equal(restoredTask.status,archivedTask.status);
  assert.equal((await dev.request('POST',`${taskPath}/restore`,409,{body:{version:archivedTask.version}})).result.code,'version_conflict');
  await dev.request('DELETE',`${taskPath}?version=${restoredTask.version}`,204);
  const deletion={body:{version:restoredTask.version+1}};
  await dev.request('POST',`${taskPath}/delete`,403,deletion);
  assert.equal((await owner.request('POST',`${taskPath}/delete`,409,{body:{version:restoredTask.version}})).result.code,'version_conflict');
  await owner.request('POST',`${taskPath}/delete`,204,deletion);
  await owner.request('GET',taskPath,404);
  assert.ok(!(await owner.request('GET',`${base}/tasks?archived=true`,200)).result.items.some(item=>item.id===archivedTask.id));
  await dev.request('DELETE',`${base}/members/${viewerProfile.user.id}`,403);
  await owner.request('DELETE',`${base}/members/${viewerProfile.user.id}`,204);
  await dev.request('DELETE',base,403);
  await owner.request('DELETE',repoPath,409);
  await owner.request('DELETE',base,204);
  await owner.request('GET',base,404);
  await owner.request('GET',taskPath,404);
  await owner.request('DELETE',base,404);
  const webhookBody={};
  const signature='sha256='+createHmac('sha256','w'.repeat(32)).update(JSON.stringify(webhookBody)).digest('hex');
  const webhook=browser();
  const webhookHeaders={'X-Hub-Signature-256':signature,'X-GitHub-Delivery':randomUUID(),'X-GitHub-Event':'ping'};
  await webhook.request('POST','/webhooks/github',401,{body:webhookBody,direct:true,headers:{...webhookHeaders,'X-Hub-Signature-256':'sha256='+'0'.repeat(64)}});
  await webhook.request('POST','/webhooks/github',202,{body:webhookBody,direct:true,headers:webhookHeaders});
  await dev.request('POST','/auth/logout',204);
  await dev.request('GET','/me',401);
  assert.deepEqual([...seen].sort(),[...contract.operations].sort(),'Every documented operation must have a runtime exchange');
  console.log(`PASS full-stack domain E2E: ${exchanges} validated exchanges, ${seen.size}/${contract.operations.length} OpenAPI operations`);
}
