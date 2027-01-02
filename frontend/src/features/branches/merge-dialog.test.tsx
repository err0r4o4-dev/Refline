// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,within } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import type { components } from '@/lib/api-types';
import type { Profile } from '../auth/api';
import type { Task } from '../tasks/task-model';
import type { BranchOperation } from './branch-operation';
import { mergeArt,MergeDialog } from './merge-dialog';

type View=components['schemas']['MergeView'];
type Result=components['schemas']['BranchActionResult'];
type Pull=components['schemas']['PullRequest'];
type Checks=components['schemas']['MergeChecks'];

const head='1'.repeat(40),next='2'.repeat(40);
const branch:BranchOperation={id:'branch',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:head,branch_name:'fix/024-login',status:'created',remote_sha:head,has_commits:true,has_new_commits:false,merged_at:null,html_url:'https://github.com/acme/api/tree/fix/024-login',error_code:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',pull_request:null,deleted_at:null,restorable_sha:null,task_archived:false};
const pull:Pull={number:7,state:'open',head_sha:head,html_url:'https://github.com/acme/api/pull/7',merged_at:null,merged_by:null};
const merged:Pull={...pull,state:'merged',merged_at:'2026-12-21T00:00:00Z',merged_by:'user'};
const changes={commits:[{sha:head,title:'<b>Add</b> login',author:'alice'}],files:[{path:'src/login.ts',status:'added',additions:3,deletions:1}],total_commits:1,total_files:1,files_truncated:false};
const none:View={branch,action:null,head_sha:head,mergeability:'none',methods:[],changes,checks:null,pull_request_title:null};
const passed:Checks={state:'passed',denied:false,total:1,items:[{name:'build',state:'passed',url:null,provider:null}]};
const open:View={branch:{...branch,pull_request:pull},action:null,head_sha:head,mergeability:'clean',methods:['squash','rebase'],changes,checks:passed,pull_request_title:'REF-024 Fix login'};
const result=(kind:'open_pr'|'merge',status:'succeeded'|'failed'|'unknown',pullRequest:Pull|null,error_code:string|null=null):Result=>({action:{id:'action',kind,status,error_code},branch:{...branch,pull_request:pullRequest}});
const task={id:'task',display_id:'REF-024',title:'Fix login',status:'review'} as unknown as Task;
const profile={user:{id:'user'},csrf_token:'csrf'} as Profile;

type Reply={status?:number;body:unknown}|Error;
const approvalURL='https://github.com/apps/refline-test/installations/new';
let views:Reply[],posts:Reply[],approvals:Reply[];
const fetcher=vi.fn<typeof fetch>();
const callbacks={onProfile:vi.fn(),onDone:vi.fn(),onDelete:vi.fn(),onChanged:vi.fn(async()=>{}),onDismiss:vi.fn()};

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
beforeEach(()=>{
  vi.clearAllMocks();views=[];posts=[];approvals=[{body:{url:approvalURL}}];
  // The last view repeats, so a test lists only the views that differ.
  fetcher.mockImplementation(async(input,options)=>{
    const reply=input==='/api/v1/workspaces/github/installation-url'?approvals.shift():options?.method==='POST'?posts.shift():views.length>1?views.shift():views[0];
    if(!reply)throw new Error('unexpected request');
    if(reply instanceof Error)throw reply;
    return Response.json(reply.body,{status:reply.status??200});
  });
  vi.stubGlobal('fetch',fetcher);
});
afterEach(()=>{cleanup();vi.useRealTimers();vi.unstubAllGlobals();});

const calls=(method:string)=>fetcher.mock.calls.filter(([,options])=>options?.method===method);
const keyOf=(call:Parameters<typeof fetch>)=>new Headers(call[1]?.headers).get('Idempotency-Key');
const button=(name:string|RegExp)=>screen.getByRole<HTMLButtonElement>('button',{name});
async function until(done:()=>boolean) {
  for(let i=0;i<50&&!done();i++)await act(async()=>{await new Promise(resolve=>setTimeout(resolve,0));});
}
const settle=()=>until(()=>!screen.queryByText(/^Loading/));
async function show(view:Reply|View,props:Partial<Parameters<typeof MergeDialog>[0]>={}) {
  views.unshift(view instanceof Error||'body' in view?view as Reply:{body:view});
  render(<QueryClientProvider client={new QueryClient()}><MergeDialog branch={branch} task={task} remaining={0} canWrite profile={profile} {...callbacks} {...props}/></QueryClientProvider>);
  await settle();
}
async function click(name:string|RegExp,times=1) {
  const target=button(name);
  await act(async()=>{for(let i=0;i<times;i++)fireEvent.click(target);await new Promise(resolve=>setTimeout(resolve,0));});
  await settle();
}

it('has nothing to open without commits',async()=>{
  await show({...none,changes:{...changes,commits:[],files:[],total_commits:0,total_files:0}});
  expect(screen.getByText('This branch has no commits that are not already in main.')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Open pull request'})).toBeNull();
});

it('opens a pull request with an editable title and description and shows commit text literally',async()=>{
  await show(none);
  expect(screen.getByText('<b>Add</b> login')).toBeTruthy();
  const title=screen.getByLabelText<HTMLInputElement>('Pull request title');
  const body=screen.getByLabelText<HTMLTextAreaElement>('Pull request description');
  expect(title.value).toBe('REF-024 Fix login');
  expect(body.value).toContain('Task: REF-024');
  expect(body.value).toContain('Branch: fix/024-login -> main');
  expect(body.value).toContain('- <b>Add</b> login');
  expect(body.value).toContain('- src/login.ts (+3, -1)');
  fireEvent.change(title,{target:{value:'  '}});
  expect(button('Open pull request').disabled).toBe(true);
  fireEvent.change(title,{target:{value:'REF-024 Login'}});
  fireEvent.change(body,{target:{value:'   '}});
  expect(button('Open pull request').disabled).toBe(true);
  fireEvent.change(body,{target:{value:'Summary of login fix'}});
  posts=[{status:201,body:result('open_pr','succeeded',pull)}];views=[{body:open}];
  await click('Open pull request',2);
  expect(calls('POST')).toHaveLength(1);
  expect(calls('POST')[0][0]).toBe('/api/v1/branches/branch/pull-request');
  expect(JSON.parse(String(calls('POST')[0][1]?.body))).toEqual({title:'REF-024 Login',body:'Summary of login fix'});
  expect(callbacks.onChanged).toHaveBeenCalled();
  expect(button('Merge into main').disabled).toBe(false);
});

it('drafts an English pull request title from the branch slug when the task title is non-English',async()=>{
  await show(none,{task:{...task,task_type:'feature',title:'เพิ่มหน้าล็อกอิน'},branch:{...branch,branch_name:'feature/024-google-login'}});
  expect(screen.getByLabelText<HTMLInputElement>('Pull request title').value).toBe('feat: REF-024 Google login');
  expect(screen.getByLabelText<HTMLTextAreaElement>('Pull request description').value).toContain('Task: REF-024');
});

it.each([
  ['feature','feat: REF-024 Fix login'],
  ['fix','fix: REF-024 Fix login'],
  ['hotfix','fix: REF-024 Fix login'],
  ['refactor','refactor: REF-024 Fix login'],
  ['docs','docs: REF-024 Fix login'],
  ['test','test: REF-024 Fix login'],
  ['chore','chore: REF-024 Fix login'],
  [null,'REF-024 Fix login'],
] as const)('starts the pull request title from task type %s',async(task_type,expected)=>{
  await show(none,{task:{...task,task_type}});
  expect(screen.getByLabelText<HTMLInputElement>('Pull request title').value).toBe(expected);
});

it('polls while GitHub checks for conflicts, and every 10 seconds after 20 seconds',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,mergeability:'checking'});
  expect(button('Merge into main').disabled).toBe(true);
  const advance=async(ms:number)=>{for(let i=0;i<ms/1000;i++)await act(async()=>{vi.advanceTimersByTime(1000);await new Promise(resolve=>setTimeout(resolve,0));});};
  await advance(4000);
  expect(fetcher).toHaveBeenCalledTimes(3);
  expect(fetcher.mock.calls[1][0]).toBe('/api/v1/branches/branch/merge?changes=false');
  await advance(20000);
  expect(screen.getByRole('status').textContent).toContain('GitHub has not completed the conflict check');
  const slowed=fetcher.mock.calls.length;
  await advance(10000);
  expect(fetcher.mock.calls.length).toBe(slowed+1);
  views=[{body:open}];
  await advance(10000);
  expect(button('Merge into main').disabled).toBe(false);
});

