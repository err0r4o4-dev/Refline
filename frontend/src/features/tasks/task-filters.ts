import { uuidV7 } from '@/lib/uuid';
import { priorities,statuses,type Priority,type Status } from './task-model';

export type TaskFilters={q:string;status:Status|'';priority:Priority|'';assignee:string};
export const noFilters:TaskFilters={q:'',status:'',priority:'',assignee:''};

// The API refuses a longer search or one with NUL. It counts characters, not UTF-16 units.
function validSearch(value:string){return !value.includes('\0')&&[...value].length<=160;}

// Anyone can edit a link, so an invalid or repeated filter is ignored and the others still apply.
export function parseTaskFilters(params:URLSearchParams,mine:boolean):TaskFilters {
  const single=(key:string)=>{const values=params.getAll(key);return values.length===1?values[0]:'';};
  const q=single('q').trim(),assignee=single('assignee');
  return {
    q:validSearch(q)?q:'',
    status:statuses.find(value=>value===single('status'))??'',
    priority:priorities.find(value=>value===single('priority'))??'',
    assignee:!mine&&uuidV7.test(assignee)?assignee:'',
  };
}

// Returns the new query without "?". The link also names the repository, because a legacy workspace can have several.
export function changeTaskFilters(search:string,change:Partial<TaskFilters>,repository:string,mine:boolean):string {
  const params=new URLSearchParams(search);
  const filters={...parseTaskFilters(params,mine),...change};
  if(repository)params.set('repository',repository);
  for(const key of ['q','status','priority','assignee'] as const){
    params.delete(key);
    if(filters[key])params.set(key,filters[key]);
  }
  return params.toString();
}
