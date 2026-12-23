// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { toast,Toaster } from '@/components/toast';
import { recordOpened } from './last-opened';
import { WorkspaceScreen } from './workspace-screen';
import type { Profile,Workspace } from '../auth/api';

vi.mock('next/navigation',()=>({useRouter:()=>({replace:vi.fn(),refresh:vi.fn()})}));
vi.mock('next-themes',()=>({useTheme:()=>({setTheme:vi.fn()})}));
const profile:Profile={user:{id:'019abc00-0000-7000-8000-000000000001',github_id:'123',username:'title',avatar_url:null},csrf_token:'fixture-csrf',theme:'system'};
const candidate={github_repo_id:'1234',github_installation_id:'5678',owner_name:'codeend',repo_name:'api-service',html_url:'https://github.com/codeend/api-service',default_branch:'main'};
const workspace:Workspace={id:'019abc00-0000-7000-8000-000000000002',name:'CodeEnd Studio',slug:'codeend-studio',task_prefix:'REF',branch_template:'{type}/{task_number}-{slug}',role:'owner',created_at:'2026-12-20T00:00:00Z'};
function mount(){const client=new QueryClient({defaultOptions:{queries:{retry:false},mutations:{retry:false}}});return render(<QueryClientProvider client={client}><WorkspaceScreen initialProfile={profile}/><Toaster/></QueryClientProvider>);}
// The screen also loads the user's own invitations and each workspace's members and repositories.
// These tests cover workspaces, so those requests are answered here.
function stubFetch(fetcher:(path:RequestInfo|URL,options?:RequestInit)=>Promise<Response>){vi.stubGlobal('fetch',(path:RequestInfo|URL,options?:RequestInit)=>String(path).endsWith('/workspaces/github/repositories')?Promise.resolve(Response.json({items:[candidate],next_cursor:null})):String(path).endsWith('/workspaces/github/installation-url')?Promise.resolve(Response.json({url:'https://github.com/apps/refline/installations/new'})):/\/(invitations|members|repositories)$/.test(String(path))?Promise.resolve(Response.json({items:[],next_cursor:null})):fetcher(path,options));}
// jsdom does not implement native modal methods. Real focus and modal behavior
// are covered by the Chrome integration test.
beforeEach(()=>{
  Object.defineProperty(HTMLDialogElement.prototype,'showModal',{configurable:true,value:function(this:HTMLDialogElement){this.setAttribute('open','');}});
  Object.defineProperty(HTMLDialogElement.prototype,'close',{configurable:true,value:function(this:HTMLDialogElement){this.removeAttribute('open');this.dispatchEvent(new Event('close'));}});
});
afterEach(()=>{act(()=>toast.clear());cleanup();localStorage.clear();vi.unstubAllGlobals();Reflect.deleteProperty(HTMLDialogElement.prototype,'showModal');Reflect.deleteProperty(HTMLDialogElement.prototype,'close');});

