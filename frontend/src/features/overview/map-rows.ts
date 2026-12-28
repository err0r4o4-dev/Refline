import type { Repository } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import { branchGroup,branchStateForTask,byNewest,isLive,joinBranches,type BranchState } from '../branches/branch-state';
import type { Task } from '../tasks/task-model';

export const dayMs=86_400_000;
export const mapDays=14;
const limit=12;

export type MapScope='recent'|'open';
export type MapRow={branch:BranchOperation;task?:Task;state:BranchState;start:number;end:number|null;clipped:boolean};
export type MapGroup={repository:Repository;baseName:string;rows:MapRow[]};
export type BranchMapData={groups:MapGroup[];more:number};

// Work on the branch is not finished. A branch can outlive its task: nothing reports a merge without a pull request or a
// deletion on GitHub. An open pull request still needs a decision, whatever the state of the task.
export function isOpenBranch(branch:BranchOperation,task:Task|undefined):boolean {
  const pull=branch.pull_request?.state;
  if(!isLive(branch)||pull==='merged')return false;
  return pull==='open'||!branch.task_archived&&!task?.archived_at&&task?.status!=='merged'&&task?.status!=='done';
}

export function mapRows({branches,tasks,repositories,scope,now,complete=true}:{branches:BranchOperation[];tasks:Task[];repositories:Repository[];scope:MapScope;now:number;complete?:boolean}):BranchMapData {
  const span=mapDays*dayMs;
  const first=now-span;
  const fraction=(time:number)=>Math.max(0,Math.min(1,(time-first)/span));
  const byRepository=new Map(repositories.map(repository=>[repository.id,repository]));
  const byTask=new Map(tasks.map(task=>[task.id,task]));
  const joined=joinBranches(branches);
  const groups=new Map<string,MapGroup>();
  let count=0;

  // A merge stays part of the history when its branch is deleted. Unmerged work that was deleted does not.
  const shown=branches.filter(branch=>isLive(branch)||branchGroup(branch)==='deleted'&&branch.pull_request?.state==='merged');
  for(const branch of shown.sort(byNewest)){
    const repository=byRepository.get(branch.repository_id);
    if(!repository)continue;
    const task=byTask.get(branch.task_id);
    if(scope==='open'&&!isOpenBranch(branch,task))continue;
    const pull=branch.pull_request;
    const created=Date.parse(branch.created_at);
    const merged=pull?.state==='merged'?Date.parse(pull.merged_at??''):null;
    if(!Number.isFinite(created)||merged!==null&&(!Number.isFinite(merged)||merged<first))continue;
    if(++count>limit)continue;
    const baseName=branch.base_branch;
    const key=`${repository.id}/${baseName}`;
    const group:MapGroup=groups.get(key)??{repository,baseName,rows:[]};
    groups.set(key,group);
    const branchState=branchStateForTask(branch,joined.get(branch.task_id),task,complete);
    // A finished merge follows its task to Completed. CI that failed or still runs stays visible.
    const state:BranchState=task?.status==='done'&&branchState.key==='branchState.merged'?{tone:'done',key:'status.done'}:branchState;
    group.rows.push({branch,task,state,start:fraction(created),end:merged===null?null:fraction(merged),clipped:created<first});
  }
  const ordered=[...groups.values()].sort((a,b)=>Number(b.baseName===b.repository.default_branch)-Number(a.baseName===a.repository.default_branch));
  return {groups:ordered,more:Math.max(0,count-limit)};
}

function laneEnd({end,clipped}:Pick<MapRow,'end'|'clipped'>,width:number):number {
  const right=Math.max(0,width-8);
  return end===null?right:Math.max(Math.min(right,clipped?11:22),end*right);
}

type Lane=Pick<MapRow,'start'|'end'|'clipped'>;
export type LaneSpan={begin:number;finish:number};
const laneGap=8;

// Where each line leaves its base and where it ends. Dates that are close together would draw one vertical line over
// another, as if one branch left the other, so those lines move apart. Separate dates stay where they are.
export function laneSpans(rows:readonly Lane[],width:number):LaneSpan[] {
  const right=Math.max(0,width-8),radius=Math.min(11,right/2);
  const starts=rows.filter(row=>!row.clipped).length;
  const gap=Math.min(laneGap,Math.max(0,right-15)/Math.max(1,starts));
  const taken:number[]=[];
  // Rows go from new to old, so each older line starts further left and passes no newer one.
  let previous=Infinity,after=starts;
  const begins=rows.map(row=>{
    if(row.clipped)return 0;
    const minimum=Math.min(right,row.end===null?15:2*radius);
    const natural=Math.max(0,Math.min(row.start*right,laneEnd(row,width)-minimum));
    after--;
    previous=Math.max(gap*after,Math.min(natural,previous-gap));
    taken.push(previous);
    return previous;
  });
  return rows.map((row,index)=>{
    const begin=begins[index],natural=laneEnd(row,width);
    if(row.end===null)return {begin,finish:natural};
    const least=Math.min(right,begin+(row.clipped?radius:2*radius));
    const free=(x:number)=>x>=least&&x<=right&&taken.every(other=>Math.abs(other-x)>=gap);
    let finish=Math.max(least,natural);
    for(let distance=0;distance<=right;distance++){
      const found=[natural+distance,natural-distance].find(free);
      if(found!==undefined){finish=found;break;}
    }
    taken.push(finish);
    return {begin,finish};
  });
}

export function lanePath(row:Lane,index:number,width:number,{begin,finish}:LaneSpan=laneSpans([row],width)[0]):string {
  const right=Math.max(0,width-8),radius=Math.min(11,right/2);
  const bottom=67+38*index;
  const launch=row.clipped?`M0 ${bottom}`:`M${begin} 36V${bottom-radius}Q${begin} ${bottom} ${begin+radius} ${bottom}`;
  return row.end!==null?`${launch}H${finish-radius}Q${finish} ${bottom} ${finish} ${bottom-radius}V36`:`${launch}H${right}`;
}
