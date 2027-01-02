// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { Toaster,toast } from '@/components/toast';
import { LocaleProvider } from '@/lib/i18n/provider';
import { ActivityItem } from '../activity/activity-feed';
import type { Activity,Profile,Workspace } from '../auth/api';
import { noFilters,type TaskFilters } from './task-filters';
import type { Task } from './task-model';
import { TasksPanel } from './tasks-panel';

vi.mock('next/navigation',()=>({useRouter:()=>({refresh:vi.fn()})}));

const repo={id:'repo',workspace_id:'workspace',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active'};
const active={id:'active',display_id:'REF-009',title:'Active',description:'',status:'todo',priority:'medium',task_type:'fix',repository_id:'repo',repository_state:'active',assignee_ids:[],due_date:null,position:'1',version:1,archived_at:null,merge_checks:null} as unknown as Task;
const stored=(id:string,number:number,more:Partial<Task>={})=>({...active,id,display_id:`REF-00${number}`,title:`Stored ${id}`,position:'1',version:4,archived_at:'2026-12-20T12:00:00Z',...more}) as Task;

let listGate:Promise<void>|undefined;
let archived:Task[],incomplete:boolean,narrow:boolean;
let answer:(id:string)=>Response|Promise<Response>;
let answerDelete:(id:string)=>Response|Promise<Response>;
const calls=(match:RegExp,method='GET')=>vi.mocked(fetch).mock.calls.filter(([url,options])=>match.test(String(url))&&(options?.method??'GET')===method);
const lists=()=>calls(/workspaces\/workspace\/tasks\?/).map(([url])=>new URL(String(url),'http://x').searchParams);
const restores=()=>calls(/\/restore$/,'POST');
const deletions=()=>calls(/\/delete$/,'POST');

beforeEach(()=>{
  archived=[stored('a',3,{status:'done'}),stored('b',1),stored('c',2,{status:'in_progress'})];incomplete=false;narrow=false;listGate=undefined;
  answer=id=>{const task=archived.find(item=>item.id===id)!;archived=archived.filter(item=>item.id!==id);return Response.json({...task,archived_at:null,version:task.version+1});};
  answerDelete=id=>{archived=archived.filter(item=>item.id!==id);return new Response(null,{status:204});};
  vi.stubGlobal('matchMedia',()=>({matches:narrow,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.open=true;}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.open=false;}});
  vi.stubGlobal('fetch',vi.fn(async(input:RequestInfo|URL,options?:RequestInit)=>{
    const url=new URL(String(input),'http://x'),restored=/tasks\/(\w+)\/restore$/.exec(url.pathname);
    if(restored&&options?.method==='POST')return await answer(restored[1]);
    const removed=/tasks\/(\w+)\/delete$/.exec(url.pathname);
    if(removed&&options?.method==='POST')return await answerDelete(removed[1]);
    if(url.pathname.endsWith('/workspace/tasks'))await listGate;
    if(url.pathname.endsWith('/workspace/tasks'))return Response.json({items:url.searchParams.get('archived')==='true'?archived:[active],next_cursor:null,incomplete});
    return Response.json({items:url.pathname.endsWith('/repositories')?[repo]:[],next_cursor:null});
  }));
});
afterEach(()=>{cleanup();toast.clear();vi.unstubAllGlobals();});

