// @vitest-environment jsdom
import { QueryClient,QueryClientProvider,useQuery } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { components } from '@/lib/api-types';
import { BranchOperationCard,type BranchOperation } from './branch-operation';

type Checks=components['schemas']['MergeChecks'];

const mergedAt='2026-12-24T10:00:00Z',minute=60_000;
const branch:BranchOperation={id:'branch',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'develop',base_sha:'sha',branch_name:'fix/024-login',status:'created',remote_sha:'sha',has_commits:true,has_new_commits:false,merged_at:null,html_url:'https://github.com/acme/api/tree/fix/024-login',error_code:null,created_by:'user',created_at:mergedAt,updated_at:mergedAt,pull_request:{number:7,state:'merged',head_sha:'sha',html_url:'https://github.com/acme/api/pull/7',merged_at:mergedAt,merged_by:'user'},deleted_at:null,restorable_sha:null,task_archived:false};
const ci=(state:Checks['state'],denied=false):Checks=>({state,denied,total:state==='none'||state==='unavailable'?0:1,items:state==='none'||state==='unavailable'?[]:[{name:'build',state,url:'https://github.com/acme/api/actions/runs/1',provider:'github_actions'}]});

let replies:(Checks|null|Error|Response)[];
let current:BranchOperation;
let unmerged:components['schemas']['MergeChanges']|null;
const refreshed=vi.fn(async()=>[]);
const fetcher=vi.fn<typeof fetch>();
beforeEach(()=>{
  vi.useFakeTimers();vi.setSystemTime(Date.parse(mergedAt)+minute);
  fetcher.mockReset();refreshed.mockClear();current=branch;unmerged=null;
  // The last reply repeats, so a test lists only the replies that differ.
  fetcher.mockImplementation(async input=>{
    if(input==='/api/v1/workspaces/github/installation-url')return Response.json({url:'https://github.com/apps/refline-test/installations/new'});
    if(input!=='/api/v1/branches/branch/merge')throw new Error(`unexpected request: ${String(input)}`);
    const reply=replies.length>1?replies.shift():replies[0];
    if(reply instanceof Error)throw reply;
    if(reply instanceof Response)return reply.clone();
    return Response.json({branch:current,action:null,head_sha:'sha',mergeability:'none',methods:[],changes:unmerged,checks:reply});
  });
  vi.stubGlobal('fetch',fetcher);
});
afterEach(()=>{cleanup();vi.useRealTimers();vi.unstubAllGlobals();});

function List() {useQuery({queryKey:['branch-operations','user','space','task'],queryFn:refreshed});return null;}
const pass=(time:number)=>act(async()=>{await vi.advanceTimersByTimeAsync(time);});
async function show(...next:typeof replies) {
  replies=next;
  render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}><List/><BranchOperationCard branch={branch} userId="user"/></QueryClientProvider>);
  await pass(50);
}

it('follows CI of the base branch after a merge until it finishes',async()=>{
  await show(ci('running'),ci('passed'));
  expect(screen.getByText('CI on develop after the merge')).toBeTruthy();
  expect(screen.getByRole('link',{name:'build'})).toBeTruthy();
  expect(screen.getByText('Running')).toBeTruthy();
  expect(screen.queryByRole('button')).toBeNull();
  await pass(10_050);
  expect(screen.getByText('CI passed.')).toBeTruthy();
  await pass(minute);
  expect(fetcher).toHaveBeenCalledTimes(2);
});

it('waits for CI that has not started, then accepts that there is none',async()=>{
  await show(ci('none'));
  expect(screen.getByText('Waiting for CI to start…')).toBeTruthy();
  await pass(minute+10_000);
  expect(screen.getByText('This commit has no CI checks.')).toBeTruthy();
  const count=fetcher.mock.calls.length;
  await pass(minute);
  expect(fetcher).toHaveBeenCalledTimes(count);
});

it('follows slow CI until it finishes, however long ago the merge was',async()=>{
  vi.setSystemTime(Date.parse(mergedAt)+31*minute);
  await show(ci('running'),ci('failed'));
  expect(screen.queryByRole('button')).toBeNull();
  await pass(10_050);
  expect(screen.getByText('CI failed: 1 of 1 checks.')).toBeTruthy();
});

it('keeps the last result after a failed reading and continues by itself',async()=>{
  await show(ci('running'),new Error('offline'),ci('passed'));
  await pass(10_050);
  expect(screen.getByText('CI is still running.')).toBeTruthy();
  expect(screen.getByRole('alert')).toBeTruthy();
  await pass(10_050);
  expect(screen.getByText('CI passed.')).toBeTruthy();
  expect(screen.queryByRole('alert')).toBeNull();
});

it('leads to the approval page when the App may not read CI',async()=>{
  await show(ci('unavailable',true));
  await pass(50);
  expect(screen.getByText('Unable to read the CI result. Please check it on GitHub.')).toBeTruthy();
  expect(screen.getByRole('link',{name:'Open approval page on GitHub'})).toBeTruthy();
});

it('shows nothing when the merge commit is unknown',async()=>{
  await show(null);
  expect(screen.queryByText('CI on develop after the merge')).toBeNull();
});

