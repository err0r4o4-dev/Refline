// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { RouterContext } from 'next/dist/shared/lib/router-context.shared-runtime';
import type { NextRouter } from 'next/router';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { loadProfile } from '@/lib/load-profile';
import type { Profile } from '../auth/api';
import { resetURL } from '../tasks/search-params.fixture';
import { isSection,type Section } from './sections';
import { WorkspaceHub } from './workspace-hub';
import WorkspaceSection from '@/app/workspaces/[workspaceId]/[section]/page';

vi.mock('next/navigation',async()=>({useSearchParams:(await import('../tasks/search-params.fixture')).useSearchParams,useRouter:()=>({replace:vi.fn(),refresh:vi.fn()}),redirect:(url:string)=>{throw new Error(url);},notFound:()=>{throw new Error('Not found');}}));
vi.mock('@/lib/load-profile',()=>({loadProfile:vi.fn()}));
vi.mock('next-themes',()=>({useTheme:()=>({setTheme:vi.fn()})}));
const id='019abc00-0000-7000-8000-000000000002';
const profile:Profile={user:{id:'019abc00-0000-7000-8000-000000000001',github_id:'123',username:'title',avatar_url:null},csrf_token:'fixture-csrf',theme:'system'};
const repository={id:'019abc00-0000-7000-8000-000000000003',workspace_id:id,owner_name:'codeend',repo_name:'api-service',default_branch:'main',state:'active',html_url:'https://github.com/codeend/api-service'};
const base={workspace_id:id,repository_id:repository.id,repository_state:'active',description:'',due_date:null,assignee_ids:[profile.user.id],version:1,archived_at:null,created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z'};
const first={...base,id:'task-1',display_id:'REF-001',task_number:1,title:'First task',status:'todo',priority:'low',position:'1',task_type:'fix'};
const second={...base,id:'task-2',display_id:'REF-002',task_number:2,title:'Second task',status:'todo',priority:'urgent',position:'2',task_type:null};
const third={...base,id:'task-3',display_id:'REF-003',task_number:3,title:'Other repository task',repository_id:'repo-2',repository_state:'unavailable',status:'todo',priority:'low',position:'3',task_type:'fix'};

let patches:unknown[];
let creates:unknown[];
let taskQueries:string[];
let branchPaths:string[];
let settings:unknown[];
let operationQueries:string[];
let push:ReturnType<typeof vi.fn>;
const operation={workspace_id:id,repository_id:repository.id,base_branch:'main',base_sha:'sha',remote_sha:'sha',has_commits:true,has_new_commits:false,html_url:null,error_code:null,created_by:profile.user.id,created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',deleted_at:null,restorable_sha:null,task_archived:false};
function mount(section:Section='board',role='owner',taskId?:string,repoItems:unknown[]=[repository,{...repository,id:'repo-2',repo_name:'paused',state:'unavailable'}],githubManaged=false,reconnectCandidates:unknown[]=[]){
  patches=[];creates=[];taskQueries=[];branchPaths=[];settings=[];operationQueries=[];
  const page=(items:unknown[])=>Response.json({items,next_cursor:null});
  vi.stubGlobal('fetch',vi.fn(async(path:RequestInfo|URL,options?:RequestInit)=>{
    const [url,query]=String(path).replace('/api/v1/','').split('?');
    if(options?.method==='PATCH'&&url==='tasks/task-1'){const body=JSON.parse(String(options.body));patches.push(body);return Response.json({...first,...body,version:2});}
    if(options?.method==='PATCH'&&url==='tasks/task-2'){const body=JSON.parse(String(options.body));patches.push(body);return Response.json({...second,...body,version:2});}
    if(options?.method==='PATCH'&&url==='tasks/task-3'){const body=JSON.parse(String(options.body));patches.push(body);return Response.json({...third,...body,version:2});}
    if(url==='tasks/task-1')return Response.json(first);
    if(url==='tasks/task-2')return Response.json(second);
    if(url==='tasks/task-3')return Response.json(third);
    if(options?.method==='POST'&&url===`workspaces/${id}/tasks`){const body=JSON.parse(String(options.body));creates.push(body);return Response.json({...first,...body});}
    if(options?.method!=='PATCH'&&url===`workspaces/${id}`)return Response.json({id,name:'CodeEnd Studio',slug:'codeend',task_prefix:'REF',branch_template:'{type}/{task_number}-{slug}',role,github_managed:githubManaged,created_at:'2026-12-20T00:00:00Z'});
    if(url===`workspaces/${id}/repositories`)return page(repoItems);
    if(url===`workspaces/${id}/repositories/available`)return page(reconnectCandidates);
    if(options?.method==='PATCH'&&url===`workspaces/${id}`){const body=JSON.parse(String(options.body));settings.push(body);return Response.json({id,name:'CodeEnd Studio',branch_template:'{type}/{task_number}-{slug}',role,...body});}
    if(url===`workspaces/${id}/activity`)return page([{id:'activity-1',workspace_id:id,actor_id:profile.user.id,action:'task.created',resource_type:'task',resource_id:'task-1',outcome:'success',metadata:{},created_at:'2026-12-20T00:00:00Z'}]);
    if(url.endsWith('/remote-branches')){branchPaths.push(String(path).replace('/api/v1/',''));return page([{name:'main',sha:'1234567890abcdef',protected:true},{name:'fix/a#b',sha:'abcdef1234567890',protected:false}]);}
    if(url===`workspaces/${id}/branches`){operationQueries.push(query??'');return page([{...operation,id:'branch-1',task_id:'task-1',branch_name:'fix/001-first',status:'failed',pull_request:null},{...operation,id:'branch-2',task_id:'task-2',branch_name:'fix/002-second',status:'created',pull_request:{number:7,state:'merged',head_sha:'sha',html_url:null,merged_at:null,merged_by:null}}]);}
    if(url===`workspaces/${id}/members`)return page([{workspace_id:id,role:'owner',user:profile.user,joined_at:'2026-12-20T00:00:00Z'}]);
    if(url===`workspaces/${id}/tasks`){taskQueries.push(query??'');return page(new URLSearchParams(query).get('repository_id')==='repo-2'?[third]:[first,second]);}
    if(url.endsWith('/branch-rules')){const right={role:'member',people:[],allowed:true},rights={base:right,merge:right,delete:right};return Response.json({version:1,editable:true,default:rights,branches:[{name:'main',github:'none',...rights}]});}
    if(url==='tasks/task-9')return Response.json({...first,id:'task-9',display_id:'REF-009',title:'Old task'});
    return page([]);
  }));
  const client=new QueryClient({defaultOptions:{queries:{retry:false},mutations:{retry:false}}});
  // Without a router, next/link ignores clicks. This one records them, and the page stays until a test renders the next one.
  // This makes next/link use its Pages Router Link, which never reports a pending navigation, so the pending state itself is checked only in a real browser.
  push=vi.fn();
  return render(<WorkspaceHub initialProfile={profile} id={id} section={section} taskId={taskId}/>,{wrapper:({children})=><RouterContext.Provider value={{push} as unknown as NextRouter}><QueryClientProvider client={client}>{children}</QueryClientProvider></RouterContext.Provider>});
}
beforeEach(()=>{
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.setAttribute('open','');}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.removeAttribute('open');}});
});
afterEach(()=>{cleanup();resetURL();document.cookie='refline-sidebar=;path=/;max-age=0';vi.unstubAllGlobals();Reflect.deleteProperty(HTMLDialogElement.prototype,'showModal');Reflect.deleteProperty(HTMLDialogElement.prototype,'close');});

