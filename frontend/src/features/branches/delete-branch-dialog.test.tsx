// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import type { components } from '@/lib/api-types';
import type { Profile } from '../auth/api';
import type { BranchOperation } from './branch-operation';
import { DeleteBranchDialog } from './delete-branch-dialog';

type Result=components['schemas']['BranchActionResult'];
type MergeView=components['schemas']['MergeView'];
type Reply={status?:number;body:unknown}|Error;

const head='1'.repeat(40);
const branch:BranchOperation={id:'branch',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:head,branch_name:'fix/024-login',status:'created',remote_sha:head,has_commits:true,has_new_commits:false,merged_at:null,html_url:'https://github.com/acme/api/tree/fix/024-login',error_code:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',deleted_at:null,restorable_sha:null,task_archived:false,
  pull_request:{number:7,state:'merged',head_sha:head,html_url:'https://github.com/acme/api/pull/7',merged_at:'2026-12-21T00:00:00Z',merged_by:'user'}};
const result=(status:Result['action']['status'],error_code:string|null=null):Reply=>({body:{action:{id:'action',kind:'delete',status,error_code},branch} satisfies Result});
let posts:Reply[],views:Reply[];
const fetcher=vi.fn<typeof fetch>();
const callbacks={onProfile:vi.fn(),onChanged:vi.fn(async()=>{}),onDismiss:vi.fn()};

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
beforeEach(()=>{
  vi.clearAllMocks();posts=[];views=[];
  fetcher.mockImplementation(async input=>{
    if(input==='/api/v1/workspaces/github/installation-url')return Response.json({url:'https://github.com/apps/refline-test/installations/new'});
    const reply=(input==='/api/v1/branches/branch/merge'?views:posts).shift();
    if(!reply)throw new Error('unexpected request');
    if(reply instanceof Error)throw reply;
    return Response.json(reply.body,{status:reply.status??200});
  });
  vi.stubGlobal('fetch',fetcher);
  show(branch);
});
function show(target:BranchOperation,creator?:string,denied?:string) {
  render(<QueryClientProvider client={new QueryClient()}><DeleteBranchDialog branch={target} creator={creator} denied={denied} profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} {...callbacks}/></QueryClientProvider>);
}
afterEach(()=>{cleanup();vi.unstubAllGlobals();});

const deletes=()=>fetcher.mock.calls.filter(([input])=>input==='/api/v1/branches/branch/delete');
const keyOf=(index:number)=>new Headers(deletes()[index][1]?.headers).get('Idempotency-Key');
async function click(name:string,times=1) {
  const target=screen.getByRole('button',{name});
  await act(async()=>{for(let i=0;i<times;i++)fireEvent.click(target);await new Promise(resolve=>setTimeout(resolve,0));});
}

it('names the branch and sends nothing until confirmed',()=>{
  expect(screen.getByText('fix/024-login')).toBeTruthy();
  expect(screen.getByRole('link',{name:'View pull request'}).getAttribute('href')).toBe('https://github.com/acme/api/pull/7');
  expect(deletes()).toHaveLength(0);
});

it('deletes the merged head once after a double click and keeps focus inside',async()=>{
  posts=[result('succeeded')];
  await click('Delete branch',2);
  expect(deletes()).toHaveLength(1);
  expect(deletes()[0][1]?.body).toBe(JSON.stringify({head_sha:head}));
  expect(screen.getByRole('status').textContent).toBe('The branch has been deleted on GitHub.');
  expect(document.activeElement).toBe(screen.getByRole('status'));
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
});

it('explains that a GitHub rule kept the branch',async()=>{
  posts=[result('failed','branch_protected')];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('protected on GitHub');
  expect(screen.getByRole('button',{name:'Delete branch'})).toBeTruthy();
});

it('repeats an unconfirmed deletion with the same key and never calls it deleted',async()=>{
  posts=[result('unknown','github_outcome_unknown'),new TypeError('Failed to fetch'),result('succeeded')];
  await click('Delete branch');
  expect(screen.getByRole('status').textContent).toContain('not yet confirmed');
  await click('Check status');
  expect(screen.getByRole('alert')).toBeTruthy();
  await click('Check status');
  expect(new Set([keyOf(0),keyOf(1),keyOf(2)]).size).toBe(1);
  expect(screen.getByRole('status').textContent).toBe('The branch has been deleted on GitHub.');
});

it('keeps the key of an unconfirmed deletion after a refused status check',async()=>{
  posts=[result('unknown'),{status:429,body:{code:'rate_limited',message:'Try again later'}},result('succeeded')];
  await click('Delete branch');await click('Check status');await click('Check status');
  expect(keyOf(2)).toBe(keyOf(0));
});