it.each([
  {name:'CodeEnd Studio',slug:/^codeend-studio-[a-f0-9]{16}$/,prefix:'CS'},
  {name:'ทีมพัฒนา',slug:/^workspace-[a-f0-9]{16}$/,prefix:'REF'},
  {name:'VELOPOS',slug:/^velopos-[a-f0-9]{16}$/,prefix:'VEL'},
  {name:'A'.repeat(80),slug:/^a{63}-[a-f0-9]{16}$/,prefix:'AAA'},
])('creates workspace $name through the modal and refreshes the list',async({name,slug,prefix})=>{
  let items:Workspace[]=[];
  const fetcher=vi.fn(async (_path:RequestInfo|URL,options?:RequestInit)=>{
    if(options?.method==='POST') {expect(new Headers(options.headers).get('x-csrf-token')).toBe(profile.csrf_token);const body=JSON.parse(String(options.body));expect(body).toMatchObject({name,slug:expect.stringMatching(slug),task_prefix:prefix,github_repo_id:candidate.github_repo_id,github_installation_id:candidate.github_installation_id});const created={...workspace,...body};items=[created];return Response.json(created,{status:201});}
    return Response.json({items,next_cursor:null});
  });
  stubFetch(fetcher);mount();
  expect(await screen.findByText('No workspaces yet')).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'New workspace'}));
  expect(screen.getByRole('dialog',{name:'Create workspace'})).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Refresh repositories'})).toBeNull();
  fireEvent.click(screen.getByRole('button',{name:'Create workspace'}));
  expect(await screen.findByText('Enter a workspace name')).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Name'),{target:{value:name}});
  expect(screen.queryByLabelText('Slug')).toBeNull();
  expect(screen.queryByLabelText('Task prefix')).toBeNull();
  fireEvent.click(screen.getByRole('button',{name:'Create workspace'}));
  expect(await screen.findByText('Select a GitHub repository')).toBeTruthy();
  fireEvent.change(await screen.findByLabelText('GitHub repository'),{target:{value:candidate.github_repo_id}});
  fireEvent.click(screen.getByRole('button',{name:'Create workspace'}));
  expect(await screen.findByRole('link',{name:`Open ${name}`})).toBeTruthy();
  await waitFor(()=>expect(screen.queryByRole('dialog')).toBeNull());
  expect(await screen.findByText(`${name} created`)).toBeTruthy();
});