it('notices a resolved conflict without a click',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,mergeability:'conflict'});
  expect(screen.queryByRole('button',{name:'Check again'})).toBeNull();
  views=[{body:open}];
  await pass(10000);
  await until(()=>!button('Merge into main').disabled);
  expect(button('Merge into main').disabled).toBe(false);
  await pass(30000);
  expect(fetcher).toHaveBeenCalledTimes(2);
});

it('explains how to resolve conflicts',async()=>{
  await show({...open,mergeability:'conflict'});
  expect(button('Merge into main').disabled).toBe(true);
  expect(screen.getByRole('link',{name:'Resolve on GitHub'}).getAttribute('href')).toBe('https://github.com/acme/api/pull/7');
  expect(document.querySelector('.branch-command')?.textContent).toBe('git fetch origin\ngit switch fix/024-login\ngit merge origin/main');
});

it('offers no commands or links with unsafe values',async()=>{
  const unsafe={...branch,base_branch:'main;rm',pull_request:{...pull,html_url:'https://github.com.evil.test/x'}};
  await show({...open,branch:unsafe,mergeability:'conflict'},{branch:unsafe});
  expect(document.querySelector('.branch-command')).toBeNull();
  expect(screen.queryByRole('link')).toBeNull();
});

it('merges the reviewed head with an allowed method, commit message and offers Done',async()=>{
  await show(open,{remaining:2});
  const methods=within(screen.getByRole('radiogroup',{name:'Merge method'})).getAllByRole<HTMLInputElement>('radio');
  expect(methods.map(method=>method.value)).toEqual(['squash','rebase']);
  expect(methods.map(method=>method.checked)).toEqual([true,false]);
  const commitTitle=screen.getByLabelText<HTMLInputElement>('Merge commit title');
  const commitMessage=screen.getByLabelText<HTMLTextAreaElement>('Merge commit message');
  expect(commitTitle.value).toBe('REF-024 Fix login (#7)');
  expect(commitMessage.value).toContain('Summary of changes (1 commit, 1 file):');
  fireEvent.change(commitTitle,{target:{value:'  '}});
  expect(button('Merge into main').disabled).toBe(true);
  fireEvent.change(commitTitle,{target:{value:'REF-024 Fix login (#7)'}});
  fireEvent.change(commitMessage,{target:{value:'  '}});
  expect(button('Merge into main').disabled).toBe(true);
  fireEvent.change(commitMessage,{target:{value:'Task: REF-024\n\nMerged login fix'}});
  posts=[{body:result('merge','succeeded',merged)}];
  await click('Merge into main',2);
  expect(calls('POST')).toHaveLength(1);
  expect(JSON.parse(String(calls('POST')[0][1]?.body))).toEqual({method:'squash',head_sha:head,commit_title:'REF-024 Fix login (#7)',commit_message:'Task: REF-024\n\nMerged login fix'});
  expect(screen.getByText('Merged into main.')).toBeTruthy();
  expect(screen.getByText('2 other branches of this task have not been merged.')).toBeTruthy();
  expect(callbacks.onDone).not.toHaveBeenCalled();
  await click('Move task to Completed');
  expect(callbacks.onDone).toHaveBeenCalledOnce();
});

