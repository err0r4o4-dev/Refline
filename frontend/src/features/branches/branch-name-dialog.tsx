'use client';

import { useRef,useState,type ChangeEvent } from 'react';
import { Dialog } from '@/components/dialog';
import { DiscardGuard,useDiscardGuard } from '@/components/discard-guard';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { usePages } from '@/lib/use-pages';
import { APIError,type Repository } from '../auth/api';
import type { Options } from '../tasks/task-dialog';
import { type Task } from '../tasks/task-model';
import { answerLost } from './app-approval';
import { BranchArt,type ArtState } from './branch-drawing';
import { BranchOperationCard,type BranchCreate,type BranchOperation } from './branch-operation';
import { isSafeName,typedName } from './branch-name';
import { denial,useBranchRules } from './branch-rules';
import { branchGroup } from './branch-state';
import { useBranchNameStart } from './use-branch-name-start';

export type SuggestionInput=components['schemas']['BranchSuggestionCreate'];
export type Suggestion=components['schemas']['BranchSuggestion'];

const operationArt:Record<BranchOperation['status'],ArtState>={created:'created',pending:'unconfirmed',unknown:'unconfirmed',failed:'empty',conflict:'empty'};

function rememberExcluded(previous:string[],extra:(string|undefined)[]){
  const next=[...previous];
  for(const item of extra){
    if(!item||!isSafeName(item))continue;
    const index=next.indexOf(item);
    if(index!==-1)next.splice(index,1);
    next.push(item);
  }
  return next.slice(-20);
}