it('groups navigation, marks the current page and collapses the sidebar',async()=>{
  mount();
  const nav=await screen.findByRole('navigation',{name:'Workspace'});
  expect(within(nav).getAllByRole('link').map(link=>link.textContent)).toEqual(['Overview','My tasks','Project board','Activity','Branches','Members','Settings']);
  expect(within(within(nav).getByRole('group',{name:'Workspace'})).getAllByRole('link').map(link=>link.textContent)).toEqual(['Overview','My tasks','Project board','Activity']);
  expect(within(within(nav).getByRole('group',{name:'Development'})).getAllByRole('link').map(link=>link.textContent)).toEqual(['Branches','Members','Settings']);
  expect(within(nav).queryByRole('group',{name:'Configuration'})).toBeNull();
  expect(isSection('repositories')).toBe(false);
  expect(within(nav).getByRole('link',{name:'Project board'}).getAttribute('aria-current')).toBe('page');
  expect(screen.getByRole('heading',{level:1,name:'Project board'})).toBeTruthy();
  const toggle=screen.getByRole('button',{name:'Show or hide sidebar'});
  expect(toggle.getAttribute('aria-expanded')).toBe('true');
  fireEvent.click(toggle);
  expect(toggle.getAttribute('aria-expanded')).toBe('false');
  expect(document.querySelector('.sidebar')!.hasAttribute('data-collapsed')).toBe(true);
  const rail=screen.getByRole('navigation',{name:'Workspace'});
  expect(within(rail).getAllByRole('link').map(link=>link.textContent)).toEqual(['Overview','My tasks','Project board','Activity','Branches','Members','Settings']);
  for(const name of ['Overview','My tasks','Project board','Activity','Branches','Members','Settings'])expect(within(rail).getByRole('link',{name}).getAttribute('data-label')).toBe(name);
  fireEvent.click(toggle);
  expect(document.querySelector('.sidebar')!.hasAttribute('data-collapsed')).toBe(false);
});

it('starts with the sidebar that the server read from the cookie',()=>{
  mount();cleanup();
  render(<QueryClientProvider client={new QueryClient()}><WorkspaceHub initialProfile={profile} id={id} section="board" initialCollapsed/></QueryClientProvider>);
  expect(document.querySelector('.sidebar')!.hasAttribute('data-collapsed')).toBe(true);
  expect(screen.getByRole('button',{name:'Show or hide sidebar'}).getAttribute('aria-expanded')).toBe('false');
});

it('opens the navigation in a dialog on narrow screens',async()=>{
  mount();
  await screen.findByRole('navigation',{name:'Workspace'});
  fireEvent.click(screen.getByRole('button',{name:'Open menu'}));
  const dialog=screen.getByRole('dialog',{name:'Menu'});
  expect(within(dialog).getByRole('link',{name:'Members'})).toBeTruthy();
  expect(within(dialog).queryByRole('link',{name:'Repositories'})).toBeNull();
  fireEvent.click(within(dialog).getByRole('button',{name:'Close menu'}));
  expect(screen.queryByRole('dialog')).toBeNull();
});