it('explains a refusal and uses a new key next time',async()=>{
  posts=[{status:409,body:{code:'default_branch',message:'refused'}},result('succeeded')];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('default branch');
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
  await click('Delete branch');
  expect(keyOf(1)).not.toBe(keyOf(0));
});

it('explains a denial by GitHub with the approval page',async()=>{
  posts=[result('failed','github_denied')];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('GitHub App');
  await act(async()=>{await new Promise(resolve=>setTimeout(resolve,0));});
  expect(await screen.findByRole('link',{name:'Open approval page on GitHub'})).toBeTruthy();
});

const fresh:BranchOperation={...branch,pull_request:null};
const moved='2'.repeat(40);
const changes=(total:number):NonNullable<MergeView['changes']>=>({commits:total?[{sha:head,title:'Add login',author:'alice'}]:[],files:[],total_commits:total,total_files:0,files_truncated:false});
const view=(edit:Partial<MergeView>={}):Reply=>({body:{branch:fresh,action:null,head_sha:head,mergeability:'none',methods:[],changes:changes(2),checks:null,pull_request_title:null,...edit} satisfies MergeView});
const settle=()=>waitFor(()=>expect(document.querySelector('.loading-state')).toBeNull());
const button=()=>screen.queryByRole<HTMLButtonElement>('button',{name:'Delete branch'});
const field=()=>screen.getByLabelText<HTMLInputElement>('Enter the branch name to confirm');
const type=(value:string)=>fireEvent.change(field(),{target:{value}});
const bodyOf=(index:number)=>JSON.parse(String(deletes()[index][1]?.body));
async function unmerged(replies:Reply[],creator?:string) {
  cleanup();views=replies;show(fresh,creator);
  expect(button()).toBeNull();
  await settle();
}

it('does not load commits for a merged branch',()=>{
  expect(fetcher).not.toHaveBeenCalled();
});

it('loads the commits before it offers the deletion',async()=>{
  await unmerged([{status:502,body:{code:'provider_failure',message:'GitHub is unavailable. Try again later'}},view({changes:changes(0)})]);
  expect(screen.getByRole('alert')).toBeTruthy();
  expect(button()).toBeNull();
  await click('Retry');
  await settle();
  expect(button()?.disabled).toBe(false);
  expect(screen.queryByRole('alert')).toBeNull();
});

it('deletes an empty branch with one click',async()=>{
  await unmerged([view({changes:changes(0)})]);
  expect(screen.queryByRole('textbox')).toBeNull();
  posts=[result('succeeded')];
  await click('Delete branch',2);
  expect(deletes()).toHaveLength(1);
  expect(bodyOf(0)).toEqual({head_sha:head});
  expect(screen.queryByText(head)).toBeNull();
});

it('asks for the name when commits would be lost and shows the last commit afterwards',async()=>{
  await unmerged([view()]);
  expect(screen.getByText(/^2 commits are not in main/)).toBeTruthy();
  expect(screen.getByText('Add login')).toBeTruthy();
  expect(screen.getByText(/^You may attempt to restore it here/)).toBeTruthy();
  for(const value of ['','fix/024','FIX/024-LOGIN','fix/024-login ']){type(value);expect(button()?.disabled).toBe(true);}
  fireEvent.submit(field().form!);
  expect(deletes()).toHaveLength(0);
  type('fix/024-login');
  posts=[result('succeeded')];
  await click('Delete branch',2);
  expect(deletes()).toHaveLength(1);
  expect(bodyOf(0)).toEqual({head_sha:head,confirm_name:'fix/024-login'});
  expect(screen.getByText(head)).toBeTruthy();
});

it('asks for the name when the base is gone',async()=>{
  await unmerged([view({mergeability:'base_missing',changes:null})]);
  expect(screen.getByText(/cannot be determined/)).toBeTruthy();
  expect(button()?.disabled).toBe(true);
  type('fix/024-login');
  expect(button()?.disabled).toBe(false);
});

it.each([
  ['branch_changed',{status:409,body:{code:'branch_changed',message:'refused'}}],
  ['unmerged_commits',{status:409,body:{code:'unmerged_commits',message:'refused'}}],
  ['a head that moved right before the deletion',result('failed','branch_changed')],
])('loads the commits again after %s',async(_,refusal)=>{
  await unmerged([view(),view({head_sha:moved,changes:changes(3)})]);
  type('fix/024-login');
  posts=[refusal,result('succeeded')];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toMatch(/review/);
  expect(await screen.findByText(/^3 commits are not in main/)).toBeTruthy();
  await waitFor(()=>expect(field().disabled).toBe(false));
  expect(field().value).toBe('');
  type('fix/024-login');
  await click('Delete branch');
  expect(bodyOf(1)).toEqual({head_sha:moved,confirm_name:'fix/024-login'});
  expect(keyOf(1)).not.toBe(keyOf(0));
});

