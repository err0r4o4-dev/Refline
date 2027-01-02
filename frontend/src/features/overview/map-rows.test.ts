import { expect,it } from 'vitest';
import type { Repository } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import type { Task } from '../tasks/task-model';
import { lanePath,laneSpans,mapRows,type MapScope } from './map-rows';

const now=Date.parse('2026-12-28T12:00:00Z');
const repo={id:'repo',default_branch:'main'} as Repository;
const task={id:'task',repository_id:repo.id,merge_checks:'failed'} as Task;
const branch=(change:Partial<BranchOperation>={}):BranchOperation=>({
  id:'branch',task_id:task.id,repository_id:repo.id,base_branch:'main',status:'created',
  created_at:'2026-12-20T12:00:00Z',deleted_at:null,pull_request:null,...change,
} as BranchOperation);
const pull=(state:'open'|'merged'|'closed',merged_at:string|null=null)=>({state,merged_at,number:7} as NonNullable<BranchOperation['pull_request']>);
const merged=pull('merged','2026-12-24T12:00:00Z');
const map=(branches:BranchOperation[],scope:MapScope='recent',repositories=[repo])=>{
  const data=mapRows({branches,tasks:[task],repositories,scope,now});
  return {...data,rows:data.groups.flatMap(group=>group.rows)};
};

it('lists live branches newest first, including multiple branches of one task',()=>{
  const older=branch({id:'older'});
  const newer=branch({id:'newer',created_at:'2026-12-24T12:00:00Z'});
  expect(map([older,newer]).rows.map(row=>[row.branch.id,row.task?.id])).toEqual([['newer','task'],['older','task']]);
});

it('omits unconfirmed creations, deletions and branches of unloaded repositories',()=>{
  const hidden=[branch({status:'pending'}),branch({status:'failed'}),branch({status:'unknown'}),branch({status:'conflict'}),branch({deleted_at:'2026-12-21'}),branch({repository_id:'missing',base_branch:'other'})];
  expect(map(hidden)).toEqual({groups:[],rows:[],more:0});
});

it('keeps a merge after its branch is deleted, but no unmerged deletion',()=>{
  const deleted_at='2026-12-25T12:00:00Z';
  const kept=branch({id:'kept',deleted_at,pull_request:merged});
  const gone=[branch({deleted_at}),branch({deleted_at,pull_request:pull('closed')}),branch({deleted_at,pull_request:pull('merged','2026-12-13T12:00:00Z')})];
  expect(map([kept,...gone]).rows.map(row=>[row.branch.id,row.end!==null])).toEqual([['kept',true]]);
  expect(map([kept,...gone],'open').rows).toEqual([]);
});

it('includes non-default bases and leaves out old or undated merges',()=>{
  const open=branch({id:'open',base_branch:'develop'});
  const closed=branch({id:'closed',base_branch:'develop',pull_request:merged});
  const outside=[branch({pull_request:pull('merged','2026-12-13T12:00:00Z')}),branch({pull_request:pull('merged')})];
  expect(map([open,closed,...outside]).groups).toMatchObject([{baseName:'develop',rows:[{branch:open},{branch:closed}]}]);
  expect(map([open,closed,...outside],'open').groups).toMatchObject([{baseName:'develop',rows:[{branch:open}]}]);
});

it('keeps the same base name distinct across repositories',()=>{
  const legacy={...repo,id:'legacy'};
  const data=map([branch(),branch({id:'legacy-work',repository_id:legacy.id})],'recent',[repo,legacy]);
  expect(data.groups.map(group=>`${group.repository.id}/${group.baseName}`).sort()).toEqual(['legacy/main','repo/main']);
});

it('draws an older open branch from the left and treats a closed PR as unmerged',()=>{
  const open=branch({created_at:'2026-12-01T12:00:00Z',pull_request:pull('closed')});
  expect(map([open,branch({pull_request:merged})],'open').rows).toMatchObject([
    {start:0,end:null,clipped:true,state:{tone:'branch',key:'branchState.closed'}},
  ]);
});

