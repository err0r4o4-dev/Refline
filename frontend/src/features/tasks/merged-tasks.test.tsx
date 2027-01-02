// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,within } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { Profile } from '../auth/api';
import { OverviewPanel } from '../overview/overview-panel';
import { TasksPanel } from './tasks-panel';
import { noFilters } from './task-filters';
import type { Task } from './task-model';

const task=(change:Partial<Task>={}):Task=>({id:'task',workspace_id:'workspace',display_id:'REF-001',task_number:1,title:'Login',description:'',status:'merged',priority:'medium',task_type:'fix',repository_id:'repo',repository_state:'active',assignee_ids:[],due_date:null,position:'1',version:3,created_at:'2026-12-24T00:00:00Z',updated_at:'2026-12-24T00:00:00Z',archived_at:null,merge_checks:'waiting',...change});
const repo={id:'repo',workspace_id:'workspace',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active'};
const branch={id:'branch',workspace_id:'workspace',task_id:'task',repository_id:'repo',branch_name:'fix/001-login',base_branch:'main',status:'created',has_commits:false,task_archived:false,pull_request:null,deleted_at:null,created_at:'2026-12-24T00:00:00Z'};
let repositories:object[],branches:object[],latest:Task|null,tasks:Task[],changed:boolean,failing:boolean,visibility:DocumentVisibilityState;
const respond=(body:unknown,status=200)=>({ok:status<400,status,headers:new Headers({'content-type':'application/json'}),json:async()=>body}) as Response;

beforeEach(()=>{
  vi.useFakeTimers();
  tasks=[task()];repositories=[repo];branches=[];latest=null;changed=false;failing=false;visibility='visible';
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  vi.spyOn(document,'visibilityState','get').mockImplementation(()=>visibility);
  vi.spyOn(document,'hidden','get').mockImplementation(()=>visibility==='hidden');
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.open=true;}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.open=false;}});
  vi.stubGlobal('fetch',vi.fn(async(url:RequestInfo|URL,options?:RequestInit)=>{
    const path=String(url);
    if(path.endsWith('/merge-checks'))return failing?respond({code:'provider_unavailable',message:'GitHub is unavailable'},502):respond({changed});
    if(options?.method==='PATCH'&&latest&&JSON.parse(String(options.body)).version!==latest.version)return respond({code:'version_conflict',message:'Task changed. Refresh and try again'},409);
    if(latest&&path.endsWith('/tasks/task')&&options?.method==='GET')return respond(latest);
    if(options?.method==='PATCH')return respond({...tasks[0],...JSON.parse(String(options.body)),version:4});
    if(path.includes('/workspace/tasks?'))return respond({items:tasks,next_cursor:null,incomplete:false});
    if(path.includes('/workspace/branches?'))return respond({items:branches,next_cursor:null});
    return respond({items:path.endsWith('/workspace/repositories')?repositories:[],next_cursor:null});
  }));
});
afterEach(()=>{cleanup();vi.useRealTimers();vi.restoreAllMocks();vi.unstubAllGlobals();});

const wait=(ms:number)=>act(async()=>{await vi.advanceTimersByTimeAsync(ms);await vi.advanceTimersByTimeAsync(1);});
const calls=(method:string,part:string)=>vi.mocked(fetch).mock.calls.filter(([url,options])=>(options?.method??'GET')===method&&String(url).includes(part));
const checks=()=>calls('POST','/workspaces/workspace/merge-checks').length;
const lists=()=>calls('GET','/workspace/tasks?').length;
const props={workspaceId:'workspace',profile:{user:{id:'user'},csrf_token:'csrf'} as Profile,onProfile:vi.fn(),filters:noFilters,onFilter:vi.fn(),repository:'repo',onRepositoryChange:vi.fn()};
async function start({role='owner',mine=false}:{role?:'owner'|'viewer';mine?:boolean}={}) {
  render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}><TasksPanel {...props} role={role} mine={mine}/></QueryClientProvider>);
  await wait(0);await wait(0);
}
const column=(name:string)=>within(screen.getByRole('region',{name}));
const status=()=>screen.getByRole<HTMLSelectElement>('combobox',{name:'Status of REF-001'});
const doneButton=()=>screen.queryByRole('button',{name:'Move to Completed'});

