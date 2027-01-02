import { describe,expect,it } from 'vitest';
import { awaitsGitHub,branchGroup,branchState,branchStateForTask,branchSteps,hasLanded,isLive,isMerged,isUnfinished,joinBranches,mainBranch } from './branch-state';
import type { Repository } from '../auth/api';
import type { BranchOperation } from './branch-operation';

type Pull=NonNullable<BranchOperation['pull_request']>;
const pull=(state:Pull['state']):Pull=>({number:7,state,head_sha:'sha',html_url:'https://github.com/acme/api/pull/7',merged_at:state==='merged'?'2026-12-20T00:00:00Z':null,merged_by:null});
let count=0;
const branch=(change:Partial<BranchOperation>={}):BranchOperation=>({id:`branch-${++count}`,workspace_id:'workspace',task_id:'task',repository_id:'repo',branch_name:'fix/001-login',base_branch:'main',base_sha:'sha',status:'created',remote_sha:'sha',has_commits:false,task_archived:false,html_url:null,error_code:null,pull_request:null,deleted_at:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',...change} as BranchOperation);

describe('branchState',()=>{
  it.each([
    [null,'failed',{tone:'branch',key:'branchState.none'}],
    [pull('open'),'failed',{tone:'open',key:'branchState.open',number:7}],
    [pull('closed'),'failed',{tone:'branch',key:'branchState.closed'}],
    [pull('merged'),undefined,{tone:'merged',key:'branchState.merged'}],
    [pull('merged'),'passed',{tone:'merged',key:'branchState.merged'}],
    [pull('merged'),'none',{tone:'merged',key:'branchState.merged'}],
    [pull('merged'),'unavailable',{tone:'merged',key:'branchState.merged'}],
    [pull('merged'),'waiting',{tone:'merged',key:'branchState.waiting'}],
    [pull('merged'),'failed',{tone:'failed',key:'branchState.failed'}],
  ] as const)('reads %j with checks %s',(pull_request,checks,expected)=>{
    expect(branchState(branch({pull_request}),checks)).toEqual(expected);
  });
});

it('turns blue with the first commit and leaves later states to the pull request',()=>{
  expect(branchState(branch({has_commits:true}))).toEqual({tone:'open',key:'branchState.commits'});
  expect(branchState(branch({has_commits:true,pull_request:pull('open')}))).toEqual({tone:'open',key:'branchState.open',number:7});
  expect(branchState(branch({has_commits:true,pull_request:pull('closed')}))).toEqual({tone:'branch',key:'branchState.closed'});
  expect(branchState(branch({has_commits:true,pull_request:pull('merged')}))).toEqual({tone:'merged',key:'branchState.merged'});
});

it('treats a merge without a pull request as merged, unless a pull request is open',()=>{
  const direct={has_commits:true,merged_at:day(21)};
  expect(branchState(branch(direct))).toEqual({tone:'merged',key:'branchState.merged'});
  expect(branchState(branch({...direct,pull_request:pull('closed')}))).toEqual({tone:'merged',key:'branchState.merged'});
  expect(branchState(branch({...direct,pull_request:pull('open')}))).toEqual({tone:'open',key:'branchState.open',number:7});
  expect(branchGroup(branch(direct))).toBe('merged');
  expect(branchGroup(branch({...direct,pull_request:pull('open')}))).toBe('open');
  expect(branchGroup(branch({...direct,deleted_at:day(22)}))).toBe('deleted');
  expect(branchSteps(branch(direct)).map(step=>step.id)).toEqual(['base','branch','merged']);
  expect(mainBranch([branch(direct)],true)).toBeNull();
});

it('keeps asking GitHub about every branch that can still change there',()=>{
  for(const change of [{},{has_commits:true},{pull_request:pull('open')},{has_commits:true,merged_at:day(21)}] as const)expect(awaitsGitHub(branch(change),{items:[],complete:false})).toBe(true);
  for(const change of [{task_archived:true},{deleted_at:day(21)},{status:'unknown'}] as const)expect(awaitsGitHub(branch(change),{items:[],complete:false})).toBe(false);
});

it('asks about a merged branch for 14 days, and about its new commits until they are merged',()=>{
  const all={items:[],complete:false},merged=branch({pull_request:pull('merged')}),now=Date.parse(day(21));
  expect(awaitsGitHub(merged,all,now)).toBe(true);
  expect(awaitsGitHub(merged,all,now+14*86_400_000)).toBe(false);
  expect(awaitsGitHub({...merged,has_new_commits:true},all,now+14*86_400_000)).toBe(true);
  expect(awaitsGitHub({...merged,deleted_at:day(21)},all,now)).toBe(false);
});

it('shows new commits after a merge as open work',()=>{
  const reopened=branch({pull_request:pull('merged'),has_new_commits:true}),expected={tone:'open',key:'branchState.newCommits'};
  for(const checks of [undefined,'failed','waiting'] as const)expect(branchState(reopened,checks)).toEqual(expected);
  expect(branchGroup(reopened)).toBe('open');
  expect(hasLanded(reopened)).toBe(false);
  expect(isUnfinished(reopened)).toBe(true);
  // The merge dialog and the rules for a deletion still see the merge.
  expect(isMerged(reopened)).toBe(true);
  const selection=joinBranches([reopened,branch({pull_request:pull('merged'),created_at:'2026-12-19T00:00:00Z'})]).get('task');
  expect(selection?.checked).toBe(reopened.id);
  expect(branchStateForTask(reopened,selection,{repository_id:'repo',merge_checks:'failed'},true)).toEqual(expected);
});

it('stops asking about branches of a repository that Refline cannot read',()=>{
  const repositories=(state:string,complete=true)=>({items:[{id:'repo',state}] as Repository[],complete});
  expect(awaitsGitHub(branch(),repositories('active'))).toBe(true);
  expect(awaitsGitHub(branch(),repositories('unavailable'))).toBe(false);
  // The list has no disconnected repositories. While it is incomplete, a missing one can still be active.
  expect(awaitsGitHub(branch({repository_id:'other'}),repositories('active'))).toBe(false);
  expect(awaitsGitHub(branch({repository_id:'other'}),repositories('active',false))).toBe(true);
});

it('counts a branch as live only while GitHub has it',()=>{
  expect(isLive(branch())).toBe(true);
  expect(isLive(branch({deleted_at:'2026-12-21T00:00:00Z'}))).toBe(false);
  for(const status of ['pending','failed','conflict','unknown'] as const)expect(isLive(branch({status}))).toBe(false);
});

const day=(date:number)=>`2026-12-${date}T00:00:00Z`;
it.each([
  [{status:'conflict'},'check'],[{status:'pending'},'check'],[{status:'failed'},'check'],[{status:'unknown'},'check'],
  [{},'open'],[{pull_request:pull('merged')},'merged'],[{deleted_at:day(21),pull_request:pull('merged')},'deleted'],
] as const)('groups %o under %s',(change,group)=>expect(branchGroup(branch(change))).toBe(group));

describe('joinBranches',()=>{
  it('shows the newest live branch and counts the others',()=>{
    const old=branch({created_at:day(10)}),fresh=branch({created_at:day(12)}),failed=branch({created_at:day(14),status:'failed'});
    expect(joinBranches([failed,fresh,old]).get('task')).toEqual({shown:fresh,others:1,checked:null,mergedCount:0});
  });
  it('has no branch to show when every branch is deleted',()=>{
    expect(joinBranches([branch({deleted_at:day(15)}),branch({deleted_at:day(16)})]).get('task')).toEqual({shown:null,others:0,checked:null,mergedCount:0});
  });
  it('gives CI to the newest merged branch, also when it is deleted',()=>{
    const old=branch({created_at:day(10),pull_request:pull('merged')}),fresh=branch({created_at:day(12),pull_request:pull('merged'),deleted_at:day(15)});
    expect(joinBranches([old,fresh]).get('task')).toEqual({shown:old,others:0,checked:fresh.id,mergedCount:2});
  });
  it('orders by creation, not by the order of the list',()=>{
    const old=branch({created_at:day(10)}),fresh=branch({created_at:day(12)});
    expect(joinBranches([old,fresh]).get('task')?.shown).toBe(fresh);
    expect(joinBranches([fresh,old]).get('task')?.shown).toBe(fresh);
    // The same second, with and without a fraction, is ordered as time and then by ID.
    const exact=branch({id:'a',created_at:'2026-12-20T00:00:00Z'}),later=branch({id:'b',created_at:'2026-12-20T00:00:00.5Z'}),same=branch({id:'c',created_at:'2026-12-20T00:00:00.5Z'});
    expect(joinBranches([same,later,exact]).get('task')?.shown).toBe(same);
    expect(joinBranches([later,exact]).get('task')?.shown).toBe(later);
  });
  it('keeps the branches of each task apart',()=>{
    const one=branch({task_id:'one'}),two=branch({task_id:'two'}),joined=joinBranches([one,two]);
    expect([joined.get('one')?.shown,joined.get('two')?.shown,joined.get('three')]).toEqual([one,two,undefined]);
  });
});

describe('branchSteps',()=>{
  const steps=(change:Partial<BranchOperation>)=>branchSteps(branch(change)).map(step=>[step.id,step.tone,step.done]);
  it.each([
    ['without a pull request',{},[['base','main',true],['branch','branch',true],['next','future',false]]],
    ['with an open one',{pull_request:pull('open')},[['base','main',true],['branch','open',true],['pull','open',true],['next','future',false]]],
    ['with a closed one',{pull_request:pull('closed')},[['base','main',true],['branch','branch',true],['pull','branch',true],['next','future',false]]],
    ['that is merged',{pull_request:pull('merged')},[['base','main',true],['branch','merged',true],['pull','merged',true],['merged','main',true]]],
    // A deleted branch cannot be merged, so no step is promised.
    ['that is deleted',{deleted_at:'2026-12-21T00:00:00Z'},[['base','main',true],['branch','branch',true]]],
  ] as const)('lists the steps of a branch %s',(_,change,expected)=>{expect(steps(change)).toEqual(expected);});
  it('has no steps for a branch that GitHub has not confirmed',()=>{
    for(const status of ['pending','failed','conflict','unknown'] as const)expect(steps({status})).toEqual([]);
  });
});

it('names a main branch only when exactly one is unmerged and the list is complete',()=>{
  const open=branch(),merged=branch({pull_request:pull('merged')}),gone=branch({deleted_at:day(15)}),failed=branch({status:'failed'});
  expect(mainBranch([merged,open,gone,failed],true)).toBe(open);
  expect(mainBranch([merged,open,gone,failed],false)).toBeNull();
  expect(mainBranch([open,branch()],true)).toBeNull();
  expect(mainBranch([merged,gone,failed],true)).toBeNull();
});
