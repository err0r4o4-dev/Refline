import { changeTaskFilters,parseTaskFilters } from '@/features/tasks/task-filters';
import { uuidV7 } from './uuid';

const home='/workspaces';
const maxLength=2048;
const parameters=['assignee','priority','q','repository','status','task'];
// Anything outside these characters must be percent-encoded, so a fragment, backslash or line feed never gets through.
const encodedQuery=/^(?:[A-Za-z0-9*._~+&=-]|%[0-9A-Fa-f]{2})*$/;

// A board or My Tasks, and null for every other path.
function taskSection(pathname:string):'board'|'my-tasks'|null {
  const [empty,workspaces,id,section,...rest]=pathname.split('/');
  if(empty!==''||workspaces!=='workspaces'||rest.length||!uuidV7.test(id??''))return null;
  return section==='board'||section==='my-tasks'?section:null;
}

// The page to open after signing in. Parameters that are unknown, repeated or invalid are left out.
export function pageDestination(pathname:string,params:URLSearchParams):string|null {
  const section=taskSection(pathname);
  if(!section)return null;
  const mine=section==='my-tasks';
  const kept=new URLSearchParams(changeTaskFilters('',parseTaskFilters(params,mine),'',mine));
  for(const key of ['repository','task']){
    const values=params.getAll(key);
    if(values.length===1&&uuidV7.test(values[0]))kept.set(key,values[0]);
  }
  kept.sort();
  const result=kept.size?`${pathname}?${kept}`:pathname;
  return result.length<=maxLength?result:null;
}

// Checks a destination that anyone could have written, and builds it again from its parts. The API applies the same
// rules in backend/internal/auth/return_path.go. Without this check a link could lead to another site after sign-in.
export function returnPath(value:unknown):string|null {
  if(value===home)return home;
  if(typeof value!=='string'||value.length>maxLength)return null;
  const mark=value.indexOf('?');
  const pathname=mark<0?value:value.slice(0,mark),query=mark<0?'':value.slice(mark+1);
  if(!encodedQuery.test(query))return null;
  const params=new URLSearchParams(query);
  const result=pageDestination(pathname,params);
  if(result===null)return null;
  // Every parameter must have survived. One that was left out was not allowed.
  const kept=new URLSearchParams(result.slice(pathname.length));
  return [...params.keys()].every(key=>parameters.includes(key)&&kept.has(key))?result:null;
}

export function signInPath(destination:string|null,reauthorize=false):string {
  const params=new URLSearchParams();
  if(reauthorize)params.set('reauthorize','1');
  if(destination&&destination!==home)params.set('return_to',destination);
  return params.size?`/login?${params}`:'/login';
}
