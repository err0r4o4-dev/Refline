// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import type { components } from '@/lib/api-types';
import type { Profile } from '../auth/api';
import type { BranchOperation } from './branch-operation';
import { DeleteBranchDialog } from './delete-branch-dialog';

type Result=components['schemas']['BranchActionResult'];
type Reply={status?:number;body:unknown}|Error;

const head='1'.repeat(40);
const branch:BranchOperation={id:'branch',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:head,branch_name:'fix/024-login',status:'created',remote_sha:head,html_url:'https://github.com/acme/api/tree/fix/024-login',error_code:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',deleted_at:null,
  pull_request:{number:7,state:'merged',head_sha:head,html_url:'https://github.com/acme/api/pull/7',merged_at:'2026-12-21T00:00:00Z',merged_by:'user'}};
const result=(status:Result['action']['status'],error_code:string|null=null):Reply=>({body:{action:{id:'action',kind:'delete',status,error_code},branch} satisfies Result});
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
  render(<QueryClientProvider client={new QueryClient()}><DeleteBranchDialog branch={branch} profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} {...callbacks}/></QueryClientProvider>);
});
afterEach(()=>{cleanup();vi.unstubAllGlobals();});

const deletes=()=>fetcher.mock.calls.filter(([input])=>input==='/api/v1/branches/branch/delete');
const keyOf=(index:number)=>new Headers(deletes()[index][1]?.headers).get('Idempotency-Key');
async function click(name:string,times=1) {
  const target=screen.getByRole('button',{name});
  await act(async()=>{for(let i=0;i<times;i++)fireEvent.click(target);await new Promise(resolve=>setTimeout(resolve,0));});
}

it('names the branch and sends nothing until confirmed',()=>{
  expect(screen.getByText('fix/024-login')).toBeTruthy();
  expect(screen.getByRole('link',{name:'View pull request'}).getAttribute('href')).toBe('https://github.com/acme/api/pull/7');
  expect(deletes()).toHaveLength(0);
});

it('deletes the merged head once after a double click and keeps focus inside',async()=>{
  posts=[result('succeeded')];
  await click('Delete branch',2);
  expect(deletes()).toHaveLength(1);
  expect(deletes()[0][1]?.body).toBe(JSON.stringify({head_sha:head}));
  expect(screen.getByRole('status').textContent).toBe('The branch was deleted on GitHub.');
  expect(document.activeElement).toBe(screen.getByRole('status'));
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
});

it('repeats an unconfirmed deletion with the same key and never calls it deleted',async()=>{
  posts=[result('unknown','github_outcome_unknown'),new TypeError('Failed to fetch'),result('succeeded')];
  await click('Delete branch');
  expect(screen.getByRole('status').textContent).toContain('not confirmed');
  await click('Check status');
  expect(screen.getByRole('alert')).toBeTruthy();
  await click('Check status');
  expect(new Set([keyOf(0),keyOf(1),keyOf(2)]).size).toBe(1);
  expect(screen.getByRole('status').textContent).toBe('The branch was deleted on GitHub.');
});

it('keeps the key of an unconfirmed deletion after a refused status check',async()=>{
  posts=[result('unknown'),{status:429,body:{code:'rate_limited',message:'Try again later'}},result('succeeded')];
  await click('Delete branch');await click('Check status');await click('Check status');
  expect(keyOf(2)).toBe(keyOf(0));
});

it.each([
  ['branch_has_new_commits','commits that were not merged'],
  ['branch_in_use','Another open pull request'],
  ['default_branch','default branch'],
])('explains the refusal %s and uses a new key next time',async(code,text)=>{
  posts=[{status:409,body:{code,message:'refused'}},result('succeeded')];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain(text);
  expect(callbacks.onChanged).toHaveBeenCalledOnce();
  await click('Delete branch');
  expect(keyOf(1)).not.toBe(keyOf(0));
});

it('explains a denial by GitHub with the approval page',async()=>{
  posts=[result('failed','github_denied')];
  await click('Delete branch');
  expect(screen.getByRole('alert').textContent).toContain('GitHub App');
  await act(async()=>{await new Promise(resolve=>setTimeout(resolve,0));});
  expect(await screen.findByRole('link',{name:'Open approval page on GitHub'})).toBeTruthy();
});
