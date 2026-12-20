// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { Profile } from '../auth/api';
import type { Section } from './sections';
import { WorkspaceHub } from './workspace-hub';

vi.mock('next/navigation',()=>({useRouter:()=>({replace:vi.fn(),refresh:vi.fn()})}));
vi.mock('next-themes',()=>({useTheme:()=>({setTheme:vi.fn()})}));
const id='019abc00-0000-7000-8000-000000000002';
const profile:Profile={user:{id:'019abc00-0000-7000-8000-000000000001',github_id:'123',username:'title',avatar_url:null},csrf_token:'fixture-csrf',theme:'system'};
const repository={id:'repo-1',workspace_id:id,owner_name:'codeend',repo_name:'api-service',default_branch:'main',state:'active',html_url:'https://github.com/codeend/api-service'};
const base={workspace_id:id,repository_id:repository.id,repository_state:'active',description:'',due_date:null,assignee_ids:[profile.user.id],label_ids:['label-1'],version:1,archived_at:null,created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z'};
const first={...base,id:'task-1',display_id:'REF-001',task_number:1,title:'First task',status:'todo',priority:'low',position:'1'};
const second={...base,id:'task-2',display_id:'REF-002',task_number:2,title:'Second task',status:'todo',priority:'urgent',position:'2'};

let patches:unknown[];
let taskQueries:string[];
function mount(section:Section='board',role='owner'){
  patches=[];taskQueries=[];
  const page=(items:unknown[])=>Response.json({items,next_cursor:null});
  vi.stubGlobal('fetch',vi.fn(async(path:RequestInfo|URL,options?:RequestInit)=>{
    const [url,query]=String(path).replace('/api/v1/','').split('?');
    if(options?.method==='PATCH'&&url==='tasks/task-1'){const body=JSON.parse(String(options.body));patches.push(body);return Response.json({...first,...body,version:2});}
    if(url===`workspaces/${id}`)return Response.json({id,name:'CodeEnd Studio',slug:'codeend',task_prefix:'REF',branch_template:'{type}/{task_number}-{slug}',role,created_at:'2026-12-20T00:00:00Z'});
    if(url===`workspaces/${id}/repositories`)return page([repository]);
    if(url===`workspaces/${id}/members`)return page([{workspace_id:id,role:'owner',user:profile.user,joined_at:'2026-12-20T00:00:00Z'}]);
    if(url===`workspaces/${id}/labels`)return page([{id:'label-1',workspace_id:id,name:'Feature',color:'#b6c5ee'}]);
    if(url===`workspaces/${id}/tasks`){taskQueries.push(query??'');return page([first,second]);}
    return page([]);
  }));
  const client=new QueryClient({defaultOptions:{queries:{retry:false},mutations:{retry:false}}});
  return render(<QueryClientProvider client={client}><WorkspaceHub initialProfile={profile} id={id} section={section}/></QueryClientProvider>);
}
beforeEach(()=>{
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.setAttribute('open','');}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.removeAttribute('open');}});
});
afterEach(()=>{cleanup();vi.unstubAllGlobals();Reflect.deleteProperty(HTMLDialogElement.prototype,'showModal');Reflect.deleteProperty(HTMLDialogElement.prototype,'close');});

it('groups navigation, marks the current page and collapses the sidebar',async()=>{
  mount();
  const nav=await screen.findByRole('navigation',{name:'Workspace'});
  expect(within(nav).getAllByRole('link').map(link=>link.textContent)).toEqual(['My tasks','Project board','Activity','Repositories','Members']);
  expect(within(nav).getByRole('link',{name:'Project board'}).getAttribute('aria-current')).toBe('page');
  expect(screen.getByRole('heading',{level:1,name:'Project board'})).toBeTruthy();
  const toggle=screen.getByRole('button',{name:'Toggle sidebar'});
  expect(toggle.getAttribute('aria-expanded')).toBe('true');
  fireEvent.click(toggle);
  expect(toggle.getAttribute('aria-expanded')).toBe('false');
  expect(screen.queryByRole('navigation',{name:'Workspace'})).toBeNull();
});

it('opens the navigation in a dialog on narrow screens',async()=>{
  mount();
  await screen.findByRole('navigation',{name:'Workspace'});
  fireEvent.click(screen.getByRole('button',{name:'Open menu'}));
  const dialog=screen.getByRole('dialog',{name:'Menu'});
  expect(within(dialog).getByRole('link',{name:'Members'})).toBeTruthy();
  fireEvent.click(within(dialog).getByRole('button',{name:'Close menu'}));
  expect(screen.queryByRole('dialog')).toBeNull();
});

it('focuses the task search with the shortcut except while a dialog is open',async()=>{
  mount();
  const search=screen.getByRole('searchbox',{name:'Search tasks'});
  await screen.findByText('First task');
  fireEvent.keyDown(document,{key:'k',ctrlKey:true});
  expect(document.activeElement).toBe(search);
  search.blur();
  fireEvent.click(screen.getByRole('button',{name:'New task'}));
  fireEvent.keyDown(document,{key:'k',ctrlKey:true});
  expect(document.activeElement).not.toBe(search);
});

it('shows task search and repository context only with tasks',async()=>{
  mount('activity');
  await screen.findByRole('navigation',{name:'Workspace'});
  expect(screen.queryByRole('searchbox')).toBeNull();
  expect(screen.queryByRole('combobox',{name:'Repository'})).toBeNull();
});

it('filters by the repository chosen in the top bar and sorts the cards',async()=>{
  mount();
  await screen.findByText('First task');
  await screen.findByRole('option',{name:'codeend/api-service'});
  fireEvent.change(screen.getByRole('combobox',{name:'Repository'}),{target:{value:repository.id}});
  await waitFor(()=>expect(taskQueries.at(-1)).toContain(`repository_id=${repository.id}`));
  const titles=()=>screen.getAllByRole('button',{name:/^Open REF-/}).map(button=>button.textContent);
  await waitFor(()=>expect(titles()).toEqual(['First task','Second task']));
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

it('keeps the detail panel read-only for viewers',async()=>{
  mount('board','viewer');
  fireEvent.click(await screen.findByRole('button',{name:'Open REF-001 First task'}));
  const detail=screen.getByRole('complementary',{name:'Details of REF-001'});
  expect(within(detail).queryByRole('combobox')).toBeNull();
  expect(within(detail).getAllByRole('button').map(button=>button.textContent)).toEqual(['Close']);
});
