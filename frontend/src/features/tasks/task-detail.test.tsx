// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,within } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { Profile } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import { TasksPanel } from './tasks-panel';
import { noFilters } from './task-filters';
import type { Task } from './task-model';

const task=(change:Partial<Task>={}):Task=>({id:'task',workspace_id:'workspace',display_id:'REF-001',task_number:1,title:'Login',description:'Sign in',status:'in_progress',priority:'medium',task_type:'fix',repository_id:'repo',repository_state:'active',assignee_ids:[],due_date:'2026-12-31',position:'1',version:3,created_at:'2026-12-24T00:00:00Z',updated_at:'2026-12-24T00:00:00Z',archived_at:null,merge_checks:null,...change});
const branch=(id:string,change:Partial<BranchOperation>={}):BranchOperation=>({id,workspace_id:'workspace',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:'sha',branch_name:`fix/${id}`,status:'created',remote_sha:'sha',has_commits:true,has_new_commits:false,merged_at:null,html_url:`https://github.com/acme/api/tree/fix/${id}`,error_code:null,created_by:'user',created_at:'2026-12-20T12:00:00Z',updated_at:'2026-12-20T12:00:00Z',pull_request:null,deleted_at:null,restorable_sha:null,task_archived:false,...change});
const pull=(state:'open'|'merged')=>({number:7,state,head_sha:'sha',html_url:'https://github.com/acme/api/pull/7',merged_at:state==='merged'?'2026-12-21T12:00:00Z':null,merged_by:null});
const repo={id:'repo',workspace_id:'workspace',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active'};
let tasks:Task[],branches:BranchOperation[],more:string|null,saving:Promise<void>|undefined;
const respond=(body:unknown,status=200)=>({ok:status<400,status,headers:new Headers({'content-type':'application/json'}),json:async()=>body}) as Response;

beforeEach(()=>{
  vi.useFakeTimers();
  tasks=[task()];branches=[];more=null;saving=undefined;
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.open=true;}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.open=false;}});
  vi.stubGlobal('fetch',vi.fn(async(url:RequestInfo|URL,options?:RequestInit)=>{
    const path=String(url);
    if(options?.method==='PATCH'){await saving;tasks=[{...tasks[0],...JSON.parse(String(options.body)),version:tasks[0].version+1}];return respond(tasks[0]);}
    if(path.includes('/workspace/tasks?'))return respond({items:tasks,next_cursor:null,incomplete:false});
    if(path.includes('/tasks/task/branches'))return respond({items:branches,next_cursor:more});
    if(/\/branches\/[^/]+\/merge$/.test(path))return respond({branch:branches[0],action:null,head_sha:'sha',mergeability:'none',methods:[],changes:null,checks:null});
    return respond({items:path.endsWith('/workspace/repositories')?[repo]:[],next_cursor:null});
  }));
});
afterEach(()=>{cleanup();vi.useRealTimers();vi.restoreAllMocks();vi.unstubAllGlobals();});

const wait=(ms:number)=>act(async()=>{await vi.advanceTimersByTimeAsync(ms);await vi.advanceTimersByTimeAsync(1);});
async function open({role='owner'}:{role?:'owner'|'viewer'}={}) {
  render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false,staleTime:10_000}}})}><TasksPanel workspaceId="workspace" role={role} mine={false} profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()} filters={noFilters} onFilter={vi.fn()} repository="repo" onRepositoryChange={vi.fn()}/></QueryClientProvider>);
  await wait(0);await wait(0);
  fireEvent.click(screen.getByRole('button',{name:/^Open REF-001/}));
  await wait(0);await wait(0);
}
const panel=()=>screen.getByRole('complementary',{name:'Details of REF-001'});
const foot=()=>panel().querySelector<HTMLElement>('.detail-foot');
const names=(scope:HTMLElement)=>within(scope).getAllByRole('button').map(button=>button.textContent);

it('shows one property per row with the year and the full repository name',async()=>{
  await open();
  const rows=[...panel().querySelectorAll('.detail-properties > div')].map(row=>[row.querySelector('dt')!.textContent,row.querySelector('dd')!]) as [string,HTMLElement][];
  expect(rows.map(([name])=>name)).toEqual(['Status','Priority','Task type','Assignee','Due date','Repository']);
  expect(rows[4][1].textContent).toBe('Dec 31, 2026');
  expect(rows[5][1].textContent).toBe('acme/api');
});

it('puts the actions of the one unmerged branch at the bottom',async()=>{
  branches=[branch('new',{pull_request:pull('open')}),branch('old',{pull_request:pull('merged')})];
  await open();
  expect(names(foot()!)).toEqual(['Merge','Copy switch command']);
  expect(within(foot()!).getByRole('link',{name:'Open on GitHub'}).getAttribute('href')).toContain('/fix/new');
  expect(within(panel()).getAllByRole('button',{name:'Merge'})).toHaveLength(1);
  expect(within(panel()).getAllByRole('button',{name:'Copy switch command'})).toHaveLength(1);
  // An open pull request blocks the deletion, so only the merged branch offers it, in its own card.
  expect(within(panel()).getAllByRole('button',{name:'Delete branch'})).toHaveLength(1);
  expect(within(foot()!).queryByRole('button',{name:'Delete branch'})).toBeNull();
});