async function openMenu(){
  await screen.findByRole('navigation',{name:'Workspace'});
  fireEvent.click(screen.getByRole('button',{name:'Open menu'}));
  return within(screen.getByRole('dialog',{name:'Menu'}));
}

it('reserves the pending feedback in every section link',async()=>{
  mount();
  const nav=await screen.findByRole('navigation',{name:'Workspace'});
  expect(within(nav).getAllByRole('link').every(link=>link.querySelectorAll('.link-pending').length===1)).toBe(true);
});

it('keeps the narrow-screen menu open while another section loads',async()=>{
  mount();
  const menu=await openMenu();
  fireEvent.click(menu.getByRole('link',{name:'Members'}));
  expect(push).toHaveBeenCalledTimes(1);
  expect(screen.getByRole('dialog',{name:'Menu'})).toBeTruthy();
});

it.each(['Project board','refline'])('closes the narrow-screen menu at once after selecting %s',async name=>{
  mount();
  const menu=await openMenu();
  fireEvent.click(menu.getByRole('link',{name}));
  expect(push).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole('dialog')).toBeNull();
});

it.each(['Project board','Members','refline'])('keeps the narrow-screen menu open when %s opens in a new tab',async name=>{
  mount();
  const menu=await openMenu();
  // jsdom cannot open the tab.
  document.addEventListener('click',event=>event.preventDefault(),{once:true});
  fireEvent.click(menu.getByRole('link',{name}),{ctrlKey:true});
  expect(push).not.toHaveBeenCalled();
  expect(screen.getByRole('dialog',{name:'Menu'})).toBeTruthy();
});

it('shows the new section with the narrow-screen menu closed',async()=>{
  vi.mocked(loadProfile).mockResolvedValue(profile);
  const page=(section:Section)=>WorkspaceSection({params:Promise.resolve({workspaceId:id,section}),searchParams:Promise.resolve({})});
  const {rerender}=mount();
  rerender(await page('board'));
  const menu=await openMenu();
  fireEvent.click(menu.getByRole('link',{name:'Members'}));
  expect(screen.getByRole('dialog',{name:'Menu'})).toBeTruthy();
  rerender(await page('members'));
  expect(await screen.findByRole('heading',{level:1,name:'Members'})).toBeTruthy();
  expect(screen.queryByRole('dialog')).toBeNull();
});

async function showSections(){
  vi.mocked(loadProfile).mockResolvedValue(profile);
  const page=(section:Section)=>WorkspaceSection({params:Promise.resolve({workspaceId:id,section}),searchParams:Promise.resolve({})});
  const {rerender}=mount();
  const show=async(section:Section)=>{rerender(await page(section));await screen.findByRole('navigation',{name:'Workspace'});};
  await show('board');
  return show;
}
const sectionLink=(name:string)=>within(screen.getByRole('navigation',{name:'Workspace'})).getByRole('link',{name});

it('keeps the focus on the selected section link after the section changes',async()=>{
  const show=await showSections();
  sectionLink('Members').focus();
  fireEvent.click(sectionLink('Members'));
  await show('members');
  expect(document.activeElement).toBe(sectionLink('Members'));
});

it('moves the focus to the page when the section link is not visible',async()=>{
  const show=await showSections();
  const menu=await openMenu();
  fireEvent.click(menu.getByRole('link',{name:'Members'}));
  // A narrow screen hides the sidebar, and a browser does not focus a hidden link.
  const focus=vi.spyOn(HTMLAnchorElement.prototype,'focus').mockImplementation(()=>{});
  await show('members');
  focus.mockRestore();
  expect(document.activeElement).toBe(screen.getByRole('main'));
});

it('leaves the focus alone when no section link was selected',async()=>{
  const show=await showSections();
  await show('members');
  expect(document.activeElement).toBe(document.body);
});

it('has a place to announce a page load in the sidebar and in the menu',async()=>{
  mount();
  await screen.findByRole('navigation',{name:'Workspace'});
  expect(screen.getByRole('complementary',{name:'Sidebar'}).querySelectorAll('[role="status"]')).toHaveLength(1);
  await openMenu();
  expect(screen.getByRole('dialog',{name:'Menu'}).querySelectorAll('.navigation-status')).toHaveLength(1);
});

it('focuses the task search with the shortcut except while a dialog is open',async()=>{
  mount();
  const search=screen.getByRole('searchbox',{name:'Search tasks or branches'});
  await screen.findByText('First task');
  fireEvent.keyDown(document,{key:'k',ctrlKey:true});
  expect(document.activeElement).toBe(search);
  search.blur();
  const newTask=screen.getByRole<HTMLButtonElement>('button',{name:'New task'});
  await waitFor(()=>expect(newTask.disabled).toBe(false));
  fireEvent.click(newTask);
  fireEvent.keyDown(document,{key:'k',ctrlKey:true});
  expect(document.activeElement).not.toBe(search);
});

it.each(['board','my-tasks'] as const)('selects the connected repository automatically on %s',async section=>{
  mount(section);
  const newTask=await screen.findByRole<HTMLButtonElement>('button',{name:'New task'});
  await waitFor(()=>expect(newTask.disabled).toBe(false));
  expect(screen.queryAllByRole<HTMLButtonElement>('button',{name:/^Add .*task/}).every(button=>!button.disabled)).toBe(true);
  fireEvent.click(newTask);
  const dialog=screen.getByRole('dialog',{name:'New task'});
  expect(within(dialog).queryByRole('combobox',{name:'Repository'})).toBeNull();
});