it('hides merge commit fields for rebase, preserves edits when switching back, and omits them from rebase requests',async()=>{
  await show(open);
  fireEvent.change(screen.getByLabelText('Merge commit message'),{target:{value:'Custom English merge summary'}});
  const rebase=screen.getByRole<HTMLInputElement>('radio',{name:/Rebase commits/});
  fireEvent.click(rebase);
  expect(screen.queryByLabelText('Merge commit title')).toBeNull();
  expect(screen.queryByLabelText('Merge commit message')).toBeNull();
  expect(screen.getByText(/does not use a merge commit message/)).toBeTruthy();
  const squash=screen.getByRole<HTMLInputElement>('radio',{name:/Squash into one commit/});
  fireEvent.click(squash);
  expect(screen.getByLabelText<HTMLTextAreaElement>('Merge commit message').value).toBe('Custom English merge summary');
  fireEvent.click(rebase);
  posts=[{body:result('merge','succeeded',merged)}];
  await click('Merge into main');
  expect(JSON.parse(String(calls('POST')[0][1]?.body))).toEqual({method:'rebase',head_sha:head});
});

it('offers to delete a merged branch only to writers and only once',async()=>{
  const view={...open,branch:{...branch,pull_request:merged},mergeability:'none' as const,methods:[],changes:null};
  await show(view);
  expect(screen.getByRole('button',{name:'Delete branch'}).dataset.tone).toBe('danger');
  await click('Delete branch');
  expect(callbacks.onDelete).toHaveBeenCalledWith(view.branch);
  expect(calls('POST')).toHaveLength(0);
  cleanup();views=[];
  await show(view,{canWrite:false});
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
  cleanup();views=[];
  await show({...view,branch:{...view.branch,deleted_at:'2026-12-22T00:00:00Z'}});
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
});

