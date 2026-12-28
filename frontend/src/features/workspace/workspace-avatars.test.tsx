// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { Profile,Workspace } from '../auth/api';
import type { Section } from './sections';
import { WorkspaceCard } from './workspace-cards';
import { WorkspaceHub } from './workspace-hub';

vi.mock('next/navigation',()=>({useSearchParams:()=>new URLSearchParams(),useRouter:()=>({replace:vi.fn(),refresh:vi.fn()})}));
vi.mock('next-themes',()=>({useTheme:()=>({setTheme:vi.fn()})}));

const avatarUrl='https://avatars.githubusercontent.com/u/123?v=4';
const id='019abc00-0000-7000-8000-000000000002';
const createdAt='2026-12-20T00:00:00Z';
const profile:Profile={user:{id:'019abc00-0000-7000-8000-000000000001',github_id:'123',username:'title',avatar_url:avatarUrl},csrf_token:'fixture-csrf',theme:'system'};
const workspace:Workspace={id,name:'CodeEnd Studio',slug:'codeend',task_prefix:'REF',branch_template:'{type}/{task_number}-{slug}',role:'owner',github_managed:false,created_at:createdAt};
const repository={id:'019abc00-0000-7000-8000-000000000003',workspace_id:id,owner_name:'codeend',repo_name:'api-service',default_branch:'main',state:'active',html_url:'https://github.com/codeend/api-service'};
const task={id:'task-1',display_id:'REF-001',task_number:1,title:'First task',status:'todo',priority:'low',position:'1',task_type:'fix',workspace_id:id,repository_id:repository.id,repository_state:'active',description:'',due_date:null,assignee_ids:[profile.user.id],version:1,archived_at:null,created_at:createdAt,updated_at:createdAt};
const activity={id:'activity-1',workspace_id:id,actor_id:profile.user.id,action:'task.created',resource_type:'task',resource_id:'task-1',outcome:'success',metadata:{},created_at:createdAt};

beforeEach(()=>{
  const pages:Record<string,unknown[]>={repositories:[repository],members:[{workspace_id:id,role:'owner',user:profile.user,joined_at:createdAt}],tasks:[task],activity:[activity]};
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  vi.stubGlobal('fetch',vi.fn(async(path:RequestInfo|URL)=>{
    const url=String(path).replace('/api/v1/','').split('?')[0];
    if(url===`workspaces/${id}`)return Response.json(workspace);
    if(url==='tasks/task-1')return Response.json(task);
    return Response.json({items:pages[url.replace(`workspaces/${id}/`,'')]??[],next_cursor:null});
  }));
});
afterEach(()=>{cleanup();vi.unstubAllGlobals();});

function mount(section:Section,taskId?:string) {
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<QueryClientProvider client={client}><WorkspaceHub initialProfile={profile} id={id} section={section} taskId={taskId}/></QueryClientProvider>);
}

async function expectPictures(containers:()=>HTMLElement[]) {
  await waitFor(()=>{
    const found=containers();
    expect(found.length).toBeGreaterThan(0);
    for(const container of found)expect((within(container).queryByRole('img',{name:'title'})??within(container).getByRole('button',{name:'title'})).querySelector('img')?.getAttribute('src')).toBe(avatarUrl);
  });
}

it('shows the profile picture in the sidebar',async()=>{
  mount('members');
  await expectPictures(()=>[screen.getByRole('button',{name:'Sign out'}).parentElement!]);
});

it('shows the profile picture in profile settings',async()=>{
  mount('settings');
  fireEvent.click(await screen.findByRole('tab',{name:'Profile'}));
  await expectPictures(()=>[screen.getByRole('link',{name:/View GitHub profile/}).parentElement!.parentElement!]);
});

it.each(['overview','my-tasks','board','activity'] as const)('shows member pictures in the workspace switcher on %s',async section=>{
  mount(section);
  fireEvent.click(within(screen.getByRole('complementary',{name:'Sidebar'})).getByRole('button',{name:'Workspace'}));
  await expectPictures(()=>screen.getAllByRole('group',{name:'Workspace members'}));
});

it.each([['board',undefined],['my-tasks',undefined],['board','task-1']] as const)('shows assignee pictures on %s with selected task %s',async(section,taskId)=>{
  mount(section,taskId);
  await expectPictures(()=>screen.getAllByRole('group',{name:'Assignees'}));
});

it.each(['overview','activity'] as const)('shows actor pictures in %s activity',async section=>{
  mount(section);
  await expectPictures(()=>[screen.getByText('created a task').closest('li')!]);
});

it('shows member pictures on workspace cards',async()=>{
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<QueryClientProvider client={client}><WorkspaceCard workspace={workspace} userId={profile.user.id} onDetails={vi.fn()}/></QueryClientProvider>);
  await expectPictures(()=>[screen.getByRole('group',{name:'Members of CodeEnd Studio'})]);
});

it.each(['overview','my-tasks','board','activity'] as const)('names a member on click in the %s workspace switcher',async section=>{
  mount(section);
  fireEvent.click(within(screen.getByRole('complementary',{name:'Sidebar'})).getByRole('button',{name:'Workspace'}));
  const button=await screen.findByRole('button',{name:'title',pressed:false});
  fireEvent.click(button);
  expect(button.getAttribute('aria-pressed')).toBe('true');
  expect(document.getElementById(button.getAttribute('aria-describedby')!)?.textContent).toBe('title');
});
