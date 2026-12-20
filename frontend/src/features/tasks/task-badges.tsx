import { Icon } from '@/components/icon';
import { labelTextColor,priorityNames,taskTypeNames,type Label,type Priority,type Status,type TaskType } from './task-model';

export function TaskTypeBadge({type}:{type:TaskType}) {
  return <span className="task-type-badge" data-task-type={type}>{taskTypeNames[type]}</span>;
}

export function StatusIcon({status}:{status:Status}) {
  return <span className="status-indicator" data-status={status} aria-hidden="true">{status==='done'&&<Icon name="check"/>}</span>;
}

export function PriorityBadge({priority}:{priority:Priority}) {
  return <span className="priority" data-priority={priority}><span className="priority-bars" aria-hidden="true"><i/><i/><i/></span>{priorityNames[priority]}</span>;
}

export function LabelPills({ids,labels}:{ids:string[];labels:Label[]}) {
  return <div className="task-tags">{ids.map(id=>{const found=labels.find(item=>item.id===id);return found?<span key={id} style={{backgroundColor:found.color,color:labelTextColor(found.color)}}>{found.name}</span>:null;})}</div>;
}