type Options={mine?:boolean;role?:Workspace['role'];filters?:Partial<TaskFilters>;linked?:Task;locale?:'en'|'th'};
function show({mine=false,role='member',filters,linked,locale='en'}:Options={}){
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<LocaleProvider initial={locale}><QueryClientProvider client={client}><TasksPanel workspaceId="workspace" role={role} profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()} mine={mine} filters={{...noFilters,...filters}} onFilter={vi.fn()} repository="repo" onRepositoryChange={vi.fn()} initialTask={linked?.id} linkedTask={linked}/><Toaster/></QueryClientProvider></LocaleProvider>);
}
const press=(name:string|RegExp)=>fireEvent.click(screen.getByRole('button',{name}));
const opener=(id:string)=>screen.getByRole('button',{name:new RegExp(`^Open ${id}`)});
// The button keeps the focus while it waits, so it is not disabled natively.
const waiting=(id:string)=>screen.getAllByRole('button',{name:`Restore ${id}`})[0].getAttribute('aria-disabled')==='true';
const details=()=>screen.queryByRole(narrow?'dialog':'complementary',{name:narrow?'Task details':/^Details of/});
async function openArchive(options?:Options){
  show(options);
  press('Archived');
  await screen.findByRole('button',{name:/^Open REF-003/});
}

it('offers the archive on the board and requests it with the current filters',async()=>{
  show({filters:{q:'login',priority:'high'}});
  await screen.findByRole('button',{name:/^Open REF-009/});
  expect(screen.getByRole('button',{name:'Archived'}).getAttribute('aria-pressed')).toBe('false');
  expect(lists().at(-1)!.has('archived')).toBe(false);
  press('Archived');
  await screen.findByRole('button',{name:/^Open REF-003/});
  expect(screen.getByRole('button',{name:'Archived'}).getAttribute('aria-pressed')).toBe('true');
  expect(Object.fromEntries(lists().at(-1)!)).toMatchObject({archived:'true',q:'login',priority:'high'});
  expect(screen.queryByRole('button',{name:/^Open REF-009/})).toBeNull();
  press('Board');
  await screen.findByRole('button',{name:/^Open REF-009/});
  expect(screen.queryByRole('button',{name:/^Open REF-003/})).toBeNull();
});

it('shows the archived tasks of the user in My Tasks, also the completed ones',async()=>{
  show({mine:true});
  await screen.findByRole('button',{name:/^Open REF-009/});
  expect(screen.queryByRole('button',{name:'Board'})).toBeNull();
  expect(screen.getByRole('button',{name:'List'}).getAttribute('aria-pressed')).toBe('true');
  press('Archived');
  await screen.findByRole('button',{name:/^Open REF-003/});
  expect(within(opener('REF-003').closest('li')!).getByText('Completed')).toBeTruthy();
  expect(Object.fromEntries(lists().at(-1)!)).toMatchObject({archived:'true',assigned_to_me:'true'});
  press('Restore REF-003');
  expect(await screen.findByText('REF-003 has been restored to Completed')).toBeTruthy();
  press('List');
  await screen.findByRole('button',{name:/^Open REF-009/});
});

it.each([['no message above completed tasks',[stored('a',3,{status:'done'})],null],['the archive message when it is empty',[],'No matching archived tasks. Archived tasks will appear here.']])('shows %s in the archive of My Tasks',async(_,items,message)=>{
  archived=items;
  show({mine:true});
  press('Archived');
  if(message)expect(await screen.findByText(message)).toBeTruthy();
  else{await screen.findByRole('button',{name:/^Open REF-003/});expect(screen.queryByRole('heading',{name:'No tasks found'})).toBeNull();}
});

it('keeps the order of the API and hides the sort control',async()=>{
  await openArchive();
  const rows=screen.getAllByRole('listitem').filter(row=>within(row).queryByRole('button',{name:/^Open/}));
  expect(rows.map(row=>within(row).getByRole('button',{name:/^Open/}).textContent)).toEqual(['Stored a','Stored b','Stored c']);
  expect(within(rows[0]).getByText('Completed')).toBeTruthy();
  expect(within(rows[0]).getByText('Archived Dec 20, 2026').getAttribute('datetime')).toBe('2026-12-20T12:00:00Z');
  expect(screen.queryByRole('combobox',{name:'Sort tasks'})).toBeNull();
  press('List');
  expect(screen.getByRole('combobox',{name:'Sort tasks'})).toBeTruthy();
});