it('offers no deletion when the commits cannot be loaded again',async()=>{
  await unmerged([view(),{status:502,body:{code:'provider_failure',message:'GitHub is unavailable. Try again later'}}]);
  type('fix/024-login');
  posts=[{status:409,body:{code:'branch_changed',message:'refused'}}];
  await click('Delete branch');
  expect(await screen.findByRole('button',{name:'Retry'})).toBeTruthy();
  expect(button()).toBeNull();
  expect(screen.getByRole('button',{name:'Retry'})).toBeTruthy();
});

it('repeats an unconfirmed discard with the same request',async()=>{
  await unmerged([view()]);
  type('fix/024-login');
  posts=[result('unknown'),result('succeeded')];
  await click('Delete branch');await click('Check status');
  expect(bodyOf(1)).toEqual(bodyOf(0));
  expect(keyOf(1)).toBe(keyOf(0));
});

it('records a branch that is already gone',async()=>{
  await unmerged([view({head_sha:'',changes:null})]);
  expect(screen.getByText(/no longer exists on GitHub/)).toBeTruthy();
  posts=[result('succeeded')];
  await click('Delete branch');
  expect(bodyOf(0)).toEqual({head_sha:fresh.remote_sha});
});

it('shows a deletion that was recorded meanwhile and refreshes the card',async()=>{
  await unmerged([view({branch:{...fresh,deleted_at:'2026-12-25T00:00:00Z'},head_sha:'',changes:null})]);
  expect(screen.getByRole('status').textContent).toBe('The branch has been deleted on GitHub.');
  expect(button()).toBeNull();
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
});

it('names the creator only when another member created the branch',async()=>{
  await unmerged([view()],'alice');
  expect(screen.getByText('This branch was created by alice.')).toBeTruthy();
  await unmerged([view()]);
  expect(screen.queryByText(/This branch was created by/)).toBeNull();
});

it('follows a merge that Refline had missed',async()=>{
  await unmerged([view({branch,changes:null})]);
  expect(screen.getByText(/already been merged into main/)).toBeTruthy();
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
  posts=[result('succeeded')];
  await click('Delete branch');
  expect(bodyOf(0)).toEqual({head_sha:head});
});

it('shows the merge when the server finds one during the deletion',async()=>{
  await unmerged([view(),view({branch,changes:null})]);
  type('fix/024-login');
  posts=[{status:409,body:{code:'branch_has_new_commits',message:'refused'}}];
  await click('Delete branch');
  expect(await screen.findByText(/already been merged into main/)).toBeTruthy();
  expect(screen.queryByRole('textbox')).toBeNull();
  expect(screen.getByRole('alert').textContent).toContain('commits that were not merged');
  expect(button()?.disabled).toBe(true);
});

const refused=(code:string):Reply=>({status:409,body:{code,message:'refused'}});
const pull=(edit:Partial<NonNullable<BranchOperation['pull_request']>>):BranchOperation=>({...branch,pull_request:{...branch.pull_request!,...edit}});

it('deletes the head of a newer merge that the server found',async()=>{
  posts=[refused('branch_changed'),result('succeeded')];
  views=[view({branch:pull({number:8,head_sha:moved}),head_sha:moved,changes:null})];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('changed on GitHub');
  await click('Delete branch');
  expect(bodyOf(1)).toEqual({head_sha:moved});
  expect(keyOf(1)).not.toBe(keyOf(0));
});

it('can delete a branch that was pushed to and merged while its unmerged commits were on screen',async()=>{
  await unmerged([view(),view({branch:pull({number:8,head_sha:moved}),head_sha:moved,changes:null})]);
  type('fix/024-login');
  posts=[refused('branch_changed'),result('succeeded')];
  await click('Delete branch');
  expect(screen.getByText(/already been merged into main/)).toBeTruthy();
  expect(screen.getByRole('alert').textContent).toContain('changed on GitHub');
  expect(button()?.disabled).toBe(false);
  await click('Delete branch');
  expect(bodyOf(1)).toEqual({head_sha:moved});
});

it('offers no deletion when the server finds an older merge behind unmerged commits',async()=>{
  // The branch still has the commits that were on screen, so the head of the merge would be refused as well.
  await unmerged([view({head_sha:moved}),view({branch,changes:null})]);
  type('fix/024-login');
  posts=[refused('branch_has_new_commits')];
  await click('Delete branch');
  expect(bodyOf(0).head_sha).toBe(moved);
  expect(screen.getByRole('alert').textContent).toContain('commits that were not merged');
  expect(button()?.disabled).toBe(true);
});