it('shows an actionable retry for an unavailable list and session expiry',async()=>{
  const fetcher=vi.fn<typeof fetch>().mockResolvedValueOnce(Response.json({message:'Unavailable'},{status:503})).mockResolvedValueOnce(Response.json({message:'Authentication required'},{status:401}));
  stubFetch(fetcher);mount();
  expect(await screen.findByText('Unable to load workspaces.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'Retry'}));
  expect(await screen.findByText('Session expired')).toBeTruthy();
});

it('says when some workspaces could not be checked on GitHub',async()=>{
  stubFetch(async()=>Response.json({items:[],next_cursor:null,incomplete:true}));mount();
  expect(await screen.findByText(/could not be checked on GitHub/)).toBeTruthy();
  expect(screen.queryByText('No workspaces yet')).toBeNull();
});

it('offers sign in when the session expires while viewing a workspace',async()=>{
  const fetcher=vi.fn<typeof fetch>().mockResolvedValueOnce(Response.json({items:[workspace],next_cursor:null})).mockResolvedValueOnce(Response.json({message:'Authentication required'},{status:401}));
  stubFetch(fetcher);mount();
  fireEvent.click(await screen.findByRole('button',{name:`View details of ${workspace.name}`}));
  expect((await screen.findByRole('link',{name:'Sign in'})).getAttribute('href')).toBe('/login?reauthorize=1');
  expect(screen.queryByRole('button',{name:'Retry'})).toBeNull();
});

it('offers sign in when the session expires while saving a workspace',async()=>{
  const fetcher=vi.fn<typeof fetch>().mockResolvedValueOnce(Response.json({items:[workspace],next_cursor:null})).mockResolvedValueOnce(Response.json(workspace)).mockResolvedValueOnce(Response.json({message:'Authentication required'},{status:401}));
  stubFetch(fetcher);mount();
  fireEvent.click(await screen.findByRole('button',{name:`View details of ${workspace.name}`}));
  fireEvent.change(await screen.findByDisplayValue(workspace.name),{target:{value:'Renamed'}});
  fireEvent.click(screen.getByRole('button',{name:'Save changes'}));
  expect(await screen.findByRole('link',{name:'Sign in'})).toBeTruthy();
});

function route(handlers:Record<string,(options?:RequestInit)=>Response|Promise<Response>>) {
  const fetcher=vi.fn(async (path:RequestInfo|URL,options?:RequestInit)=>{
    const key=`${options?.method??'GET'} ${String(path).replace('/api/v1/','')}`;
    const handler=handlers[key];
    if(!handler) throw new Error(`Unexpected request ${key}`);
    return handler(options);
  });
  stubFetch(fetcher);
  return fetcher;
}
const listed=()=>Response.json({items:[workspace],next_cursor:null});
const forbidden=()=>Response.json({message:'Forbidden'},{status:403});

async function renameWorkspace() {
  fireEvent.click(await screen.findByRole('button',{name:`View details of ${workspace.name}`}));
  const name=await screen.findByDisplayValue(workspace.name);
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Save changes'}).disabled).toBe(true);
  fireEvent.change(name,{target:{value:'Renamed'}});
  fireEvent.click(screen.getByRole('button',{name:'Save changes'}));
}

it('sends only changed settings and recovers after signing in again elsewhere',async()=>{
  const bodies:unknown[]=[];const tokens:(string|null)[]=[];
  route({
    'GET workspaces':listed,[`GET workspaces/${workspace.id}`]:()=>Response.json(workspace),
    'GET me':()=>Response.json({...profile,csrf_token:'rotated-csrf'}),
    [`PATCH workspaces/${workspace.id}`]:options=>{const token=new Headers(options?.headers).get('x-csrf-token');tokens.push(token);bodies.push(JSON.parse(String(options?.body)));return token==='rotated-csrf'?Response.json({...workspace,name:'Renamed'}):forbidden();},
  });
  mount();await renameWorkspace();
  await waitFor(()=>expect(screen.queryByRole('dialog')).toBeNull());
  expect(tokens).toEqual([profile.csrf_token,'rotated-csrf']);
  expect(bodies).toEqual([{name:'Renamed'},{name:'Renamed'}]);
});

it('does not retry a real permission denial',async()=>{
  const fetcher=route({'GET workspaces':listed,[`GET workspaces/${workspace.id}`]:()=>Response.json(workspace),'GET me':()=>Response.json(profile),[`PATCH workspaces/${workspace.id}`]:forbidden});
  mount();await renameWorkspace();
  expect(await screen.findByText('Forbidden')).toBeTruthy();
  expect(fetcher.mock.calls.filter(([,options])=>options?.method==='PATCH')).toHaveLength(1);
});

it('removes a workspace only after owner confirmation and refreshes the list',async()=>{
  let items=[workspace];
  const fetcher=route({
    'GET workspaces':()=>Response.json({items,next_cursor:null}),
    [`GET workspaces/${workspace.id}`]:()=>Response.json(workspace),
    [`DELETE workspaces/${workspace.id}`]:options=>{expect(new Headers(options?.headers).get('x-csrf-token')).toBe(profile.csrf_token);items=[];return new Response(null,{status:204});},
  });
  mount();
  fireEvent.click(await screen.findByRole('button',{name:`View details of ${workspace.name}`}));
  fireEvent.click(await screen.findByRole('button',{name:'Delete workspace'}));
  expect(fetcher.mock.calls.filter(([,options])=>options?.method==='DELETE')).toHaveLength(0);
  const confirm=screen.getByRole('dialog',{name:'Delete workspace'});
  fireEvent.click(within(confirm).getByRole('button',{name:'Cancel'}));
  fireEvent.click(screen.getByRole('button',{name:'Delete workspace'}));
  fireEvent.click(within(screen.getByRole('dialog',{name:'Delete workspace'})).getByRole('button',{name:'Delete'}));
  expect(await screen.findByText('No workspaces yet')).toBeTruthy();
  await waitFor(()=>expect(screen.queryByRole('dialog')).toBeNull());
  expect(fetcher.mock.calls.filter(([,options])=>options?.method==='DELETE')).toHaveLength(1);
});

it.each(['admin','member','viewer'] as const)('hides workspace deletion for %s',async role=>{
  const restricted={...workspace,role};
  route({'GET workspaces':()=>Response.json({items:[restricted],next_cursor:null}),[`GET workspaces/${workspace.id}`]:()=>Response.json(restricted)});
  mount();
  fireEvent.click(await screen.findByRole('button',{name:`View details of ${workspace.name}`}));
  await screen.findByDisplayValue(workspace.name);
  expect(screen.queryByRole('button',{name:'Delete workspace'})).toBeNull();
});

it('never repeats a change as a different signed-in user',async()=>{
  const fetcher=route({'GET workspaces':listed,[`GET workspaces/${workspace.id}`]:()=>Response.json(workspace),'GET me':()=>Response.json({...profile,user:{...profile.user,id:'019abc00-0000-7000-8000-000000000009'},csrf_token:'other-csrf'}),[`PATCH workspaces/${workspace.id}`]:forbidden});
  mount();await renameWorkspace();
  expect(await screen.findByRole('link',{name:'Sign in'})).toBeTruthy();
  expect(fetcher.mock.calls.filter(([,options])=>options?.method==='PATCH')).toHaveLength(1);
});

it('reports theme and sign out failures without leaving the page',async()=>{
  route({'GET workspaces':listed,'PATCH me':()=>Response.json({message:'Theme unavailable'},{status:503}),'POST auth/logout':()=>Response.json({message:'Sign out unavailable'},{status:503})});
  mount();
  fireEvent.click(screen.getByRole('button',{name:profile.user.username}));
  fireEvent.click(screen.getByRole('button',{name:'Switch between light and dark'}));
  expect(await screen.findByText('Theme unavailable')).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'Sign out'}));
  expect(await screen.findByText('Sign out unavailable')).toBeTruthy();
  expect(screen.getByRole('button',{name:'Sign out'})).toBeTruthy();
});

