import type { components } from '@/lib/api-types';

export type Task=components['schemas']['Task'];
export type TaskCreate=components['schemas']['TaskCreate'];
export type TaskType=components['schemas']['TaskType'];
export type TaskFormInput=Omit<TaskCreate,'task_type'>&{task_type?:TaskType};
export type TaskUpdate=components['schemas']['TaskUpdate'];
export type Label=components['schemas']['Label'];
export type Status=Task['status'];
export type Priority=Task['priority'];
export const inactiveRepositoryNames={unavailable:'Repository unavailable',disconnected:'Repository disconnected'} as const;
export const statuses=['todo','in_progress','done'] as const;
export const priorities=['urgent','high','medium','low'] as const;
export const taskTypes=['feature','fix','hotfix','refactor','docs','test','chore'] as const satisfies readonly TaskType[];
export const taskTypeNames:Record<TaskType,string>={feature:'Feature',fix:'Fix',hotfix:'Hotfix',refactor:'Refactor',docs:'Docs',test:'Test',chore:'Chore'};
export const statusNames:Record<Status,string>={todo:'To do',in_progress:'In progress',done:'Done'};
export const priorityNames:Record<Priority,string>={urgent:'Urgent',high:'High',medium:'Medium',low:'Low'};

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
  if(input.label_ids&&JSON.stringify([...input.label_ids].sort())!==JSON.stringify([...task.label_ids].sort()))update.label_ids=input.label_ids;
  return update;
}

export const sortNames={position:'Board order',priority:'Priority',due_date:'Due date',title:'Title'} as const;
export type Sort=keyof typeof sortNames;

// Orders loaded tasks only. Ties and the default keep the board position.
export function sortTasks(tasks:Task[],sort:Sort):Task[] {
  return [...tasks].sort((a,b)=>{
    let difference=0;
    if(sort==='priority')difference=priorities.indexOf(a.priority)-priorities.indexOf(b.priority);
    if(sort==='title')difference=a.title.localeCompare(b.title);
    if(sort==='due_date'&&a.due_date!==b.due_date)difference=!a.due_date?1:!b.due_date?-1:a.due_date.localeCompare(b.due_date);
    return difference||compareTaskPosition(a,b);
  });
}

function luminance(hex:string) {
  const [red,green,blue]=[1,3,5].map(start=>{const value=parseInt(hex.slice(start,start+2),16)/255;return value<=.04045?value/12.92:((value+.055)/1.055)**2.4;});
  return .2126*red+.7152*green+.0722*blue;
}

export function labelTextColor(background:string) {
  const dark='#18181b',light='#ffffff';
  const contrast=(color:string)=>{const [high,low]=[luminance(color),luminance(background)].sort((a,b)=>b-a);return (high+.05)/(low+.05);};
  return contrast(dark)>=contrast(light)?dark:light;
}

const dateFormat=new Intl.DateTimeFormat('en-US',{month:'short',day:'numeric',year:'numeric',timeZone:'UTC'});
const shortDateFormat=new Intl.DateTimeFormat('en-US',{month:'short',day:'numeric',timeZone:'UTC'});
export function formatDueDate(date:string) { return dateFormat.format(new Date(`${date}T00:00:00Z`)); }
// Cards have little room, so they show the year only when it is not the current one.
export function formatCardDate(date:string,now=new Date()) { return date.startsWith(`${now.getFullYear()}-`)?shortDateFormat.format(new Date(`${date}T00:00:00Z`)):formatDueDate(date); }

export type TaskGroup={id:'overdue'|'today'|'upcoming'|'unscheduled'|'completed';label:string;tasks:Task[]};

// Groups tasks by due date. The date is the local calendar day as YYYY-MM-DD.
export function groupTasks(tasks:Task[],today:string):TaskGroup[] {
  const groups:TaskGroup[]=[{id:'overdue',label:'Overdue',tasks:[]},{id:'today',label:'Today',tasks:[]},{id:'upcoming',label:'Upcoming',tasks:[]},{id:'unscheduled',label:'No due date',tasks:[]},{id:'completed',label:'Completed',tasks:[]}];
  for(const task of tasks){
    const id=task.status==='done'?'completed':!task.due_date?'unscheduled':task.due_date<today?'overdue':task.due_date===today?'today':'upcoming';
    groups.find(group=>group.id===id)?.tasks.push(task);
  }
  return groups.filter(group=>group.tasks.length>0);
}

export function localDay(now=new Date()) { return `${now.getFullYear()}-${String(now.getMonth()+1).padStart(2,'0')}-${String(now.getDate()).padStart(2,'0')}`; }
