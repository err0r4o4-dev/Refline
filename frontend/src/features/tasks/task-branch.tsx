import { useT } from '@/lib/i18n/provider';
import { BranchGlyph } from '../branches/branch-drawing';
import { branchStateForTask,type TaskBranches } from '../branches/branch-state';
import type { Task } from './task-model';

// The newest branch of a task. A list that is not complete cannot say how many others there are.
export function TaskBranch({branches,task,complete}:{branches?:TaskBranches;task:Pick<Task,'repository_id'|'merge_checks'>;complete:boolean}) {
  const t=useT();
  const branch=branches?.shown;
  if(!branch)return null;
  const state=branchStateForTask(branch,branches,task,complete);
  const others=complete?branches.others:0;
  return <div className="task-branch">
    <BranchGlyph tone={state.tone} shape={branch.pull_request?.state==='merged'?'back':'out'}/>
    <code title={branch.branch_name}>{branch.branch_name}</code>
    {others>0&&<span className="task-branch-more"><span aria-hidden="true">+{others}</span><span className="sr-only">{t(others===1?'tasks.moreBranches.one':'tasks.moreBranches.many',{count:others})}</span></span>}
    <span className="branch-state" data-tone={state.tone}>{t(state.key,{number:state.number??0})}</span>
  </div>;
}