it('opens another pull request for new commits of a merged branch',async()=>{
  const again:View={...open,branch:{...branch,pull_request:merged},mergeability:'none',methods:[]};
  await show(again);
  expect(screen.getByText('The previous pull request was merged, but this branch has new commits. You may open a new one into main.')).toBeTruthy();
  expect(screen.getByText('<b>Add</b> login')).toBeTruthy();
  // The work is not finished, and the server would refuse the deletion.
  expect(screen.queryByRole('button',{name:'Move task to Completed'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
  const second={...pull,number:8};
  posts=[{status:201,body:result('open_pr','succeeded',second)}];views=[{body:{...open,branch:{...branch,pull_request:second}}}];
  await click('Open pull request');
  expect(calls('POST')[0][0]).toBe('/api/v1/branches/branch/pull-request');
  expect(button('Merge into main').disabled).toBe(false);
});

it('does not offer another pull request to a viewer',async()=>{
  await show({...open,branch:{...branch,pull_request:merged},mergeability:'none',methods:[]},{canWrite:false});
  expect(screen.getByText('<b>Add</b> login')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Open pull request'})).toBeNull();
});

it('does not offer Done for a finished task',async()=>{
  await show({...open,branch:{...branch,pull_request:merged},mergeability:'none',methods:[],changes:null},{task:{...task,status:'done'}});
  expect(screen.getByText('Merged into main.')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Move task to Completed'})).toBeNull();
});

it('leaves the move to Done to CI and offers it only when CI cannot decide',async()=>{
  const view={...open,branch:{...branch,pull_request:merged},mergeability:'none' as const,methods:[],changes:null};
  await show(view,{task:{...task,status:'merged',merge_checks:'waiting'}});
  expect(screen.getByText('The task is in Merged. It will move to Completed when CI passes.')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Move task to Completed'})).toBeNull();
  cleanup();views=[];
  await show(view,{remaining:1,task:{...task,status:'in_progress',merge_checks:'waiting'}});
  expect(screen.queryByText(/It will move to Completed when CI passes/)).toBeNull();
  expect(screen.getByText('1 other branch of this task has not been merged.')).toBeTruthy();
  for(const merge_checks of ['failed','none','unavailable'] as const){
    cleanup();views=[];
    await show(view,{task:{...task,status:'merged',merge_checks}});
    expect(screen.queryByText(/It will move to Completed when CI passes/)).toBeNull();
    await click('Move task to Completed');
  }
  expect(callbacks.onDone).toHaveBeenCalledTimes(3);
});

it('reloads changes after new commits and needs another click',async()=>{
  await show(open);
  posts=[{status:409,body:{code:'head_changed',message:'The branch has new commits'}}];
  views=[{body:{...open,head_sha:next,changes:{...changes,commits:[{sha:next,title:'Second',author:'bob'}]}}}];
  await click('Merge into main');
  expect(screen.getByText('Second')).toBeTruthy();
  expect(screen.getByRole('status').textContent).toContain('new commits');
  expect(calls('POST')).toHaveLength(1);
  posts=[{body:result('merge','succeeded',merged)}];
  await click('Merge into main');
  expect(JSON.parse(String(calls('POST')[1][1]?.body)).head_sha).toBe(next);
  expect(keyOf(calls('POST')[1])).not.toBe(keyOf(calls('POST')[0]));
});

it('repeats the same request after a network error',async()=>{
  await show(open);
  posts=[new TypeError('Failed to fetch'),{body:result('merge','succeeded',merged)}];
  await click('Merge into main');
  expect(screen.getByRole('alert')).toBeTruthy();
  await click('Merge into main');
  expect(keyOf(calls('POST')[1])).toBe(keyOf(calls('POST')[0]));
  expect(screen.getByText('Merged into main.')).toBeTruthy();
});

it('never calls an unconfirmed result merged',async()=>{
  await show(open);
  posts=[{status:202,body:result('merge','unknown',pull,'github_outcome_unknown')}];
  await click('Merge into main');
  expect(screen.getByRole('status').textContent).toContain('not yet confirmed');
  expect(document.body.textContent).not.toContain('Merged into main');
  expect(screen.queryByRole('button',{name:'Merge into main'})).toBeNull();
  views=[{body:{...open,branch:{...branch,pull_request:merged},action:result('merge','succeeded',merged).action,mergeability:'none',methods:[],changes:null}}];
  await click('Check status');
  expect(screen.getByText('Merged into main.')).toBeTruthy();
});

it('explains an attempt that was not applied and then makes a new one',async()=>{
  await show(open);
  posts=[{status:202,body:result('merge','unknown',pull,'github_outcome_unknown')},{body:result('merge','succeeded',merged)}];
  await click('Merge into main');
  views=[{body:{...open,action:result('merge','failed',pull,'not_applied').action}}];
  await click('Check status');
  expect(screen.getByRole('alert').textContent).toContain('did not apply the previous attempt');
  await click('Merge into main');
  expect(keyOf(calls('POST')[1])).not.toBe(keyOf(calls('POST')[0]));
});

it('uses a new key to open again after the pull request was closed',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(none);
  posts=[{status:201,body:result('open_pr','succeeded',pull)},{status:201,body:result('open_pr','succeeded',pull)}];
  views=[{body:{...open,mergeability:'conflict'}}];
  await click('Open pull request');
  views=[{body:{...none,branch:{...branch,pull_request:{...pull,state:'closed'}}}}];
  await pass(10000);
  await until(()=>!!screen.queryByRole('button',{name:'Open pull request'}));
  await click('Open pull request');
  expect(keyOf(calls('POST')[1])).not.toBe(keyOf(calls('POST')[0]));
});

it('sends a retargeted pull request back to GitHub',async()=>{
  await show({...none,branch:{...branch,pull_request:{...pull,state:'closed'}},mergeability:'retargeted',changes:null});
  expect(screen.getByRole('status').textContent).toContain('no longer targets main');
  expect(screen.getByRole('link',{name:'View pull request'})).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Open pull request'})).toBeNull();
});

it('explains a missing base branch and missing merge methods',async()=>{
  await show({...none,mergeability:'base_missing',changes:null});
  expect(screen.getByRole('status').textContent).toContain('main no longer exists');
  expect(screen.queryByRole('button',{name:'Open pull request'})).toBeNull();
  cleanup();views=[];
  await show({...open,methods:[]});
  expect(screen.getByText('This repository does not allow any merge method supported by Refline.')).toBeTruthy();
});

it('mentions the App permission when GitHub denies a change',async()=>{
  await show(open);
  posts=[{body:result('merge','failed',pull,'github_denied')}];
  await click('Merge into main');
  expect(screen.getByRole('alert').textContent).toContain('GitHub App');
});

it('leads from a denied change to the approval page and the repository it is for',async()=>{
  await show(open);
  expect(screen.queryByRole('link',{name:'Open approval page on GitHub'})).toBeNull();
  posts=[{body:result('merge','failed',pull,'github_denied')},{body:result('merge','succeeded',merged)}];
  await click('Merge into main');
  expect(screen.getByRole('link',{name:'Open approval page on GitHub'}).getAttribute('href')).toBe(approvalURL);
  expect(screen.getByText(/acme\/api/)).toBeTruthy();
  await click('Merge into main');
  expect(screen.queryByRole('link',{name:'Open approval page on GitHub'})).toBeNull();
});

it('leads to the approval page when the changes cannot be read',async()=>{
  await show({status:409,body:{code:'github_permission_required',message:'denied'}},{canWrite:false});
  expect(screen.getByRole('link',{name:'Open approval page on GitHub'}).getAttribute('href')).toBe(approvalURL);
});

it('does not suggest an approval for other refusals',async()=>{
  await show(open);
  posts=[{body:result('merge','failed',pull,'merge_blocked')}];
  await click('Merge into main');
  expect(screen.getByRole('alert')).toBeTruthy();
  expect(screen.queryByRole('link',{name:'Open approval page on GitHub'})).toBeNull();
  expect(fetcher.mock.calls.some(([input])=>input==='/api/v1/workspaces/github/installation-url')).toBe(false);
});

it('copies the approval link for the owner, or shows it when copying is blocked',async()=>{
  const writeText=vi.fn<(text:string)=>Promise<void>>().mockResolvedValueOnce().mockRejectedValueOnce(new Error('blocked'));
  vi.stubGlobal('navigator',{clipboard:{writeText}});
  await show({status:409,body:{code:'github_permission_required',message:'denied'}});
  await click('Copy link');
  expect(writeText).toHaveBeenCalledWith(approvalURL);
  expect(screen.getByRole('status').textContent).toBe('The link has been copied');
  expect(screen.queryByText(approvalURL)).toBeNull();
  await click('Copy link');
  expect(screen.getByText(approvalURL)).toBeTruthy();
});

it.each([
  ['a failed request',{status:503,body:{code:'unavailable',message:'Service unavailable'}}],
  ['a link outside GitHub',{body:{url:'https://github.com.evil.test/apps/x'}}],
])('can load the approval link again after %s',async(_,reply)=>{
  approvals=[reply,{body:{url:approvalURL}}];
  await show(open);
  posts=[{body:result('merge','failed',pull,'github_denied')}];
  await click('Merge into main');
  expect(screen.queryByRole('link',{name:'Open approval page on GitHub'})).toBeNull();
  await click('Retry');
  expect(screen.getByRole('link',{name:'Open approval page on GitHub'}).getAttribute('href')).toBe(approvalURL);
});

it('explains a refusal by GitHub and allows a new attempt',async()=>{
  await show(open);
  posts=[{body:result('merge','failed',pull,'merge_blocked')},{body:result('merge','succeeded',merged)}];
  await click('Merge into main');
  expect(screen.getByRole('alert').textContent).toContain('rules of this repository');
  await click('Merge into main');
  expect(keyOf(calls('POST')[1])).not.toBe(keyOf(calls('POST')[0]));
});

it('explains a missing App permission',async()=>{
  await show({status:409,body:{code:'github_permission_required',message:'denied'}});
  expect(screen.getByRole('alert').textContent).toContain('owner of the GitHub App installation');
});

it.each<[string,Checks,string]>([
  ['passed',passed,'CI passed.'],
  ['failed',{state:'failed',denied:false,total:3,items:[{name:'lint',state:'failed',url:null,provider:null},{name:'build',state:'passed',url:null,provider:null},{name:'e2e',state:'passed',url:null,provider:null}]},'CI failed: 1 of 3 checks. Merging is still permitted.'],
  ['running',{state:'running',denied:false,total:1,items:[{name:'build',state:'running',url:null,provider:null}]},'CI is still running. You may wait or merge now.'],
  ['none',{state:'none',denied:false,total:0,items:[]},'This commit has no CI checks.'],
  ['unavailable',{state:'unavailable',denied:false,total:0,items:[]},'Unable to read the CI result. Please check it on GitHub before merging.'],
])('explains CI without blocking the merge: %s',async(_,checks,text)=>{
  await show({...open,checks});
  expect(screen.getByText(text)).toBeTruthy();
  expect(button('Merge into main').disabled).toBe(false);
  expect(screen.queryByRole('link',{name:'Open approval page on GitHub'})).toBeNull();
});

it('does not promise a merge that is not possible',async()=>{
  const checks:Checks={state:'failed',denied:false,total:1,items:[{name:'lint',state:'failed',url:null,provider:null}]};
  await show({...open,mergeability:'conflict',checks});
  expect(screen.getByText('CI failed: 1 of 1 checks.')).toBeTruthy();
  cleanup();views=[];
  await show({...open,checks:{...checks,state:'running'}},{canWrite:false});
  expect(screen.getByText('CI is still running.')).toBeTruthy();
});

it('names failed checks literally and links only to https',async()=>{
  await show({...open,checks:{state:'failed',denied:false,total:2,items:[{name:'<b>lint</b>',state:'failed',url:'https://ci.test/1',provider:null},{name:'unit',state:'failed',url:'javascript:alert(1)',provider:null}]}});
  expect(screen.getByRole('link',{name:'<b>lint</b>'}).getAttribute('href')).toBe('https://ci.test/1');
  expect(screen.getByText('unit')).toBeTruthy();
  expect(screen.queryByRole('link',{name:'unit'})).toBeNull();
});

it('always lists checks with their source, and spins only while running',async()=>{
  const items:Checks['items']=[{name:'foundation',state:'running',url:null,provider:'github_actions'},{name:'preview',state:'passed',url:null,provider:'vercel'},{name:'lint',state:'passed',url:null,provider:null}];
  await show({...open,checks:{state:'running',denied:false,total:3,items}});
  const section=screen.getByText('foundation').closest('.merge-checks')!;
  expect(section.querySelector('details,summary')).toBeNull();
  expect([...section.querySelectorAll('li')].map(item=>item.querySelector('[data-provider]')?.getAttribute('data-provider')??null)).toEqual(['github_actions','vercel',null]);
  expect([...section.querySelectorAll('li')].map(item=>!!item.querySelector('.button-spinner'))).toEqual([true,false,false]);
  cleanup();views=[];
  await show(open);
  expect(screen.getByText('build')).toBeTruthy();
  expect(document.querySelector('.merge-checks .button-spinner')).toBeNull();
});

it('leads to the approval page when the App may not read CI',async()=>{
  await show({...open,checks:{state:'unavailable',denied:true,total:0,items:[]}});
  expect(screen.getByRole('link',{name:'Open approval page on GitHub'}).getAttribute('href')).toBe(approvalURL);
  expect(button('Merge into main').disabled).toBe(false);
});

it('keeps the CI result while polling and drops it when the head changes',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,mergeability:'checking'});
  const poll=async()=>{await act(async()=>{vi.advanceTimersByTime(2000);await new Promise(resolve=>setTimeout(resolve,0));});};
  views=[{body:{...open,mergeability:'checking',changes:null,checks:null}}];
  await poll();
  await until(()=>fetcher.mock.calls.length===2);
  expect(screen.getByText('CI passed.')).toBeTruthy();
  let answer:(response:Response)=>void=()=>{};
  fetcher.mockImplementation(async input=>String(input).endsWith('changes=false')?Response.json({...open,mergeability:'checking',head_sha:next,changes:null,checks:null}):new Promise(resolve=>{answer=resolve;}));
  await poll();
  await until(()=>!screen.queryByText('CI passed.'));
  expect(screen.queryByText('CI passed.')).toBeNull();
  await act(async()=>{answer(Response.json({...open,head_sha:next,checks:{...passed,state:'none',total:0,items:[]}}));await new Promise(resolve=>setTimeout(resolve,0));});
  await until(()=>!!screen.queryByText('This commit has no CI checks.'));
  expect(screen.getByText('This commit has no CI checks.')).toBeTruthy();
});

const running:Checks={state:'running',denied:false,total:1,items:[{name:'build',state:'running',url:null,provider:null}]};
async function pass(ms:number) {await act(async()=>{vi.advanceTimersByTime(ms);});for(let i=0;i<5;i++)await act(async()=>{await new Promise(resolve=>setTimeout(resolve,0));});}

it('follows running CI every 10 seconds until it finishes',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks:running});
  expect(screen.queryByRole('button',{name:'Check again'})).toBeNull();
  await pass(9000);
  expect(fetcher).toHaveBeenCalledTimes(1);
  await pass(1000);
  expect(fetcher).toHaveBeenCalledTimes(2);
  expect(button('Merge into main').disabled).toBe(false);
  views=[{body:open}];
  await pass(10000);
  await until(()=>!!screen.queryByText('CI passed.'));
  expect(screen.getByText('CI passed.')).toBeTruthy();
  await pass(30000);
  expect(fetcher).toHaveBeenCalledTimes(3);
});

