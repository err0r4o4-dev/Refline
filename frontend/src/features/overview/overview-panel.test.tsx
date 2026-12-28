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

function mount({branches=[open,merged],tasksMore=false,branchesMore=false,repositoriesMore=false,fail=false,remote}:{branches?:unknown[];tasksMore?:boolean;branchesMore?:boolean;repositoriesMore?:boolean;fail?:boolean;remote?:(query:URLSearchParams)=>Response}={}){
  let branchCalls=0;
  const fetcher=vi.fn(async(input:RequestInfo|URL)=>{
    const route=String(input);
    if(route.includes('/remote-branches'))return remote?.(new URL(route,'http://localhost').searchParams)??list([]);
    if(route.includes('/tasks?'))return list(tasksMore?[]:tasks,tasksMore?'next':null);
    if(route.endsWith('/repositories?cursor=next'))return list([{id:'legacy',default_branch:'main',state:'active'}]);
    if(route.endsWith('/repositories'))return list([{id:'repo',default_branch:'main',state:'active',html_url:'https://github.com/acme/repo'}],repositoriesMore?'next':null);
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
  expect(await screen.findByText('Nothing in the loaded tasks needs attention.')).toBeTruthy();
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
  const toggle=screen.getByRole('button',{name:'Open only'});
  fireEvent.click(toggle);
  expect(toggle.getAttribute('aria-pressed')).toBe('true');
  expect(screen.queryByText('fix/merged')).toBeNull();
  expect(screen.getByText('fix/open')).toBeTruthy();
  const paths=fetcher.mock.calls.map(([url])=>String(url));
  expect(paths.filter(path=>path.includes('/branches?'))).toHaveLength(1);
  expect(paths.some(path=>path.includes('assigned_to_me'))).toBe(false);
});

const remoteBranch=(name:string)=>({name,sha:`sha-${name}`,protected:false,author:null});

it('draws one line per current GitHub branch with verified branch and merge connections',async()=>{
  const branches=[{...open,base_branch:'develop'},{...merged,base_branch:'develop',pull_request:{...merged.pull_request,head_sha:'sha-fix/merged'}},{...other,id:'gone',branch_name:'fix/gone'}];
  const fetcher=mount({branches,remote:()=>list(['develop','fix/open','fix/merged','main','chore/git#only'].map(remoteBranch))});
  await screen.findByText('Branch map');
  expect(fetcher.mock.calls.some(([url])=>String(url).includes('/remote-branches'))).toBe(false);
  fireEvent.click(screen.getByRole('button',{name:'All branches'}));
  const graph=await screen.findByRole('list',{name:'All branches'});
  expect(within(graph).getAllByRole('listitem')).toHaveLength(5);
  expect(within(graph).getByText('Default branch')).toBeTruthy();
  expect(within(graph).getByText('Base: develop')).toBeTruthy();
  expect(within(graph).getByText('Merged into develop')).toBeTruthy();
  expect(within(graph).queryByText('fix/gone')).toBeNull();
  const remoteOnly=within(graph).getByRole('link',{name:/chore\/git#only/});
  expect(remoteOnly.getAttribute('href')).toBe('https://github.com/acme/repo/tree/chore/git%23only');
  expect(within(remoteOnly).getByText('Base unknown')).toBeTruthy();
  expect(graph.parentElement?.querySelectorAll('[data-connection="fork"]')).toHaveLength(2);
  expect(graph.parentElement?.querySelectorAll('[data-connection="merge"]')).toHaveLength(1);
  const lane=graph.parentElement?.querySelector('path[data-branch="fix/open"]');
  expect(lane?.getAttribute('data-connection')).toBe('fork');
  expect(lane?.getAttribute('d')).toMatch(/^M\S+ \S+C.*H97$/);
  expect(graph.parentElement?.querySelectorAll('path[data-branch="fix/open"]')).toHaveLength(1);
});

it('paginates remote branches and searches across the repository',async()=>{
  const fetcher=mount({remote:query=>query.get('q')?list([remoteBranch('release/1')]):query.get('cursor')?list([remoteBranch('develop')]):list([remoteBranch('main')],'next')});
  fireEvent.click(screen.getByRole('button',{name:'All branches'}));
  const graph=await screen.findByRole('list',{name:'All branches'});
  fireEvent.click(screen.getByRole('button',{name:'Load more'}));
  expect(await within(graph).findByText('develop')).toBeTruthy();
  fireEvent.change(screen.getByRole('searchbox',{name:'Search branches'}),{target:{value:'release/'}});
  expect(await screen.findByText('release/1')).toBeTruthy();
  expect(screen.queryByText('develop')).toBeNull();
  expect(fetcher.mock.calls.some(([url])=>String(url).endsWith('remote-branches?q=release%2F'))).toBe(true);
});

it('keeps the recorded base in view when the search only returns the child branch',async()=>{
  mount({branches:[{...open,base_branch:'develop'}],remote:query=>list((query.get('q')?['fix/open']:['main','develop','fix/open']).map(remoteBranch))});
  fireEvent.click(screen.getByRole('button',{name:'All branches'}));
  await screen.findByText('fix/open');
  fireEvent.change(screen.getByRole('searchbox',{name:'Search branches'}),{target:{value:'fix/open'}});
  const label=await screen.findByText('Recorded base');
  expect(label.closest('li')?.textContent).toContain('develop');
  expect(label.closest('a')).toBeNull();
  const graph=screen.getByRole('list',{name:'All branches'});
  expect(within(graph).queryByText('main')).toBeNull();
  expect(graph.parentElement?.querySelector('path[data-branch="fix/open"][data-connection="fork"]')).not.toBeNull();
});

it('recovers the remote graph without showing a merge for a changed head',async()=>{
  let calls=0;
  mount({branches:[{...merged,pull_request:{...merged.pull_request,head_sha:'old-head'}}],remote:()=>calls++===0?Response.json({message:'GitHub unavailable'},{status:502}):list(['main','fix/merged'].map(remoteBranch))});
  fireEvent.click(screen.getByRole('button',{name:'All branches'}));
  const map=screen.getByRole('region',{name:'Branch map'});
  fireEvent.click(await within(map).findByRole('button',{name:'Retry'}));
  expect(await within(map).findByText('Base: main')).toBeTruthy();
  expect(within(map).queryByText('Merged into main')).toBeNull();
  expect(map.querySelector('[data-connection="merge"]')).toBeNull();
});

it('explains omitted older branches, extra rows and different bases',async()=>{
  mount({branchesMore:true,branches:[other,...Array.from({length:13},(_,i)=>({...open,id:`branch-${i}`,branch_name:`fix/${i}`}))]});
  expect(await screen.findByText('Older branches are not shown.')).toBeTruthy();
  expect(screen.getByRole('link',{name:'Showing the newest 12. See all branches'})).toBeTruthy();
  expect(screen.getByRole('link',{name:'1 on another base branch'})).toBeTruthy();
  expect(document.querySelectorAll('.map-row')).toHaveLength(12);
});

it('links to the board from the empty map without an axis',async()=>{
  mount({branches:[]});
  const link=await screen.findByRole('link',{name:/No branches to show/});
  expect(link.getAttribute('href')).toBe('/workspaces/workspace/board');
  expect(document.querySelector('.map-axis')).toBeNull();
});

it('flags a partial map and loads the next page of repository data on demand',async()=>{
  const fetcher=mount({repositoriesMore:true,branches:[{...open,repository_id:'legacy'}]});
  const map=await screen.findByRole('region',{name:'Branch map'});
  const load=await within(map).findByRole('button',{name:'Load more'});
  expect(within(map).getByText('Some repositories are missing from the map.')).toBeTruthy();
  expect(within(map).getByRole('link',{name:/No branches to show from the loaded data/})).toBeTruthy();
  fireEvent.click(load);
  expect(await within(map).findByText('fix/open')).toBeTruthy();
  expect(within(map).queryByText('Some repositories are missing from the map.')).toBeNull();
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
