// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,expect,it,vi } from 'vitest';
import type { PanelProps } from '../auth/api';
import { OverviewPanel } from './overview-panel';

const props={workspaceId:'workspace',role:'owner',profile:{user:{id:'user'}}} as PanelProps;
const tasks=[{id:'task',display_id:'REF-001',title:'First task',status:'todo',repository_id:'repo',due_date:null}];
const open={id:'open',task_id:'task',repository_id:'repo',branch_name:'fix/open',base_branch:'main',status:'created',created_at:new Date().toISOString()};
const merged={...open,id:'merged',branch_name:'fix/merged',task_archived:true,pull_request:{state:'merged',merged_at:open.created_at}};
const other={...open,id:'other',base_branch:'release'};
const list=(items:unknown[],next_cursor:string|null=null)=>Response.json({items,next_cursor});

function mount({branches=[open,merged],extraTasks=[],tasksMore=false,branchesMore=false,repositoriesMore=false,fail=false}:{branches?:unknown[];extraTasks?:unknown[];tasksMore?:boolean;branchesMore?:boolean;repositoriesMore?:boolean;fail?:boolean}={}){
  let branchCalls=0;
  const fetcher=vi.fn(async(input:RequestInfo|URL)=>{
    const route=String(input);
    if(route.includes('/tasks?'))return list(tasksMore?[]:[...tasks,...extraTasks],tasksMore?'next':null);
    if(route.endsWith('/repositories?cursor=next'))return list([{id:'legacy',default_branch:'main',state:'active'}]);
    if(route.endsWith('/repositories'))return list([{id:'repo',default_branch:'main',state:'active'}],repositoriesMore?'next':null);
    if(route.includes('/branches?')){
      if(branchCalls++===0&&fail)return Response.json({message:'GitHub unavailable'},{status:502});
      return list(branches,branchesMore?'next':null);
    }
    return list([]);
  });
  vi.stubGlobal('fetch',fetcher);
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<QueryClientProvider client={client}><OverviewPanel {...props}/></QueryClientProvider>);
  return fetcher;
}

afterEach(()=>{cleanup();vi.unstubAllGlobals();});

it('links status counts to the board and marks incomplete counts and attention results',async()=>{
  mount({tasksMore:true});
  const todo=(await screen.findByText('To do',{selector:'dt'})).parentElement!;
  await waitFor(()=>expect(within(todo).getByRole('definition').textContent).toBe('0+'));
  expect(todo.closest('a')?.getAttribute('href')).toBe('/workspaces/workspace/board?status=todo');
  expect(await screen.findByText('None of the loaded tasks require attention.')).toBeTruthy();
});

it('shows accessible rows without a measured drawing and links to a task or Branches',async()=>{
  mount();
  const row=(await screen.findByText('fix/open')).closest('a')!;
  expect(row.getAttribute('href')).toBe('/workspaces/workspace/board?task=task');
  expect(within(row).getByText('First task')).toBeTruthy();
  expect(within(row).getByText(/Created/)).toBeTruthy();
  expect((await screen.findByText('fix/merged')).closest('a')?.getAttribute('href')).toBe('/workspaces/workspace/branches');
  expect(document.querySelector('.map-lines')).toBeNull();
});

it('filters to open branches with no extra request or request for My tasks',async()=>{
  const fetcher=mount();
  await screen.findByText('fix/merged');
  const scopes=screen.getByRole('group',{name:'Branches shown'});
  expect(within(scopes).getAllByRole('button').map(button=>button.textContent)).toEqual(['Last 14 days','Open only']);
  const toggle=screen.getByRole('button',{name:'Open only'});
  fireEvent.click(toggle);
  expect(toggle.getAttribute('aria-pressed')).toBe('true');
  expect(screen.queryByText('fix/merged')).toBeNull();
  expect(screen.getByText('fix/open')).toBeTruthy();
  const paths=fetcher.mock.calls.map(([url])=>String(url));
  expect(paths.filter(path=>path.includes('/branches?'))).toHaveLength(1);
  expect(paths.some(path=>path.includes('assigned_to_me'))).toBe(false);
});

