'use client';

import { useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { usePages } from '@/lib/use-pages';
import type { Repository } from '../auth/api';
import type { Options } from '../tasks/task-dialog';
import { taskTypes,type Task } from '../tasks/task-model';
import { BranchOperationCard,type BranchCreate,type BranchOperation } from './branch-operation';

export type SuggestionInput=components['schemas']['BranchSuggestionCreate'];
export type Suggestion=components['schemas']['BranchSuggestion'];
const types=taskTypes;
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

export function BranchNameDialog({task,template,repositories,userId,busy,error,onDismiss,onGenerate,onCreate,onRefresh}:{task:Task;template:string;repositories:Options<Repository>;userId:string;busy:boolean;error:Error|null;onDismiss:()=>void;onGenerate:(input:SuggestionInput)=>Promise<Suggestion>|void;onCreate:(input:BranchCreate,key:string)=>Promise<BranchOperation>;onRefresh:(id:string)=>Promise<BranchOperation>}) {
  const [repository,setRepository]=useState(task.repository_id);
  const [baseChoice,setBaseChoice]=useState<string|null>(null);
  const [type,setType]=useState<SuggestionInput['type']|''>(task.task_type??'');
  const [name,setName]=useState('');
  const [generated,setGenerated]=useState(false);
  const [suggestion,setSuggestion]=useState<Suggestion|null>(null);
  const [notice,setNotice]=useState('');
  const [review,setReview]=useState<{input:BranchCreate;key:string;repository:string}|null>(null);
  const [operation,setOperation]=useState<BranchOperation|null>(null);
  const [creationError,setCreationError]=useState<Error|null>(null);
  const [creating,setCreating]=useState(false);
  const [attempted,setAttempted]=useState(false);
  const pending=useRef(false);
  const choices=repositories.items.filter(repo=>repo.state==='active');
  const selected=choices.find(repo=>repo.id===repository);
  const branches=usePages<components['schemas']['RemoteBranch']>(['remote-branches',userId,repository,''],`repositories/${repository}/remote-branches`,!!selected);
  const base=baseChoice??selected?.default_branch??'';
  const baseAvailable=!!selected&&!branches.isPending&&!branches.error&&branches.items.some(branch=>branch.name===base);
  const valid=validName(name,template,task.task_number,type);
  async function generate(){
    if(!selected||!baseAvailable||pending.current)return;
    pending.current=true;
    setNotice('');
    try {
      const result=await onGenerate({repository_id:selected.id,base_branch:base,...(type?{type}:{})});
      if(result){setName(result.branch_name);setGenerated(true);setSuggestion(result);}
    } catch { /* The mutation provides an actionable error. Preserve any manual draft. */ }
    finally {pending.current=false;}
  }
  async function copy(){
    if(!valid)return;
    try {await navigator.clipboard.writeText(name);setNotice('Branch name copied');}
    catch {setNotice('Select and copy the branch name manually.');}
  }
  function prepareReview(){
    if(!selected||!baseAvailable||!valid||pending.current)return;
    const suggestionMatches=suggestion?.repository_id===selected.id&&suggestion.base_branch===base&&suggestion.branch_name===name;
    setReview({input:{repository_id:selected.id,base_branch:base,branch_name:name,...(suggestionMatches?{suggestion_id:suggestion.id}:{})},key:crypto.randomUUID(),repository:`${selected.owner_name}/${selected.repo_name}`});
  }
  async function confirm(){
    if(!review||pending.current||operation)return;
    pending.current=true;setCreating(true);setAttempted(true);setCreationError(null);
    try{setOperation(await onCreate(review.input,review.key));}
    catch(err){setCreationError(err instanceof Error?err:new Error('Could not confirm branch creation'));}
    finally{pending.current=false;setCreating(false);}
  }
  if(review)return <Dialog title={operation?'Branch creation status':'Review branch'} busy={creating} onDismiss={onDismiss}>
    {operation?<BranchOperationCard branch={operation} repository={review.repository} onRefresh={async()=>{setOperation(await onRefresh(operation.id));}}/>:<>
      <dl className="branch-review"><dt>Repository</dt><dd>{review.repository}</dd><dt>Base branch</dt><dd><code>{review.input.base_branch}</code></dd><dt>Branch name</dt><dd><code>{review.input.branch_name}</code></dd></dl>
      <p className="item-meta">Confirm to create this branch on GitHub.</p>
      <RequestError error={creationError}/>
      {creationError&&<p className="item-meta">Retry uses the same request key to check any recorded attempt.</p>}
    </>}
    <div className="dialog-actions"><button type="button" className="secondary-button" autoFocus disabled={creating} onClick={attempted?onDismiss:()=>setReview(null)}>{attempted?'Close':'Back'}</button>{!operation&&<button type="button" className="primary-button" disabled={creating} onClick={confirm}>{creating?'Creating…':attempted?'Retry same request':'Confirm creation'}</button>}</div>
  </Dialog>;
  return <Dialog title={`Branch name for ${task.display_id}`} busy={busy} onDismiss={onDismiss}>
    <fieldset disabled={busy} className="task-form-fields">
      <label htmlFor="branch-repository">Repository</label>
      <select id="branch-repository" value={repository} onChange={event=>{setRepository(event.target.value);setBaseChoice(null);setNotice('');}}>
        {!selected&&<option value={repository}>Select an active repository</option>}
        {choices.map(repo=><option key={repo.id} value={repo.id}>{repo.owner_name}/{repo.repo_name}</option>)}
      </select>
      {repositories.isPending&&<LoadingState inline label="Loading repositories…"/>}
      <RequestError error={repositories.error} onRetry={repositories.refetch}/><LoadMore query={repositories}/>
      <label htmlFor="branch-base">Base branch</label>
      <select id="branch-base" value={baseAvailable?base:''} disabled={!selected||branches.isPending||!!branches.error} onChange={event=>{setBaseChoice(event.target.value);setNotice('');}}>
        <option value="">Select a base branch</option>
        {selected&&branches.items.map(branch=><option key={branch.name} value={branch.name}>{branch.name}</option>)}
      </select>
      {selected&&branches.isPending&&<LoadingState inline label="Loading base branches…"/>}
      {selected&&!branches.isPending&&!branches.error&&!branches.items.length&&!branches.hasNextPage&&<p role="status">No base branches found.</p>}
      {selected&&<><RequestError error={branches.error} onRetry={branches.refetch}/><LoadMore query={branches}/></>}
      <label htmlFor="branch-type">Branch type</label>
      <select id="branch-type" value={type} onChange={event=>{setType(event.target.value as typeof type);setNotice('');}}>
        <option value="">Automatic</option>{types.map(value=><option key={value} value={value}>{value}</option>)}
      </select>
      <button type="button" className="secondary-button" disabled={busy||!baseAvailable} onClick={generate}>{busy?'Generating…':generated?'Regenerate name':'Generate name'}</button>
    </fieldset>
    <RequestError error={error}/>
    <label htmlFor="branch-name">Branch name</label>
    <input id="branch-name" value={name} maxLength={128} disabled={busy} onChange={event=>{setName(event.target.value);setNotice('');}} aria-invalid={!!name&&!valid} aria-describedby="branch-template" spellCheck={false} autoComplete="off"/>
    <p id="branch-template" className="item-meta">Use {template}. You can edit or enter a name manually.</p>
    {name&&!valid&&<p role="alert" className="form-error">Enter a name matching the workspace template and task number.</p>}
    <p role="status" className="item-meta">{notice}</p>
    <div className="dialog-actions"><button type="button" className="secondary-button" disabled={busy} onClick={onDismiss}>Close</button><button type="button" className="secondary-button" disabled={busy||!valid} onClick={copy}>Copy name</button><button type="button" className="primary-button" disabled={busy||!valid||!baseAvailable} onClick={prepareReview}>Review branch</button></div>
  </Dialog>;
}
