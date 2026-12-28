import { Icon } from '@/components/icon';
import { useT } from '@/lib/i18n/provider';
import { priorityKeys,taskTypeNames,type Priority,type Status,type TaskType } from './task-model';

export function TaskTypeBadge({type}:{type:TaskType}) {
  return <span className="task-type-badge" data-task-type={type}>{taskTypeNames[type]}</span>;
}

export function StatusIcon({status}:{status:Status}) {
  return <span className="status-indicator" data-status={status} aria-hidden="true">{status==='done'&&<Icon name="check"/>}</span>;
}

// Compact is for cards and rows: the bars keep the name for screen readers and as a tooltip. Urgent also has a mark, so it is not only a colour.
export function PriorityBadge({priority,compact=false}:{priority:Priority;compact?:boolean}) {
  const t=useT();
  const name=t(priorityKeys[priority]);
  return <span className="priority" data-priority={priority} title={compact?name:undefined}><span className="priority-bars" aria-hidden="true"><i/><i/><i/>{priority==='urgent'&&<b>!</b>}</span>{compact?<span className="sr-only">{name}</span>:name}</span>;
}