it.each(['my-tasks','board'] as const)('shows the active repository on task rows only in the board list (%s)',async section=>{
  mount(section);
  if(section==='board')fireEvent.click(await screen.findByRole('button',{name:'List'}));
  const title=await screen.findByRole('button',{name:'Open REF-001 First task'});
  const row=title.closest('li')!;
  expect(within(row).queryAllByText('codeend/api-service')).toHaveLength(section==='board'?1:0);
  expect(lastQuery().get('repository_id')).toBe(repository.id);
});

it('shows task search only with tasks and the workspace switcher without a repository selector in the sidebar',async()=>{
  mount('activity');
  await screen.findByRole('navigation',{name:'Workspace'});
  expect(screen.queryByRole('searchbox')).toBeNull();
  const sidebar=within(screen.getByRole('complementary',{name:'Sidebar'}));
  const trigger=await sidebar.findByRole('button',{name:'Workspace'});
  await waitFor(()=>expect(trigger.textContent).toContain('CodeEnd Studio'));
  expect(trigger.getAttribute('aria-expanded')).toBe('false');
  fireEvent.click(trigger);
  expect(trigger.getAttribute('aria-expanded')).toBe('true');
  expect(sidebar.getByRole('link',{name:'CodeEnd Studio'}).getAttribute('href')).toBe(`/workspaces/${id}/activity`);
  expect(sidebar.queryByRole('combobox',{name:'Repository'})).toBeNull();
});

it('filters by the connected repository and sorts the cards',async()=>{
  mount();
  await screen.findByText('First task');
  await waitFor(()=>expect(taskQueries.at(-1)).toContain(`repository_id=${repository.id}`));
  expect(taskQueries.every(query=>new URLSearchParams(query).has('repository_id'))).toBe(true);
  await waitFor(()=>expect(taskQueries.at(-1)).toContain(`repository_id=${repository.id}`));
  const titles=()=>screen.getAllByRole('button',{name:/^Open REF-/}).map(button=>button.textContent);
  await waitFor(()=>expect(titles()).toEqual(['Second task','First task']));
  fireEvent.change(screen.getByRole('combobox',{name:'Sort tasks'}),{target:{value:'position'}});
  expect(titles()).toEqual(['First task','Second task']);
  fireEvent.change(screen.getByRole('combobox',{name:'Sort tasks'}),{target:{value:'priority'}});
  expect(titles()).toEqual(['Second task','First task']);
});

it('changes the status from the detail panel',async()=>{
  mount();
  fireEvent.click(await screen.findByRole('button',{name:'Open REF-001 First task'}));
  const detail=screen.getByRole('complementary',{name:'Details of REF-001'});
  fireEvent.change(within(detail).getByRole('combobox',{name:'Task status'}),{target:{value:'done'}});
  await waitFor(()=>expect(patches).toEqual([{version:1,status:'done',before_task_id:null}]));
});

it('requires task type on creation and sends the selected type',async()=>{
  mount();
  const newTask=await screen.findByRole<HTMLButtonElement>('button',{name:'New task'});
  await waitFor(()=>expect(newTask.disabled).toBe(false));
  fireEvent.click(newTask);
  const dialog=within(screen.getByRole('dialog',{name:'New task'}));
  fireEvent.change(dialog.getByLabelText('Title'),{target:{value:'New feature'}});
  fireEvent.click(dialog.getByRole('button',{name:'Create task'}));
  expect(await dialog.findByText('Please select a task type.')).toBeTruthy();
  expect(creates).toHaveLength(0);
  expect(dialog.getByRole('radiogroup',{name:'Task type'}).getAttribute('aria-invalid')).toBe('true');
  fireEvent.click(dialog.getByRole('radio',{name:'Feature'}));
  fireEvent.click(dialog.getByRole('button',{name:'Create task'}));
  await waitFor(()=>expect(creates).toHaveLength(1));
  expect(creates[0]).toMatchObject({title:'New feature',task_type:'feature',repository_id:repository.id});
});

it('shows the task type on cards and leaves legacy cards neutral',async()=>{
  mount();
  const typed=(await screen.findByRole('button',{name:'Open REF-001 First task'})).closest('article')!;
  const legacy=screen.getByRole('button',{name:'Open REF-002 Second task'}).closest('article')!;
  expect(typed.getAttribute('data-task-type')).toBe('fix');
  expect(within(typed).getByText('Fix')).toBeTruthy();
  expect(legacy.hasAttribute('data-task-type')).toBe(false);
});

it('edits the task type using the current version',async()=>{
  mount();
  fireEvent.click(await screen.findByRole('button',{name:'Open REF-001 First task'}));
  fireEvent.click(screen.getByRole('button',{name:'Edit task'}));
  const dialog=within(screen.getByRole('dialog',{name:'Edit REF-001'}));
  expect(dialog.getByRole<HTMLInputElement>('radio',{name:'Fix'}).checked).toBe(true);
  fireEvent.click(dialog.getByRole('radio',{name:'Docs'}));
  fireEvent.click(dialog.getByRole('button',{name:'Save changes'}));
  await waitFor(()=>expect(patches).toEqual([{version:1,task_type:'docs'}]));
});