it('closes the details of the other view',async()=>{
  show({linked:active});
  await waitFor(()=>expect(details()).toBeTruthy());
  press('Archived');
  await screen.findByRole('button',{name:/^Open REF-003/});
  expect(details()).toBeNull();
  fireEvent.click(opener('REF-003'));
  expect(details()).toBeTruthy();
  press('Board');
  await screen.findByRole('button',{name:/^Open REF-009/});
  expect(details()).toBeNull();
});

it('opens the archive for a link to an archived task, also beyond the loaded page',async()=>{
  const linked=stored('z',7);
  show({linked});
  await screen.findByRole('button',{name:/^Open REF-003/});
  expect(screen.getByRole('button',{name:'Archived'}).getAttribute('aria-pressed')).toBe('true');
  expect(within(details()!).getByRole('button',{name:'Restore REF-007'})).toBeTruthy();
  press('Board');
  await screen.findByRole('button',{name:/^Open REF-009/});
  expect(details()).toBeNull();
});

it('shows read-only details with the branch history',async()=>{
  await openArchive();
  fireEvent.click(opener('REF-003'));
  const panel=within(details()!);
  expect(panel.getByText('This task is archived and read-only.')).toBeTruthy();
  expect(panel.getByRole('button',{name:'Restore REF-003'})).toBeTruthy();
  for(const name of ['Edit task','Archive','Create branch','Move to another repository'])expect(panel.queryByRole('button',{name})).toBeNull();
  expect(panel.queryByRole('combobox')).toBeNull();
  await waitFor(()=>expect(calls(/tasks\/a\/branches/)).toHaveLength(1));
  expect(calls(/merge-checks/,'POST')).toHaveLength(0);
});

it('offers no restore to a viewer',async()=>{
  await openArchive({role:'viewer'});
  fireEvent.click(opener('REF-003'));
  expect(details()).toBeTruthy();
  expect(screen.queryByRole('button',{name:/^Restore/})).toBeNull();
});

it('explains why a task of an inactive repository cannot be restored',async()=>{
  archived=[stored('a',3,{repository_state:'disconnected'})];
  await openArchive();
  expect(screen.getByText('Repository disconnected')).toBeTruthy();
  fireEvent.click(opener('REF-003'));
  expect(within(details()!).getByText(/Please reconnect its repository to restore the task\./)).toBeTruthy();
  expect(screen.queryByRole('button',{name:/^Restore/})).toBeNull();
  expect(screen.queryByRole('button',{name:'Move to another repository'})).toBeNull();
});

it('restores once and waits for the new list',async()=>{
  let release!:()=>void;
  const reply=answer;
  answer=async id=>{await new Promise<void>(resolve=>{release=resolve;});return reply(id);};
  await openArchive();
  const button=screen.getByRole<HTMLButtonElement>('button',{name:'Restore REF-002'});
  fireEvent.click(button);fireEvent.click(button);
  expect(waiting('REF-002')).toBe(true);expect(button.disabled).toBe(false);
  await waitFor(()=>expect(restores()).toHaveLength(1));
  const [,options]=restores()[0];
  expect(JSON.parse(String(options?.body))).toEqual({version:4});
  expect(new Headers(options?.headers).get('X-CSRF-Token')).toBe('csrf');
  let showList!:()=>void;
  listGate=new Promise(resolve=>{showList=resolve;});
  release();
  expect(await screen.findByText('REF-002 has been restored to In progress')).toBeTruthy();
  expect(waiting('REF-001')).toBe(true);
  press('Restore REF-001');
  showList();
  await waitFor(()=>expect(screen.queryByRole('button',{name:/^Open REF-002/})).toBeNull());
  await waitFor(()=>expect(waiting('REF-001')).toBe(false));
  expect(restores()).toHaveLength(1);
});