it('shows Merged between In progress and Done everywhere',async()=>{
  await start();
  const names=['To do','In progress','Merged','Completed'];
  expect([...document.querySelectorAll('.task-column h2')].map(item=>item.textContent)).toEqual(names);
  expect([...status().options].map(item=>item.text)).toEqual(names);
  expect(within(screen.getByRole('group',{name:'Board status'})).getAllByRole('button').map(item=>item.textContent)).toEqual(['To do0','In progress0','Merged1','Completed0']);
  expect(column('Merged').getByText('Login')).toBeTruthy();
});

it.each([['waiting','Awaiting CI',false],['failed','CI failed',true],['none','No CI',true],['unavailable','CI result unavailable',true],['passed','CI passed',true]] as const)('shows the CI state %s and when Done is offered',async(state,text,offered)=>{
  tasks=[task({merge_checks:state})];
  await start();
  expect(column('Merged').getByText(text)).toBeTruthy();
  expect(!!doneButton()).toBe(offered);
});

it('offers no move to people who cannot change the task',async()=>{
  tasks=[task({merge_checks:'failed'})];
  await start({role:'viewer'});
  expect(screen.getByText('CI failed')).toBeTruthy();
  expect(doneButton()).toBeNull();
  cleanup();
  tasks=[task({merge_checks:'failed',repository_state:'unavailable'})];
  await start();
  expect(doneButton()).toBeNull();
});

it('asks before failed work moves to Done and keeps it after a cancel',async()=>{
  tasks=[task({merge_checks:'failed'})];
  await start();
  fireEvent.click(doneButton()!);
  expect(screen.getByRole('dialog',{name:'Do you want to move this task to Completed before CI passes?'})).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'Cancel'}));
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(calls('PATCH','tasks/task')).toHaveLength(0);
  fireEvent.click(doneButton()!);
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button',{name:'Move to Completed'}));
  await wait(0);
  expect(calls('PATCH','tasks/task').map(([,options])=>JSON.parse(String(options?.body)))).toEqual([{version:3,status:'done',before_task_id:null}]);
  expect(screen.queryByRole('dialog')).toBeNull();
});

it('asks for the status menu, a drag and the task form too',async()=>{
  await start();
  fireEvent.change(status(),{target:{value:'done'}});
  expect(screen.getByRole('dialog',{name:'Do you want to move this task to Completed before CI passes?'})).toBeTruthy();
  expect(status().value).toBe('merged');
  fireEvent.click(screen.getByRole('button',{name:'Cancel'}));

  const card=document.querySelector<HTMLElement>('.task-card')!;
  fireEvent.dragStart(card,{dataTransfer:{setData:vi.fn()}});
  fireEvent.drop(screen.getByRole('region',{name:'Completed'}));
  expect(screen.getByRole('dialog',{name:'Do you want to move this task to Completed before CI passes?'})).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'Cancel'}));

  fireEvent.click(screen.getByRole('button',{name:/^Open REF-001/}));
  fireEvent.click(screen.getByRole('button',{name:'Edit task'}));
  fireEvent.change(screen.getByLabelText('Status',{selector:'#task-status'}),{target:{value:'done'}});
  fireEvent.click(screen.getByRole('button',{name:'Save changes'}));
  await wait(0);
  expect(calls('PATCH','tasks/task')).toHaveLength(0);
  fireEvent.click(within(screen.getByRole('dialog',{name:'Do you want to move this task to Completed before CI passes?'})).getByRole('button',{name:'Move to Completed'}));
  await wait(0);
  expect(calls('PATCH','tasks/task')).toHaveLength(1);
});