export function BranchNameDialog({task,repositories,userId,busy,error,onDismiss,onGenerate,onCreate,onRefresh}:{task:Task;repositories:Options<Repository>;userId:string;busy:boolean;error:Error|null;onDismiss:()=>void;onGenerate:(input:SuggestionInput)=>Promise<Suggestion>|void;onCreate:(input:BranchCreate,key:string)=>Promise<BranchOperation>;onRefresh:(id:string)=>Promise<BranchOperation>}) {
  const t=useT();
  const [repository,setRepository]=useState(task.repository_id);
  const [baseChoice,setBaseChoice]=useState<string|null>(null);
  const type:SuggestionInput['type']|''=task.task_type??'';
  const start=useBranchNameStart(userId,task.id);
  const prefix=start??(type?`${type}/`:'');
  // Without a draft the field follows the prefix, which can arrive after the dialog opens.
  const [draft,setDraft]=useState<string|null>(null);
  const name=draft??prefix;
  const guard=useDiscardGuard(!!name&&name!==prefix,onDismiss);
  const [suggestion,setSuggestion]=useState<Suggestion|null>(null);
  const [excluded,setExcluded]=useState<string[]>([]);
  const [notice,setNotice]=useState('');
  const [review,setReview]=useState<{input:BranchCreate;key:string;repository:string}|null>(null);
  const [operation,setOperation]=useState<BranchOperation|null>(null);
  const [creationError,setCreationError]=useState<Error|null>(null);
  const [creating,setCreating]=useState(false);
  const [taken,setTaken]=useState<{repository:string;name:string;message:MessageKey}|null>(null);
  const pending=useRef(false);
  const choices=repositories.items.filter(repo=>repo.state==='active');
  const selected=choices.find(repo=>repo.id===repository);
  // A workspace has one repository, so there is a choice only in an older one with several.
  const single=!!selected&&choices.length===1&&!repositories.isPending&&!repositories.error&&!repositories.hasNextPage;
  const branches=usePages<components['schemas']['RemoteBranch']>(['remote-branches',userId,repository,''],`repositories/${repository}/remote-branches`,!!selected);
  // The task details behind this dialog read the same query. Without an answer there is no warning, because creation does not depend on it.
  const own=usePages<BranchOperation>(['branch-operations',userId,task.workspace_id,task.id],`tasks/${task.id}/branches`);
  const unmerged=own.items.filter(branch=>branchGroup(branch)==='open');
  const rules=useBranchRules(userId,selected?.id);
  const defaultDenied=selected?.default_branch?denial(t,rules.data,selected.default_branch,'base'):undefined;
  const base=baseChoice??(defaultDenied?'':selected?.default_branch)??'';
  const baseDenied=baseChoice?denial(t,rules.data,baseChoice,'base'):defaultDenied;
  const baseAvailable=!!selected&&!baseDenied&&!branches.isPending&&!branches.error&&branches.items.some(branch=>branch.name===base);
  const valid=isSafeName(name);
  const nameTaken=taken?.repository===repository&&taken.name===name?taken.message:null;
  async function generate(){
    if(!selected||!baseAvailable||pending.current)return;
    pending.current=true;
    setNotice('');
    const excludeNames=rememberExcluded(excluded,[taken?.repository===selected.id?taken.name:undefined,name]);
    if(excludeNames.length!==excluded.length||excludeNames.some((item,index)=>item!==excluded[index]))setExcluded(excludeNames);
    try {
      const result=await onGenerate({repository_id:selected.id,base_branch:base,...(type?{type}:{}),...(excludeNames.length?{exclude_names:excludeNames}:{})});
      if(result){
        setDraft(result.branch_name);
        setSuggestion(result);
        setExcluded(previous=>rememberExcluded(previous,[...excludeNames,result.branch_name]));
      }
    } catch { /* The mutation provides an actionable error. Preserve any manual draft. */ }
    finally {pending.current=false;}
  }
  async function confirm(current:{input:BranchCreate;key:string;repository:string}) {
    if(pending.current||operation)return;
    pending.current=true;setCreating(true);setCreationError(null);
    // A used name can never succeed, so go back to the field instead of offering to retry the same request.
    const reject=(message:MessageKey)=>{setTaken({repository:current.input.repository_id,name:current.input.branch_name,message});setReview(null);};
    try{
      const result=await onCreate(current.input,current.key);
      if(result.status==='conflict')reject('branchDlg.nameExists');
      else setOperation(result);
    }
    catch(err){if(err instanceof APIError&&err.code==='branch_reserved')reject('branchDlg.nameReserved');else{if(err instanceof APIError&&err.code==='branch_rule_denied')void rules.refetch();setCreationError(err instanceof Error?err:new Error('branchDlg.confirmFailed'));}}
    finally{pending.current=false;setCreating(false);}
  }
  function changeName(event:ChangeEvent<HTMLInputElement>){
    const input=event.target,caret=input.selectionStart,next=typedName(input.value,task.display_id);
    // Writing the value moves the caret to the end, so put it back for edits in the middle of the name.
    if(next!==input.value){input.value=next;input.setSelectionRange(caret,caret);}
    setDraft(next);setNotice('');
  }
  function create(){
    if(!selected||!baseAvailable||!valid||nameTaken||pending.current)return;
    const suggestionMatches=suggestion?.repository_id===selected.id&&suggestion.base_branch===base&&suggestion.branch_name===name;
    const next={input:{repository_id:selected.id,base_branch:base,branch_name:name,...(suggestionMatches?{suggestion_id:suggestion.id}:{})},key:crypto.randomUUID(),repository:`${selected.owner_name}/${selected.repo_name}`};
    setReview(next);void confirm(next);
  }
  if(review)return <Dialog title={operation?t('branchDlg.statusTitle'):t('branchDlg.create')} busy={creating} onDismiss={onDismiss}>
    <BranchArt state={operation?operationArt[operation.status]:answerLost(creationError)?'unconfirmed':'planned'} name={review.input.branch_name} base={review.input.base_branch}/>
    {operation?<BranchOperationCard branch={operation} repository={review.repository} onRefresh={async()=>{setOperation(await onRefresh(operation.id));}}/>:<>
      <dl className="branch-review"><dt>{t('branchDlg.repository')}</dt><dd>{review.repository}</dd><dt>{t('branchDlg.base')}</dt><dd><code>{review.input.base_branch}</code></dd><dt>{t('branchDlg.name')}</dt><dd><code>{review.input.branch_name}</code></dd></dl>
      <RequestError error={creationError}/>
      {creationError&&<p className="item-meta">{t('branchDlg.retryHint')}</p>}
    </>}
    <div className="dialog-actions"><button type="button" className="secondary-button" autoFocus disabled={creating} onClick={onDismiss}>{t('common.close')}</button>{!operation&&<button type="button" className="primary-button" disabled={creating} onClick={()=>void confirm(review)}>{creating?t('common.creating'):t('branchDlg.retry')}</button>}</div>
  </Dialog>;
  return <Dialog title={t('branchDlg.title',{id:task.display_id})} busy={busy} onDismiss={guard.dismiss}>
    <BranchArt state={valid&&!nameTaken?'planned':'empty'} name={name} base={base}/>
    {unmerged.length>0&&<div role="note" className="detail-note branch-warning">
      <strong>{t(unmerged.length===1?'branchDlg.unmerged.one':'branchDlg.unmerged.many',{count:unmerged.length})}</strong>
      <ul>{unmerged.map(branch=><li key={branch.id}><code>{branch.branch_name}</code></li>)}</ul>
      <p>{t('branchDlg.unmergedHint')}</p>
    </div>}
    <fieldset disabled={busy} className="task-form-fields">
      {!single&&<><label htmlFor="branch-repository">{t('branchDlg.repository')}</label>
      <select id="branch-repository" value={repository} onChange={event=>{setRepository(event.target.value);setBaseChoice(null);setNotice('');}}>
        {!selected&&<option value={repository}>{t('branchDlg.selectRepository')}</option>}
        {choices.map(repo=><option key={repo.id} value={repo.id}>{repo.owner_name}/{repo.repo_name}</option>)}
      </select>
      {repositories.isPending&&<LoadingState inline label={t('workspace.loadingRepositories')}/>}
      <RequestError error={repositories.error} onRetry={repositories.refetch}/><LoadMore query={repositories}/></>}
      <label htmlFor="branch-base">{t('branchDlg.base')}</label>
      <select id="branch-base" value={baseAvailable?base:''} disabled={!selected||branches.isPending||!!branches.error} aria-describedby={[single&&'branch-base-help',baseDenied&&'branch-base-denied'].filter(Boolean).join(' ')||undefined} onChange={event=>{setBaseChoice(event.target.value);setNotice('');}}>
        <option value="">{t('branchDlg.selectBase')}</option>
        {selected&&branches.items.map(branch=><option key={branch.name} value={branch.name} disabled={!!denial(t,rules.data,branch.name,'base')}>{branch.name}</option>)}
      </select>
      {single&&<p id="branch-base-help" className="field-help">{t('branchDlg.repository')}: {selected.owner_name}/{selected.repo_name}</p>}
      {baseDenied&&<p id="branch-base-denied" className="detail-note">{baseDenied}</p>}
      {selected&&branches.isPending&&<LoadingState inline label={t('branchDlg.loadingBase')}/>}
      {selected&&!branches.isPending&&!branches.error&&!branches.items.length&&!branches.hasNextPage&&<p role="status">{t('branchDlg.noBase')}</p>}
      {selected&&<><RequestError error={branches.error} onRetry={branches.refetch}/><LoadMore query={branches}/></>}
    </fieldset>
    <RequestError error={error}/>
    <label htmlFor="branch-name">{t('branchDlg.name')}</label>
    <div className="input-action">
      <input id="branch-name" value={name} maxLength={128} disabled={busy} autoFocus={!!taken} onChange={changeName} aria-invalid={(!!name&&name!==prefix&&!valid)||!!nameTaken} aria-describedby={nameTaken?'branch-name-error':'branch-name-help'} spellCheck={false} autoComplete="off"/>
      <button type="button" className="secondary-button" disabled={busy||!baseAvailable} onClick={generate}>{busy?t('branchDlg.generating'):t('branchDlg.generate')}</button>
    </div>
    {nameTaken&&<p id="branch-name-error" role="alert" className="form-error field-error">{t(nameTaken)}</p>}
    <p id="branch-name-help" className="field-help">{t('branchDlg.nameHelp')}</p>
    <p role="status" className="item-meta">{notice}</p>
    <DiscardGuard guard={guard}><button type="button" className="secondary-button" disabled={busy} onClick={guard.dismiss}>{t('common.cancel')}</button><button type="button" className="primary-button" disabled={busy||!valid||!!nameTaken||!baseAvailable} onClick={create}>{t('branchDlg.create')}</button></DiscardGuard>
  </Dialog>;
}