it('leaves the actions with each branch when two are unmerged, or when more may follow',async()=>{
  branches=[branch('new'),branch('old')];
  await open();
  expect(foot()).toBeNull();
  expect(within(panel()).getAllByRole('button',{name:'Merge'})).toHaveLength(2);
  cleanup();
  branches=[branch('new')];more='next';
  await open();
  expect(foot()).toBeNull();
  expect(within(panel()).getAllByRole('button',{name:'Merge'})).toHaveLength(1);
});

it('lists several branches with the newest first',async()=>{
  branches=[branch('old',{created_at:'2026-12-19T00:00:00Z'}),branch('new')];
  await open();
  expect([...panel().querySelectorAll('.branch-operation')].map(card=>card.querySelector('code')!.textContent)).toEqual(['fix/new','fix/old']);
});

it('shows the steps of a branch as a list',async()=>{
  branches=[branch('new',{pull_request:pull('open')})];
  await open();
  const steps=[...panel().querySelectorAll('.branch-steps > li')].map(step=>step.textContent);
  expect(steps[0]).toContain('Created from main');
  expect(steps[0]).toContain('Dec 20, 2026');
  expect(steps[1]).toContain('fix/new');
  expect(steps[2]).toContain('#7 Open');
  expect(steps[3]).toContain('Merge into main');
  expect(steps).toHaveLength(4);
});

it('offers Move to Done at the bottom for a merged task',async()=>{
  tasks=[task({status:'merged',merge_checks:'passed'})];branches=[branch('new',{pull_request:pull('merged')})];
  await open();
  expect(names(foot()!)).toEqual(['Move to Completed']);
  expect(within(panel()).getAllByRole('button',{name:'Move to Completed'})).toHaveLength(1);
  expect(within(panel().querySelector<HTMLElement>('.detail-properties')!).getByText('CI passed')).toBeTruthy();
  fireEvent.click(within(foot()!).getByRole('button',{name:'Move to Completed'}));
  await wait(0);
  expect(tasks[0].status).toBe('done');
  cleanup();
  // While CI runs the task moves by itself.
  tasks=[task({status:'merged',merge_checks:'waiting'})];
  await open();
  expect(within(panel()).queryByRole('button',{name:'Move to Completed'})).toBeNull();
});

it('says why a task is read-only and offers the move',async()=>{
  tasks=[task({repository_state:'disconnected'})];branches=[branch('new')];
  await open();
  const note=within(panel()).getByRole('note');
  expect(note.textContent).toContain('This task is read-only. Please move it to an active repository to continue.');
  expect(within(note).getByRole('button',{name:'Move to another repository'})).toBeTruthy();
  for(const name of ['Edit task','Archive','Create branch','Delete branch','Merge'])expect(within(panel()).queryByRole('button',{name})).toBeNull();
  cleanup();
  await open({role:'viewer'});
  expect(within(panel()).getByRole('note').textContent).toBe('This task is read-only.');
  expect(within(panel()).queryByRole('button',{name:'Move to another repository'})).toBeNull();
});

it('keeps the focus on the status after a change',async()=>{
  await open();
  const status=within(panel()).getByRole<HTMLSelectElement>('combobox',{name:'Task status'});
  let saved!:()=>void;saving=new Promise(done=>{saved=done;});
  status.focus();
  fireEvent.change(status,{target:{value:'done'}});
  // A disabled control loses its focus in the browser.
  await wait(0);
  expect(status.getAttribute('aria-disabled')).toBe('true');
  expect(status.disabled).toBe(false);
  saved();
  await wait(0);await wait(0);
  expect(status.value).toBe('done');
  expect(document.activeElement).toBe(status);
});

it('keeps every action of today',async()=>{
  branches=[branch('gone',{deleted_at:'2026-12-22T00:00:00Z',restorable_sha:'1'.repeat(40)})];
  await open();
  for(const name of ['Edit task','Open full view','Close','Archive','Create branch','Restore branch'])expect(within(panel()).getByRole('button',{name})).toBeTruthy();
  expect(within(panel()).getByRole('button',{name:'Create branch'}).className).toBe('secondary-button');
  cleanup();
  branches=[];
  await open();
  expect(within(panel()).getByText('No linked branches')).toBeTruthy();
  expect(within(panel()).getByRole('button',{name:'Create branch'}).className).toBe('primary-button');
  fireEvent.click(within(panel()).getByRole('button',{name:'Open full view'}));
  await wait(0);
  for(const name of ['Return to board','Edit task','Archive','Create branch'])expect(screen.getByRole('button',{name})).toBeTruthy();
  expect(screen.getByRole('heading',{level:1,name:'Login'})).toBeTruthy();
});