it('does not follow CI in a hidden tab',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks:running});
  const hidden=vi.spyOn(document,'hidden','get').mockReturnValue(true);
  await pass(20000);
  expect(fetcher).toHaveBeenCalledTimes(1);
  hidden.mockRestore();
  await pass(10000);
  expect(fetcher).toHaveBeenCalledTimes(2);
});

it('shows a failed reading and keeps following CI',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks:running});
  views=[new TypeError('Failed to fetch')];
  await pass(10000);
  await until(()=>!!screen.queryByRole('alert'));
  expect(screen.getByRole('alert')).toBeTruthy();
  expect(screen.getByText('build')).toBeTruthy();
  views=[{body:open}];
  await pass(10000);
  await until(()=>!!screen.queryByText('CI passed.'));
  expect(screen.getByText('CI passed.')).toBeTruthy();
  expect(screen.queryByRole('alert')).toBeNull();
});

it('says so when following CI brings new commits',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks:running});
  views=[{body:{...open,head_sha:next,checks:running}}];
  await pass(10000);
  await until(()=>!!screen.getByRole('status').textContent?.includes('new commits'));
  expect(screen.getByRole('status').textContent).toContain('new commits');
});

it('ignores a CI answer that arrives after a merge',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks:running});
  let answer:(response:Response)=>void=()=>{};
  fetcher.mockImplementation(async(_,options)=>options?.method==='POST'?Response.json(result('merge','succeeded',merged)):new Promise(resolve=>{answer=resolve;}));
  await pass(10000);
  await click('Merge into main');
  await until(()=>!!screen.queryByText('Merged into main.'));
  await act(async()=>{answer(Response.json({...open,checks:running}));});
  await pass(0);
  expect(screen.getByText('Merged into main.')).toBeTruthy();
});

