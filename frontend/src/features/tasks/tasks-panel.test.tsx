// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { Profile } from '../auth/api';
import { TasksPanel } from './tasks-panel';
import type { Task } from './task-model';

const task={id:'task',display_id:'REF-001',title:'Test-1',description:'',status:'todo',priority:'medium',task_type:'test',repository_id:'repo',repository_state:'active',assignee_ids:[],due_date:null,version:1} as unknown as Task;

beforeEach(()=>{
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  vi.stubGlobal('fetch',vi.fn(async(url:RequestInfo|URL)=>Response.json({items:/workspaces\/workspace\/tasks\?/.test(String(url))?[task]:[],next_cursor:null})));
});
afterEach(()=>{cleanup();vi.restoreAllMocks();vi.unstubAllGlobals();});

async function open(mine:boolean){
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<QueryClientProvider client={client}><TasksPanel workspaceId="workspace" role="owner" profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()} mine={mine} search="" onSearch={vi.fn()} repository="" onRepositoryChange={vi.fn()}/></QueryClientProvider>);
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
  const generate=await screen.findByRole<HTMLButtonElement>('button',{name:'Generate'});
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
