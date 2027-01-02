// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,beforeAll,expect,it,vi } from 'vitest';
import type { Profile,Repository,Workspace } from '../auth/api';
import type { BranchOperation } from './branch-operation';
import { BranchesPanel } from './branches-panel';

const head='1'.repeat(40);
const repository={id:'repo',workspace_id:'space',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active',html_url:'https://github.com/acme/api'} as Repository;
const profile={user:{id:'user',username:'title'},csrf_token:'csrf'} as Profile;
const base:BranchOperation={id:'free',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:head,branch_name:'fix/024-login',status:'created',remote_sha:head,has_commits:true,has_new_commits:false,merged_at:null,html_url:null,error_code:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',deleted_at:null,restorable_sha:null,task_archived:false,
  pull_request:{number:7,state:'merged',head_sha:head,html_url:'https://github.com/acme/api/pull/7',merged_at:'2026-12-21T00:00:00Z',merged_by:'user'}};
const locked:BranchOperation={...base,id:'locked',branch_name:'release/2'};
let deleted:boolean;
const fetcher=vi.fn<typeof fetch>();
const requests=(part:string)=>fetcher.mock.calls.filter(([url])=>String(url).includes(part)).length;

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
afterEach(()=>{cleanup();forbidden=false;vi.unstubAllGlobals();vi.clearAllMocks();});

const posted:string[]=[];
let forbidden=false;
const rights=(allowed:boolean)=>{const right={role:'owner',people:[],allowed};return {base:right,merge:right,delete:right};};
async function openRefline(role:Workspace['role'],protection=()=>Response.json({items:[{name:'release/2',sha:head,protected:true,author:null}],next_cursor:null}),pageOverride?:{items:BranchOperation[];next_cursor:string|null}) {
  deleted=false;posted.length=0;
  const page=(items:unknown[])=>Response.json({items,next_cursor:null});
  fetcher.mockImplementation(async(input,options)=>{
    const url=String(input).replace('/api/v1/','');
    if(options?.method==='POST'&&url==='branches/free/delete'){deleted=true;return Response.json({action:{id:'action',kind:'delete',status:'succeeded',error_code:null},branch:base});}
    if(options?.method==='POST'&&url==='branches/free/restore'){deleted=false;posted.push(String(options.body));return Response.json({action:{id:'action',kind:'restore',status:'succeeded',error_code:null},branch:base});}
    if(url==='workspaces/space/repositories')return page([repository]);
    if(url.startsWith('workspaces/space/branches'))return pageOverride?Response.json(pageOverride):page([deleted?{...base,deleted_at:'2026-12-22T00:00:00Z',restorable_sha:head}:base,locked]);
    if(url.startsWith('repositories/repo/remote-branches?protected=true'))return protection();
    if(url==='repositories/repo/branch-rules')return Response.json({version:1,editable:false,default:rights(true),branches:forbidden?[{name:'fix/024-login',github:null,...rights(false)}]:[]});
    return page([]);
  });
  vi.stubGlobal('fetch',fetcher);
  render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}><BranchesPanel workspaceId="space" role={role} profile={profile} onProfile={vi.fn()} repository={repository}/></QueryClientProvider>);
  expect((await screen.findByRole('tab',{name:'Created from Refline'})).getAttribute('aria-selected')).toBe('true');
  await screen.findByText('fix/024-login');
}
const card=(name:string)=>within(screen.getByText(name).closest('article')!);
const button=(name:string)=>card(name).getByRole<HTMLButtonElement>('button',{name:'Delete branch'});

it('groups the loaded branches in order and keeps Check status for pending operations',async()=>{
  await openRefline('member',undefined,{items:[
    base,{...base,id:'d',branch_name:'fix/deleted',deleted_at:'2026-12-22'},
    {...base,id:'o',branch_name:'fix/open',pull_request:null},
    {...base,id:'p',branch_name:'fix/pending',status:'pending',pull_request:null},
  ],next_cursor:'older'});
  expect(screen.getAllByRole('heading',{level:2}).map(heading=>heading.textContent)).toEqual(['Requires verification 1+','Open 1+','Merged 1+','Deleted 1+']);
  expect(card('fix/pending').getByRole('button',{name:'Check status'})).toBeTruthy();
});

