// @vitest-environment jsdom
import { focusManager,QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,within } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { components } from '@/lib/api-types';
import { queryDefaults } from '@/lib/rate-limit';
import type { Profile,Repository } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import { MergeDialog } from '../branches/merge-dialog';
import { changesKey,lineTotals } from './task-changes';
import { TaskDetail } from './task-detail';
import type { Task } from './task-model';

type View=components['schemas']['MergeView'];
const task={id:'task',workspace_id:'workspace',display_id:'REF-001',title:'Login',description:'',status:'in_progress',priority:'medium',task_type:'fix',repository_id:'repo',repository_state:'active',assignee_ids:[],due_date:null,merge_checks:null,archived_at:null,version:1} as unknown as Task;
const branch=(id:string,change:Partial<BranchOperation>={}):BranchOperation=>({id,workspace_id:'workspace',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:'sha',branch_name:`fix/${id}`,status:'created',remote_sha:'sha',has_commits:true,has_new_commits:false,merged_at:null,html_url:null,error_code:null,created_by:'user',created_at:'2026-12-20T12:00:00Z',updated_at:'2026-12-20T12:00:00Z',pull_request:null,deleted_at:null,restorable_sha:null,task_archived:false,...change});
const pull=(state:'open'|'merged')=>({number:7,state,head_sha:'sha',html_url:'https://github.com/acme/api/pull/7',merged_at:null,merged_by:null});
const changes:View['changes']={commits:[{sha:'0123456789',title:'Add login',author:'alice'}],files:[{path:'a.ts',status:'added',additions:30,deletions:1},{path:'b.ts',status:'modified',additions:4,deletions:5},{path:'c.ts',status:'modified',additions:0,deletions:0}],total_commits:1,total_files:3,files_truncated:false};
const view=(change:Partial<View>={}):View=>({branch:branches[0],action:null,head_sha:'sha',mergeability:'none',methods:[],changes,checks:null,pull_request_title:null,...change});
const respond=(body:unknown,status=200)=>({ok:status<400,status,headers:new Headers({'content-type':'application/json'}),json:async()=>body}) as Response;
let branches:BranchOperation[],more:string|null,repository:Repository,answer:()=>Response|Promise<Response>,client:QueryClient;

beforeEach(()=>{
  vi.useFakeTimers();
  branches=[branch('new',{pull_request:pull('open')})];more=null;answer=()=>respond(view());
  repository={id:'repo',workspace_id:'workspace',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active'} as Repository;
  client=new QueryClient({defaultOptions:{queries:queryDefaults}});
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.open=true;}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.open=false;}});
  vi.stubGlobal('fetch',vi.fn(async(url:RequestInfo|URL)=>{
    const path=String(url);
    if(path.includes('/merge'))return answer();
    return respond({items:path.includes('/tasks/task/branches')?branches:[],next_cursor:path.includes('/tasks/task/branches')?more:null});
  }));
});
afterEach(()=>{cleanup();client.clear();focusManager.setFocused(undefined);vi.useRealTimers();vi.restoreAllMocks();vi.unstubAllGlobals();});

const wait=(ms:number)=>act(async()=>{await vi.advanceTimersByTimeAsync(ms);await vi.advanceTimersByTimeAsync(1);});
const requests=()=>vi.mocked(fetch).mock.calls.filter(([url])=>/\/branches\/[^/]+\/merge/.test(String(url))).length;
const none=()=>{};
async function open(onBranchChanged:()=>Promise<void>=async()=>{}) {
  const {unmount}=render(<QueryClientProvider client={client}><TaskDetail variant="panel" task={task} workspaceId="workspace" userId="user" repositories={[repository]} writable editable canRestore canDelete={false} restoring={null} status="In progress" people={[]} repository="acme/api" backLabel="Back" onEdit={none} onExpand={none} onBack={none} onClose={none} onArchive={none} onRestore={none} onRemove={none} onRelocate={none} onDone={none} onCreateBranch={none} onMerge={none} onDelete={none} onRestoreBranch={none} onBranchChanged={onBranchChanged}/></QueryClientProvider>);
  await wait(0);await wait(0);
  return unmount;
}
const section=()=>screen.queryByRole('region',{name:'Changes'});

it('requests the merge view once for exactly one unmerged branch',async()=>{
  await open();
  expect(requests()).toBe(1);
  expect(within(section()!).getByText('3 files')).toBeTruthy();
  expect(within(section()!).getByText('+34')).toBeTruthy();
  expect(within(section()!).getByText('−6')).toBeTruthy();
  expect(within(section()!).getByText('1 commit')).toBeTruthy();
  await wait(300_000);
  expect(requests()).toBe(1);
});

