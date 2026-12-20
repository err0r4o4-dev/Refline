import { Icon } from '@/components/icon';
import { priorityNames,taskTypeNames,type Priority,type Status,type TaskType } from './task-model';

export function TaskTypeBadge({type}:{type:TaskType}) {
  return <span className="task-type-badge" data-task-type={type}>{taskTypeNames[type]}</span>;
}

export function StatusIcon({status}:{status:Status}) {
  return <span className="status-indicator" data-status={status} aria-hidden="true">{status==='done'&&<Icon name="check"/>}</span>;
}

export function PriorityBadge({priority}:{priority:Priority}) {
  return <span className="priority" data-priority={priority}><span className="priority-bars" aria-hidden="true"><i/><i/><i/></span>{priorityNames[priority]}</span>;
}