it('allows a legacy task to be edited without guessing its type',async()=>{
  mount();
  fireEvent.click(await screen.findByRole('button',{name:'Open REF-002 Second task'}));
  fireEvent.click(screen.getByRole('button',{name:'Edit task'}));
  const dialog=within(screen.getByRole('dialog',{name:'Edit REF-002'}));
  expect(dialog.getAllByRole<HTMLInputElement>('radio').filter(radio=>radio.checked)).toEqual([]);
  fireEvent.change(dialog.getByLabelText('Title'),{target:{value:'Updated legacy task'}});
  fireEvent.click(dialog.getByRole('button',{name:'Save changes'}));
  await waitFor(()=>expect(patches).toEqual([{version:1,title:'Updated legacy task'}]));
});

it('keeps the detail panel read-only for viewers',async()=>{
  mount('board','viewer');
  fireEvent.click(await screen.findByRole('button',{name:'Open REF-001 First task'}));
  const detail=screen.getByRole('complementary',{name:'Details of REF-001'});
  expect(within(detail).queryByRole('combobox')).toBeNull();
  expect(within(detail).getAllByRole('button').map(button=>button.textContent)).toEqual(['Open full view','Close']);
});

it('opens a task in the full view and returns to the board',async()=>{
  mount();
  fireEvent.click(await screen.findByRole('button',{name:'Open REF-001 First task'}));
  fireEvent.click(screen.getByRole('button',{name:'Open full view'}));
  expect(screen.getByRole('heading',{level:1,name:'First task'})).toBeTruthy();
  expect(screen.queryByRole('complementary',{name:'Details of REF-001'})).toBeNull();
  fireEvent.change(screen.getByRole('combobox',{name:'Task status'}),{target:{value:'done'}});
  await waitFor(()=>expect(patches).toHaveLength(1));
  fireEvent.click(screen.getByRole('button',{name:'Return to board'}));
  expect(screen.getByRole('heading',{level:1,name:'Project board'})).toBeTruthy();
});

it('opens the task named in the link and groups my tasks by due date',async()=>{
  mount('my-tasks','owner','task-2');
  expect(await screen.findByRole('complementary',{name:'Details of REF-002'})).toBeTruthy();
  expect(within(screen.getByRole('region',{name:'No due date'})).getAllByRole('button',{name:/^Open REF-/})).toHaveLength(2);
  expect(within(screen.getByRole('group',{name:'Task view'})).getAllByRole('button').map(button=>button.textContent)).toEqual(['List','Archived']);
});

it('keeps the selected repository in workspace navigation',async()=>{
  mount();
  const nav=await screen.findByRole('navigation',{name:'Workspace'});
  await waitFor(()=>expect(within(nav).getByRole('link',{name:'Branches'}).getAttribute('href')).toBe(`/workspaces/${id}/branches?repository=${repository.id}`));
});

it('opens a linked task that is not in the loaded pages and keeps it current after a change',async()=>{
  mount('board','owner','task-9');
  expect(await screen.findByRole('complementary',{name:'Details of REF-009'})).toBeTruthy();
  const reads=()=>vi.mocked(fetch).mock.calls.filter(([path,options])=>String(path).endsWith('/tasks/task-9')&&options?.method==='GET').length;
  const before=reads();
  fireEvent.change(within(screen.getByRole('complementary',{name:'Details of REF-009'})).getByRole('combobox',{name:'Task status'}),{target:{value:'done'}});
  await waitFor(()=>expect(reads()).toBeGreaterThan(before));
});

it('loads the largest task page and sends one search request after typing',async()=>{
  mount();
  await screen.findByRole('button',{name:'Open REF-001 First task'});
  expect(taskQueries).toHaveLength(1);
  expect(new URLSearchParams(taskQueries[0]).get('limit')).toBe('100');
  const search=screen.getByRole('searchbox',{name:'Search tasks or branches'});
  for(const value of ['f','fi','fir'])fireEvent.change(search,{target:{value}});
  await waitFor(()=>expect(taskQueries.at(-1)).toContain('q=fir'));
  expect(taskQueries).toHaveLength(2);
});

it('selects the repository of a task opened from a link',async()=>{
  mount('my-tasks','owner','task-3');
  expect(await screen.findByRole('complementary',{name:'Details of REF-003'})).toBeTruthy();
  expect(within(screen.getByRole('navigation',{name:'Workspace'})).getByRole('link',{name:'Branches'}).getAttribute('href')).toBe(`/workspaces/${id}/branches?repository=repo-2`);
  expect(taskQueries.every(query=>new URLSearchParams(query).get('repository_id')==='repo-2')).toBe(true);
});

it('disables task creation when the workspace has no repositories',async()=>{
  mount('board','owner',undefined,[]);
  expect((await screen.findByRole('button',{name:'New task'}) as HTMLButtonElement).disabled).toBe(true);
});

it('summarizes workspace data on the overview',async()=>{
  mount('overview');
  const todo=(await screen.findByText('To do',{selector:'dt'})).parentElement!;
  await waitFor(()=>expect(within(todo).getByRole('definition').textContent).toBe('2'));
  expect(await screen.findByText(/no branches to display/)).toBeTruthy();
  expect(screen.queryByText('fix/002-second')).toBeNull();
  expect(screen.queryByRole('link',{name:'First task'})).toBeNull();
  expect(await screen.findByText('created a task')).toBeTruthy();
});