it('keeps the typed text when CI moves the task during an edit',async()=>{
  await start();
  fireEvent.click(screen.getByRole('button',{name:/^Open REF-001/}));
  fireEvent.click(screen.getByRole('button',{name:'Edit task'}));
  fireEvent.change(screen.getByLabelText('Description'),{target:{value:'Typed for a long time'}});
  latest=task({status:'done',merge_checks:'passed',version:4,priority:'high'});tasks=[latest];
  fireEvent.click(screen.getByRole('button',{name:'Save changes'}));
  await wait(0);await wait(0);
  const dialog=within(screen.getByRole('dialog'));
  expect(dialog.getByLabelText<HTMLTextAreaElement>('Description').value).toBe('Typed for a long time');
  expect(dialog.getByRole('alert').textContent).toContain('Your changes have been kept');
  // Untouched fields follow the task, so saving again does not undo the automatic move.
  expect(dialog.getByLabelText<HTMLSelectElement>('Status').value).toBe('done');
  fireEvent.click(dialog.getByRole('button',{name:'Save changes'}));
  await wait(0);await wait(0);
  expect(JSON.parse(String(calls('PATCH','tasks/task').at(-1)?.[1]?.body))).toEqual({version:4,description:'Typed for a long time'});
  expect(screen.queryByRole('dialog')).toBeNull();
});

it('does not ask when there is no unfinished CI',async()=>{
  tasks=[task({merge_checks:null})];
  await start();
  expect(doneButton()).toBeNull();
  fireEvent.change(status(),{target:{value:'done'}});
  await wait(0);
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(calls('PATCH','tasks/task')).toHaveLength(1);
});

it('checks CI while a merged task waits and refreshes the list after a change',async()=>{
  await start();
  expect(checks()).toBe(1);
  await wait(29_000);
  expect(checks()).toBe(1);
  await wait(1_500);
  expect(checks()).toBe(2);
  const before=lists();
  changed=true;tasks=[task({status:'done',merge_checks:'passed',version:4})];
  await wait(30_000);
  expect(checks()).toBe(3);
  expect(lists()).toBeGreaterThan(before);
  expect(column('Completed').getByText('Login')).toBeTruthy();
  await wait(90_000);
  expect(checks()).toBe(3);
});

it('checks only once when nothing waits, and never for a viewer',async()=>{
  tasks=[task({status:'in_progress',merge_checks:null})];
  await start();
  await wait(90_000);
  expect(checks()).toBe(1);
  cleanup();vi.mocked(fetch).mockClear();
  tasks=[task()];
  await start({role:'viewer'});
  await wait(90_000);
  expect(checks()).toBe(0);
});

it('looks for the first commit of a branch and shows it with the moved task',async()=>{
  tasks=[task({status:'todo',merge_checks:null})];branches=[branch];
  await start();
  expect(column('To do').getByText('No commits yet').getAttribute('data-tone')).toBe('branch');
  await wait(30_500);
  expect(checks()).toBe(2);
  changed=true;tasks=[task({status:'in_progress',merge_checks:null,version:4})];branches=[{...branch,has_commits:true}];
  await wait(30_000);
  expect(checks()).toBe(3);
  expect(column('In progress').getByText('In development').getAttribute('data-tone')).toBe('open');
  // The branch can still be merged or deleted on GitHub.
  await wait(30_000);
  expect(checks()).toBe(4);
  tasks=[task({status:'merged',merge_checks:null,version:5})];branches=[{...branch,has_commits:true,has_new_commits:false,deleted_at:'2026-12-28T00:00:00Z'}];
  await wait(30_000);
  const after=checks();
  await wait(90_000);
  expect(checks()).toBe(after);
});

