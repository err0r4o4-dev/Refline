// @vitest-environment jsdom
import { QueryClient,QueryClientProvider,useQuery } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { useState } from 'react';
import { afterEach,beforeEach,describe,expect,it,vi } from 'vitest';
import { queryDefaults } from '@/lib/rate-limit';
import type { Profile } from '../auth/api';
import { TasksPanel } from './tasks-panel';
import { noFilters } from './task-filters';
import type { Task } from './task-model';

const task={id:'task',display_id:'REF-001',title:'Test-1',description:'',status:'todo',priority:'medium',task_type:'test',repository_id:'repo',repository_state:'active',assignee_ids:[],due_date:null,position:'1',version:1} as unknown as Task;

beforeEach(()=>{
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  vi.stubGlobal('fetch',vi.fn(async(url:RequestInfo|URL)=>Response.json({items:/workspaces\/workspace\/tasks\?/.test(String(url))?[task]:[],next_cursor:null})));
});
afterEach(()=>{cleanup();vi.restoreAllMocks();vi.unstubAllGlobals();vi.useRealTimers();});

async function open(mine:boolean){
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<QueryClientProvider client={client}><TasksPanel workspaceId="workspace" role="owner" profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()} mine={mine} filters={noFilters} onFilter={vi.fn()} repository="" onRepositoryChange={vi.fn()}/></QueryClientProvider>);
  return (await screen.findByRole('button',{name:'Open REF-001 Test-1'})).closest<HTMLElement>('.task-card')!;
}
it('asks for a branch name again with the new token after the session rotated',async()=>{
  const tokens:(string|null)[]=[];
  const listing=vi.mocked(fetch).getMockImplementation()!;
  const repo={id:'repo',workspace_id:'workspace',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active'};
  vi.mocked(fetch).mockImplementation(async(url,options)=>{
    const path=String(url);
    if(path.endsWith('/me'))return Response.json({user:{id:'user'},csrf_token:'rotated'});
    if(path.endsWith('/workspaces/workspace/repositories'))return Response.json({items:[repo],next_cursor:null});
    if(path.endsWith('/branch-rules'))return Response.json({code:'service_unavailable',message:'Service unavailable'},{status:503});
    if(path.includes('/remote-branches'))return Response.json({items:[{name:'main',sha:'abc',protected:false}],next_cursor:null});
    if(path.endsWith('/branch-suggestions')){
      const token=new Headers(options?.headers).get('X-CSRF-Token');tokens.push(token);
      return token==='rotated'?Response.json({id:'suggestion',repository_id:'repo',base_branch:'main',branch_name:'test/new-name'}):Response.json({code:'forbidden',message:'Permission denied'},{status:403});
    }
    return listing(url,options);
  });
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.setAttribute('open','');}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.removeAttribute('open');}});
  fireEvent.click(await open(true));
  fireEvent.click(await screen.findByRole('button',{name:'Create branch'}));
  const generate=await screen.findByRole<HTMLButtonElement>('button',{name:'Generate name'});
  await waitFor(()=>expect(generate.disabled).toBe(false));
  fireEvent.click(generate);
  await waitFor(()=>expect(tokens).toEqual(['csrf','rotated']));
  expect(await screen.findByDisplayValue('test/new-name')).toBeTruthy();
});

const detail=()=>screen.queryByRole('complementary',{name:/REF-001/});

it.each([['list row',true],['board card',false]])('opens the details from anywhere on a %s',async(_,mine)=>{
  const card=await open(mine);
  expect(detail()).toBeNull();
  fireEvent.click(card.querySelector('.priority')!);
  expect(detail()).toBeTruthy();
});

it.each([['list row',true],['board card',false]])('keeps the details closed when the status control of a %s is used',async(_,mine)=>{
  await open(mine);
  fireEvent.click(screen.getByRole('combobox',{name:'Status of REF-001'}));
  expect(detail()).toBeNull();
});

it('keeps the details closed when the click ends a text selection',async()=>{
  const card=await open(true);
  vi.spyOn(window,'getSelection').mockReturnValue({isCollapsed:false} as Selection);
  fireEvent.click(card);
  expect(detail()).toBeNull();
});