it('lists branches of the first active repository and sends one request after typing',async()=>{
  mount('branches');
  fireEvent.click(await screen.findByRole('tab',{name:'On GitHub'}));
  expect((await screen.findByRole('link',{name:'Open fix/a#b on GitHub'})).getAttribute('href')).toBe('https://github.com/codeend/api-service/tree/fix/a%23b');
  expect(screen.getByText('Default')).toBeTruthy();expect(screen.getByText('Protected')).toBeTruthy();
  const search=screen.getByRole('searchbox',{name:'Search branches'});
  for(const value of ['f','fi','fix'])fireEvent.change(search,{target:{value}});
  await waitFor(()=>expect(branchPaths.at(-1)).toContain('q=fix'));
  expect(branchPaths.filter(path=>!path.includes('protected=true'))).toHaveLength(2);
});

it('saves workspace settings and keeps them read-only for members',async()=>{
  mount('settings');
  const name=await screen.findByRole('textbox',{name:'Workspace name'});
  fireEvent.change(name,{target:{value:'Renamed'}});
  fireEvent.click(screen.getByRole('button',{name:'Save changes'}));
  await waitFor(()=>expect(settings).toHaveLength(1));
  expect(settings[0]).toMatchObject({name:'Renamed'});
  cleanup();
  mount('settings','member');
  expect((await screen.findByRole('textbox',{name:'Workspace name'}) as HTMLInputElement).readOnly).toBe(true);
  expect(screen.queryByRole('button',{name:'Save changes'})).toBeNull();
});

it('changes the branch naming template with a live example and sends only that setting',async()=>{
  mount('settings');
  const template=await screen.findByRole<HTMLInputElement>('textbox',{name:'Branch naming template'});
  expect(template.value).toBe('{type}/{task_number}-{slug}');
  expect(screen.getByText('feature/024-google-login')).toBeTruthy();
  fireEvent.change(template,{target:{value:'{slug}'}});
  fireEvent.click(screen.getByRole('button',{name:'Save changes'}));
  expect((await screen.findByRole('alert')).textContent).toContain('{slug}');
  expect(settings).toHaveLength(0);
  fireEvent.change(template,{target:{value:'{type}-{slug}'}});
  expect(screen.getByText('feature-google-login')).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'Save changes'}));
  await waitFor(()=>expect(settings).toEqual([{branch_template:'{type}-{slug}'}]));
  cleanup();
  mount('settings','viewer');
  expect((await screen.findByRole<HTMLInputElement>('textbox',{name:'Branch naming template'})).readOnly).toBe(true);
});

it('lists the branches created from Refline with their task and without loading CI results',async()=>{
  mount('branches');
  const tabs=await screen.findByRole('tablist',{name:'Branches'});
  expect(within(tabs).getByRole('tab',{name:'Created from Refline'}).getAttribute('aria-selected')).toBe('true');
  expect(await screen.findByText('fix/001-first')).toBeTruthy();
  expect(operationQueries).toEqual([expect.stringContaining(`repository_id=${repository.id}`)]);
  expect(screen.getByText('Failed').dataset.tone).toBe('danger');
  expect(screen.getAllByRole('link',{name:'Open task'}).map(link=>link.getAttribute('href'))).toEqual([`/workspaces/${id}/board?task=task-1`,`/workspaces/${id}/board?task=task-2`]);
  expect(vi.mocked(fetch).mock.calls.filter(([path])=>/branches\/[^/]+\/(merge|checks)/.test(String(path)))).toHaveLength(0);
  fireEvent.click(within(tabs).getByRole('tab',{name:'On GitHub'}));
  expect(await screen.findByText('fix/a#b')).toBeTruthy();
});

it('manages repositories within settings integrations',async()=>{
  mount('settings');
  fireEvent.click(await screen.findByRole('tab',{name:'Integrations'}));
  expect(await screen.findByRole('heading',{level:2,name:'Repositories'})).toBeTruthy();
  expect(await screen.findByRole('link',{name:'api-service'})).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Connect repository'})).toBeNull();
  expect(screen.getByRole('button',{name:'Disconnect codeend/api-service'})).toBeTruthy();
  expect(screen.queryByRole('link',{name:'Repositories'})).toBeNull();
});

