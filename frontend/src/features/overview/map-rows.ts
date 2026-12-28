import type { Repository } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import { branchStateForTask,byNewest,isLive,joinBranches,type BranchState } from '../branches/branch-state';
import type { Task } from '../tasks/task-model';

export const dayMs=86_400_000;
export const mapDays=14;
const limit=12;

export type MapScope='recent'|'open';
export type MapRow={branch:BranchOperation;task?:Task;state:BranchState;start:number;end:number|null;clipped:boolean};
export type MapGroup={repository:Repository;baseName:string;rows:MapRow[]};
export type BranchMapData={groups:MapGroup[];more:number};

export function mapRows({branches,tasks,repositories,scope,now,complete=true}:{branches:BranchOperation[];tasks:Task[];repositories:Repository[];scope:MapScope;now:number;complete?:boolean}):BranchMapData {
  const span=mapDays*dayMs;
  const first=now-span;
  const fraction=(time:number)=>Math.max(0,Math.min(1,(time-first)/span));
  const byRepository=new Map(repositories.map(repository=>[repository.id,repository]));
  const byTask=new Map(tasks.map(task=>[task.id,task]));
  const joined=joinBranches(branches);
  const groups=new Map<string,MapGroup>();
  let count=0;

  for(const branch of branches.filter(isLive).sort(byNewest)){
    const repository=byRepository.get(branch.repository_id);
    if(!repository)continue;
    const pull=branch.pull_request;
    const created=Date.parse(branch.created_at);
    const merged=pull?.state==='merged'?Date.parse(pull.merged_at??''):null;
    if(!Number.isFinite(created)||merged!==null&&(scope==='open'||!Number.isFinite(merged)||merged<first))continue;
    if(++count>limit)continue;
    const baseName=branch.base_branch;
    const key=`${repository.id}/${baseName}`;
    const group:MapGroup=groups.get(key)??{repository,baseName,rows:[]};
    groups.set(key,group);
    const task=byTask.get(branch.task_id);
    const state=branchStateForTask(branch,joined.get(branch.task_id),task,complete);
    group.rows.push({branch,task,state,start:fraction(created),end:merged===null?null:fraction(merged),clipped:created<first});
  }
  const ordered=[...groups.values()].sort((a,b)=>Number(b.baseName===b.repository.default_branch)-Number(a.baseName===a.repository.default_branch));
  return {groups:ordered,more:Math.max(0,count-limit)};
}

export function laneEnd({end,clipped}:Pick<MapRow,'end'|'clipped'>,width:number):number {
  const right=Math.max(0,width-8);
  return end===null?right:Math.max(Math.min(right,clipped?11:22),end*right);
}

export function lanePath(row:Pick<MapRow,'start'|'end'|'clipped'>,index:number,width:number):string {
  const {start,end,clipped}=row;
  const right=Math.max(0,width-8);
  const bottom=67+38*index;
  const returning=end!==null;
  const radius=Math.min(11,right/2);
  const minimum=Math.min(right,returning?2*radius:15);
  const finish=laneEnd(row,width);
  const begin=Math.max(0,Math.min(start*right,finish-minimum));
  const launch=clipped?`M0 ${bottom}`:`M${begin} 36V${bottom-radius}Q${begin} ${bottom} ${begin+radius} ${bottom}`;
  return returning?`${launch}H${finish-radius}Q${finish} ${bottom} ${finish} ${bottom-radius}V36`:`${launch}H${right}`;
}