it('refreshes the list after a conflict',async()=>{
  answer=id=>{archived=archived.filter(item=>item.id!==id);return Response.json({code:'version_conflict',message:'Task changed. Refresh and try again'},{status:409});};
  await openArchive();
  press('Restore REF-003');
  expect(await screen.findByText('The task has changed. Please review the updated list before restoring it.')).toBeTruthy();
  await waitFor(()=>expect(screen.queryByRole('button',{name:/^Open REF-003/})).toBeNull());
  expect(screen.queryByRole('alert')).toBeNull();
});

it.each([
  [409,'repository_unavailable','Repository is not active. Reconnect it to restore the task'],
  [500,'internal','An error occurred. Please try again.'],
])('shows a %i %s near the list and keeps the task',async(status,code,message)=>{
  answer=()=>Response.json({code,message},{status});
  await openArchive();
  const button=screen.getByRole('button',{name:'Restore REF-003'});button.focus();fireEvent.click(button);
  expect((await screen.findByRole('alert')).textContent).toContain(message);
  await waitFor(()=>expect(waiting('REF-003')).toBe(false));
  expect(document.activeElement).toBe(button);
  press('Board');
  await screen.findByRole('button',{name:/^Open REF-009/});
  expect(screen.queryByRole('alert')).toBeNull();
});

it.each([['the next row','REF-001','REF-002'],['the previous row for the last one','REF-002','REF-001']])('moves the focus to %s',async(_,id,next)=>{
  await openArchive();
  const button=screen.getByRole('button',{name:`Restore ${id}`});button.focus();fireEvent.click(button);
  await waitFor(()=>expect(document.activeElement).toBe(opener(next)));
  await waitFor(()=>expect(screen.queryByRole('button',{name:new RegExp(`^Open ${id}`)})).toBeNull());
  expect(document.activeElement).toBe(opener(next));
});

it.each([['wide',false],['narrow',true]])('moves the focus after a restore from the details on a %s screen',async(_,small)=>{
  narrow=small;
  await openArchive();
  fireEvent.click(opener('REF-003'));
  const button=within(details()!).getByRole('button',{name:'Restore REF-003'});button.focus();fireEvent.click(button);
  await waitFor(()=>expect(document.activeElement).toBe(opener('REF-001')));
  expect(details()).toBeNull();
});

it('moves the focus to the heading and explains the empty archive after the last restore',async()=>{
  archived=[stored('a',3)];
  await openArchive();
  const button=screen.getByRole('button',{name:'Restore REF-003'});button.focus();fireEvent.click(button);
  expect(await screen.findByText('No matching archived tasks. Archived tasks will appear here.')).toBeTruthy();
  await waitFor(()=>expect(document.activeElement).toBe(screen.getByRole('heading',{level:1})));
});

it.each([['full view',false],['narrow details',true]])('shows a failure in the %s and keeps the focus',async(_,small)=>{
  narrow=small;
  answer=()=>Response.json({code:'internal',message:'An error occurred. Please try again.'},{status:500});
  await openArchive();
  fireEvent.click(opener('REF-003'));
  if(!small)press('Open full view');
  const scope=small?within(details()!):screen;
  const button=scope.getByRole('button',{name:'Restore REF-003'});button.focus();fireEvent.click(button);
  expect((await scope.findByRole('alert')).textContent).toContain('An error occurred');
  await waitFor(()=>expect(button.getAttribute('aria-disabled')).not.toBe('true'));
  expect(document.activeElement).toBe(button);
});

it.each([['fails',true],['succeeds',false]])('reports a restore that %s after the user went back to the board',async(_,fails)=>{
  let release!:()=>void;
  const reply=answer;
  answer=async id=>{await new Promise<void>(resolve=>{release=resolve;});return fails?Response.json({code:'internal',message:'An error occurred. Please try again.'},{status:500}):reply(id);};
  await openArchive();
  press('Restore REF-003');
  await waitFor(()=>expect(restores()).toHaveLength(1));
  press('Board');
  await screen.findByRole('button',{name:/^Open REF-009/});
  (document.activeElement as HTMLElement).blur();
  const before=lists().length;
  release();
  expect(await screen.findByText(fails?'An error occurred. Please try again.':'REF-003 has been restored to Completed')).toBeTruthy();
  if(!fails)await waitFor(()=>expect(lists().length).toBeGreaterThan(before));
  await new Promise(resolve=>setTimeout(resolve,50));
  expect(document.activeElement).toBe(document.body);
});

