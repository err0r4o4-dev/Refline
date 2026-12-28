// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import { toast,Toaster } from '@/components/toast';
import type { PanelProps } from '../auth/api';
import { GitHubManagementDialog } from '../members/github-management-dialog';
import { MembersPanel } from '../members/members-panel';
import { MyInvitations } from '../members/my-invitations';
import { WorkspaceInvitations } from '../members/workspace-invitations';
import { RepositoriesPanel } from '../repository/repositories-panel';
import { NewTaskButton } from '../tasks/new-task-button';
import { TasksPanel } from '../tasks/tasks-panel';
import { noFilters } from '../tasks/task-filters';
import { WorkspaceDetails } from './workspace-details';

const user={id:'user',github_id:'1',username:'owner',avatar_url:null};
const props:PanelProps={workspaceId:'space',role:'owner',profile:{user,csrf_token:'csrf',theme:'system'},onProfile:vi.fn()};
const repository={id:'repo',workspace_id:'space',owner_name:'acme',repo_name:'api',html_url:'https://github.com/acme/api',default_branch:'main',state:'active'};
const candidate={github_repo_id:'9',github_installation_id:'8',owner_name:'acme',repo_name:'web'};
const invitation={id:'invite',github_username:'guest',role:'member',status:'pending',expires_at:'2026-12-31T00:00:00Z',repositories:[]};
const task={id:'task',display_id:'REF-001',task_number:1,title:'First',description:'',status:'todo',priority:'medium',task_type:'test',position:'1',workspace_id:'space',repository_id:'repo',repository_state:'active',assignee_ids:[],due_date:null,version:1,archived_at:null};
const workspace={id:'space',name:'Studio',slug:'studio',task_prefix:'REF',branch_template:'x',role:'owner',github_managed:false,created_at:'2026-12-20T00:00:00Z'};
let reply:()=>Response;

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
beforeEach(()=>{
  reply=()=>new Response(null,{status:204});
  vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
  vi.stubGlobal('fetch',vi.fn(async(path:RequestInfo|URL,options?:RequestInit)=>{
    if(options?.method&&options.method!=='GET')return reply();
    const url=String(path).split('?')[0];
    if(url.endsWith('/workspaces/space'))return Response.json(workspace);
    if(url.endsWith('/installation-url'))return Response.json({url:'https://github.com/apps/refline'});
    const items=url.endsWith('/members')?[{workspace_id:'space',role:'owner',user,joined_at:'2026-12-20T00:00:00Z'},{workspace_id:'space',role:'member',user:{...user,id:'guest',username:'guest'},joined_at:'2026-12-20T00:00:00Z'}]
      :url.endsWith('/invitations')?[invitation]:url.endsWith('/available')?[candidate]:url.endsWith('/repositories')?[repository]:url.endsWith('/tasks')?[task]:[];
    return Response.json({items,next_cursor:null});
  }));
});
afterEach(()=>{act(()=>toast.clear());cleanup();vi.unstubAllGlobals();});

function show(panel:ReactNode){render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}>{panel}<Toaster/></QueryClientProvider>);}
async function press(name:string|RegExp){fireEvent.click(await screen.findByRole('button',{name}));}
async function confirm(title:string,name:string){fireEvent.click(within(await screen.findByRole('dialog',{name:title})).getByRole('button',{name}));}
async function toasted(text:string){return (await screen.findByText(text)).closest<HTMLElement>('.toast')!;}
const board=<TasksPanel {...props} mine={false} filters={noFilters} onFilter={vi.fn()} repository="repo" onRepositoryChange={vi.fn()}/>;

it('confirms a removed member',async()=>{
  show(<MembersPanel {...props}/>);
  await press('Remove guest');await confirm('Remove member','Remove');
  expect((await toasted('guest has been removed')).dataset.tone).toBe('success');
});

it('confirms a revoked invitation',async()=>{
  reply=()=>Response.json({...invitation,status:'revoked'});
  show(<WorkspaceInvitations {...props}/>);
  await press('Revoke invitation for guest');await confirm('Revoke invitation','Revoke');
  expect((await toasted('The invitation for guest has been revoked')).dataset.tone).toBe('success');
});

it('does not report full success when GitHub did not confirm the withdrawal',async()=>{
  reply=()=>Response.json({...invitation,status:'revoked',repositories:[{repository_id:'repo',requested_permission:'push',state:'unknown'}]});
  show(<WorkspaceInvitations {...props}/>);
  await press('Revoke invitation for guest');await confirm('Revoke invitation','Revoke');
  expect((await toasted('The invitation for guest has been revoked, but GitHub has not confirmed the withdrawal. Please retry the withdrawal from the list.')).dataset.tone).toBe('error');
});

it('confirms a disconnected repository',async()=>{
  reply=()=>Response.json({...repository,state:'disconnected'});
  show(<RepositoriesPanel {...props}/>);
  await press('Disconnect acme/api');await confirm('Disconnect repository','Disconnect');
  expect(await toasted('acme/api has been disconnected')).toBeTruthy();
});

it('confirms a connected repository inside the dialog that stays open',async()=>{
  reply=()=>Response.json(repository);
  show(<RepositoriesPanel {...props}/>);
  await press('Reconnect repository');await press('Connect acme/web');
  expect((await toasted('acme/web has been connected')).closest('dialog')).toBeTruthy();
});

it('confirms a created task by its ID',async()=>{
  reply=()=>Response.json({...task,display_id:'REF-002'});
  show(<NewTaskButton {...props}/>);
  await press('New task');
  fireEvent.change(await screen.findByLabelText('Title'),{target:{value:'Second'}});
  fireEvent.click(screen.getByRole('radio',{name:'Fix'}));
  await press('Create task');
  expect(await toasted('REF-002 has been created')).toBeTruthy();
});