it('shows the single bound repository without add or disconnect controls',async()=>{
  mount('settings','owner',undefined,[repository],true);
  fireEvent.click(await screen.findByRole('tab',{name:'Integrations'}));
  expect(await screen.findByRole('heading',{level:2,name:'Repository'})).toBeTruthy();
  expect(await screen.findByRole('link',{name:'api-service'})).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Connect repository'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Reconnect repository'})).toBeNull();
  expect(screen.queryByRole('searchbox',{name:'Search repositories'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Disconnect codeend/api-service'})).toBeNull();
});

it('offers reconnection for an unavailable bound repository',async()=>{
  mount('settings','owner',undefined,[{...repository,state:'unavailable'}],true);
  fireEvent.click(await screen.findByRole('tab',{name:'Integrations'}));
  expect(await screen.findByRole('button',{name:'Reconnect repository'})).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Connect repository'})).toBeNull();
});

it('offers reconnection of a disconnected legacy association beside an active repository',async()=>{
  mount('settings','owner',undefined,[repository],true,[{github_repo_id:'42',github_installation_id:'12',owner_name:'codeend',repo_name:'old-project',default_branch:'main',html_url:'https://github.com/codeend/old-project'}]);
  fireEvent.click(await screen.findByRole('tab',{name:'Integrations'}));
  fireEvent.click(await screen.findByRole('button',{name:'Reconnect repository'}));
  expect(await screen.findByRole('button',{name:'Connect codeend/old-project'})).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Connect repository'})).toBeNull();
});

it('redirects the former repositories route to settings integrations',async()=>{
  await expect(WorkspaceSection({params:Promise.resolve({workspaceId:id,section:'repositories'}),searchParams:Promise.resolve({})})).rejects.toThrow(`/workspaces/${id}/settings?tab=integrations`);
});

it.each([['general','General'],['integrations','Integrations'],['rules','Branch rules'],['notifications','Notifications'],['profile','Profile'],['unknown','General']])('opens the settings tab %s from the URL',async(tab,name)=>{
  mount('settings');cleanup();
  vi.mocked(loadProfile).mockResolvedValue(profile);
  const page=await WorkspaceSection({params:Promise.resolve({workspaceId:id,section:'settings'}),searchParams:Promise.resolve({tab})});
  render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}>{page}</QueryClientProvider>);
  expect((await screen.findByRole('tab',{name})).getAttribute('aria-selected')).toBe('true');
});

it.each([['invites','Invitations'],['unknown','Members']])('opens the members tab %s from the URL',async(tab,name)=>{
  mount('members');cleanup();
  vi.mocked(loadProfile).mockResolvedValue(profile);
  const page=await WorkspaceSection({params:Promise.resolve({workspaceId:id,section:'members'}),searchParams:Promise.resolve({tab})});
  render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}>{page}</QueryClientProvider>);
  expect((await screen.findByRole('tab',{name:new RegExp(`^${name}`)})).getAttribute('aria-selected')).toBe('true');
});

it('opens the archive when a linked task was archived after it was cached',async()=>{
  mount('board','owner','task-1');cleanup();
  const answer=vi.mocked(fetch).getMockImplementation()!;
  vi.mocked(fetch).mockImplementation(async(path,options)=>String(path).endsWith('/tasks/task-1')?Response.json({...first,archived_at:'2026-12-21T00:00:00Z'}):answer(path,options));
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  client.setQueryData(['tasks',profile.user.id,id,'linked','task-1'],first,{updatedAt:0});
  render(<QueryClientProvider client={client}><WorkspaceHub initialProfile={profile} id={id} section="board" taskId="task-1"/></QueryClientProvider>);
  expect((await screen.findByRole('button',{name:'Archived'})).getAttribute('aria-pressed')).toBe('true');
  expect(await screen.findByRole('button',{name:'Restore REF-001'})).toBeTruthy();
});