it('shows no CI section without an open pull request',async()=>{
  await show({...none,checks:passed});
  expect(screen.queryByText('CI passed.')).toBeNull();
  cleanup();views=[];
  await show(open);
  posts=[{body:result('merge','succeeded',merged)}];
  await click('Merge into main');
  expect(screen.queryByText('CI passed.')).toBeNull();
});

it('shows a viewer the changes without actions',async()=>{
  await show(open,{canWrite:false});
  expect(screen.getByText('src/login.ts')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Merge into main'})).toBeNull();
  cleanup();views=[];
  await show(none,{canWrite:false});
  expect(screen.queryByLabelText('Pull request title')).toBeNull();
  expect(screen.queryByRole('button',{name:'Open pull request'})).toBeNull();
});

const noChecks:Checks={state:'none',denied:false,total:0,items:[]};
const failedChecks:Checks={state:'failed',denied:false,total:1,items:[{name:'build',state:'failed',url:null,provider:null}]};

it('waits for CI after opening a pull request and then warns about its failure',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(none);
  posts=[{status:201,body:result('open_pr','succeeded',pull)}];
  views=[{body:{...open,checks:noChecks}}];
  await click('Open pull request');
  expect(screen.getByText(/Waiting for CI to start/)).toBeTruthy();
  expect(screen.queryByText('This commit has no CI checks.')).toBeNull();
  expect(button('Merge into main').disabled).toBe(false);
  views=[{body:{...open,checks:failedChecks}}];
  await pass(10000);
  await until(()=>!!screen.queryByText(/^CI failed: 1 of 1/));
  expect(screen.getByText('CI failed: 1 of 1 checks. Merging is still permitted.')).toBeTruthy();
});

it.each<[string,Checks]>([
  ['has not started',noChecks],
  ['could not be read',{...noChecks,state:'unavailable'}],
])('reads CI again when it %s at first',async(_,checks)=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks});
  views=[{body:open}];
  await pass(10000);
  await until(()=>!!screen.queryByText('CI passed.'));
  expect(screen.getByText('CI passed.')).toBeTruthy();
});

it('follows CI that had passed before the pull request was opened',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(none);
  posts=[{status:201,body:result('open_pr','succeeded',pull)}];
  views=[{body:open}];
  await click('Open pull request');
  expect(screen.getByText('CI passed.')).toBeTruthy();
  views=[{body:{...open,checks:failedChecks}}];
  await pass(10000);
  await until(()=>!!screen.queryByText(/^CI failed: 1 of 1/));
  expect(screen.getByText('CI failed: 1 of 1 checks. Merging is still permitted.')).toBeTruthy();
});

