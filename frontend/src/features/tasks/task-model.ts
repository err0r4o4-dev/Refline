import type { components } from '@/lib/api-types';

export type Task=components['schemas']['Task'];
export type TaskCreate=components['schemas']['TaskCreate'];
export type TaskUpdate=components['schemas']['TaskUpdate'];
export type Label=components['schemas']['Label'];
export type Status=Task['status'];
export type Priority=Task['priority'];
export const inactiveRepositoryNames={unavailable:'Repository unavailable',disconnected:'Repository disconnected'} as const;
export const statuses=['todo','in_progress','done'] as const;
export const priorities=['urgent','high','medium','low'] as const;
export const statusNames:Record<Status,string>={todo:'To do',in_progress:'In progress',done:'Done'};
export const priorityNames:Record<Priority,string>={urgent:'Urgent',high:'High',medium:'Medium',low:'Low'};

export function compareTaskPosition(a:Pick<Task,'position'|'id'>,b:Pick<Task,'position'|'id'>) {
  const difference=BigInt(a.position)-BigInt(b.position);
  return difference<0?-1:difference>0?1:a.id.localeCompare(b.id);
}

export function taskChanges(task:Task,input:TaskCreate):TaskUpdate {
  const update:TaskUpdate={version:task.version};
  if(input.repository_id!==task.repository_id)update.repository_id=input.repository_id;
  if(input.title!==task.title)update.title=input.title;
  if(input.description!==task.description)update.description=input.description;
  if(input.status!==task.status)update.status=input.status;
  if(input.priority!==task.priority)update.priority=input.priority;
  if(input.due_date!==task.due_date)update.due_date=input.due_date;
  if(input.assignee_ids&&JSON.stringify([...input.assignee_ids].sort())!==JSON.stringify([...task.assignee_ids].sort()))update.assignee_ids=input.assignee_ids;
  if(input.label_ids&&JSON.stringify([...input.label_ids].sort())!==JSON.stringify([...task.label_ids].sort()))update.label_ids=input.label_ids;
  return update;
}