it.each([
  ['merged',{status:'merged'}],
  ['completed',{status:'done'}],
  ['archived',{status:'todo',archived_at:'2026-12-26T12:00:00Z'}],
] as [string,Partial<Task>][])('leaves the branch of a %s task out of Open only, unless its pull request is open',(_,change)=>{
  const ids=(source:BranchOperation,scope:MapScope)=>mapRows({branches:[source],tasks:[{...task,...change}],repositories:[repo],scope,now})
    .groups.flatMap(group=>group.rows.map(row=>row.branch.id));
  expect(ids(branch(),'open')).toEqual([]);
  expect(ids(branch({has_commits:true}),'open')).toEqual([]);
  expect(ids(branch({pull_request:pull('closed')}),'open')).toEqual([]);
  expect(ids(branch({pull_request:pull('open')}),'open')).toEqual(['branch']);
  expect(ids(branch(),'recent')).toEqual(['branch']);
});

it('leaves the branch of an archived task out of Open only when the task is not loaded',()=>{
  const archived=branch({task_id:'unknown',task_archived:true});
  expect(map([archived],'open').rows).toEqual([]);
  expect(map([{...archived,pull_request:pull('open')}],'open').rows).toHaveLength(1);
  expect(map([branch({task_id:'unknown'})],'open').rows).toHaveLength(1);
});

it('ends the line of a merge without a pull request and leaves it out of Open only',()=>{
  const direct=branch({has_commits:true,merged_at:'2026-12-24T12:00:00Z'});
  expect(map([direct]).rows).toMatchObject([{end:10/14,state:{tone:'merged',key:'branchState.merged'}}]);
  expect(map([{...direct,deleted_at:'2026-12-25T12:00:00Z'}]).rows).toHaveLength(1);
  expect(map([direct],'open').rows).toEqual([]);
  expect(map([{...direct,merged_at:'2026-12-13T12:00:00Z'}]).rows).toEqual([]);
  expect(map([{...direct,pull_request:pull('open')}],'open').rows).toMatchObject([{end:null}]);
});

it('continues the line of a merged branch with new commits and keeps it in Open only',()=>{
  const reopened=branch({pull_request:pull('merged','2026-12-10T12:00:00Z'),has_new_commits:true});
  for(const scope of ['recent','open'] as const)expect(map([reopened],scope).rows).toMatchObject([{end:null,state:{tone:'open',key:'branchState.newCommits'}}]);
});

it('does not count finished branches toward the limit of Open only',()=>{
  const finished=Array.from({length:12},(_,index)=>branch({id:`finished-${index}`,task_archived:true,created_at:'2026-12-24T12:00:00Z'}));
  expect(map([...finished,branch()],'open')).toMatchObject({more:0,rows:[{branch:{id:'branch'}}]});
});

it('clamps a future creation and keeps a branch without a loaded task',()=>{
  const future=branch({created_at:'2026-12-29T12:00:00Z',task_id:'unknown'});
  expect(map([future]).rows[0]).toMatchObject({start:1,end:null,clipped:false});
  expect(map([future]).rows[0].task).toBeUndefined();
});

it('shows task-level CI on the newest merged row without coloring an unverified branch as failed',()=>{
  const older=branch({id:'older',pull_request:merged});
  const newer=branch({id:'newer',created_at:'2026-12-22T12:00:00Z',pull_request:merged});
  expect(map([older,newer]).rows.map(row=>row.state)).toEqual([
    {tone:'merged',key:'branchState.taskFailed'},{tone:'merged',key:'branchState.merged'},
  ]);
  expect(map([older,{...newer,deleted_at:'2026-12-26'}]).rows.map(row=>row.state.key)).toEqual(['branchState.taskFailed','branchState.merged']);
});

it('uses branch-level failed styling only when the matching merged branch is the sole CI source',()=>{
  const source=branch({pull_request:merged});
  expect(map([source]).rows[0].state).toEqual({tone:'failed',key:'branchState.failed'});
  const incomplete=mapRows({branches:[source],tasks:[task],repositories:[repo],scope:'recent',now,complete:false});
  expect(incomplete.groups[0].rows[0].state).toEqual({tone:'merged',key:'branchState.taskFailed'});
  const legacy={...repo,id:'legacy'};
  expect(map([branch({repository_id:legacy.id,pull_request:merged})],'recent',[repo,legacy]).rows[0].state)
    .toEqual({tone:'merged',key:'branchState.merged'});
});