it('stops following passed CI of a new pull request after two minutes',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(none);
  posts=[{status:201,body:result('open_pr','succeeded',pull)}];
  views=[{body:open}];
  await click('Open pull request');
  const started=fetcher.mock.calls.length;
  await pass(10000);
  expect(fetcher).toHaveBeenCalledTimes(started+1);
  for(let i=0;i<12;i++)await pass(10000);
  const stopped=fetcher.mock.calls.length;
  await pass(60000);
  expect(fetcher).toHaveBeenCalledTimes(stopped);
});

it('follows CI that has passed for a head pushed while the dialog is open',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks:{...noChecks,state:'running'}});
  views=[{body:{...open,head_sha:next}}];
  await pass(10000);
  await until(()=>!!screen.queryByText('CI passed.'));
  views=[{body:{...open,head_sha:next,checks:failedChecks}}];
  await pass(10000);
  await until(()=>!!screen.queryByText(/^CI failed: 1 of 1/));
  expect(screen.getByText('CI failed: 1 of 1 checks. Merging is still permitted.')).toBeTruthy();
});

it('follows CI that has passed after an unconfirmed opening is confirmed',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(none);
  posts=[{status:202,body:result('open_pr','unknown',null,'github_outcome_unknown')}];
  await click('Open pull request');
  views=[{body:{...open,action:result('open_pr','succeeded',pull).action}}];
  await click('Check status');
  expect(screen.getByText('CI passed.')).toBeTruthy();
  views=[{body:{...open,checks:failedChecks}}];
  await pass(10000);
  await until(()=>!!screen.queryByText(/^CI failed: 1 of 1/));
  expect(screen.getByText('CI failed: 1 of 1 checks. Merging is still permitted.')).toBeTruthy();
});

it.each<[string,Reply]>([
  ['Refline refused the old head',{status:409,body:{code:'head_changed',message:'The branch has new commits'}}],
  ['GitHub refused the old head',{body:result('merge','failed',pull,'head_changed')}],
  ['another refusal loaded the new head',{status:409,body:{code:'state_changed',message:'State changed'}}],
])('follows CI that has passed for a new head after %s',async(_,refusal)=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(open);
  posts=[refusal];
  views=[{body:{...open,head_sha:next}}];
  await click('Merge into main');
  expect(screen.getByText('CI passed.')).toBeTruthy();
  views=[{body:{...open,head_sha:next,checks:failedChecks}}];
  await pass(10000);
  await until(()=>!!screen.queryByText(/^CI failed: 1 of 1/));
  expect(screen.getByText('CI failed: 1 of 1 checks. Merging is still permitted.')).toBeTruthy();
});

it('does not follow CI that has passed for a pull request opened earlier',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(open);
  await pass(30000);
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it('stops waiting for CI after two minutes, and waits again for a new head',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show(none);
  posts=[{status:201,body:result('open_pr','succeeded',pull)}];
  views=[{body:{...open,checks:noChecks}}];
  await click('Open pull request');
  for(let i=0;i<13;i++)await pass(10000);
  expect(screen.getByText('This commit has no CI checks.')).toBeTruthy();
  const stopped=fetcher.mock.calls.length;
  await pass(60000);
  expect(fetcher).toHaveBeenCalledTimes(stopped);
  posts=[{status:409,body:{code:'head_changed',message:'The branch has new commits'}}];
  views=[{body:{...open,head_sha:next,checks:noChecks}}];
  await click('Merge into main');
  views=[{body:{...open,head_sha:next}}];
  await pass(10000);
  await until(()=>!!screen.queryByText('CI passed.'));
  expect(screen.getByText('CI passed.')).toBeTruthy();
});

it('does not repeat a CI reading that the App may not make',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  await show({...open,checks:{...noChecks,state:'unavailable',denied:true}});
  const before=fetcher.mock.calls.length;
  await pass(30000);
  expect(fetcher).toHaveBeenCalledTimes(before);
});

const limited:Reply={status:429,body:{code:'rate_limited',message:'Try again later'}};

it('waits 5 minutes after a 429 response, then continues',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  views=[limited,{body:open}];
  await show({...open,checks:running});
  await pass(10_000);
  expect(screen.getByRole('alert')).toBeTruthy();
  expect(fetcher).toHaveBeenCalledTimes(2);
  await pass(290_000);
  expect(fetcher).toHaveBeenCalledTimes(2);
  await pass(10_000);
  expect(fetcher).toHaveBeenCalledTimes(3);
  expect(screen.queryByRole('alert')).toBeNull();
});

it('continues without the wait after a successful retry',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  views=[limited,{body:{...open,checks:running}}];
  await show({...open,checks:running});
  await pass(10_000);
  await click('Retry');
  expect(fetcher).toHaveBeenCalledTimes(3);
  await pass(10_000);
  expect(fetcher).toHaveBeenCalledTimes(4);
});

it('waits again when the retry is limited too',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  views=[limited];
  await show({...open,checks:running});
  await pass(10_000);
  await click('Retry');
  expect(fetcher).toHaveBeenCalledTimes(3);
  await pass(290_000);
  expect(fetcher).toHaveBeenCalledTimes(3);
});