it('counts the same open branches as Open only',async()=>{
  const archived={...open,id:'archived',branch_name:'fix/archived',task_id:'gone',task_archived:true};
  const completed={...open,id:'completed',branch_name:'fix/completed',task_id:'done'};
  const review={...completed,id:'review',branch_name:'fix/review',pull_request:{state:'open',number:7}};
  mount({branches:[open,merged,archived,completed,review],extraTasks:[{...tasks[0],id:'done',display_id:'REF-002',title:'Done task',status:'done'}]});
  expect(await screen.findByText(/^2 open branches,/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'Open only'}));
  expect(document.querySelectorAll('.map-row')).toHaveLength(2);
  expect(screen.getByText('fix/review')).toBeTruthy();
});

it('shows branches from main and develop in the initial dated map',async()=>{
  const branchFromDevelop={...open,id:'develop-work',branch_name:'fix/test-develop',base_branch:'develop'};
  mount({branches:[open,branchFromDevelop]});
  expect(screen.getByRole('button',{name:'Last 14 days'}).getAttribute('aria-pressed')).toBe('true');
  const main=await screen.findByRole('list',{name:'Base: main'});
  const develop=screen.getByRole('list',{name:'Base: develop'});
  expect(within(main).getByText('fix/open')).toBeTruthy();
  expect(within(develop).getByText('fix/test-develop')).toBeTruthy();
  expect(screen.queryByText(/on another base branch/)).toBeNull();
  fireEvent.click(screen.getByRole('button',{name:'Open only'}));
  expect(screen.getByRole('list',{name:'Base: develop'})).toBeTruthy();
});

it('explains omitted older branches and extra rows',async()=>{
  mount({branchesMore:true,branches:[other,...Array.from({length:13},(_,i)=>({...open,id:`branch-${i}`,branch_name:`fix/${i}`}))]});
  expect(await screen.findByText('Older branches are not shown.')).toBeTruthy();
  expect(screen.getByRole('link',{name:'Showing the 12 most recent branches. View all branches.'})).toBeTruthy();
  expect(screen.queryByText(/on another base branch/)).toBeNull();
  expect(document.querySelectorAll('.map-row')).toHaveLength(12);
});

it('links to the board from the empty map without an axis',async()=>{
  mount({branches:[]});
  const link=await screen.findByRole('link',{name:/no branches to display/});
  expect(link.getAttribute('href')).toBe('/workspaces/workspace/board');
  expect(document.querySelector('.map-axis')).toBeNull();
});

it('flags a partial map and loads the next page of repository data on demand',async()=>{
  const fetcher=mount({repositoriesMore:true,branches:[{...open,repository_id:'legacy'}]});
  const map=await screen.findByRole('region',{name:'Branch map'});
  const load=await within(map).findByRole('button',{name:'Load more'});
  expect(within(map).getByText('Some repositories are not included in the map.')).toBeTruthy();
  expect(within(map).getByRole('link',{name:/no branches to display in the loaded data/})).toBeTruthy();
  fireEvent.click(load);
  expect(await within(map).findByText('fix/open')).toBeTruthy();
  expect(within(map).queryByText('Some repositories are not included in the map.')).toBeNull();
  expect(fetcher.mock.calls.filter(([url])=>String(url).includes('/branches?'))).toHaveLength(1);
});

it('keeps the rest of the page when the branch list fails and offers a local Retry',async()=>{
  mount({fail:true});
  const map=await screen.findByRole('region',{name:'Branch map'});
  const retry=await within(map).findByRole('button',{name:'Retry'});
  expect(screen.getByRole('heading',{name:'Recent activity'})).toBeTruthy();
  fireEvent.click(retry);
  expect(await screen.findByText('fix/open')).toBeTruthy();
});