it('leaves the focus where the user moved it meanwhile',async()=>{
  let release!:()=>void;
  const reply=answer;
  answer=async id=>{await new Promise<void>(resolve=>{release=resolve;});return reply(id);};
  await openArchive();
  press('Restore REF-003');
  await waitFor(()=>expect(restores()).toHaveLength(1));
  const filter=screen.getByRole('button',{name:'Filter'});filter.focus();
  release();
  await waitFor(()=>expect(screen.queryByRole('button',{name:/^Open REF-003/})).toBeNull());
  await waitFor(()=>expect(waiting('REF-001')).toBe(false));
  expect(document.activeElement).toBe(filter);
});

it.each([['another archived task','REF-001',false],['a task on the board','REF-009',true]])('keeps the details of %s that the user opens meanwhile',async(_,id,board)=>{
  let release!:()=>void;
  const reply=answer;
  answer=async restored=>{await new Promise<void>(resolve=>{release=resolve;});return reply(restored);};
  await openArchive();
  fireEvent.click(opener('REF-003'));
  fireEvent.click(within(details()!).getByRole('button',{name:'Restore REF-003'}));
  await waitFor(()=>expect(restores()).toHaveLength(1));
  if(board)press('Board');
  fireEvent.click(await screen.findByRole('button',{name:new RegExp(`^Open ${id}`)}));
  release();
  expect(await screen.findByText('REF-003 has been restored to Completed')).toBeTruthy();
  expect(screen.getByRole('complementary',{name:`Details of ${id}`})).toBeTruthy();
});

it('shows when some repositories could not be checked',async()=>{
  incomplete=true;
  await openArchive();
  expect(screen.getByText(/Some repositories could not be verified/)).toBeTruthy();
});

it('shows the archive and its activity in Thai',async()=>{
  show({locale:'th'});
  press('คลังงาน');
  fireEvent.click(await screen.findByRole('button',{name:'กู้คืน REF-003'}));
  expect(await screen.findByText('กู้คืน REF-003 แล้ว สถานะปัจจุบัน: เสร็จสิ้น')).toBeTruthy();
  cleanup();
  const item={id:'1',action:'task.restored',resource_type:'task',outcome:'success',metadata:{},actor_id:'x',created_at:'2026-12-20T12:00:00Z'} as unknown as Activity;
  render(<LocaleProvider initial="th"><ActivityItem item={item} members={[]}/></LocaleProvider>);
  expect(screen.getByText('กู้คืนงานจากคลัง')).toBeTruthy();
});

const confirmation=()=>within(screen.getByRole('dialog',{name:'Delete task permanently'}));

it.each(['owner','admin'] as const)('deletes a task for an %s only after a confirmation',async role=>{
  await openArchive({role});
  press('Delete REF-003 permanently');
  expect(confirmation().getByText(/REF-003.*cannot be undone/)).toBeTruthy();
  fireEvent.click(confirmation().getByRole('button',{name:'Cancel'}));
  expect(screen.queryByRole('dialog')).toBeNull();expect(deletions()).toHaveLength(0);
  const button=screen.getByRole('button',{name:'Delete REF-003 permanently'});button.focus();fireEvent.click(button);
  fireEvent.click(confirmation().getByRole('button',{name:'Delete permanently'}));
  expect(await screen.findByText('REF-003 has been permanently deleted')).toBeTruthy();
  expect(deletions()).toHaveLength(1);
  const [url,options]=deletions()[0];
  expect(String(url)).toMatch(/tasks\/a\/delete$/);
  expect(JSON.parse(String(options?.body))).toEqual({version:4});
  expect(new Headers(options?.headers).get('X-CSRF-Token')).toBe('csrf');
  await waitFor(()=>expect(document.activeElement).toBe(opener('REF-001')));
  await waitFor(()=>expect(screen.queryByRole('button',{name:/^Open REF-003/})).toBeNull());
});

