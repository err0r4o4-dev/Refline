import type { components } from '@/lib/api-types';
import { intlLocale,type Locale } from '@/lib/i18n/locale';
import type { MessageKey } from '@/lib/i18n/messages/en';

export type Task=components['schemas']['Task'];
export type TaskCreate=components['schemas']['TaskCreate'];
export type TaskType=components['schemas']['TaskType'];
export type TaskFormInput=Omit<TaskCreate,'task_type'>&{task_type?:TaskType};
export type TaskUpdate=components['schemas']['TaskUpdate'];
export type Status=Task['status'];
export type Priority=Task['priority'];
export type MergeChecks=NonNullable<Task['merge_checks']>;
export const inactiveRepositoryNames={unavailable:'Repository unavailable',disconnected:'Repository disconnected'} as const;
export const inactiveRepositoryKeys={unavailable:'repo.unavailable',disconnected:'repo.disconnectedName'} as const satisfies Record<keyof typeof inactiveRepositoryNames,MessageKey>;
export const statuses=['todo','in_progress','merged','done'] as const;
export const priorities=['urgent','high','medium','low'] as const;
export const taskTypes=['feature','fix','hotfix','refactor','docs','test','chore'] as const satisfies readonly TaskType[];
export const taskTypeNames:Record<TaskType,string>={feature:'Feature',fix:'Fix',hotfix:'Hotfix',refactor:'Refactor',docs:'Docs',test:'Test',chore:'Chore'};
export const statusNames:Record<Status,string>={todo:'To do',in_progress:'In progress',merged:'Merged',done:'Done'};
export const priorityNames:Record<Priority,string>={urgent:'Urgent',high:'High',medium:'Medium',low:'Low'};
export const taskStatusKeys={todo:'status.todo',in_progress:'status.in_progress',merged:'status.merged',done:'status.done'} as const satisfies Record<Status,MessageKey>;
export const priorityKeys={urgent:'priority.urgent',high:'priority.high',medium:'priority.medium',low:'priority.low'} as const satisfies Record<Priority,MessageKey>;

// Unfinished or failed CI of merged code needs a decision before the task counts as done.
export function needsDoneConfirmation(task:Task):boolean {
  return task.status!=='done'&&(task.merge_checks==='waiting'||task.merge_checks==='failed');
}

export function compareTaskPosition(a:Pick<Task,'position'|'id'>,b:Pick<Task,'position'|'id'>) {
  const difference=BigInt(a.position)-BigInt(b.position);
  return difference<0?-1:difference>0?1:a.id.localeCompare(b.id);
}

export function taskChanges(task:Task,input:TaskFormInput):TaskUpdate {
  const update:TaskUpdate={version:task.version};
  if(input.repository_id!==task.repository_id)update.repository_id=input.repository_id;
  if(input.title!==task.title)update.title=input.title;
  if(input.description!==task.description)update.description=input.description;
  if(input.status!==task.status)update.status=input.status;
  if(input.priority!==task.priority)update.priority=input.priority;
  if(input.task_type&&input.task_type!==task.task_type)update.task_type=input.task_type;
  if(input.due_date!==task.due_date)update.due_date=input.due_date;
  if(input.assignee_ids&&JSON.stringify([...input.assignee_ids].sort())!==JSON.stringify([...task.assignee_ids].sort()))update.assignee_ids=input.assignee_ids;
  return update;
}

export const sortNames={newest:'Newest',position:'Board order',priority:'Priority',due_date:'Due date',title:'Title'} as const;
export type Sort=keyof typeof sortNames;
export const sortKeys={newest:'sort.newest',position:'sort.position',priority:'sort.priority',due_date:'sort.due_date',title:'sort.title'} as const satisfies Record<Sort,MessageKey>;

// Orders loaded tasks only. Ties keep the board position. IDs are UUID v7, so they follow creation time like the order of the API.
export function sortTasks(tasks:Task[],sort:Sort):Task[] {
  return [...tasks].sort((a,b)=>{
    let difference=0;
    if(sort==='newest')difference=b.id<a.id?-1:b.id>a.id?1:0;
    if(sort==='priority')difference=priorities.indexOf(a.priority)-priorities.indexOf(b.priority);
    if(sort==='title')difference=a.title.localeCompare(b.title);
    if(sort==='due_date'&&a.due_date!==b.due_date)difference=!a.due_date?1:!b.due_date?-1:a.due_date.localeCompare(b.due_date);
    return difference||compareTaskPosition(a,b);
  });
}

const dateLocale=(locale:Locale)=>locale==='th'?intlLocale.th:'en-US';
export function formatDueDate(date:string,locale:Locale='en') { return new Intl.DateTimeFormat(dateLocale(locale),{month:'short',day:'numeric',year:'numeric',timeZone:'UTC'}).format(new Date(`${date}T00:00:00Z`)); }
// A moment, shown as the day in the time zone of the user. Due dates are calendar days and use UTC above.
export function formatTimestamp(value:string,locale:Locale='en') { return new Intl.DateTimeFormat(dateLocale(locale),{month:'short',day:'numeric',year:'numeric'}).format(new Date(value)); }
// Cards have little room, so they show the year only when it is not the current one.
export function formatCardDate(date:string,now=new Date(),locale:Locale='en') { return date.startsWith(`${now.getFullYear()}-`)?new Intl.DateTimeFormat(dateLocale(locale),{month:'short',day:'numeric',timeZone:'UTC'}).format(new Date(`${date}T00:00:00Z`)):formatDueDate(date,locale); }

export type TaskGroup={id:'overdue'|'today'|'upcoming'|'unscheduled'|'completed';label:string;labelKey:MessageKey;tasks:Task[]};

// Groups tasks by due date. The date is the local calendar day as YYYY-MM-DD.
export function groupTasks(tasks:Task[],today:string):TaskGroup[] {
  const groups:TaskGroup[]=[{id:'overdue',label:'Overdue',labelKey:'tasks.group.overdue',tasks:[]},{id:'today',label:'Today',labelKey:'tasks.group.today',tasks:[]},{id:'upcoming',label:'Upcoming',labelKey:'tasks.group.upcoming',tasks:[]},{id:'unscheduled',label:'No due date',labelKey:'tasks.group.unscheduled',tasks:[]},{id:'completed',label:'Completed',labelKey:'tasks.group.completed',tasks:[]}];
  for(const task of tasks){
    const id=task.status==='done'?'completed':!task.due_date?'unscheduled':task.due_date<today?'overdue':task.due_date===today?'today':'upcoming';
    groups.find(group=>group.id===id)?.tasks.push(task);
  }
  return groups.filter(group=>group.tasks.length>0);
}

export function localDay(now=new Date()) { return `${now.getFullYear()}-${String(now.getMonth()+1).padStart(2,'0')}-${String(now.getDate()).padStart(2,'0')}`; }
