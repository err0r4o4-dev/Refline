'use client';

import { useQuery,useQueryClient } from '@tanstack/react-query';
import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { limited,limitedPause } from '@/lib/rate-limit';
import { useActive } from '@/lib/use-active';
import { api,APIError,withCurrentSession,type Profile } from '../auth/api';
import type { Task } from '../tasks/task-model';
import { AppApproval,explain,mayNeedApproval } from './app-approval';
import { isSafeName } from './branch-name';
import { switchCommand,type BranchOperation } from './branch-operation';
import { BranchArt,type ArtState } from './branch-drawing';
import { CheckResults } from './check-results';
import { githubURL } from './github-url';
import { draftChangeMessage,draftMergeTitle,draftPullRequestTitle } from './merge-message';

type MergeView=components['schemas']['MergeView'];
type MergeChecks=components['schemas']['MergeChecks'];
export type MergeChanges=components['schemas']['MergeChanges'];
type ActionResult=components['schemas']['BranchActionResult'];
type Method=components['schemas']['BranchMerge']['method'];
type Change={path:'pull-request';body:components['schemas']['PullRequestCreate']}|{path:'merge';body:components['schemas']['BranchMerge']};

const methodKeys:Record<Method,MessageKey>={merge:'merge.method.merge',squash:'merge.method.squash',rebase:'merge.method.rebase'};
const methodHints:Record<Method,MessageKey>={merge:'merge.method.merge.hint',squash:'merge.method.squash.hint',rebase:'merge.method.rebase.hint'};
// The details of a task show the same commits and files.
export const changesKey=(userId:string,branchId:string)=>['branch-changes',userId,branchId] as const;
const pollInterval=2000,pollLimit=20000;
// Each full reading costs several GitHub calls, so it is slower.
const followInterval=10000;
// GitHub registers CI some time after a push or a new pull request, so an early empty result is not final.
const startLimit=2*60000;

function failure(code:string|null) {return explain(new APIError(409,'merge.error.github_rejected',code??''));}

// A pull request that waits for its merge keeps the line open. Only a confirmed merge returns it to the base branch.
export function mergeArt(state:'loading'|'unresolved'|'none'|'open'|'merged'|'again',mergeability?:MergeView['mergeability'],checks?:MergeChecks['state']):ArtState {
  switch(state){
    case 'loading':return 'base';
    case 'unresolved':return 'unconfirmed';
    case 'none':case 'again':return 'unopened';
    case 'merged':return 'merged';
    case 'open':return mergeability==='conflict'?'conflict':checks==='failed'?'failed':'open';
  }
}