it.each(['member','viewer'] as const)('offers no deletion to a %s',async role=>{
  await openArchive({role});
  fireEvent.click(opener('REF-003'));
  expect(details()).toBeTruthy();
  expect(screen.queryByRole('button',{name:/^Delete/})).toBeNull();
});

it('offers no deletion for active tasks or an inactive repository',async()=>{
  archived=[stored('a',3,{repository_state:'disconnected'})];
  show({role:'owner'});
  fireEvent.click(await screen.findByRole('button',{name:/^Open REF-009/}));
  expect(screen.queryByRole('button',{name:/^Delete/})).toBeNull();
  press('Archived');
  fireEvent.click(await screen.findByRole('button',{name:/^Open REF-003/}));
  expect(screen.queryByRole('button',{name:/^Delete/})).toBeNull();
});

it.each([['wide',false],['narrow',true]])('deletes from the details on a %s screen in My Tasks',async(_,small)=>{
  narrow=small;
  await openArchive({role:'owner',mine:true});
  fireEvent.click(opener('REF-003'));
  fireEvent.click(within(details()!).getByRole('button',{name:'Delete REF-003 permanently'}));
  fireEvent.click(confirmation().getByRole('button',{name:'Delete permanently'}));
  await waitFor(()=>expect(screen.queryByRole('button',{name:/^Open REF-003/})).toBeNull());
  expect(details()).toBeNull();
  await waitFor(()=>expect(document.activeElement).toBe(opener('REF-001')));
});

it.each([[409,'version_conflict'],[404,'not_found']])('refreshes the list when the task changed first (%i)',async(status,code)=>{
  answerDelete=id=>{archived=archived.filter(item=>item.id!==id);return Response.json({code,message:'x'},{status});};
  await openArchive({role:'owner'});
  press('Delete REF-003 permanently');
  fireEvent.click(confirmation().getByRole('button',{name:'Delete permanently'}));
  expect(await screen.findByText('The task has changed. Please review the updated list before deleting it.')).toBeTruthy();
  expect(screen.queryByRole('dialog')).toBeNull();
  await waitFor(()=>expect(screen.queryByRole('button',{name:/^Open REF-003/})).toBeNull());
});

it('keeps the confirmation open with the error when a deletion fails',async()=>{
  answerDelete=()=>Response.json({code:'internal',message:'An error occurred. Please try again.'},{status:500});
  await openArchive({role:'owner'});
  press('Delete REF-003 permanently');
  fireEvent.click(confirmation().getByRole('button',{name:'Delete permanently'}));
  expect((await confirmation().findByRole('alert')).textContent).toContain('An error occurred');
  fireEvent.click(confirmation().getByRole('button',{name:'Cancel'}));
  expect(opener('REF-003')).toBeTruthy();
  press('Delete REF-001 permanently');
  expect(confirmation().queryByRole('alert')).toBeNull();
});

it('names a deletion in Activity and in the archive in Thai',async()=>{
  show({role:'owner',locale:'th'});
  press('คลังงาน');
  fireEvent.click(await screen.findByRole('button',{name:'ลบ REF-003 ถาวร'}));
  expect(screen.getByRole('dialog',{name:'ลบงานถาวร'}).textContent).toContain('ไม่สามารถกู้คืนได้');
  cleanup();
  const item={id:'1',action:'task.deleted',resource_type:'task',outcome:'success',metadata:{},actor_id:'x',created_at:'2026-12-20T12:00:00Z'} as unknown as Activity;
  render(<LocaleProvider initial="th"><ActivityItem item={item} members={[]}/></LocaleProvider>);
  expect(screen.getByText('ลบงานถาวร')).toBeTruthy();
});
