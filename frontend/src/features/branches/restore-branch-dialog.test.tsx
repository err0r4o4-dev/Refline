// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import type { components } from '@/lib/api-types';
import type { Profile } from '../auth/api';
import type { BranchOperation } from './branch-operation';
import { RestoreBranchDialog } from './restore-branch-dialog';

type Result=components['schemas']['BranchActionResult'];
type Reply={status?:number;body:unknown}|Error;

const head='1234567'+'0'.repeat(33);
const branch:BranchOperation={id:'branch',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:head,branch_name:'fix/024-login',status:'created',remote_sha:head,has_commits:true,has_new_commits:false,merged_at:null,html_url:null,error_code:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',deleted_at:'2026-12-22T00:00:00Z',restorable_sha:head,task_archived:false,pull_request:null};
const result=(status:Result['action']['status'],error_code:string|null=null):Reply=>({body:{action:{id:'action',kind:'restore',status,error_code},branch} satisfies Result});
const refused=(code:string):Reply=>({status:409,body:{code,message:'server text'}});
let posts:Reply[];
const fetcher=vi.fn<typeof fetch>();
const callbacks={onProfile:vi.fn(),onChanged:vi.fn(async()=>{}),onDismiss:vi.fn()};

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
beforeEach(()=>{
  vi.clearAllMocks();posts=[];
  fetcher.mockImplementation(async input=>{
    if(input==='/api/v1/workspaces/github/installation-url')return Response.json({url:'https://github.com/apps/refline-test/installations/new'});
    const reply=posts.shift();
    if(!reply)throw new Error('unexpected request');
    if(reply instanceof Error)throw reply;
    return Response.json(reply.body,{status:reply.status??200});
  });
  vi.stubGlobal('fetch',fetcher);
  render(<QueryClientProvider client={new QueryClient()}><RestoreBranchDialog branch={branch} profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} {...callbacks}/></QueryClientProvider>);
});
afterEach(()=>{cleanup();vi.unstubAllGlobals();});

const restores=()=>fetcher.mock.calls.filter(([input])=>input==='/api/v1/branches/branch/restore');
const keys=()=>restores().map(([,options])=>new Headers(options?.headers).get('Idempotency-Key'));
async function click(name:string,times=1) {
  const target=screen.getByRole('button',{name});
  await act(async()=>{for(let i=0;i<times;i++)fireEvent.click(target);await new Promise(resolve=>setTimeout(resolve,0));});
}

it('names the branch and its commit and sends nothing until confirmed',()=>{
  expect(screen.getByText('fix/024-login')).toBeTruthy();
  expect(screen.getByText('1234567').title).toBe(head);
  expect(fetcher).not.toHaveBeenCalled();
});

it('restores the commit once after a double click and keeps focus inside',async()=>{
  posts=[result('succeeded')];
  await click('Restore branch',2);
  expect(restores()).toHaveLength(1);
  expect(restores()[0][1]?.body).toBe(JSON.stringify({head_sha:head}));
  expect(screen.getByRole('status').textContent).toBe('The branch has been restored on GitHub.');
  expect(document.activeElement).toBe(screen.getByRole('status'));
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
  expect(screen.queryByRole('button',{name:'Restore branch'})).toBeNull();
});

it('repeats an unconfirmed restore with the same key and never calls it restored',async()=>{
  posts=[result('unknown','github_outcome_unknown'),{status:429,body:{code:'rate_limited',message:'Try again later'}},result('succeeded')];
  await click('Restore branch');
  expect(screen.getByRole('status').textContent).toContain('not yet confirmed');
  await click('Check status');
  expect(screen.getByRole('alert')).toBeTruthy();
  await click('Check status');
  expect(new Set(keys()).size).toBe(1);
  expect(screen.getByRole('status').textContent).toBe('The branch has been restored on GitHub.');
});

it('keeps the key when no answer arrived and uses a new one after a refusal',async()=>{
  posts=[new TypeError('Failed to fetch'),result('failed','github_rejected'),refused('branch_reserved'),result('succeeded')];
  for(let i=0;i<4;i++)await click('Restore branch');
  const [first,second,third,fourth]=keys();
  expect(second).toBe(first);
  expect(new Set([second,third,fourth]).size).toBe(3);
});

it.each([
  ['failed: the commit is gone',result('failed','commit_unavailable'),'last commit of this branch is no longer available'],
  ['failed: another branch',result('failed','branch_exists'),'another commit'],
  ['refused: another branch',refused('branch_exists'),'another commit'],
  ['refused: the name is used',refused('branch_reserved'),'earlier creation attempt'],
  ['failed: the branch moved before the result was confirmed',result('failed','restore_unconfirmed'),'cannot confirm the restoration'],
])('explains a restore that %s and allows another try',async(_,reply,text)=>{
  posts=[reply];
  await click('Restore branch');
  expect(screen.getByRole('alert').textContent).toContain(text);
  expect(screen.getByRole('button',{name:'Restore branch'})).toBeTruthy();
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
});

it.each([
  ['branch_not_deleted','no longer deleted'],['branch_changed','deleted again at another commit'],['restore_unavailable','unknown'],
])('stops offering the restore after %s',async(code,text)=>{
  posts=[refused(code)];
  await click('Restore branch');
  expect(screen.getByRole('alert').textContent).toContain(text);
  expect(screen.queryByRole('button',{name:'Restore branch'})).toBeNull();
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
  await click('Close');
  expect(callbacks.onDismiss).toHaveBeenCalledOnce();
});

it('explains a denial by GitHub with the approval page',async()=>{
  posts=[result('failed','github_denied')];
  await click('Restore branch');
  expect(await screen.findByRole('link',{name:'Open approval page on GitHub'})).toBeTruthy();
});

const art=()=>document.querySelector('.branch-art-form')?.getAttribute('data-state');

it('draws the branch only after GitHub has confirmed the restore',async()=>{
  expect(art()).toBe('planned');
  posts=[new TypeError('Failed to fetch'),result('unknown','github_outcome_unknown'),result('succeeded')];
  await click('Restore branch');
  expect(art()).toBe('unconfirmed');
  await click('Restore branch');
  expect(art()).toBe('unconfirmed');
  await click('Check status');
  expect(art()).toBe('created');
});

it('keeps the drawing of the plan after a refusal',async()=>{
  posts=[result('failed','github_rejected')];
  await click('Restore branch');
  expect(art()).toBe('planned');
});