it.each([
  ['open',{number:8,state:'open' as const}],
  ['merged',{number:8,state:'merged' as const}],
])('refreshes the card instead of showing CI of a newer pull request that is %s',async(_,newer)=>{
  current={...branch,pull_request:{...branch.pull_request!,...newer}};
  await show(ci('running'));
  expect(screen.queryByText('Running')).toBeNull();
  expect(refreshed).toHaveBeenCalledTimes(2);
  await pass(minute);
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it('does not refresh the card for its own merge',async()=>{
  await show(ci('passed'));
  expect(refreshed).toHaveBeenCalledTimes(1);
});

it('waits 5 minutes after a 429 response, then continues',async()=>{
  await show(ci('running'),Response.json({code:'rate_limited',message:'Try again later'},{status:429}),ci('passed'));
  await pass(10_050);
  expect(screen.getByRole('alert')).toBeTruthy();
  for(let i=0;i<4;i++){fireEvent.pointerMove(window);await pass(minute);}
  expect(fetcher).toHaveBeenCalledTimes(2);
  await pass(minute+50);
  expect(fetcher).toHaveBeenCalledTimes(3);
  expect(screen.getByText('CI passed.')).toBeTruthy();
});

it('does not start the wait again when the user returns during it',async()=>{
  await show(ci('running'),Response.json({code:'rate_limited',message:'Try again later'},{status:429}),ci('passed'));
  // The wait began after 10 seconds. The user becomes idle after 5 minutes and returns shortly before it ends.
  await pass(5*minute);
  await pass(5_000);
  expect(fetcher).toHaveBeenCalledTimes(2);
  fireEvent.pointerMove(window);
  await pass(5_050);
  expect(fetcher).toHaveBeenCalledTimes(3);
});

it('continues soon when the user returns after the wait',async()=>{
  await show(ci('running'),Response.json({code:'rate_limited',message:'Try again later'},{status:429}),ci('passed'));
  await pass(5*minute);
  await pass(minute);
  expect(fetcher).toHaveBeenCalledTimes(2);
  fireEvent.pointerMove(window);
  await pass(10_050);
  expect(fetcher).toHaveBeenCalledTimes(3);
});

it('stops for an idle user and continues with the next input',async()=>{
  await show(ci('running'));
  await pass(5*minute);
  const count=fetcher.mock.calls.length;
  await pass(5*minute);
  expect(fetcher).toHaveBeenCalledTimes(count);
  fireEvent.pointerMove(window);
  await pass(10_050);
  expect(fetcher).toHaveBeenCalledTimes(count+1);
});

const newCommits=(count:number)=>({commits:[],files:[],total_commits:count,total_files:1,files_truncated:false});
async function showCard(canWrite:boolean,onMerge=vi.fn()) {
  replies=[ci('none')];vi.setSystemTime(Date.parse(mergedAt)+3*minute);
  render(<QueryClientProvider client={new QueryClient({defaultOptions:{queries:{retry:false}}})}><BranchOperationCard branch={branch} userId="user" canWrite={canWrite} onMerge={onMerge}/></QueryClientProvider>);
  await pass(50);
  return onMerge;
}

it('offers a new pull request when a merged branch has new commits',async()=>{
  unmerged=newCommits(2);
  const onMerge=await showCard(true);
  expect(screen.getByText('2 new commits have not been merged.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button',{name:'Open new pull request'}));
  expect(onMerge).toHaveBeenCalledOnce();
});

it('shows new commits of a merged branch to a viewer without offering a pull request',async()=>{
  unmerged=newCommits(1);
  await showCard(false);
  expect(screen.getByText('1 new commit has not been merged.')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Open new pull request'})).toBeNull();
  expect(screen.getByRole('button',{name:'View changes'})).toBeTruthy();
});

it('offers no new pull request when everything is merged',async()=>{
  await showCard(true);
  expect(screen.getByText('This commit has no CI checks.')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Open new pull request'})).toBeNull();
});

it('shows new commits when the merge commit is unknown',async()=>{
  unmerged=newCommits(1);
  await show(null);
  expect(screen.getByText('1 new commit has not been merged.')).toBeTruthy();
  expect(screen.queryByText('CI on develop after the merge')).toBeNull();
});

it('reads the commits again when the branch gets new ones',async()=>{
  replies=[ci('passed')];
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  const card=(shown:BranchOperation)=><QueryClientProvider client={client}><BranchOperationCard branch={shown} userId="user" canWrite onMerge={vi.fn()}/></QueryClientProvider>;
  const {rerender}=render(card(branch));
  await pass(50);
  expect(screen.getByText('CI passed.')).toBeTruthy();
  expect(screen.queryByRole('button',{name:'Open new pull request'})).toBeNull();
  unmerged=newCommits(2);
  rerender(card({...branch,has_new_commits:true}));
  await pass(50);
  expect(screen.getByText('2 new commits have not been merged.')).toBeTruthy();
  expect(screen.getByRole('button',{name:'Open new pull request'})).toBeTruthy();
});