it('shows a merged branch of a completed task as Completed',()=>{
  const state=(change:Partial<Task>,source=branch({pull_request:merged}))=>
    mapRows({branches:[source],tasks:[{...task,merge_checks:null,...change} as Task],repositories:[repo],scope:'recent',now}).groups[0].rows[0].state;
  expect(state({status:'done'})).toEqual({tone:'done',key:'status.done'});
  expect(state({status:'done',merge_checks:'passed'})).toEqual({tone:'done',key:'status.done'});
  expect(state({status:'merged'})).toEqual({tone:'merged',key:'branchState.merged'});
  // CI that failed or still runs stays visible, and so does a branch that is not merged.
  expect(state({status:'done',merge_checks:'failed'})).toEqual({tone:'failed',key:'branchState.failed'});
  expect(state({status:'done',merge_checks:'waiting'})).toEqual({tone:'merged',key:'branchState.waiting'});
  expect(state({status:'done'},branch())).toEqual({tone:'branch',key:'branchState.none'});
});

it('limits the map to the newest 12 and labels their actual base',()=>{
  const branches=Array.from({length:13},(_,index)=>branch({id:String(index).padStart(2,'0')}));
  const data=map(branches,'recent',[repo,{...repo,id:'other',default_branch:'trunk'}]);
  expect(data.rows).toHaveLength(12);
  expect(data.rows.at(-1)?.branch.id).toBe('01');
  expect(data).toMatchObject({more:1,groups:[{baseName:'main'}]});
});

it.each([
  [{start:.25,end:.75,clipped:false},'M50 36V56Q50 67 61 67H139Q150 67 150 56V36'],
  [{start:.25,end:null,clipped:false},'M50 36V56Q50 67 61 67H200'],
  [{start:0,end:null,clipped:true},'M0 67H200'],
  [{start:0,end:.75,clipped:true},'M0 67H139Q150 67 150 56V36'],
  [{start:1,end:1,clipped:false},'M178 36V56Q178 67 189 67H189Q200 67 200 56V36'],
  [{start:1,end:null,clipped:false},'M185 36V56Q185 67 196 67H200'],
] as const)('draws %o inside a 208px track',(row,path)=>expect(lanePath(row,0,208)).toBe(path));

type Lane=Parameters<typeof laneSpans>[0][number];
const open=(start:number):Lane=>({start,end:null,clipped:false}),back=(start:number,end:number):Lane=>({start,end,clipped:false});
// The x of every vertical line between the base line and a row.
const verticals=(rows:Lane[],width:number)=>laneSpans(rows,width).flatMap(({begin,finish},index)=>[...(rows[index].clipped?[]:[begin]),...(rows[index].end===null?[]:[finish])]).sort((a,b)=>a-b);
const gaps=(values:number[])=>values.slice(1).map((value,index)=>value-values[index]);

it.each([
  ['branches created together',[open(.5),open(.5),open(.5)]],
  ['branches created today',[open(1),open(1),open(.99)]],
  ['branches merged together',[back(.6,.8),back(.5,.8),back(.4,.8)]],
  ['a branch created when another is merged',[open(.5),back(.2,.5)]],
  ['branches created at the left edge',[open(.01),open(.01),open(0)]],
  ['twelve branches of one day',Array.from({length:12},()=>open(1))],
] as const)('keeps the lines apart for %s',(_,rows)=>{
  const xs=verticals([...rows],548);
  expect(Math.min(...gaps(xs))).toBeGreaterThanOrEqual(8);
  expect(xs[0]).toBeGreaterThanOrEqual(0);
  expect(xs.at(-1)).toBeLessThanOrEqual(540);
});

it('starts an older branch to the left of a newer one and leaves separate dates in place',()=>{
  const [newer,older]=laneSpans([open(.5),open(.5)],208);
  expect([newer.begin,older.begin]).toEqual([100,92]);
  expect(laneSpans([open(.75),back(.25,.5)],208)).toEqual([{begin:150,finish:200},{begin:50,finish:100}]);
});

it('stays inside a track that is too narrow for the full distance',()=>{
  const xs=verticals(Array.from({length:12},()=>open(1)),60);
  expect(xs[0]).toBeGreaterThanOrEqual(0);
  expect(xs.at(-1)).toBeLessThanOrEqual(52);
  expect(Math.min(...gaps(xs))).toBeGreaterThan(0);
});