it('waits after a 429 response to a change and offers a retry',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  posts=[limited];views=[{body:{...open,checks:running}}];
  await show({...open,checks:running});
  await click('Merge into main');
  expect(screen.getByRole('alert')).toBeTruthy();
  const count=fetcher.mock.calls.length;
  await pass(290_000);
  expect(fetcher).toHaveBeenCalledTimes(count);
  await click('Retry');
  expect(fetcher).toHaveBeenCalledTimes(count+1);
  expect(screen.queryByRole('alert')).toBeNull();
  await pass(10_000);
  expect(fetcher).toHaveBeenCalledTimes(count+2);
});

it('waits when the reading after a conflicting change is limited',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  posts=[{status:409,body:{code:'state_changed',message:'State changed'}}];views=[limited];
  await show({...open,checks:running});
  await click('Merge into main');
  const count=fetcher.mock.calls.length;
  await pass(290_000);
  expect(fetcher).toHaveBeenCalledTimes(count);
  expect(screen.getByRole('button',{name:'Retry'})).toBeTruthy();
});

it('removes the message of a limited change when following continues',async()=>{
  vi.useFakeTimers({toFake:['setInterval','clearInterval','Date']});
  posts=[limited];views=[{body:{...open,checks:running}}];
  await show({...open,checks:running});
  await click('Merge into main');
  await pass(300_000);
  await pass(10_000);
  expect(screen.queryByRole('alert')).toBeNull();
  expect(screen.queryByRole('button',{name:'Retry'})).toBeNull();
});

it('offers no second retry while the first one runs',async()=>{
  posts=[{status:409,body:{code:'state_changed',message:'State changed'}}];views=[limited];
  await show({...open,checks:running});
  await click('Merge into main');
  let answer:(response:Response)=>void=()=>{};
  fetcher.mockImplementationOnce(()=>new Promise(resolve=>{answer=resolve;}));
  fireEvent.click(screen.getByRole('button',{name:'Retry'}));
  await act(async()=>{});
  expect(screen.queryByRole('button',{name:'Retry'})).toBeNull();
  await act(async()=>{answer(Response.json({...limited.body as object},{status:429}));});
  await until(()=>!!screen.queryByRole('button',{name:'Retry'}));
  expect(screen.getByRole('button',{name:'Retry'})).toBeTruthy();
});

it('stops following CI for an idle user and continues with the next input',async()=>{
  vi.useFakeTimers();
  const later=(ms:number)=>act(async()=>{await vi.advanceTimersByTimeAsync(ms);});
  views=[{body:{...open,checks:running}}];
  render(<QueryClientProvider client={new QueryClient()}><MergeDialog branch={branch} task={task} remaining={0} canWrite profile={profile} {...callbacks}/></QueryClientProvider>);
  await later(300_050);
  const count=fetcher.mock.calls.length;
  expect(count).toBeGreaterThan(10);
  await later(300_000);
  expect(fetcher).toHaveBeenCalledTimes(count);
  fireEvent.pointerMove(window);
  await later(10_050);
  expect(fetcher).toHaveBeenCalledTimes(count+1);
});

const art=()=>document.querySelector('.branch-art-form')?.getAttribute('data-state');

it.each([
  ['loading',undefined,undefined,'base'],
  ['unresolved','clean','passed','unconfirmed'],
  ['none','none',undefined,'unopened'],
  ['again','none',undefined,'unopened'],
  ['open','conflict','passed','conflict'],
  ['open','conflict','failed','conflict'],
  ['open','clean','failed','failed'],
  ['open','clean','passed','open'],
  ['open','retargeted',undefined,'open'],
  ['open','base_missing',undefined,'open'],
  ['merged','none',undefined,'merged'],
] as const)('draws %s with mergeability %s and checks %s as %s',(state,mergeability,checks,drawing)=>{
  expect(mergeArt(state,mergeability,checks)).toBe(drawing);
});

it('returns the line to main only after the merge',async()=>{
  await show(open);
  expect(art()).toBe('open');
  let answer:(value:Response)=>void=()=>{};
  fetcher.mockImplementationOnce(()=>new Promise(resolve=>{answer=resolve;}));
  await click('Merge into main');
  expect(screen.getByRole('button',{name:'Merging…'})).toBeTruthy();
  expect(art()).toBe('open');
  await act(async()=>{answer(Response.json(result('merge','succeeded',merged)));await new Promise(resolve=>setTimeout(resolve,0));});
  await settle();
  expect(art()).toBe('merged');
});

it('draws a branch that GitHub no longer has as gone',async()=>{
  await show({...none,head_sha:'',changes:null});
  expect(screen.getByText('This branch no longer exists on GitHub.')).toBeTruthy();
  expect(art()).toBe('gone');
});

it('explains a branch rule that forbids the merge, before and after the pull request is open',async()=>{
  const denied='You cannot merge into main. Allowed: Owner.';
  views=[{body:open}];posts=[{body:result('open_pr','succeeded',pull)}];
  await show(none,{denied});
  expect(screen.getByText(denied)).toBeTruthy();
  await click('Open pull request');
  expect(calls('POST')).toHaveLength(1);
  const merge=button('Merge into main');
  expect(merge.disabled).toBe(true);
  expect(document.getElementById(merge.getAttribute('aria-describedby')!)?.textContent).toBe(denied);
  expect(screen.queryByLabelText('Merge commit title')).toBeNull();
  expect(screen.queryByRole('radiogroup')).toBeNull();
});

it('explains a merge that a rule refused after the dialog was opened',async()=>{
  // Any 403 reads the session again, in case its token is old.
  posts=[{status:403,body:{code:'branch_rule_denied',message:'A branch rule does not allow this'}}];views=[{body:{user:{id:'user'},csrf_token:'csrf'}}];
  await show(open);
  await click('Merge into main');
  expect(screen.getByRole('alert').textContent).toContain('A branch rule does not allow this.');
});