// A natively disabled button loses focus in Chrome, and that blur used to close the account menu mid-save.
it('keeps the account menu open and the theme button focusable while the theme saves',async()=>{
  let finish:(response:Response)=>void=()=>{};
  route({'GET workspaces':listed,'PATCH me':()=>new Promise<Response>(resolve=>{finish=resolve;})});
  mount();
  const account=screen.getByRole('button',{name:profile.user.username});
  fireEvent.click(account);
  const theme=screen.getByRole('button',{name:'Switch between light and dark'});
  theme.focus();
  fireEvent.click(theme);
  await waitFor(()=>expect(theme.getAttribute('aria-disabled')).toBe('true'));
  expect(theme.hasAttribute('disabled')).toBe(false);
  expect(account.getAttribute('aria-expanded')).toBe('true');
  finish(Response.json({...profile,theme:'dark'}));
  await waitFor(()=>expect(theme.getAttribute('aria-disabled')).toBe('false'));
  expect(account.getAttribute('aria-expanded')).toBe('true');
});

it('opens account actions from the username and dismisses them with Escape or an outside click',async()=>{
  route({'GET workspaces':listed});
  mount();
  const account=screen.getByRole('button',{name:profile.user.username});
  expect(account.getAttribute('aria-expanded')).toBe('false');
  expect(screen.queryByRole('button',{name:'Sign out'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Switch between light and dark'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Switch language to ไทย'})).toBeNull();
  fireEvent.click(account);
  expect(account.getAttribute('aria-expanded')).toBe('true');
  expect(screen.getByRole('button',{name:'Switch between light and dark'})).toBeTruthy();
  expect(screen.getByRole('button',{name:'Switch language to ไทย'})).toBeTruthy();
  expect(screen.getByRole('button',{name:'Sign out'})).toBeTruthy();
  fireEvent.keyDown(screen.getByRole('button',{name:'Sign out'}),{key:'Escape'});
  expect(screen.queryByRole('button',{name:'Sign out'})).toBeNull();
  expect(document.activeElement).toBe(account);
  fireEvent.click(account);
  fireEvent.pointerDown(screen.getByRole('heading',{name:'Workspaces'}));
  expect(account.getAttribute('aria-expanded')).toBe('false');
  expect(screen.queryByRole('combobox',{name:'Theme'})).toBeNull();
});

