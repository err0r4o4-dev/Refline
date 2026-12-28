import type { MouseEvent } from 'react';
import { useLocale,useT } from '@/lib/i18n/provider';
import { StatusIcon,TaskTypeBadge } from './task-badges';
import { formatTimestamp,taskStatusKeys,type Task } from './task-model';

type ActionProps={task:Task;restoring:string|null;canDelete:boolean;onRestore:(task:Task)=>void;onRemove:(task:Task)=>void};

// One restore runs at a time, because its result also refreshes the other rows. A disabled button would drop its focus.
export function ArchivedActions({task,restoring,canDelete,onRestore,onRemove}:ActionProps) {
  const t=useT();
  return <div className="archived-actions"><button type="button" className="secondary-button" aria-label={t('tasks.restoreLabel',{id:task.display_id})} data-archive-action={task.id} aria-disabled={!!restoring||undefined} onClick={()=>onRestore(task)}>{restoring===task.id?t('common.working'):t('tasks.restore')}</button>
    {canDelete&&<button type="button" className="secondary-button" data-tone="danger" aria-label={t('tasks.deleteLabel',{id:task.display_id})} data-archive-action={task.id} aria-disabled={!!restoring||undefined} onClick={()=>onRemove(task)}>{t('common.delete')}</button>}
  </div>;
}

// Keeps the order of the API: the task archived last comes first.
export function ArchivedTasks({tasks,selected,canRestore,repository,onOpen,onRowClick,...actions}:Omit<ActionProps,'task'>&{
  tasks:Task[];selected:string|null;canRestore:(task:Task)=>boolean;repository:(task:Task)=>string;
  onOpen:(id:string)=>void;onRowClick:(event:MouseEvent<HTMLElement>,id:string)=>void;
}) {
  const t=useT();
  const {locale}=useLocale();
  return <ul className="task-table">{tasks.map(task=><li key={task.id} className="task-card task-row archived-row" data-selected={task.id===selected||undefined} onClick={event=>onRowClick(event,task.id)}>
    <span className="task-id">{task.display_id}</span>
    <div className="row-title"><button type="button" id={`task-${task.id}`} className="task-title-button" aria-label={t('tasks.openLabel',{id:task.display_id,title:task.title})} aria-current={task.id===selected||undefined} onClick={()=>onOpen(task.id)}>{task.title}</button>{task.task_type&&<TaskTypeBadge type={task.task_type}/>}<span className="task-repository">{repository(task)}</span></div>
    <span className="task-status-control" data-named><StatusIcon status={task.status}/>{t(taskStatusKeys[task.status])}</span>
    {task.archived_at&&<time className="row-due" dateTime={task.archived_at}>{t('tasks.archivedOn',{date:formatTimestamp(task.archived_at,locale)})}</time>}
    {canRestore(task)&&<ArchivedActions task={task} {...actions}/>}
  </li>)}</ul>;
}