it('looks for the first commit from Overview, but not for a viewer',async()=>{
  tasks=[task({status:'todo',merge_checks:null})];branches=[branch];
  const open=async(role:'owner'|'viewer')=>{
    render(<QueryClientProvider client={new QueryClient()}><OverviewPanel {...props} role={role}/></QueryClientProvider>);
    await wait(0);await wait(0);
  };
  await open('viewer');
  await wait(60_000);
  expect(checks()).toBe(0);
  cleanup();
  changed=true;
  await open('owner');
  expect(checks()).toBe(1);
  branches=[{...branch,has_commits:true}];
  await wait(31_000);
  expect(screen.getByText('In development')).toBeTruthy();
  branches=[{...branch,has_commits:true,has_new_commits:false,deleted_at:'2026-12-28T00:00:00Z'}];
  await wait(31_000);
  expect(screen.queryByText('In development')).toBeNull();
  const after=checks();
  await wait(90_000);
  expect(checks()).toBe(after);
});

it('shows a new pull request on Overview without a reload',async()=>{
  tasks=[task({status:'in_progress',merge_checks:null})];branches=[{...branch,has_commits:true}];
  render(<QueryClientProvider client={new QueryClient()}><OverviewPanel {...props} role="viewer"/></QueryClientProvider>);
  await wait(0);await wait(0);
  expect(screen.getByText('In development')).toBeTruthy();
  branches=[{...branch,has_commits:true,has_new_commits:false,pull_request:{number:7,state:'open',merged_at:null}}];
  tasks=[task({status:'merged',merge_checks:null})];
  await wait(31_000);
  expect(screen.getByText('PR #7 open')).toBeTruthy();
  expect(screen.getByRole('link',{name:'Merged 1'})).toBeTruthy();
  // Without input for five minutes the page stops asking.
  await wait(300_000);
  const idle=lists();
  await wait(120_000);
  expect(lists()).toBe(idle);
});

it('stops the check while the page is hidden or in use',async()=>{
  await start();
  visibility='hidden';
  await wait(60_000);
  expect(checks()).toBe(1);
  visibility='visible';
  await wait(30_000);
  expect(checks()).toBe(2);
  fireEvent.click(screen.getByRole('button',{name:'New task'}));
  await wait(60_000);
  expect(checks()).toBe(2);
});

it('stays quiet when the check fails',async()=>{
  failing=true;
  await start();
  expect(screen.queryByRole('alert')).toBeNull();
  await wait(25_000);
  expect(checks()).toBe(1);
  await wait(6_000);
  expect(checks()).toBe(2);
});

it.each(['board','overview'])('checks branches on the %s again soon after their repository returns',async page=>{
  tasks=[task({status:'todo',merge_checks:null})];branches=[branch];repositories=[{...repo,state:'unavailable'}];
  if(page==='board')await start();
  else{
    render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}><OverviewPanel {...props} role="owner"/></QueryClientProvider>);
    await wait(0);await wait(0);
  }
  // The page can ask once before it knows its repositories.
  const early=checks();
  await wait(60_000);
  expect(checks()).toBe(early);
  repositories=[repo];
  await wait(70_000);
  expect(checks()).toBeGreaterThan(early);
});

it('counts merged tasks as open work',async()=>{
  tasks=[task()];
  await start({mine:true});
  expect(screen.getByText('Login')).toBeTruthy();
  expect(screen.getByText('Awaiting CI')).toBeTruthy();
  cleanup();
  render(<QueryClientProvider client={new QueryClient()}><OverviewPanel {...props} role="owner"/></QueryClientProvider>);
  await wait(0);await wait(0);
  const stat=[...document.querySelectorAll('.stat')].find(item=>item.querySelector('dt')?.textContent==='Merged');
  expect(stat?.querySelector('dd')?.textContent).toBe('1');
  expect(screen.getByRole('link',{name:'Merged 1'}).getAttribute('href')).toBe('/workspaces/workspace/board?status=merged');
});
