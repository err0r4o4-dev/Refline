import type { ReactNode } from 'react';
import { AvatarGroup,type Person } from '@/components/avatar';
import { Icon,type IconName } from '@/components/icon';
import { useLocale,useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import type { Repository } from '../auth/api';
import { BranchMainActions,BranchOperations,type BranchOperation } from '../branches/branch-operation';
import { mainBranch } from '../branches/branch-state';
import { ArchivedActions } from './archived-tasks';
import { TaskChanges } from './task-changes';
import { MergeState } from './merge-state';
import { PriorityBadge,TaskTypeBadge } from './task-badges';
import { formatDueDate,type Task } from './task-model';

export type TaskDetailProps={
  variant:'panel'|'dialog'|'full';
  task:Task;workspaceId:string;userId:string;repositories:Repository[];
  // writable: the role may change tasks. editable: this task may also be changed now.
  writable:boolean;editable:boolean;canRestore:boolean;canDelete:boolean;restoring:string|null;
  status:ReactNode;people:Person[];repository:string;notice?:ReactNode;backLabel:string;
  onEdit:()=>void;onExpand:()=>void;onBack:()=>void;onClose:()=>void;onArchive:()=>void;onRestore:(task:Task)=>void;onRemove:(task:Task)=>void;onRelocate:()=>void;onDone:()=>void;onCreateBranch:()=>void;
  onMerge:(branch:BranchOperation,remaining:number)=>void;onDelete:(branch:BranchOperation,creator?:string)=>void;onRestoreBranch:(branch:BranchOperation)=>void;onBranchChanged:(branch:BranchOperation)=>Promise<void>;
};

// The details of a task beside the board, in a dialog on small screens, and as a full view. State and changes belong to the panel around it.
export function TaskDetail(props:TaskDetailProps) {
  const {variant,task,workspaceId,userId,writable,editable}=props;
  const t=useT();
  const {locale}=useLocale();
  const full=variant==='full',Section=full?'h2':'h3';
  // The list below reads the same query, so this sends no request of its own.
  const path=`tasks/${task.id}/branches`,queryKey=['branch-operations',userId,workspaceId,task.id];
  const branches=usePages<BranchOperation>(queryKey,path);
  const main=mainBranch(branches.items,branches.isSuccess&&!branches.hasNextPage&&!branches.incomplete);
  const property=(icon:IconName,name:string,value:ReactNode)=><div><dt><Icon name={icon}/>{name}</dt><dd>{value}</dd></div>;
  const properties=<dl className="detail-properties">
    {property('circle',t('task.status'),props.status)}
    {task.merge_checks&&property('branch',t('mergeState.label'),<MergeState task={task}/>)}
    {property('priority',t('task.priority'),<PriorityBadge priority={task.priority}/>)}
    {property('tag',t('task.type'),task.task_type?<TaskTypeBadge type={task.task_type}/>:t('task.unclassified'))}
    {property('user',t('task.assignee'),props.people.length?<><AvatarGroup people={props.people} label={t('tasks.assignees')}/><span>{props.people.map(person=>person.name).join(', ')}</span></>:t('task.unassigned'))}
    {property('calendar',t('task.dueDate'),task.due_date?<time dateTime={task.due_date}>{formatDueDate(task.due_date,locale)}</time>:t('tasks.noDueDate'))}
    {property('database',t('branchDlg.repository'),<span>{props.repository}</span>)}
  </dl>;
  const inactive=task.repository_state!=='active';
  const reason=task.archived_at?t('tasks.archivedNote')+(writable&&inactive?` ${t('tasks.archivedInactive')}`:''):inactive?t('tasks.readOnly')+(writable?` ${t('tasks.readOnlyMove')}`:''):null;
  const note=reason&&<div role="note" className="detail-note"><p>{reason}</p>
    {task.archived_at&&props.canRestore&&<ArchivedActions task={task} restoring={props.restoring} canDelete={props.canDelete} onRestore={props.onRestore} onRemove={props.onRemove}/>}
    {!task.archived_at&&writable&&<button type="button" className="secondary-button" onClick={props.onRelocate}>{t('tasks.moveAnother')}</button>}
  </div>;
  // While CI runs the task moves by itself.
  const done=editable&&task.status==='merged'&&!!task.merge_checks&&task.merge_checks!=='waiting';
  const foot=(main||done)&&<div className="detail-foot">
    {main&&<BranchMainActions branch={main} canWrite={editable} onMerge={()=>props.onMerge(main,0)}/>}
    {done&&<button type="button" className="secondary-button" onClick={props.onDone}>{t('mergeState.moveDone')}</button>}
  </div>;
  const branch=<section className="detail-branch" aria-labelledby="detail-branch-title">
    <Section id="detail-branch-title">{t('tasks.gitBranch')}</Section>
    <BranchOperations path={path} queryKey={queryKey} workspaceId={workspaceId} userId={userId} repositories={props.repositories} canWrite={editable} mainId={main?.id} onMerge={props.onMerge} onDelete={props.onDelete} onRestore={props.onRestoreBranch}/>
    {full&&foot}
    {editable&&<button type="button" className={branches.items.length?'secondary-button':'primary-button'} onClick={props.onCreateBranch}><Icon name="branch"/>{t('branchDlg.create')}</button>}
  </section>;
  // GitHub cannot be read for a repository that Refline has lost.
  const changes=main&&props.repositories.some(item=>item.id===main.repository_id&&item.state==='active')&&<TaskChanges key={main.id} branch={main} userId={userId} onChanged={()=>props.onBranchChanged(main)}/>;
  const archive=editable&&<button type="button" className="secondary-button detail-archive" onClick={props.onArchive}>{t('tasks.archive')}</button>;
  const tool=(icon:IconName,name:string,run:()=>void)=><button type="button" className="icon-button" title={name} onClick={run}><Icon name={icon}/><span className="sr-only">{name}</span></button>;
  const edit=editable&&tool('edit',t('tasks.edit'),props.onEdit);
  const description=<p className="task-description" data-empty={!task.description||undefined}>{task.description||t('tasks.noDescription')}</p>;
  if(full)return <div className="task-page">
    <button type="button" className="back-link" onClick={props.onBack}><Icon name="arrowLeft"/>{props.backLabel}</button>
    <div className="task-page-heading"><div><span className="task-id">{task.display_id}</span><h1 id="tasks-title">{task.title}</h1></div><div className="item-actions">{edit}{archive}</div></div>
    {props.notice}{note}{properties}
    <div className="task-page-grid">
      <section aria-label={t('task.description')}><h2>{t('task.description')}</h2>{description}</section>
      <div>{branch}{changes}</div>
    </div>
  </div>;
  return <div className="detail-body">
    <div className="detail-top"><strong>{task.display_id}</strong><div>{variant==='panel'&&tool('expand',t('tasks.fullView'),props.onExpand)}{edit}{tool('close',t('common.close'),props.onClose)}</div></div>
    {/* Another task starts at its top, while the panel around it stays. */}
    <div key={task.id} className="detail-scroll">
      {props.notice}
      <h2 className="detail-title">{task.title}</h2>
      {description}{note}{properties}{branch}{changes}{archive}
    </div>
    {foot}
  </div>;
}