describe('order',()=>{
  const older={...task,id:'019b0000-0000-7000-8000-000000000000',position:'1024'} as Task;
  const newer={...task,id:'019c0000-0000-7000-8000-000000000000',display_id:'REF-002',title:'Test-2',position:'2048'} as Task;
  const titles=()=>screen.getAllByRole('button',{name:/^Open REF/}).map(button=>button.textContent);
  const sort=()=>screen.getByRole<HTMLSelectElement>('combobox',{name:'Sort tasks'});
  const changes=()=>vi.mocked(fetch).mock.calls.filter(([,options])=>options?.method==='PATCH').map(([,options])=>JSON.parse(String(options?.body)));
  const dropNewerOnOlder=()=>{
    const card=(name:string)=>screen.getByRole('button',{name}).closest('.task-card')!;
    fireEvent.dragStart(card('Open REF-002 Test-2'),{dataTransfer:{setData:vi.fn()}});
    fireEvent.drop(card('Open REF-001 Test-1'));
  };
  beforeEach(()=>{
    vi.mocked(fetch).mockImplementation(async(url,options)=>options?.method==='PATCH'?Response.json({...newer,version:2}):Response.json({items:/workspaces\/workspace\/tasks\?/.test(String(url))?[older,newer]:[],next_cursor:null}));
  });

  it('shows the newest task first on the board and in its list',async()=>{
    await open(false);
    expect(sort().value).toBe('newest');
    expect(titles()).toEqual(['Test-2','Test-1']);
    fireEvent.click(screen.getByRole('button',{name:'List'}));
    expect(titles()).toEqual(['Test-2','Test-1']);
  });

  it('keeps My Tasks sorted by due date',async()=>{
    await open(true);
    expect(sort().value).toBe('due_date');
  });

  it('changes the position of a card within its column only in board order',async()=>{
    await open(false);
    dropNewerOnOlder();
    // A request starts after the event, so wait before deciding that none was sent.
    await act(async()=>{await new Promise(done=>setTimeout(done,20));});
    expect(changes()).toEqual([]);
    fireEvent.change(sort(),{target:{value:'position'}});
    expect(titles()).toEqual(['Test-1','Test-2']);
    dropNewerOnOlder();
    await waitFor(()=>expect(changes()).toEqual([{version:1,status:'todo',before_task_id:older.id}]));
  });
});