it('confirms a moved task',async()=>{
  reply=()=>Response.json({...task,status:'done',version:2});
  show(board);
  fireEvent.change(await screen.findByRole('combobox',{name:'Status of REF-001'}),{target:{value:'done'}});
  expect((await toasted('The task has been moved')).dataset.tone).toBe('success');
});

it.each([
  ['success',()=>new Response(null,{status:204}),'The task has been archived'],
  ['error',()=>Response.json({code:'version_conflict',message:'Name conflict'},{status:409}),'The task has changed. Please review the updated task before archiving it.'],
])('reports an archive that ends in %s',async(tone,answer,text)=>{
  reply=answer;
  show(board);
  await press('Open REF-001 First');await press('Archive');await confirm('Archive task','Archive');
  expect((await toasted(text)).dataset.tone).toBe(tone);
  expect(screen.getAllByText(text)).toHaveLength(1);
});

it('confirms settings saved from the workspace list',async()=>{
  reply=()=>Response.json({...workspace,name:'Lab'});
  show(<WorkspaceDetails id="space" profile={props.profile} onProfile={vi.fn()} onClose={vi.fn()} onArchived={vi.fn()}/>);
  fireEvent.change(await screen.findByLabelText('Name'),{target:{value:'Lab'}});
  await press('Save changes');
  expect(await toasted('Settings saved')).toBeTruthy();
});

it.each([
  ['Remove guest',()=><MembersPanel {...props}/>],
  ['Revoke invitation for guest',()=><WorkspaceInvitations {...props}/>],
  ['Disconnect acme/api',()=><RepositoriesPanel {...props}/>],
  ['Delete workspace',()=><WorkspaceDetails id="space" profile={props.profile} onProfile={vi.fn()} onClose={vi.fn()} onArchived={vi.fn()}/>],
])('marks %s as destructive and keeps solid red for the confirmation',async(name,panel)=>{
  show(panel());
  const opener=await screen.findByRole('button',{name});
  expect(opener.className).toBe('secondary-button');
  expect(opener.dataset.tone).toBe('danger');
  fireEvent.click(opener);
  expect((await screen.findAllByRole('dialog')).at(-1)!.querySelectorAll('.danger-button')).toHaveLength(1);
});

it('asks before a changed task form is closed',async()=>{
  show(<NewTaskButton {...props}/>);
  await press('New task');
  fireEvent.keyDown(await screen.findByLabelText('Title'),{key:'Escape'});
  expect(screen.queryByRole('dialog')).toBeNull();
  await press('New task');
  fireEvent.change(await screen.findByLabelText('Title'),{target:{value:'Second'}});
  fireEvent.keyDown(screen.getByLabelText('Title'),{key:'Escape'});
  expect(screen.getByLabelText<HTMLInputElement>('Title').value).toBe('Second');
  await press('Discard changes');
  expect(screen.queryByRole('dialog')).toBeNull();
});

it.each([
  ['success',()=>Response.json({workspace_id:'space',role:'viewer',user:{...user,id:'guest',username:'guest'},joined_at:'2026-12-20T00:00:00Z'}),'The role of guest has been changed to Viewer'],
  ['error',()=>Response.json({code:'provider_failure',message:'GitHub is unavailable. Try again later'},{status:502}),'GitHub is unavailable. Try again later'],
])('reports a role change that ends in %s',async(outcome,answer,text)=>{
  reply=answer;
  show(<MembersPanel {...props}/>);
  fireEvent.change(await screen.findByRole('combobox',{name:'Role of guest'}),{target:{value:'viewer'}});
  if(outcome==='success')expect((await toasted(text)).dataset.tone).toBe('success');
  else{expect(await screen.findByText(text)).toBeTruthy();expect(document.querySelector('.toast')).toBeNull();}
});

it('confirms joining a workspace',async()=>{
  reply=()=>Response.json({workspace_id:'space',role:'member',user,joined_at:'2026-12-20T00:00:00Z'});
  show(<MyInvitations profile={props.profile} onProfile={vi.fn()}/>);
  await press('Join workspace');
  expect(await toasted('You have joined the workspace')).toBeTruthy();
});

it('confirms a deleted workspace by its name',async()=>{
  show(<WorkspaceDetails id="space" profile={props.profile} onProfile={vi.fn()} onClose={vi.fn()} onArchived={vi.fn()}/>);
  await press('Delete workspace');await confirm('Delete workspace','Delete');
  expect((await toasted('Studio deleted')).dataset.tone).toBe('success');
});

it('confirms that GitHub now manages the members',async()=>{
  reply=()=>Response.json({applied:vi.mocked(fetch).mock.calls.some(([,options])=>options?.body==='{"apply":true}'),removed:[],changed:[],added:[],pending_invitations:0,sent_invitations:0});
  show(<GitHubManagementDialog workspaceId="space" profile={props.profile} onProfile={vi.fn()} onClose={vi.fn()}/>);
  await press('Enable GitHub membership');
  expect(await toasted('Membership is now managed by GitHub')).toBeTruthy();
});

it('asks before changed workspace details are closed',async()=>{
  const onClose=vi.fn();
  show(<WorkspaceDetails id="space" profile={props.profile} onProfile={vi.fn()} onClose={onClose} onArchived={vi.fn()}/>);
  fireEvent.change(await screen.findByLabelText('Name'),{target:{value:'Lab'}});
  fireEvent.keyDown(screen.getByLabelText('Name'),{key:'Escape'});
  await press('Continue editing');await press('Close');
  expect(onClose).not.toHaveBeenCalled();
  expect(screen.getByLabelText<HTMLInputElement>('Name').value).toBe('Lab');
  await press('Discard changes');
  expect(onClose).toHaveBeenCalledOnce();
});
