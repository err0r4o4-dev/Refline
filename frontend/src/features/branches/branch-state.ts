import type { MessageKey } from '@/lib/i18n/messages/en';
import type { Repository } from '../auth/api';
import type { Task } from '../tasks/task-model';
import { mergeable,type BranchOperation } from './branch-operation';

export type BranchTone='branch'|'open'|'merged'|'done'|'failed';
export type BranchState={tone:BranchTone;key:MessageKey;number?:number};
export type BranchGroup='check'|'open'|'merged'|'deleted';

// A pull request that is open again takes precedence over a merge that Refline found without one.
export function isMerged({pull_request:pull,merged_at}:BranchOperation):boolean {
  return pull?.state==='merged'||!!merged_at&&pull?.state!=='open';
}

// Merged, and nobody has pushed new commits since.
export function hasLanded(branch:BranchOperation):boolean {return isMerged(branch)&&!branch.has_new_commits;}

export function mergedAt(branch:BranchOperation):string|null {
  if(!isMerged(branch))return null;
  return (branch.pull_request?.state==='merged'?branch.pull_request.merged_at:branch.merged_at)??null;
}

export function branchGroup(branch:BranchOperation):BranchGroup {
  if(branch.status!=='created')return 'check';
  if(branch.deleted_at)return 'deleted';
  return hasLanded(branch)?'merged':'open';
}

// Created and not deleted, so GitHub has confirmed that it exists.
export function isLive(branch:BranchOperation):boolean {return branch.status==='created'&&!branch.deleted_at;}

// Live work that its base does not have yet, also after an earlier merge.
export function isUnfinished(branch:BranchOperation):boolean {return isLive(branch)&&!hasLanded(branch);}

// The list leaves out disconnected repositories, so only a complete one shows that a repository is gone.
export type KnownRepositories={items:Pick<Repository,'id'|'state'>[];complete:boolean};

// An open page reads its repositories again at this pace, so that it notices when one returns.
export const repositoryPace=120_000;

// The server looks for the first new commits this long after a merge.
const mergedWatch=14*86_400_000;

// Someone can push to, merge or delete the branch on GitHub. The server skips the other branches too.
export function awaitsGitHub(branch:BranchOperation,repositories:KnownRepositories,now=Date.now()):boolean {
  const repository=repositories.items.find(item=>item.id===branch.repository_id);
  const readable=repository?repository.state==='active':!repositories.complete;
  const pull=branch.pull_request;
  const changeable=pull?.state!=='merged'||branch.has_new_commits||!!pull.merged_at&&now-Date.parse(pull.merged_at)<mergedWatch;
  return readable&&isLive(branch)&&!branch.task_archived&&changeable;
}

// The API reports CI per task, so only the caller knows whether the checks belong to this branch.
export function branchState(branch:BranchOperation,checks?:Task['merge_checks']):BranchState {
  const pull=branch.pull_request;
  if(branch.has_new_commits)return {tone:'open',key:'branchState.newCommits'};
  if(pull?.state!=='merged'&&isMerged(branch))return {tone:'merged',key:'branchState.merged'};
  if(!pull)return branch.has_commits?{tone:'open',key:'branchState.commits'}:{tone:'branch',key:'branchState.none'};
  if(pull.state==='open')return {tone:'open',key:'branchState.open',number:pull.number};
  if(pull.state==='closed')return {tone:'branch',key:'branchState.closed'};
  if(checks==='failed')return {tone:'failed',key:'branchState.failed'};
  return {tone:'merged',key:checks==='waiting'?'branchState.waiting':'branchState.merged'};
}

// Newest first. The API can leave out the fraction of a second, so the times are compared as numbers.
export function byNewest(a:BranchOperation,b:BranchOperation):number {
  return Date.parse(b.created_at)-Date.parse(a.created_at)||(b.id<a.id?-1:b.id>a.id?1:0);
}

export type BranchStep={id:'base'|'branch'|'pull'|'merged'|'next';tone:'main'|BranchTone|'future';done:boolean};
// What happened to a branch and what comes next. A branch that GitHub has not confirmed has no steps.
export function branchSteps(branch:BranchOperation):BranchStep[] {
  if(branch.status!=='created')return [];
  const {tone}=branchState(branch),pull=branch.pull_request;
  const steps:BranchStep[]=[{id:'base',tone:'main',done:true},{id:'branch',tone,done:true}];
  if(pull)steps.push({id:'pull',tone,done:true});
  if(isMerged(branch))steps.push({id:'merged',tone:'main',done:true});
  else if(!branch.deleted_at)steps.push({id:'next',tone:'future',done:false});
  return steps;
}

export type TaskBranches={
  // The newest live branch, and how many other live ones there are.
  shown:BranchOperation|null;others:number;
  // The newest merged branch, including deleted branches, anchors the task's aggregate CI label.
  checked:string|null;mergedCount:number;
};
export function joinBranches(branches:BranchOperation[]):Map<string,TaskBranches> {
  const joined=new Map<string,TaskBranches>();
  for(const branch of [...branches].sort(byNewest)){
    const entry=joined.get(branch.task_id)??{shown:null,others:0,checked:null,mergedCount:0};
    joined.set(branch.task_id,entry);
    if(isLive(branch)){if(entry.shown)entry.others++;else entry.shown=branch;}
    if(branch.pull_request?.state==='merged'){entry.checked??=branch.id;entry.mergedCount++;}
  }
  return joined;
}

// The task endpoint aggregates checks in its primary repository and does not identify the source PR.
export function branchStateForTask(branch:BranchOperation,selection:TaskBranches|undefined,task:Pick<Task,'repository_id'|'merge_checks'>|undefined,complete:boolean):BranchState {
  // CI of the earlier merge says nothing about new commits.
  if(branch.has_new_commits||selection?.checked!==branch.id||task?.repository_id!==branch.repository_id)return branchState(branch);
  if(complete&&selection.mergedCount===1)return branchState(branch,task?.merge_checks);
  if(task?.merge_checks==='failed')return {tone:'merged',key:'branchState.taskFailed'};
  if(task?.merge_checks==='waiting')return {tone:'merged',key:'branchState.taskWaiting'};
  return branchState(branch);
}

// The branch whose actions stand for the task. An incomplete list may hide a second one.
export function mainBranch(branches:BranchOperation[],complete:boolean):BranchOperation|null {
  const open=branches.filter(mergeable);
  return complete&&open.length===1?open[0]:null;
}
