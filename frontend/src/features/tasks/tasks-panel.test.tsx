// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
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
  render(<QueryClientProvider client={client}><TasksPanel workspaceId="workspace" role="owner" profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()} mine={mine} branchTemplate="" search="" onSearch={vi.fn()} repository="" onRepositoryChange={vi.fn()}/></QueryClientProvider>);
  return (await screen.findByRole('button',{name:'Open REF-001 Test-1'})).closest<HTMLElement>('.task-card')!;
}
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
