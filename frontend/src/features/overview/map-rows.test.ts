import { expect,it } from 'vitest';
import type { Repository } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import type { Task } from '../tasks/task-model';
import { lanePath,mapRows,type MapScope } from './map-rows';

const now=Date.parse('2026-12-28T12:00:00Z');
const repo={id:'repo',default_branch:'main'} as Repository;
const task={id:'task',repository_id:repo.id,merge_checks:'failed'} as Task;
const branch=(change:Partial<BranchOperation>={}):BranchOperation=>({
  id:'branch',task_id:task.id,repository_id:repo.id,base_branch:'main',status:'created',
  created_at:'2026-12-20T12:00:00Z',deleted_at:null,pull_request:null,...change,
} as BranchOperation);
const pull=(state:'merged'|'closed',merged_at:string|null=null)=>({state,merged_at,number:7} as NonNullable<BranchOperation['pull_request']>);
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
  expect(map([older,{...newer,deleted_at:'2026-12-26'}]).rows.map(row=>row.state.tone)).toEqual(['merged']);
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