// denied is the reason why a branch rule forbids this merge. Opening a pull request has no rule.
export function MergeDialog({branch,task,remaining,canWrite,denied,profile,onProfile,onDone,onDelete,onChanged,onDismiss}:{branch:BranchOperation;task:Task;remaining:number;canWrite:boolean;denied?:string;profile:Profile;onProfile:(profile:Profile)=>void;onDone:()=>void;onDelete:(branch:BranchOperation)=>void;onChanged:()=>Promise<void>;onDismiss:()=>void}) {
  const t=useT();
  const client=useQueryClient();
  const path=`branches/${branch.id}/merge`;
  const queryKey=['branch-merge',profile.user.id,branch.id];
  const query=useQuery({queryKey,queryFn:()=>api<MergeView>(path),gcTime:0,staleTime:Infinity,retry:false});
  const [title,setTitle]=useState(()=>draftPullRequestTitle(task,branch));
  const [editedPrBody,setEditedPrBody]=useState<string|null>(null);
  const [editedMergeTitle,setEditedMergeTitle]=useState<string|null>(null);
  const [editedMergeMessage,setEditedMergeMessage]=useState<string|null>(null);
  const [chosen,setChosen]=useState<Method|null>(null);
  const [busy,setBusy]=useState<Change['path']|null>(null);
  const [notice,setNotice]=useState<MessageKey|null>(null);
  const [error,setError]=useState<Error|null>(null);
  const [stalled,setStalled]=useState(false);
  const [opened,setOpened]=useState(false);
  // The pull request or its head is new, so GitHub can still add checks to a result that has passed.
  const [recent,setRecent]=useState(false);
  const [shownHead,setShownHead]=useState<string|null>(null);
  // The head for which waiting for CI has ended.
  const [settledHead,setSettledHead]=useState<string|null>(null);
  const [pollError,setPollError]=useState<Error|null>(null);
  const pending=useRef(false);
  // Following waits until this time after GitHub or Refline limited the requests.
  const resumeAt=useRef(0);
  const present=useActive();
  // A request without an answer may have been applied, so repeating it must reuse its key.
  const attempt=useRef<{input:string;key:string}|null>(null);
  const status=useRef<HTMLParagraphElement>(null);
  const known=useRef(branch.pull_request?.state);
  const changed=useRef(onChanged);
  useEffect(()=>{changed.current=onChanged;});

  const view=query.data;
  const current=view?.branch??branch;
  const pull=current.pull_request;
  const base=current.base_branch;
  const unresolved=!!view?.action&&(view.action.status==='unknown'||view.action.status==='pending');
  const state=!view?'loading':unresolved?'unresolved':pull?.state==='merged'?(view.changes?.total_commits?'again':'merged'):pull?.state==='open'?'open':'none';
  const checking=state==='open'&&view?.mergeability==='checking';
  const method=chosen&&view?.methods.includes(chosen)?chosen:view?.methods[0];
  const link=githubURL(pull?.html_url);
  const checks=state==='open'?view?.checks:null;
  const checksDenied=checks?.state==='unavailable'&&checks.denied;
  const head=view?.head_sha??null;
  // Every way of reading the view can bring a new head: following, a refused merge or a retry.
  if(head&&head!==shownHead){
    setShownHead(head);
    if(shownHead)setRecent(true);
  }
  const starting=!!checks&&(checks.state==='none'||(checks.state==='unavailable'&&!checks.denied)||(recent&&checks.state==='passed'))&&settledHead!==head;
  const canOpen=canWrite&&(state==='none'||state==='again')&&view?.mergeability==='none'&&!!view.head_sha&&view.changes?.total_commits!==0;
  const canMerge=canWrite&&state==='open'&&!denied;
  const prBody=editedPrBody??draftChangeMessage(task,current,view?.changes);
  const mergeTitle=editedMergeTitle??draftMergeTitle(task,current,view?.pull_request_title,pull?.number);
  const mergeMessage=editedMergeMessage??draftChangeMessage(task,current,view?.changes);
  const needsMergeMessage=!!method&&method!=='rebase';
  const mergeMessageReady=!needsMergeMessage||(!!mergeTitle.trim()&&!!mergeMessage.trim());
  const local=switchCommand(current);

  // The details behind the dialog need no request of their own for what was just read.
  useEffect(()=>{if(view?.changes)client.setQueryData(changesKey(profile.user.id,branch.id),view);},[view,client,profile.user.id,branch.id]);

  // Reading the view can discover a change made on GitHub, so the lists behind the dialog need it too.
  useEffect(()=>{
    if(!view||view.branch.pull_request?.state===known.current)return;
    known.current=view.branch.pull_request?.state;
    void changed.current();
  },[view]);

  // Swapping the content can remove the focused button. Keep keyboard users inside, at the new state.
  useEffect(()=>{if(state!=='loading'&&document.activeElement===document.body)status.current?.focus();},[state]);

  const key=queryKey.join('/');
  // Everything that can change on GitHub updates by itself. Only the short conflict calculation is read quickly.
  const quick=checking&&!stalled;
  const polling=present&&!busy&&(checking||(state==='open'&&view?.mergeability==='conflict')||checks?.state==='running'||starting);
  useEffect(()=>{
    if(!polling)return;
    let active=true,running=false;
    const started=Date.now();
    const timer=setInterval(async()=>{
      if(running||document.hidden||Date.now()<resumeAt.current)return;
      if(quick&&Date.now()-started>pollLimit){setStalled(true);return;}
      running=true;
      try{
        const next=await api<MergeView>(quick?`${path}?changes=false`:path);
        if(!active)return;
        setPollError(null);
        setError(old=>limited(old)?null:old);
        const previous=client.getQueryData<MergeView>(key.split('/'));
        const moved=previous?.head_sha!==next.head_sha;
        if(!quick){
          if(moved)setNotice('merge.headChanged');
          client.setQueryData<MergeView>(key.split('/'),next);
        }else if(!moved)client.setQueryData<MergeView>(key.split('/'),{...next,changes:previous.changes,checks:previous.checks});
        else{
          // The shown CI result belongs to the previous head.
          client.setQueryData<MergeView>(key.split('/'),old=>old&&{...old,checks:null});
          await client.invalidateQueries({queryKey:key.split('/')});
        }
      }catch(reason){if(limited(reason))resumeAt.current=Date.now()+limitedPause;if(active){setPollError(explain(reason));setStalled(true);}}
      finally{
        running=false;
        // Checked after the reading, so a tab that was hidden for long still gets a current result.
        if(active&&!quick&&starting&&Date.now()-started>=startLimit)setSettledHead(head);
      }
    },quick?pollInterval:followInterval);
    return ()=>{active=false;clearInterval(timer);};
  },[polling,quick,starting,head,path,key,client]);

  function pause(reason:unknown){
    if(!limited(reason))return;
    resumeAt.current=Date.now()+limitedPause;
    setStalled(true);
  }

  async function reload(){
    setError(null);setPollError(null);setNotice(null);setStalled(false);
    resumeAt.current=0;
    const {data,error:refused}=await query.refetch();
    if(limited(refused)){pause(refused);setPollError(explain(refused));return;}
    if(!unresolved||!data?.action||data.action.status==='pending'||data.action.status==='unknown')return;
    // The attempt has a final result, so the next click is a new one.
    attempt.current=null;
    if(data.action.status==='failed')setError(failure(data.action.error_code));
    else if(data.action.kind==='open_pr'){setOpened(true);setRecent(true);}
  }

  async function submit(change:Change) {
    if(pending.current)return;
    pending.current=true;setBusy(change.path);setError(null);setPollError(null);setNotice(null);
    const input=JSON.stringify(change);
    if(attempt.current?.input!==input)attempt.current={input,key:crypto.randomUUID()};
    const {key:idempotencyKey}=attempt.current;
    try{
      const result=await withCurrentSession(profile,onProfile,csrf=>api<ActionResult>(`branches/${branch.id}/${change.path}`,{method:'POST',body:change.body,csrf,idempotencyKey}));
      const {action}=result;
      resumeAt.current=0;
      if(action.status==='failed'||action.status==='succeeded')attempt.current=null;
      if(action.status==='failed')setError(failure(action.error_code));
      known.current=result.branch.pull_request?.state;
      await onChanged();
      if(change.path==='merge'&&action.status==='succeeded')client.setQueryData<MergeView>(queryKey,old=>old&&{...old,branch:result.branch,action,mergeability:'none',methods:[],changes:null,checks:null});
      else if(action.status==='unknown'||action.status==='pending')client.setQueryData<MergeView>(queryKey,old=>old&&{...old,branch:result.branch,action});
      else{if(change.path==='pull-request'&&action.status==='succeeded'){setOpened(true);setRecent(true);}setStalled(false);pause((await query.refetch()).error);}
    }catch(reason){
      // The API answers 4xx before it starts an attempt, so the next click is a new one.
      if(reason instanceof APIError&&reason.status<500){
        attempt.current=null;
        if(reason.status===409){
          setStalled(false);pause((await query.refetch()).error);
          if(reason.code==='head_changed'){setNotice('merge.headChanged');return;}
        }
      }
      pause(reason);
      if(reason instanceof APIError&&reason.code==='branch_rule_denied')void client.invalidateQueries({queryKey:['branch-rules',profile.user.id]});
      setError(explain(reason));
    }finally{pending.current=false;setBusy(null);}
  }

  const spinner=<span className="button-spinner" aria-hidden="true"/>;
  const summary=state==='unresolved'?t('merge.unconfirmed')
    :state==='merged'?t('merge.merged',{base})
    :state==='again'?t('merge.again',{base})
    :view?.mergeability==='retargeted'?t('merge.retargeted',{base})
    :view?.mergeability==='base_missing'?t('merge.baseMissing',{base})
    :state==='none'&&!view?.head_sha?t('merge.branchGone')
    :state==='none'&&view?.changes?.total_commits===0?t('merge.noCommits',{base})
    :state==='none'?t(pull?'merge.closed':'merge.notOpened',{base})
    :checking?t(stalled?'merge.checkStalled':'merge.checking')
    :state==='open'?t(view?.mergeability==='conflict'?'merge.conflict':'merge.clean',{base}):'';

  return <Dialog title={t('merge.title',{base})} busy={!!busy} onDismiss={onDismiss} className="merge-dialog">
    <BranchArt state={state==='none'&&!view?.head_sha?'gone':mergeArt(state,view?.mergeability,checks?.state)} name={branch.branch_name} base={base}/>
    {query.isPending&&<LoadingState inline label={t('merge.loading')}/>}
    {!view&&<RequestError error={query.error&&explain(query.error)} onRetry={()=>void reload()}/>}
    {!view&&mayNeedApproval(query.error)&&<AppApproval branch={branch} userId={profile.user.id}/>}
    {view&&<div className="merge-state" key={state}>
      <p role="status" ref={status} tabIndex={-1} className="merge-summary" data-tone={state==='merged'||view.mergeability==='clean'?'success':view.mergeability==='conflict'?'danger':undefined}>{checking&&!stalled&&spinner}<span>{notice&&`${t(notice)} `}{summary}</span></p>
      {state==='merged'&&remaining>0&&<p className="item-meta">{t(remaining===1?'merge.remaining.one':'merge.remaining.many',{count:remaining})}</p>}
      {state==='merged'&&task.status==='merged'&&task.merge_checks==='waiting'&&<p className="item-meta">{t('merge.autoDone')}</p>}
      {state==='open'&&view.mergeability==='conflict'&&<div className="merge-conflict">
        <p>{t('merge.conflictHelp')}</p>
        {local&&isSafeName(base)&&<><p className="item-meta">{t('merge.conflictLocal')}</p><pre className="branch-command"><code>{`${local}\ngit merge origin/${base}`}</code></pre></>}
      </div>}
      {view.changes&&view.changes.total_commits>0&&<Changes changes={view.changes}/>}
      {checks&&<CheckResults checks={checks} canMerge={canMerge&&view.mergeability==='clean'&&!!view.methods.length} waiting={opened&&starting&&checks.state==='none'}/>}
      {checksDenied&&<AppApproval branch={current} userId={profile.user.id}/>}
      {canOpen&&<form id="open-pull-request" className="merge-fields" onSubmit={event=>{event.preventDefault();if(title.trim()&&prBody.trim())void submit({path:'pull-request',body:{title:title.trim(),body:prBody.trim()}});}}>
        <div className="merge-field">
          <label htmlFor="pull-request-title">{t('merge.prTitle')}</label>
          <input id="pull-request-title" value={title} maxLength={256} disabled={!!busy} autoComplete="off" onChange={event=>setTitle(event.target.value)}/>
        </div>
        <div className="merge-field">
          <label htmlFor="pull-request-body">{t('merge.prBody')}</label>
          <textarea id="pull-request-body" value={prBody} rows={6} maxLength={4000} disabled={!!busy} onChange={event=>setEditedPrBody(event.target.value)}/>
        </div>
      </form>}
      {canMerge&&!!view.methods.length&&<fieldset id="merge-method" role="radiogroup" aria-labelledby="merge-method-label" disabled={!!busy}><legend id="merge-method-label">{t('merge.method')}</legend>
        <div className="option-list">{view.methods.map(value=><label key={value}><input type="radio" name="merge-method" value={value} checked={value===method} aria-labelledby={`merge-method-${value}`} aria-describedby={`merge-method-${value}-hint`} onChange={()=>setChosen(value)}/><span id={`merge-method-${value}`}>{t(methodKeys[value])}</span><small id={`merge-method-${value}-hint`}>{t(methodHints[value])}</small></label>)}</div></fieldset>}
      {canMerge&&needsMergeMessage&&<div className="merge-fields">
        <div className="merge-field">
          <label htmlFor="merge-commit-title">{t('merge.commitTitle')}</label>
          <input id="merge-commit-title" value={mergeTitle} maxLength={256} disabled={!!busy} autoComplete="off" onChange={event=>setEditedMergeTitle(event.target.value)}/>
        </div>
        <div className="merge-field">
          <label htmlFor="merge-commit-message">{t('merge.commitMessage')}</label>
          <textarea id="merge-commit-message" value={mergeMessage} rows={6} maxLength={4000} disabled={!!busy} onChange={event=>setEditedMergeMessage(event.target.value)}/>
        </div>
      </div>}
      {canMerge&&method==='rebase'&&<p className="item-meta">{t('merge.rebaseNoMessage')}</p>}
      {canMerge&&!view.methods.length&&<p className="item-meta">{t('merge.noMethods')}</p>}
      {canWrite&&denied&&(canOpen||state==='open')&&<p id="merge-denied" className="detail-note">{denied}</p>}
      <RequestError error={error??pollError??(query.error&&explain(query.error))} onRetry={!busy&&!query.isFetching&&[error,pollError,query.error].some(limited)?()=>void reload():undefined}/>
      {mayNeedApproval(error??pollError??query.error)&&!checksDenied&&<AppApproval branch={current} userId={profile.user.id}/>}
      <div className="dialog-actions">
        {link&&<a className="secondary-button" href={link.href} target="_blank" rel="noreferrer"><Icon name="external"/>{t(view.mergeability==='conflict'?'merge.resolveOnGithub':'merge.viewPullRequest')}</a>}
        {state==='unresolved'&&<button type="button" className="secondary-button" disabled={query.isFetching} onClick={()=>void reload()}>{query.isFetching&&spinner}{t('branchOp.check')}</button>}
        {canWrite&&state!=='merged'&&<button type="button" className="secondary-button" disabled={!!busy} onClick={onDismiss}>{t(canOpen||state==='open'?'common.cancel':'common.close')}</button>}
        {canOpen&&<button type="submit" form="open-pull-request" className="primary-button" aria-busy={!!busy} disabled={!!busy||!title.trim()||!prBody.trim()}>{busy&&spinner}{t(busy?'merge.opening':'merge.open')}</button>}
        {canWrite&&state==='open'&&<button type="button" className="primary-button" aria-busy={!!busy} aria-describedby={denied?'merge-denied':undefined} disabled={!!busy||!!denied||query.isFetching||view.mergeability!=='clean'||!method||!mergeMessageReady} onClick={()=>{if(method&&mergeMessageReady)void submit({path:'merge',body:method==='rebase'?{method,head_sha:view.head_sha}:{method,head_sha:view.head_sha,commit_title:mergeTitle.trim(),commit_message:mergeMessage.trim()}});}}>{busy&&spinner}{busy?t('merge.merging'):t('merge.confirm',{base})}</button>}
        {canWrite&&state==='merged'&&!current.deleted_at&&<button type="button" className="secondary-button" data-tone="danger" onClick={()=>onDelete(current)}><Icon name="trash"/>{t('deleteBranch.action')}</button>}
        {canWrite&&state==='merged'&&task.status!=='done'&&task.merge_checks!=='waiting'&&<button type="button" className="primary-button" onClick={onDone}><Icon name="check"/>{t('merge.moveDone')}</button>}
      </div>
    </div>}
  </Dialog>;
}