describe('branch line',()=>{
  const pull=(number:number,state:'open'|'closed'|'merged')=>({number,state,head_sha:'sha',html_url:`https://github.com/acme/api/pull/${number}`,merged_at:null,merged_by:null});
  const branch=(id:string,change:object={})=>({id,workspace_id:'workspace',task_id:'task',repository_id:'repo',branch_name:'fix/001-login',base_branch:'main',status:'created',pull_request:null,deleted_at:null,created_at:'2026-12-20T00:00:00Z',...change});
  const branchRequests=()=>vi.mocked(fetch).mock.calls.filter(([url])=>String(url).includes('/branches')).map(([url])=>String(url));
  const answer=(branches:()=>Response,tasks:Task[]=[task])=>vi.mocked(fetch).mockImplementation(async url=>{
    if(String(url).includes('/workspaces/workspace/branches'))return branches();
    return Response.json({items:/workspaces\/workspace\/tasks\?/.test(String(url))?tasks:[],next_cursor:null});
  });
  const list=(items:object[],next_cursor:string|null=null)=>()=>Response.json({items,next_cursor});
  const line=(card:HTMLElement)=>waitFor(()=>{const found=card.querySelector<HTMLElement>('.task-branch');expect(found).toBeTruthy();return within(found!);});
  const newest=branch('b2',{pull_request:pull(7,'open'),created_at:'2026-12-21T00:00:00Z'}),older=branch('b1',{branch_name:'fix/001-old'});

  it.each([['board card',false],['list row',true]])('shows the newest branch of a task with the state of its pull request on a %s',async(_,mine)=>{
    answer(list([newest,older,branch('b0',{task_id:'other'})]));
    const card=await open(mine),shown=await line(card);
    expect(shown.getByText('fix/001-login')).toBeTruthy();
    expect(shown.getByText('PR #7 open')).toBeTruthy();
    expect(shown.getByText('+1').getAttribute('aria-hidden')).toBe('true');
    expect(shown.getByText('1 more branch')).toBeTruthy();
    expect(card.querySelector('.task-branch svg')?.getAttribute('aria-hidden')).toBe('true');
  });

  it('shows no branch line and no error when the branch list fails',async()=>{
    answer(()=>Response.json({code:'failed',message:'GitHub failed'},{status:502}));
    const card=await open(false);
    await act(async()=>{await new Promise(done=>setTimeout(done,20));});
    expect(branchRequests()).toHaveLength(1);
    expect(card.querySelector('.task-branch')).toBeNull();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('shows no branch line and no count for what an incomplete list may miss',async()=>{
    const other={...task,id:'other',display_id:'REF-002',title:'Test-2'} as Task;
    answer(list([newest,older],'more'),[task,other]);
    const card=await open(false),shown=await line(card);
    expect(shown.getByText('fix/001-login')).toBeTruthy();
    expect(shown.queryByText('+1')).toBeNull();
    expect(screen.getByRole('button',{name:'Open REF-002 Test-2'}).closest('.task-card')!.querySelector('.task-branch')).toBeNull();
  });

  it('marks CI only on the newest merged branch',async()=>{
    const failing={...task,status:'merged',merge_checks:'failed'} as Task;
    // The newest merged branch is deleted, so the line shows an older one, which these checks do not describe.
    answer(list([branch('b2',{branch_name:'fix/001-new',pull_request:pull(8,'merged'),deleted_at:'2026-12-22T00:00:00Z',created_at:'2026-12-21T00:00:00Z'}),branch('b1',{pull_request:pull(7,'merged')})]),[failing]);
    const shown=await line(await open(false));
    expect(shown.getByText('fix/001-login')).toBeTruthy();
    expect(shown.getByText('Merged')).toBeTruthy();
    cleanup();
    answer(list([branch('b1',{pull_request:pull(7,'merged')})]),[failing]);
    expect((await line(await open(false))).getByText('CI failed')).toBeTruthy();
  });

  it('requests the branches once for the whole board',async()=>{
    answer(list([newest]),[task,{...task,id:'two',display_id:'REF-002',title:'Test-2'} as Task,{...task,id:'three',display_id:'REF-003',title:'Test-3'} as Task]);
    await line(await open(false));
    expect(branchRequests()).toEqual([expect.stringMatching(/\/workspaces\/workspace\/branches\?limit=100$/)]);
  });

  it('keeps CI and Move to Done on a merged card',async()=>{
    answer(list([branch('b1',{pull_request:pull(7,'merged')})]),[{...task,status:'merged',merge_checks:'passed'} as Task]);
    const card=await open(false);
    await line(card);
    expect(within(card).getByText('CI passed')).toBeTruthy();
    expect(within(card).getByRole('button',{name:'Move to Completed'})).toBeTruthy();
  });

  it('does not request the branches for the Archived view',async()=>{
    answer(list([newest]));
    const card=await open(false);
    await line(card);
    fireEvent.click(screen.getByRole('button',{name:'Archived'}));
    await waitFor(()=>expect(document.querySelector('.archived-row')).toBeTruthy());
    expect(document.querySelector('.archived-row .task-branch')).toBeNull();
    expect(branchRequests()).toHaveLength(1);
  });
});

describe('list groups',()=>{
  const item=(number:number,change:object)=>({...task,id:`019${number}0000-0000-7000-8000-000000000000`,display_id:`REF-00${number}`,title:`Test-${number}`,...change}) as Task;
  it('groups the list by status and keeps the chosen order inside each group',async()=>{
    const tasks=[item(1,{priority:'low'}),item(2,{status:'done'}),item(3,{priority:'urgent'}),item(4,{priority:'high'})];
    vi.mocked(fetch).mockImplementation(async url=>Response.json({items:/workspaces\/workspace\/tasks\?/.test(String(url))?tasks:[],next_cursor:null}));
    await open(false);
    fireEvent.click(screen.getByRole('button',{name:'List'}));
    const titles=(name:string)=>within(screen.getByRole('region',{name})).getAllByRole('button',{name:/^Open REF/}).map(button=>button.textContent);
    expect(titles('To do')).toEqual(['Test-4','Test-3','Test-1']);
    expect(titles('Completed')).toEqual(['Test-2']);
    expect(screen.queryByRole('region',{name:'In progress'})).toBeNull();
    fireEvent.change(screen.getByRole('combobox',{name:'Sort tasks'}),{target:{value:'priority'}});
    expect(titles('To do')).toEqual(['Test-3','Test-4','Test-1']);
  });
});

describe('refresh',()=>{
  type Answer={status?:number;body?:unknown};
  const page=(items:Task[],next_cursor:string|null=null,incomplete=false):Answer=>({body:{items,next_cursor,incomplete}});
  const failure=(status:number,message:string):Answer=>({status,body:{code:'failed',message}});
  // A plain object, because reading the body of a real Response does not follow the fake clock.
  const respond=({status=200,body}:Answer)=>({ok:status<400,status,headers:new Headers({'content-type':'application/json'}),json:async()=>body}) as Response;
  const later=()=>{let resolve!:(answer:Answer)=>void;const promise=new Promise<Answer>(done=>{resolve=done;});return {promise,resolve};};
  const other={...task,id:'other',display_id:'REF-002',title:'Test-2',position:'2'} as Task;
  const repo={id:'repo',workspace_id:'workspace',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active'};
  const nextRepo={...repo,id:'next',repo_name:'web'};
  let narrow:boolean;
  let list:(url:string)=>Answer|Promise<Answer>;
  let change:()=>Answer|Promise<Answer>;
  let visibility:DocumentVisibilityState;

  beforeEach(()=>{
    vi.useFakeTimers();
    visibility='visible';narrow=false;
    vi.stubGlobal('matchMedia',()=>({matches:narrow,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
    vi.spyOn(document,'visibilityState','get').mockImplementation(()=>visibility);
    Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.open=true;}});
    Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.open=false;}});
    list=()=>page([task]);
    change=()=>({body:{...task,version:2}});
    vi.mocked(fetch).mockImplementation(async(url,options)=>{
      if(options?.method&&options.method!=='GET')return respond(await change());
      if(String(url).includes('/workspace/tasks?'))return respond(await list(String(url)));
      return respond({body:{items:String(url).endsWith('/workspace/repositories')?[repo,nextRepo]:[],next_cursor:null}});
    });
  });

  // The query client reports a result in a new timer, which the fake clock runs 1 ms later.
  const wait=(ms:number)=>act(async()=>{await vi.advanceTimersByTimeAsync(ms);await vi.advanceTimersByTimeAsync(1);});
  const requests=()=>vi.mocked(fetch).mock.calls.filter(([url,options])=>String(url).includes('/workspace/tasks?')&&(options?.method??'GET')==='GET').length;
  const move=async()=>{fireEvent.pointerMove(window);await wait(0);};
  const show=(state:DocumentVisibilityState)=>act(async()=>{visibility=state;document.dispatchEvent(new Event('visibilitychange',{bubbles:true}));await vi.advanceTimersByTimeAsync(1);});
  const press=async(name:string|RegExp)=>{fireEvent.click(screen.getByRole('button',{name}));await wait(0);};
  const opener=(id='REF-001')=>screen.getByRole('button',{name:new RegExp(`^Open ${id}`)});
  const card=(id='REF-001')=>opener(id).closest<HTMLElement>('.task-card')!;
  const drag=(id?:string)=>fireEvent.dragStart(card(id),{dataTransfer:{setData:vi.fn()}});
  const column=(name:string)=>within(screen.getByRole('region',{name}));
  const status=(name='REF-001')=>screen.getByRole<HTMLSelectElement>('combobox',{name:`Status of ${name}`});

  // Uses the query defaults of the app.
  const newClient=()=>new QueryClient({defaultOptions:{queries:queryDefaults}});
  let select:(repository:string)=>void;
  function Panel({mine,linked}:{mine:boolean;linked?:Task}){
    const [repository,setRepository]=useState('repo');
    select=id=>act(()=>setRepository(id));
    // The hub reads the linked task in the same way.
    const link=useQuery({queryKey:['tasks','user','workspace','linked',linked?.id],queryFn:()=>linked,enabled:!!linked});
    return <TasksPanel workspaceId="workspace" role="owner" profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()} mine={mine} filters={noFilters} onFilter={vi.fn()} repository={repository} onRepositoryChange={setRepository} initialTask={linked?.id} linkedTask={link.data}/>;
  }
  async function start(mine=false,client=newClient(),linked?:Task){
    const before=requests();
    const {unmount}=render(<QueryClientProvider client={client}><Panel mine={mine} linked={linked}/></QueryClientProvider>);
    await wait(0);
    expect(requests()).toBe(before+1);
    return unmount;
  }
  // The last input is 5 s after the first load, so the user is idle at 305 s and the last refresh was at 300 s.
  async function idle(){await wait(5000);await move();await wait(300_000);}

  it.each([['Board',false],['My Tasks',true]])('requests only the tasks and branches of %s again every 30 seconds',async(_,mine)=>{
    await start(mine);
    const before=vi.mocked(fetch).mock.calls.length;
    await wait(29_000);
    expect(requests()).toBe(1);
    list=()=>page([task,other]);
    await wait(1000);
    expect(requests()).toBe(2);
    expect(opener('REF-002')).toBeTruthy();
    await wait(30_000);
    expect(requests()).toBe(3);
    const after=vi.mocked(fetch).mock.calls.slice(before).map(([url])=>String(url));
    expect(after).toHaveLength(4);
    expect(after.filter(url=>url.includes('/branches'))).toHaveLength(2);
  });

  it('waits while the tab is hidden and refreshes an old list once on return',async()=>{
    await start();
    await show('hidden');
    await wait(90_000);
    expect(requests()).toBe(1);
    await show('visible');
    expect(requests()).toBe(2);
    await move();
    expect(requests()).toBe(2);
  });

  it('does not refresh a new list on return to the tab',async()=>{
    await start();
    await show('hidden');
    await wait(9000);
    await show('visible');
    expect(requests()).toBe(1);
  });

  it.each([['Edit task','Edit REF-001','Close dialog'],['Archive','Archive task','Cancel']])('waits while the dialog of %s is open',async(name,title,close)=>{
    await start();
    await press(/^Open REF-001/);await press(name);
    const dialog=within(screen.getByRole('dialog',{name:title}));
    await wait(90_000);
    expect(requests()).toBe(1);
    fireEvent.click(dialog.getByRole('button',{name:close}));
    await wait(0);
    expect(requests()).toBe(2);
    await wait(30_000);
    expect(requests()).toBe(3);
  });

  it('waits while a card is dragged',async()=>{
    await start();
    drag();
    await wait(90_000);
    expect(requests()).toBe(1);
    fireEvent.dragEnd(card());
    await wait(0);
    expect(requests()).toBe(2);
  });

  it('refreshes the branches with the tasks after a drag, also when they never loaded',async()=>{
    const branches=()=>vi.mocked(fetch).mock.calls.filter(([url])=>String(url).includes('/branches')).length;
    await start();
    drag();
    await wait(90_000);
    expect(branches()).toBe(1);
    fireEvent.dragEnd(card());
    await wait(0);
    expect(branches()).toBe(2);
    cleanup();
    const tasksOnly=vi.mocked(fetch).getMockImplementation()!;
    vi.mocked(fetch).mockImplementation(async(url,options)=>String(url).includes('/branches')?respond(failure(502,'GitHub failed')):tasksOnly(url,options));
    await start();
    const before=branches();
    drag();
    await wait(90_000);
    fireEvent.dragEnd(card());
    await wait(0);
    expect(branches()).toBe(before+1);
  });

  it('waits while a change is saved and then shows it at once',async()=>{
    await start();
    const saving=later();change=()=>saving.promise;
    fireEvent.change(status(),{target:{value:'done'}});
    await wait(90_000);
    expect(requests()).toBe(1);
    list=()=>page([{...task,status:'done',version:2}]);
    await act(async()=>{saving.resolve({body:{...task,status:'done',version:2}});await vi.advanceTimersByTimeAsync(1);});
    expect(requests()).toBe(2);
    expect(status().value).toBe('done');
    await wait(30_000);
    expect(requests()).toBe(3);
  });

  it('stops for an idle user and refreshes an old list once on the next input',async()=>{
    await start();
    await idle();
    const before=requests();
    await wait(120_000);
    expect(requests()).toBe(before);
    await move();
    expect(requests()).toBe(before+1);
    await move();
    expect(requests()).toBe(before+1);
    await wait(30_000);
    expect(requests()).toBe(before+2);
  });

  it('joins the refresh of a tab return when the user becomes active',async()=>{
    await start();
    await show('hidden');
    await wait(400_000);
    const answer=later();list=()=>answer.promise;
    await show('visible');
    await move();
    expect(requests()).toBe(2);
  });

  it('does not refresh a new list when the user becomes active',async()=>{
    await start();
    await idle();
    const before=requests();
    await wait(4000);
    await move();
    expect(requests()).toBe(before);
    await wait(30_000);
    expect(requests()).toBe(before+1);
  });

  it('refreshes for a returning user only after the open dialog is closed',async()=>{
    await start();
    await press(/^Open REF-001/);await press('Edit task');
    await wait(400_000);
    await move();
    expect(requests()).toBe(1);
    await press('Close dialog');await wait(0);
    expect(requests()).toBe(2);
  });

  it('does not request several loaded pages again',async()=>{
    list=url=>url.includes('cursor=')?page([other]):page([task],'next');
    await start();
    await press('Load more');
    expect(opener('REF-002')).toBeTruthy();
    expect(requests()).toBe(2);
    await wait(400_000);
    await move();
    await wait(60_000);
    expect(requests()).toBe(2);
  });

  it('still loads more tasks when a drag starts meanwhile',async()=>{
    const more=later();
    list=url=>url.includes('cursor=')?more.promise:page([task],'next');
    await start();
    await press('Load more');
    drag();
    await wait(0);
    await act(async()=>{more.resolve(page([other]));await vi.advanceTimersByTimeAsync(1);});
    expect(opener('REF-002')).toBeTruthy();
  });

  it('keeps the list after a failed refresh and clears the error with the next success',async()=>{
    await start();
    list=()=>failure(500,'Server failed');
    await wait(30_000);
    expect(requests()).toBe(2);
    expect(screen.getByRole('alert').textContent).toContain('Server failed');
    expect(screen.getByRole('button',{name:'Retry'})).toBeTruthy();
    expect(opener()).toBeTruthy();
    list=()=>page([task]);
    await wait(30_000);
    expect(requests()).toBe(3);
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('stops after a 401 response',async()=>{
    await start();
    list=()=>failure(401,'Session ended');
    await wait(30_000);
    expect(requests()).toBe(2);
    expect(screen.getByRole('alert').textContent).toContain('Session ended');
    expect(opener()).toBeTruthy();
    await wait(400_000);
    await move();
    await wait(60_000);
    expect(requests()).toBe(2);
  });

  describe('after a 429 response',()=>{
    // Stays below the idle time, so only the response can stop the timer.
    const waitActive=async(ms:number)=>{for(let left=ms;left>0;left-=60_000){await move();await wait(Math.min(left,60_000));}};
    async function limit(){
      await start();
      list=()=>failure(429,'GitHub is limiting requests');
      await wait(30_000);
      expect(requests()).toBe(2);
    }

    it('keeps the list and waits 5 minutes before the next refresh',async()=>{
      await limit();
      expect(screen.getByRole('alert').textContent).toContain('GitHub is limiting requests');
      expect(opener()).toBeTruthy();
      await waitActive(290_000);
      expect(requests()).toBe(2);
      list=()=>page([task]);
      await waitActive(10_000);
      expect(requests()).toBe(3);
      expect(screen.queryByRole('alert')).toBeNull();
      await wait(30_000);
      expect(requests()).toBe(4);
    });

    it('does not refresh on return to the tab during the wait',async()=>{
      await limit();
      await show('hidden');
      await wait(60_000);
      await show('visible');
      expect(requests()).toBe(2);
      await show('hidden');
      await wait(300_000);
      await show('visible');
      expect(requests()).toBe(3);
    });

    it('does not refresh when a dialog closes during the wait',async()=>{
      await limit();
      await press(/^Open REF-001/);await press('Edit task');
      await wait(60_000);
      await press('Close dialog');await wait(0);
      expect(requests()).toBe(2);
    });

    it('starts the timer again after a successful retry',async()=>{
      await limit();
      list=()=>page([task]);
      await press('Retry');
      expect(requests()).toBe(3);
      await wait(30_000);
      expect(requests()).toBe(4);
    });
  });

  it('removes the tasks after a 404 until a retry succeeds',async()=>{
    const client=newClient();
    await start(false,client,task);
    // This filter leaves a second list in the cache.
    select('next');await wait(0);
    select('repo');await wait(0);
    expect(detail()).toBeTruthy();
    list=()=>failure(404,'Resource not found');
    await wait(30_000);
    const before=requests();
    const gone=()=>{expect(screen.queryByText('Test-1')).toBeNull();expect(detail()).toBeNull();expect(screen.getAllByRole('alert')).toHaveLength(1);};
    gone();
    expect(screen.getByRole('alert').textContent).toContain('Resource not found');
    // Both lists and the linked task.
    expect(client.getQueryCache().findAll({queryKey:['tasks']}).map(({state})=>[state.status,state.data])).toEqual([['error',undefined],['error',undefined],['error',undefined]]);
    await wait(400_000);
    await move();
    expect(requests()).toBe(before);
    list=()=>failure(500,'Server failed');
    await press('Retry');
    gone();
    expect(screen.getByRole('alert').textContent).toContain('Server failed');
    list=()=>page([task]);
    await press('Retry');
    expect(opener()).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(requests()).toBe(before+2);
    await wait(30_000);
    expect(requests()).toBe(before+3);
  });

  it('removes the full view after a 404 and shows the error of the list',async()=>{
    await start();
    await press(/^Open REF-001/);await press('Open full view');
    list=()=>failure(404,'Resource not found');
    await wait(30_000);
    expect(screen.queryByText('Test-1')).toBeNull();
    expect(screen.getByRole('heading',{name:'Project board'})).toBeTruthy();
    expect(screen.getByRole('alert').textContent).toContain('Resource not found');
  });

  it.each([[401,'Session ended','link','Sign in'],[500,'Server failed','button','Retry']])('shows a %i of the list in the full view of a task',async(code,message,role,action)=>{
    await start();
    await press(/^Open REF-001/);await press('Open full view');
    list=()=>failure(code,message);
    await wait(30_000);
    expect(screen.getByRole('heading',{level:1,name:'Test-1'})).toBeTruthy();
    const alert=within(screen.getByRole('alert'));
    expect(alert.getByText(message)).toBeTruthy();
    expect(alert.getByRole(role,{name:action})).toBeTruthy();
  });

  it('does not repeat a first load that failed, because that would show the loading state',async()=>{
    list=()=>failure(500,'Server failed');
    await start();
    const retry=screen.getByRole('button',{name:'Retry'});
    await wait(400_000);
    await move();
    expect(requests()).toBe(1);
    expect(retry.isConnected).toBe(true);
  });

  it('keeps the open task and the focus and shows no loading state',async()=>{
    list=()=>page([task],null,true);
    await start();
    await press(/^Open REF-001/);
    const again=screen.getByRole<HTMLButtonElement>('button',{name:'Try again'});
    const title=opener();title.focus();
    const refresh=later();list=()=>refresh.promise;
    await wait(30_000);
    expect(requests()).toBe(2);
    expect(screen.queryByText('Loading tasks…')).toBeNull();
    expect(again.disabled).toBe(false);
    await act(async()=>{refresh.resolve(page([other,{...task,title:'Renamed',version:2}],null,true));await vi.advanceTimersByTimeAsync(1);});
    expect(within(detail()!).getByRole('heading',{name:'Renamed'})).toBeTruthy();
    expect(opener()).toBe(title);
    expect(document.activeElement).toBe(title);
  });

  it('shows when the user asks for an incomplete list again',async()=>{
    list=()=>page([task],null,true);
    await start();
    const again=screen.getByRole<HTMLButtonElement>('button',{name:'Try again'});
    const answer=later();list=()=>answer.promise;
    await press('Try again');
    expect(again.disabled).toBe(true);
    await act(async()=>{answer.resolve(page([task],null,true));await vi.advanceTimersByTimeAsync(1);});
    expect(again.disabled).toBe(false);
  });

  it('does not let a running refresh replace a change that starts meanwhile',async()=>{
    await start();
    const refresh=later(),saving=later();
    list=()=>refresh.promise;change=()=>saving.promise;
    await wait(30_000);
    expect(requests()).toBe(2);
    fireEvent.change(status(),{target:{value:'done'}});
    await wait(0);
    const saved={...task,status:'done',version:2} as Task;
    list=()=>page([saved]);
    await act(async()=>{saving.resolve({body:saved});await vi.advanceTimersByTimeAsync(1);});
    expect(status().value).toBe('done');
    // The answer of the older request arrives last.
    await act(async()=>{refresh.resolve(page([task]));await vi.advanceTimersByTimeAsync(1);});
    expect(status().value).toBe('done');
    expect(requests()).toBe(3);
  });

  it('does not let a running refresh move a card that is dragged meanwhile',async()=>{
    await start();
    const refresh=later();list=()=>refresh.promise;
    await wait(30_000);
    drag();
    await wait(0);
    await act(async()=>{refresh.resolve(page([{...task,status:'done',version:2}]));await vi.advanceTimersByTimeAsync(1);});
    expect(column('To do').getByRole('button',{name:/^Open REF-001/})).toBeTruthy();
    fireEvent.dragEnd(card());
    list=()=>page([{...task,status:'done',version:2}]);
    await wait(30_000);
    expect(column('Completed').getByRole('button',{name:/^Open REF-001/})).toBeTruthy();
  });

  it('still loads the first list when a dialog opens meanwhile',async()=>{
    const first=later();list=()=>first.promise;
    await start();
    await press('New task');
    await act(async()=>{first.resolve(page([task]));await vi.advanceTimersByTimeAsync(1);});
    expect(opener()).toBeTruthy();
  });

  it('still shows a saved change when a drag starts before its list arrives',async()=>{
    await start();
    await press(/^Open REF-001/);await press('Edit task');
    const saved=later();list=()=>saved.promise;
    fireEvent.change(screen.getByLabelText('Title'),{target:{value:'Mine'}});
    await press('Save changes');
    expect(requests()).toBe(2);
    drag();
    await wait(0);
    await act(async()=>{saved.resolve(page([{...task,title:'Mine',version:2}]));await vi.advanceTimersByTimeAsync(1);});
    expect(opener().textContent).toBe('Mine');
  });

  it('still removes an archived task when a drag starts before its list arrives',async()=>{
    list=()=>page([task,other]);
    await start();
    await press(/^Open REF-001/);await press('Archive');
    const archived=later();list=()=>archived.promise;
    change=()=>({status:204});
    fireEvent.click(within(screen.getByRole('dialog',{name:'Archive task'})).getByRole('button',{name:'Archive'}));
    await wait(0);
    expect(requests()).toBe(2);
    drag('REF-002');
    await wait(0);
    await act(async()=>{archived.resolve(page([other]));await vi.advanceTimersByTimeAsync(1);});
    expect(screen.queryByRole('button',{name:/^Open REF-001/})).toBeNull();
  });
  it('refreshes after a pause when pauses shorter than 30 seconds follow each other',async()=>{
    await start();
    for(let i=0;i<4;i++){
      await wait(5000);
      drag();
      await wait(1000);
      fireEvent.dragEnd(card());
      await wait(0);
    }
    // Only the second and the fourth pause end with a list older than 10 s.
    expect(requests()).toBe(3);
  });

  it.each([['one page',1],['two pages',2]])('repeats a cancelled request for a cached list of %s once',async(_,pages)=>{
    const client=newClient();
    list=url=>url.includes('cursor=')?page([other]):page([task],pages===2?'next':null);
    const unmount=await start(false,client);
    if(pages===2)await press('Load more');
    unmount();
    await wait(20_000);
    const answer=later(),usual=list;list=()=>answer.promise;
    await start(false,client);
    const before=requests();
    drag();
    await wait(1000);
    list=usual;
    fireEvent.dragEnd(card());
    await wait(0);
    expect(requests()).toBe(before+pages);
    drag();
    await wait(1000);
    fireEvent.dragEnd(card());
    await wait(0);
    expect(requests()).toBe(before+pages);
  });

  it('repeats a cancelled request after a filter change',async()=>{
    await start();
    select('next');await wait(11_000);
    const before=requests(),answer=later();
    list=()=>answer.promise;
    select('repo');await wait(0);
    expect(requests()).toBe(before+1);
    drag();
    await wait(0);
    list=()=>page([{...task,title:'Renamed',version:2}]);
    fireEvent.dragEnd(card());
    await wait(0);
    expect(requests()).toBe(before+2);
    expect(opener().textContent).toBe('Renamed');
  });

  it('shows a save that changes the repository after a dialog that opens at once',async()=>{
    await start();
    select('next');await wait(0);
    select('repo');await wait(0);
    await press(/^Open REF-001/);await press('Edit task');
    fireEvent.change(screen.getByLabelText('Title'),{target:{value:'Mine'}});
    const moved={...task,title:'Mine',repository_id:'next',version:2} as Task;
    const answer=later();
    change=()=>({body:moved});
    list=url=>url.includes('repository_id=next')?answer.promise:page([]);
    await press('Save changes');
    await wait(10);
    expect(opener().textContent).toBe('Test-1');
    const before=requests();
    await press('New task');
    list=()=>page([moved]);
    await press('Close dialog');await wait(0);
    expect(requests()).toBe(before+1);
    expect(opener().textContent).toBe('Mine');
  });

  it('does not repeat a cancelled request after a 401',async()=>{
    await start();
    list=()=>failure(401,'Session ended');
    await wait(30_000);
    const answer=later();list=()=>answer.promise;
    await show('hidden');await show('visible');
    expect(requests()).toBe(3);
    drag();
    await wait(1000);
    fireEvent.dragEnd(card());
    await wait(60_000);
    expect(requests()).toBe(3);
  });

  it('sends only the change and its refresh after a drop on an old list',async()=>{
    await start();
    await wait(9000);
    drag();
    await wait(5000);
    const saving=later();change=()=>saving.promise;
    fireEvent.drop(screen.getByRole('region',{name:'Completed'}));
    await wait(5000);
    expect(requests()).toBe(1);
    await act(async()=>{saving.resolve({body:{...task,status:'done',version:2}});});
    await wait(5000);
    expect(requests()).toBe(2);
  });

  it('accepts an answer that arrives after unmount',async()=>{
    const unmount=await start();
    const answer=later();list=()=>answer.promise;
    await wait(30_000);
    expect(requests()).toBe(2);
    unmount();
    await act(async()=>{answer.resolve(page([task]));});
    await wait(60_000);
    expect(requests()).toBe(2);
  });

  it('waits while the details cover a narrow screen',async()=>{
    narrow=true;
    await start();
    await press(/^Open REF-001/);
    expect(screen.getByRole('dialog',{name:'Task details'})).toBeTruthy();
    await wait(90_000);
    expect(requests()).toBe(1);
    await press('Close');await wait(0);
    expect(requests()).toBe(2);
  });

  it('refreshes on a narrow screen when the selected task is not in the list',async()=>{
    narrow=true;
    await start();
    await press(/^Open REF-001/);
    list=()=>page([other]);
    await show('hidden');await wait(11_000);await show('visible');await wait(0);
    expect(screen.queryByRole('dialog')).toBeNull();
    const before=requests();
    await wait(30_000);
    expect(requests()).toBe(before+1);
  });

  it('still loads an old list behind the details of a linked task on a narrow screen',async()=>{
    narrow=true;
    const client=newClient();
    const unmount=await start(false,client);
    unmount();
    await wait(20_000);
    const answer=later();list=()=>answer.promise;
    await start(false,client,task);
    const details=()=>within(screen.getByRole('dialog',{name:'Task details'}));
    expect(details().getByRole('heading',{name:'Test-1'})).toBeTruthy();
    await act(async()=>{answer.resolve(page([{...task,title:'Renamed',version:2}]));await vi.advanceTimersByTimeAsync(1);});
    expect(details().getByRole('heading',{name:'Renamed'})).toBeTruthy();
    await wait(60_000);
    expect(requests()).toBe(2);
  });

  it('repeats a cancelled request while the details still cover a narrow screen',async()=>{
    narrow=true;
    await start();
    await press(/^Open REF-001/);
    await show('hidden');await wait(20_000);
    const answer=later();list=()=>answer.promise;
    await show('visible');
    expect(requests()).toBe(2);
    await press('Edit task');
    list=()=>page([{...task,title:'Renamed',version:2}]);
    await press('Close dialog');await wait(0);
    expect(requests()).toBe(3);
    expect(within(screen.getByRole('dialog',{name:'Task details'})).getByRole('heading',{name:'Renamed'})).toBeTruthy();
    await wait(60_000);
    await press('Edit task');await press('Close dialog');await wait(0);
    expect(requests()).toBe(3);
  });

  it('keeps refreshing beside the details on a wide screen',async()=>{
    await start();
    await press(/^Open REF-001/);
    await wait(30_000);
    expect(requests()).toBe(2);
  });

  it.each([['moves without a button',()=>fireEvent.pointerMove(window,{buttons:0})],['is pressed',()=>fireEvent.pointerDown(window,{buttons:1})]])('ends a drag without dragend when the pointer %s',async(_,input)=>{
    await start();
    drag();
    fireEvent.pointerMove(window,{buttons:1});
    await wait(60_000);
    expect(requests()).toBe(1);
    expect(card().dataset.dragging).toBe('true');
    input();
    await wait(0);
    expect(card().dataset.dragging).toBeUndefined();
    expect(requests()).toBe(2);
  });

  it('disables Try again only for the list that is requested again',async()=>{
    list=()=>page([task],null,true);
    await start();
    const answer=later();
    list=url=>url.includes('repository_id=next')?page([task],null,true):answer.promise;
    const again=()=>screen.getByRole<HTMLButtonElement>('button',{name:'Try again'}).disabled;
    await press('Try again');
    expect(again()).toBe(true);
    select('next');await wait(0);
    expect(again()).toBe(false);
  });
});