it('omits headings for empty groups',async()=>{
  await openRefline('member');
  expect(screen.getAllByRole('heading',{level:2}).map(heading=>heading.textContent)).toEqual(['Merged 2']);
});

it('deletes a branch from its card, shows the result and restores it',async()=>{
  await openRefline('member');
  fireEvent.click(button('fix/024-login'));
  const dialog=within(screen.getByRole('dialog'));
  expect(deleted).toBe(false);
  fireEvent.click(dialog.getByRole('button',{name:'Delete branch'}));
  expect(await dialog.findByText('The branch has been deleted on GitHub.')).toBeTruthy();
  fireEvent.click(dialog.getByRole('button',{name:'Done'}));
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(await card('fix/024-login').findByText('Deleted')).toBeTruthy();
  expect(card('fix/024-login').queryByRole('button',{name:'Delete branch'})).toBeNull();
  fireEvent.click(card('fix/024-login').getByRole('button',{name:'Restore branch'}));
  const restore=within(screen.getByRole('dialog'));
  expect(posted).toEqual([]);
  fireEvent.click(restore.getByRole('button',{name:'Restore branch'}));
  expect(await restore.findByText('The branch has been restored on GitHub.')).toBeTruthy();
  expect(posted).toEqual([JSON.stringify({head_sha:head})]);
  fireEvent.click(restore.getByRole('button',{name:'Done'}));
  await waitFor(()=>expect(button('fix/024-login').disabled).toBe(false));
});

it('blocks the deletion of a branch that GitHub protects',async()=>{
  await openRefline('member');
  await waitFor(()=>expect(button('release/2').disabled).toBe(true));
  expect(card('release/2').getByText('Protected')).toBeTruthy();
  expect(button('fix/024-login').disabled).toBe(false);
});

it('keeps the list usable when the protection cannot be read',async()=>{
  await openRefline('owner',()=>Response.json({code:'provider_unavailable',message:'GitHub is unavailable'},{status:502}));
  await waitFor(()=>expect(requests('protected=true')).toBe(1));
  expect(button('release/2').disabled).toBe(false);
  expect(screen.queryByRole('alert')).toBeNull();
});

it('offers a viewer no deletion and asks GitHub nothing',async()=>{
  await openRefline('viewer');
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
  expect(requests('protected=true')).toBe(0);
});

it('looks for the first commit of a shown branch, but not for a viewer',async()=>{
  const waiting={items:[{...base,pull_request:null,has_commits:false}],next_cursor:null};
  await openRefline('member',undefined,waiting);
  await waitFor(()=>expect(requests('merge-checks')).toBe(1));
  expect(requests('/branches?repository_id=')).toBe(1);
  expect(card('fix/024-login').getByText('No commits yet')).toBeTruthy();
  cleanup();fetcher.mockClear();
  await openRefline('viewer',undefined,waiting);
  expect(requests('merge-checks')).toBe(0);
});

it('reads the branch rules for a deletion and explains a refusal before anything is sent',async()=>{
  forbidden=true;
  await openRefline('member');
  const reads=()=>fetcher.mock.calls.filter(([url])=>String(url).endsWith('/branch-rules')).length;
  expect(reads()).toBe(0);
  fireEvent.click(button('fix/024-login'));
  const dialog=within(await screen.findByRole('dialog',{hidden:true}));
  expect(await dialog.findByText('You cannot delete fix/024-login. Allowed: Owner.')).toBeTruthy();
  expect(dialog.getByRole<HTMLButtonElement>('button',{name:'Delete branch',hidden:true}).disabled).toBe(true);
  expect(reads()).toBe(1);
});