it('hides invitations from members without the manager role',async()=>{
  mount('members','member');
  expect(await screen.findByRole('heading',{level:1,name:'Members'})).toBeTruthy();
  expect(screen.queryByRole('tab',{name:'Invitations'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Invite member'})).toBeNull();
});

const lastQuery=()=>new URLSearchParams(taskQueries.at(-1));
const currentURL=()=>Object.fromEntries(new URLSearchParams(window.location.search));
const searchBox=()=>screen.getByRole<HTMLInputElement>('searchbox',{name:'Search tasks or branches'});
const filter=(name:string)=>screen.getByRole<HTMLSelectElement>('combobox',{name});
const settle=(ms:number)=>act(()=>new Promise(resolve=>setTimeout(resolve,ms)));
async function openFilters(){
  await screen.findByRole('button',{name:'Open REF-001 First task'});
  fireEvent.click(screen.getByRole('button',{name:/^Filter/}));
}
async function serverPage(){
  vi.mocked(loadProfile).mockResolvedValue(profile);
  return WorkspaceSection({params:Promise.resolve({workspaceId:id,section:'board'}),searchParams:Promise.resolve(currentURL())});
}

it('reads the filters from the link',async()=>{
  resetURL('/?q=First&status=todo&priority=low');
  mount();
  await screen.findByRole('button',{name:'Open REF-001 First task'});
  const query=new URLSearchParams(taskQueries[0]);
  expect([query.get('q'),query.get('status'),query.get('priority')]).toEqual(['First','todo','low']);
  expect(taskQueries).toHaveLength(1);
  expect(searchBox().value).toBe('First');
  expect(screen.getByRole('button',{name:/^Filter/}).textContent).toContain('2');
});

it('keeps two quick filter changes in the URL without a history entry',async()=>{
  mount();
  await openFilters();
  const entries=window.history.length;
  fireEvent.change(filter('Priority'),{target:{value:'low'}});
  expect(filter('Priority').value).toBe('low');
  fireEvent.change(filter('Status'),{target:{value:'todo'}});
  expect([filter('Priority').value,filter('Status').value]).toEqual(['low','todo']);
  expect(currentURL()).toEqual({repository:repository.id,priority:'low',status:'todo'});
  await waitFor(()=>expect([lastQuery().get('priority'),lastQuery().get('status')]).toEqual(['low','todo']));
  await settle(10);
  expect([filter('Priority').value,filter('Status').value]).toEqual(['low','todo']);
  expect(window.history.length).toBe(entries);
});

it('writes the search to the URL once after typing',async()=>{
  mount();
  await openFilters();
  const write=vi.spyOn(window.history,'replaceState');
  for(const value of ['ง','งา','งาน '])fireEvent.change(searchBox(),{target:{value}});
  expect(write).not.toHaveBeenCalled();
  await waitFor(()=>expect(currentURL().q).toBe('งาน'));
  await settle(400);
  expect(write).toHaveBeenCalledTimes(1);
  expect(searchBox().value).toBe('งาน ');
  write.mockRestore();
});

it('clears a search that is still being typed and keeps the repository',async()=>{
  mount();
  await openFilters();
  fireEvent.change(searchBox(),{target:{value:'fir'}});
  fireEvent.blur(searchBox());
  fireEvent.click(screen.getByRole('button',{name:'Clear filters'}));
  await settle(400);
  expect(searchBox().value).toBe('');
  expect(currentURL()).toEqual({repository:repository.id});
  expect(lastQuery().has('q')).toBe(false);
});

it('follows the URL when a link removes the filters',async()=>{
  resetURL('/?q=First&priority=low');
  mount();
  await openFilters();
  window.history.replaceState(null,'','/');
  await waitFor(()=>expect(searchBox().value).toBe(''));
  expect(filter('Priority').value).toBe('');
  expect(lastQuery().has('q')).toBe(false);
});

it('keeps the open task and the filters when the server renders the page again',async()=>{
  const {rerender}=mount();
  rerender(await serverPage());
  await openFilters();
  fireEvent.click(screen.getByRole('button',{name:'Open REF-001 First task'}));
  fireEvent.change(filter('Priority'),{target:{value:'low'}});
  await screen.findByRole('complementary',{name:'Details of REF-001'});
  rerender(await serverPage());
  expect(screen.getByRole('complementary',{name:'Details of REF-001'})).toBeTruthy();
  expect(filter('Priority').value).toBe('low');
});

it('follows the repository of the URL, also after another one was selected',async()=>{
  resetURL('/?repository=repo-2');
  mount();
  fireEvent.click(await screen.findByRole('button',{name:'Open REF-003 Other repository task'}));
  fireEvent.click(await screen.findByRole('button',{name:'Move to another repository'}));
  const dialog=within(await screen.findByRole('dialog'));
  fireEvent.change(dialog.getByRole('combobox'),{target:{value:repository.id}});
  fireEvent.click(dialog.getByRole('button',{name:/^Move/}));
  await waitFor(()=>expect(lastQuery().get('repository_id')).toBe(repository.id));
  // The Back button.
  window.history.replaceState(null,'','/?repository=repo-2');
  await waitFor(()=>expect(sectionLink('Branches').getAttribute('href')).toContain('repository=repo-2'));
  expect(await screen.findByRole('button',{name:'Open REF-003 Other repository task'})).toBeTruthy();
});

it('drops a filter when a link returns to the previous URL before the change was rendered',async()=>{
  mount();
  await openFilters();
  act(()=>{
    fireEvent.change(filter('Priority'),{target:{value:'low'}});
    window.history.replaceState(null,'','/');
  });
  await settle(10);
  expect(window.location.search).toBe('');
  expect(filter('Priority').value).toBe('');
});

it('names an assignee who is not in the loaded members',async()=>{
  const stranger='019abc00-0000-7000-8000-000000000099';
  resetURL(`/?assignee=${stranger}`);
  mount();
  await openFilters();
  await waitFor(()=>expect(filter('Assignee').options).toHaveLength(3));
  expect(filter('Assignee').selectedOptions[0].textContent).toBe('Unknown member');
  expect(lastQuery().get('assignee_id')).toBe(stranger);
});

it('ignores an assignee in a My Tasks link',async()=>{
  resetURL(`/?assignee=${profile.user.id}`);
  mount('my-tasks');
  await screen.findByRole('button',{name:'Open REF-001 First task'});
  expect(lastQuery().get('assigned_to_me')).toBe('true');
  expect(lastQuery().has('assignee_id')).toBe(false);
});

it('writes the new repository of a moved task to the URL',async()=>{
  resetURL('/?task=task-3');
  mount('board','owner','task-3');
  fireEvent.click(await screen.findByRole('button',{name:'Move to another repository'}));
  const dialog=within(await screen.findByRole('dialog'));
  fireEvent.change(dialog.getByRole('combobox'),{target:{value:repository.id}});
  fireEvent.click(dialog.getByRole('button',{name:/^Move/}));
  await waitFor(()=>expect(currentURL()).toEqual({task:'task-3',repository:repository.id}));
});

it('passes the filtered page to the sign-in',async()=>{
  vi.mocked(loadProfile).mockResolvedValue(profile);
  const open=(section:Section,searchParams:Record<string,string|string[]>)=>WorkspaceSection({params:Promise.resolve({workspaceId:id,section}),searchParams:Promise.resolve(searchParams)});
  await open('board',{q:'login',priority:['low','high'],utm_source:'x'});
  expect(loadProfile).toHaveBeenLastCalledWith(`/workspaces/${id}/board?q=login`);
  await open('members',{});
  expect(loadProfile).toHaveBeenLastCalledWith(null);
});