export function Changes({changes,folded=false}:{changes:MergeChanges;folded?:boolean}) {
  const t=useT();
  const {commits,files,total_commits,total_files,files_truncated}=changes;
  return <>
    <details className="merge-changes" open={!folded}><summary>{t(total_commits===1?'merge.commits.one':'merge.commits.many',{count:total_commits})}</summary>
      <ul>{commits.map(commit=><li key={commit.sha}><span>{commit.title}</span><span className="item-meta">{commit.author&&`${commit.author} · `}<code>{commit.sha.slice(0,7)}</code></span></li>)}</ul>
      {total_commits>commits.length&&<p className="item-meta">{t('merge.truncated',{shown:commits.length})}</p>}
    </details>
    <details className="merge-changes"><summary>{t(total_files===1&&!files_truncated?'merge.files.one':'merge.files.many',{count:`${total_files}${files_truncated&&total_files<=files.length?'+':''}`})}</summary>
      <ul>{files.map(file=><li key={file.path}><code>{file.path}</code><span className="item-meta"><span className="diff-added">+{file.additions}</span> <span className="diff-removed">−{file.deletions}</span></span></li>)}</ul>
      {files_truncated&&<p className="item-meta">{t('merge.truncated',{shown:files.length})}</p>}
    </details>
  </>;
}