it.each([
  ['before the attempt',refused('branch_has_new_commits')],
  ['during the attempt',result('failed','branch_has_new_commits')],
])('offers no repeat of a deletion that new commits refused %s',async(_,refusal)=>{
  posts=[refusal];views=[view({branch,changes:null})];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('commits that were not merged');
  expect(button()?.disabled).toBe(true);
  expect(document.activeElement?.textContent).toContain('already been merged into main');
});

it.each(['merged','unmerged'])('shows the open pull request that refused the deletion of a branch shown as %s',async shown=>{
  const open=view({branch:pull({number:8,state:'open'}),mergeability:'clean'});
  if(shown==='unmerged'){await unmerged([view(),open]);type('fix/024-login');}
  else views=[open];
  posts=[refused('branch_in_use')];
  await click('Delete branch');
  expect(screen.getByRole('status').textContent).toContain('An open pull request uses this branch');
  expect(screen.queryByRole('alert')).toBeNull();
  expect(button()).toBeNull();
});

it('can repeat a deletion that a pull request into the branch refused',async()=>{
  posts=[refused('branch_in_use'),result('succeeded')];views=[view({branch,changes:null})];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('An open pull request');
  await click('Delete branch');
  expect(keyOf(1)).not.toBe(keyOf(0));
  expect(screen.getByRole('status').textContent).toBe('The branch has been deleted on GitHub.');
});

it('shows a deletion that someone else finished first',async()=>{
  posts=[refused('branch_not_ready')];views=[view({branch:{...branch,deleted_at:'2026-12-25T00:00:00Z'},changes:null})];
  await click('Delete branch');
  expect(screen.getByRole('status').textContent).toBe('The branch has been deleted on GitHub.');
  expect(screen.queryByRole('alert')).toBeNull();
  expect(button()).toBeNull();
});

it('offers no deletion of a merged branch that cannot be read again',async()=>{
  posts=[refused('branch_has_new_commits')];views=[{status:502,body:{code:'provider_failure',message:'GitHub is unavailable. Try again later'}}];
  await click('Delete branch');
  expect(await screen.findByRole('button',{name:'Retry'})).toBeTruthy();
  expect(button()).toBeNull();
});

it.each([
  ['open',{branch:{...branch,pull_request:{...branch.pull_request!,state:'open' as const}},mergeability:'clean' as const}],
  ['moved to another base',{branch:{...branch,pull_request:{...branch.pull_request!,state:'closed' as const}},mergeability:'retargeted' as const}],
])('offers no deletion while a pull request is %s',async(_,edit)=>{
  await unmerged([view(edit)]);
  expect(screen.getByText(/An open pull request uses this branch/)).toBeTruthy();
  expect(screen.getByRole('link',{name:'View pull request'})).toBeTruthy();
  expect(button()).toBeNull();
});

const art=()=>document.querySelector('.branch-art-form')?.getAttribute('data-state');

it('draws a deletion without an answer as unconfirmed',async()=>{
  expect(art()).toBe('gone');
  posts=[new TypeError('Failed to fetch'),result('unknown','github_outcome_unknown'),result('succeeded')];
  await click('Delete branch');
  expect(art()).toBe('unconfirmed');
  await click('Delete branch');
  expect(art()).toBe('unconfirmed');
  await click('Check status');
  expect(art()).toBe('gone');
});

it('keeps the drawing of the plan after a refusal',async()=>{
  posts=[result('failed','branch_protected')];
  await click('Delete branch');
  expect(art()).toBe('gone');
});

it('draws a branch that an open pull request keeps as open',async()=>{
  await unmerged([view({branch:{...fresh,pull_request:{...branch.pull_request!,state:'open'}}})]);
  expect(art()).toBe('open');
});

it('explains a branch rule that forbids the deletion',async()=>{
  cleanup();
  const denied='You cannot delete fix/024-login. Allowed: Owner.';
  show(branch,undefined,denied);
  const remove=screen.getByRole<HTMLButtonElement>('button',{name:'Delete branch'});
  expect(remove.disabled).toBe(true);
  expect(document.getElementById(remove.getAttribute('aria-describedby')!)?.textContent).toBe(denied);
  fireEvent.submit(remove.closest('form')!);
  expect(deletes()).toHaveLength(0);
});

it('explains a deletion that a rule refused after the dialog was opened',async()=>{
  // Any 403 reads the session again, in case its token is old.
  posts=[{status:403,body:{code:'branch_rule_denied',message:'A branch rule does not allow this'}},{body:{user:{id:'user'},csrf_token:'csrf'}}];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('A branch rule does not allow this.');
});