it.each([
  ['no branch',()=>{branches=[];}],
  ['a merged one',()=>{branches=[branch('new',{pull_request:pull('merged')})];answer=()=>respond(view({changes:null}));}],
  ['two unmerged ones',()=>{branches=[branch('new'),branch('old')];}],
  ['an incomplete branch list',()=>{more='next';}],
  ['a repository that is not active',()=>{repository={...repository,state:'disconnected'};}],
] as const)('requests nothing for %s',async(name,prepare)=>{
  prepare();
  await open();
  expect(section()).toBeNull();
  // The finished branch reads its own CI result.
  expect(requests()).toBe(name==='a merged one'?1:0);
});

it('does not request again within 60 seconds',async()=>{
  const close=await open();
  close();await wait(58_000);
  (await open())();
  expect(requests()).toBe(1);
  await wait(3000);
  await open();
  expect(requests()).toBe(2);
});

it('does not request again on focus',async()=>{
  await open();
  await wait(120_000);
  await act(async()=>{focusManager.setFocused(false);focusManager.setFocused(true);});
  await wait(0);
  expect(requests()).toBe(1);
});

it('keeps the rest of the details usable while it loads and when it fails',async()=>{
  let release!:(response:Response)=>void;
  answer=()=>new Promise(done=>{release=done;});
  await open();
  const usable=()=>{expect(screen.getByRole('button',{name:'Merge'})).toBeTruthy();expect(screen.getByText('acme/api')).toBeTruthy();};
  usable();
  expect(within(section()!).queryByText('3 files')).toBeNull();
  release(respond({code:'provider_unavailable',message:'GitHub is unavailable'},502));
  await wait(0);
  usable();
  const alerts=screen.getAllByRole('alert');
  expect(alerts).toHaveLength(1);
  expect(section()!.contains(alerts[0])).toBe(true);
  expect(alerts[0].textContent).toContain('Unable to retrieve the changes from GitHub.');
  answer=()=>respond(view());
  fireEvent.click(within(section()!).getByRole('button',{name:'Retry'}));
  await wait(0);
  expect(within(section()!).getByText('3 files')).toBeTruthy();
  expect(screen.queryByRole('alert')).toBeNull();
});

it('waits after a 429',async()=>{
  answer=()=>respond({code:'rate_limited',message:'Too many requests'},429);
  (await open())();
  await open();
  expect(requests()).toBe(1);
  fireEvent.click(within(section()!).getByRole('button',{name:'Retry'}));
  await wait(0);
  expect(requests()).toBe(2);
});

it('waits after a 429 that follows an older result',async()=>{
  (await open())();
  await wait(61_000);
  answer=()=>respond({code:'rate_limited',message:'Too many requests'},429);
  (await open())();
  expect(requests()).toBe(2);
  await wait(61_000);
  await open();
  expect(requests()).toBe(2);
});

it('leaves out the line totals when the file list is cut',async()=>{
  answer=()=>respond(view({changes:{...changes!,files_truncated:true}}));
  await open();
  expect(within(section()!).getByText('3+ files')).toBeTruthy();
  expect(section()!.querySelector('.changes-totals')).toBeNull();
  expect(lineTotals({...changes!,total_files:9})).toBeNull();
  expect(lineTotals(changes!)).toEqual({added:34,removed:6});
});

it('refreshes the lists once when GitHub reports another pull request state',async()=>{
  const changed=vi.fn(async()=>{});
  answer=()=>respond(view({branch:branch('new',{pull_request:pull('merged')}),changes:null}));
  await open(changed);
  await wait(1000);
  expect(changed).toHaveBeenCalledOnce();
  cleanup();
  await open(changed);
  expect(changed).toHaveBeenCalledOnce();
});

it('uses what the merge dialog has just read',async()=>{
  const dialog=render(<QueryClientProvider client={client}><MergeDialog branch={branches[0]} task={task} remaining={0} canWrite profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={none} onDone={none} onDelete={none} onChanged={async()=>{}} onDismiss={none}/></QueryClientProvider>);
  await wait(0);
  expect(client.getQueryData(changesKey('user','new'))).toBeTruthy();
  dialog.unmount();
  const before=requests();
  await open();
  expect(requests()).toBe(before);
  expect(within(section()!).getByText('3 files')).toBeTruthy();
});

it('shows no CI line without a result',async()=>{
  const close=await open();
  expect(section()!.querySelector('.merge-checks')).toBeNull();
  close();client.clear();
  answer=()=>respond(view({checks:{state:'passed',denied:false,total:1,items:[]}}));
  await open();
  expect(within(section()!).getByText('CI passed.')).toBeTruthy();
});