it('features the workspace last opened in this browser and searches the list',async()=>{
  const other={...workspace,id:'019abc00-0000-7000-8000-000000000008',name:'VELOPOS',slug:'velopos',task_prefix:'VEL'};
  recordOpened(profile.user.id,other.id);
  route({'GET workspaces':()=>Response.json({items:[workspace,other],next_cursor:null})});
  mount();
  const featured=await screen.findByRole('region',{name:'Last opened workspace'});
  expect(within(featured).getByRole('heading',{name:'VELOPOS'})).toBeTruthy();
  expect(within(featured).getByText('Last opened just now')).toBeTruthy();
  expect(await within(featured).findByText('VEL · 0 members · 0 repositories')).toBeTruthy();
  fireEvent.change(screen.getByRole('searchbox',{name:'Search workspaces'}),{target:{value:'ref'}});
  expect(screen.getAllByRole('link',{name:/^Open (CodeEnd|VELOPOS)/}).map(link=>link.textContent)).toEqual(['CodeEnd Studio']);
  fireEvent.click(screen.getByRole('button',{name:'List view'}));
  expect(screen.getByRole('button',{name:'List view'}).getAttribute('aria-pressed')).toBe('true');
});

it('does not claim a last visit when none is stored',async()=>{
  route({'GET workspaces':listed});mount();
  expect(await screen.findByRole('region',{name:'Featured workspace'})).toBeTruthy();
  expect(screen.queryByText(/Last opened/)).toBeNull();
});

it('leads to a new GitHub authorization when the workspace list needs it',async()=>{
  stubFetch(async()=>Response.json({code:'github_authorization_required',message:'Sign in with GitHub again to continue'},{status:401}));mount();
  expect((await screen.findByRole('link',{name:'Sign in'})).getAttribute('href')).toBe('/login?reauthorize=1');
});

it('asks before a changed workspace form is closed and starts empty after discarding',async()=>{
  stubFetch(async()=>Response.json({items:[],next_cursor:null}));mount();
  const open=()=>fireEvent.click(screen.getByRole('button',{name:'New workspace'}));
  open();
  fireEvent.click(screen.getByRole('button',{name:'Cancel'}));
  expect(screen.queryByRole('dialog')).toBeNull();
  open();
  fireEvent.change(screen.getByLabelText('Name'),{target:{value:'Draft'}});
  fireEvent.click(screen.getByRole('button',{name:'Close dialog'}));
  expect(screen.getByLabelText<HTMLInputElement>('Name').value).toBe('Draft');
  fireEvent.click(screen.getByRole('button',{name:'Discard'}));
  expect(screen.queryByRole('dialog')).toBeNull();
  open();
  expect(screen.getByLabelText<HTMLInputElement>('Name').value).toBe('');
  expect(screen.queryByRole('button',{name:'Discard'})).toBeNull();
});

// Safari does not focus a clicked button, so the browser alone cannot return the focus.
it('returns the focus to the button that opened the workspace form',async()=>{
  stubFetch(async()=>Response.json({items:[],next_cursor:null}));mount();
  const opener=screen.getByRole('button',{name:'New workspace'});
  fireEvent.click(opener);
  fireEvent.click(screen.getByRole('button',{name:'Cancel'}));
  await waitFor(()=>expect(document.activeElement).toBe(opener));
});

it('returns the focus to the button that opened the workspace details',async()=>{
  route({'GET workspaces':listed,[`GET workspaces/${workspace.id}`]:()=>Response.json(workspace)});mount();
  const opener=await screen.findByRole('button',{name:`View details of ${workspace.name}`});
  fireEvent.click(opener);
  await screen.findByDisplayValue(workspace.name);
  fireEvent.click(screen.getByRole('button',{name:'Close'}));
  await waitFor(()=>expect(document.activeElement).toBe(opener));
  expect(screen.queryByRole('dialog')).toBeNull();
});
