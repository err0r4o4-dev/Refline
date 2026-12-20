'use client';

import { useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import type { Repository } from '../auth/api';
import type { Options } from '../tasks/task-dialog';
import type { Task } from '../tasks/task-model';

export type SuggestionInput=components['schemas']['BranchSuggestionCreate'];
export type Suggestion=components['schemas']['BranchSuggestion'];
const types=['feature','fix','hotfix','refactor','docs','test','chore'] as const;
const safeName=/^[a-z0-9]+(?:[-_]+[a-z0-9]+)*(?:\/[a-z0-9]+(?:[-_]+[a-z0-9]+)*)*$/;

function validName(name:string,template:string,number:number,type:SuggestionInput['type']| '') {
  if(!name||name.length>128||!safeName.test(name)||name==='head'||name.startsWith('refs/'))return false;
  const pieces=template.split(/(\{type\}|\{task_number\}|\{slug\})/);
  const pattern=pieces.map(piece=>{
    if(piece==='{type}')return type||`(?:${types.join('|')})`;
    if(piece==='{task_number}')return String(number).padStart(3,'0');
    if(piece==='{slug}')return '[a-z0-9]+(?:[-_]+[a-z0-9]+)*';
    return piece.replace(/[.*+?^${}()|[\]\\]/g,'\\$&');
  }).join('');
  return new RegExp(`^${pattern}$`).test(name);
}

export function BranchNameDialog({task,template,repositories,busy,error,onDismiss,onGenerate}:{task:Task;template:string;repositories:Options<Repository>;busy:boolean;error:Error|null;onDismiss:()=>void;onGenerate:(input:SuggestionInput)=>Promise<Suggestion>|void}) {
  const [repository,setRepository]=useState(task.repository_id);
  const [type,setType]=useState<SuggestionInput['type']|''>('');
  const [name,setName]=useState('');
  const [generated,setGenerated]=useState(false);
  const [notice,setNotice]=useState('');
  const pending=useRef(false);
  const choices=repositories.items.filter(repo=>repo.state==='active');
  const selected=choices.find(repo=>repo.id===repository);
  const valid=validName(name,template,task.task_number,type);
  async function generate(){
    if(!selected?.default_branch||pending.current)return;
    pending.current=true;
    setNotice('');
    try {
      const result=await onGenerate({repository_id:selected.id,base_branch:selected.default_branch,...(type?{type}:{})});
      if(result){setName(result.branch_name);setGenerated(true);}
    } catch { /* The mutation provides an actionable error. Preserve any manual draft. */ }
    finally {pending.current=false;}
  }
  async function copy(){
    if(!valid)return;
    try {await navigator.clipboard.writeText(name);setNotice('Branch name copied');}
    catch {setNotice('Select and copy the branch name manually.');}
  }
  return <Dialog title={`Branch name for ${task.display_id}`} busy={busy} onDismiss={onDismiss}>
    <fieldset disabled={busy} className="task-form-fields">
      <label htmlFor="branch-repository">Repository</label>
      <select id="branch-repository" value={repository} onChange={event=>{setRepository(event.target.value);setNotice('');}}>
        {!selected&&<option value={repository}>Select an active repository</option>}
        {choices.map(repo=><option key={repo.id} value={repo.id}>{repo.owner_name}/{repo.repo_name}</option>)}
      </select>
      {repositories.isPending&&<p role="status">Loading repositories…</p>}
      <RequestError error={repositories.error} onRetry={repositories.refetch}/><LoadMore query={repositories}/>
      {selected&&<p className="item-meta">Base branch: {selected.default_branch}</p>}
      <label htmlFor="branch-type">Branch type</label>
      <select id="branch-type" value={type} onChange={event=>{setType(event.target.value as typeof type);setNotice('');}}>
        <option value="">Automatic</option>{types.map(value=><option key={value} value={value}>{value}</option>)}
      </select>
      <button type="button" className="secondary-button" disabled={busy||!selected?.default_branch} onClick={generate}>{busy?'Generating…':generated?'Regenerate name':'Generate name'}</button>
    </fieldset>
    <RequestError error={error}/>
    <label htmlFor="branch-name">Branch name</label>
    <input id="branch-name" value={name} maxLength={128} disabled={busy} onChange={event=>{setName(event.target.value);setNotice('');}} aria-invalid={!!name&&!valid} aria-describedby="branch-template" spellCheck={false} autoComplete="off"/>
    <p id="branch-template" className="item-meta">Use {template}. You can edit or enter a name manually.</p>
    {name&&!valid&&<p role="alert" className="form-error">Enter a name matching the workspace template and task number.</p>}
    <p role="status" className="item-meta">{notice}</p>
    <div className="dialog-actions"><button type="button" className="secondary-button" disabled={busy} onClick={onDismiss}>Close</button><button type="button" className="primary-button" disabled={busy||!valid} onClick={copy}>Copy name</button></div>
  </Dialog>;
}
