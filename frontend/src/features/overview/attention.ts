import type { Task } from '../tasks/task-model';
import { dayMs } from './map-rows';

export type AttentionItem={task:Task;reason:'ci'|'overdue'|'today';days:number};

export function attention(tasks:Task[],today:string):AttentionItem[] {
  const current=Date.parse(today);
  const items:AttentionItem[]=[];
  for(const task of tasks){
    if(task.status==='merged'&&task.merge_checks==='failed'){
      items.push({task,reason:'ci',days:0});
    }else if((task.status==='todo'||task.status==='in_progress')&&task.due_date&&task.due_date<=today){
      const days=(current-Date.parse(task.due_date))/dayMs;
      items.push({task,reason:days>0?'overdue':'today',days});
    }
  }
  return items.sort((a,b)=>Number(b.reason==='ci')-Number(a.reason==='ci')||b.days-a.days);
}
