'use client';

import { useQuery,useQueryClient } from '@tanstack/react-query';
import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon,type IconName } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { isMessageKey } from '@/lib/i18n/locale';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { api,APIError,withCurrentSession,type Profile } from '../auth/api';
import type { Task } from '../tasks/task-model';
import { CheckLogo } from './check-logo';
import { githubURL,isSafeName,switchCommand,type BranchOperation } from './branch-operation';

type MergeView=components['schemas']['MergeView'];
type MergeChanges=components['schemas']['MergeChanges'];
type MergeChecks=components['schemas']['MergeChecks'];
type ActionResult=components['schemas']['BranchActionResult'];
type Method=components['schemas']['BranchMerge']['method'];
type Change={path:'pull-request';body:components['schemas']['PullRequestCreate']}|{path:'merge';body:components['schemas']['BranchMerge']};

const methodKeys:Record<Method,MessageKey>={merge:'merge.method.merge',squash:'merge.method.squash',rebase:'merge.method.rebase'};
const checkKeys:Record<MergeChecks['state'],MessageKey>={failed:'merge.ci.failed',running:'merge.ci.running',passed:'merge.ci.passed',none:'merge.ci.none',unavailable:'merge.ci.unavailable'};
const checkIcons:Record<MergeChecks['state'],IconName>={failed:'close',running:'clock',passed:'check',none:'info',unavailable:'info'};
const checkItemKeys:Record<MergeChecks['items'][number]['state'],MessageKey>={failed:'merge.ci.item.failed',running:'merge.ci.item.running',passed:'merge.ci.item.passed'};
// Conventional Commits has no hotfix type and shortens feature. The other task types already match.
function pullRequestTitle({task_type:type,display_id,title}:Task) {
  const prefix=type==='feature'?'feat: ':type==='hotfix'?'fix: ':type?`${type}: `:'';
  return `${prefix}${display_id} ${title}`.slice(0,256);
}
const pollInterval=2000,pollLimit=20000;
// Each reading costs several GitHub calls, so following CI is slower and ends after half an hour.
const checksInterval=10000,checksLimit=30*60*1000;

// Stable API codes are explained in the current language. Anything else keeps the server's message.
function explain(error:unknown):Error {
  if(!(error instanceof Error))return new Error('error.generic');
  const key=error instanceof APIError?`merge.error.${error.code}`:'';
  return error instanceof APIError&&isMessageKey(key)?new APIError(error.status,key,error.code):error;
}

// GitHub answers these when the App lacks a permission that the owner of its installation has not approved yet.
function mayNeedApproval(error?:Error|null) {return error instanceof APIError&&(error.code==='github_permission_required'||error.code==='github_denied');}

function failure(code:string|null) {return explain(new APIError(409,'merge.error.github_rejected',code??''));}

export function MergeDialog({branch,task,remaining,canWrite,profile,onProfile,onDone,onChanged,onDismiss}:{branch:BranchOperation;task:Task;remaining:number;canWrite:boolean;profile:Profile;onProfile:(profile:Profile)=>void;onDone:()=>void;onChanged:()=>Promise<void>;onDismiss:()=>void}) {
  const t=useT();
  const client=useQueryClient();
  const path=`branches/${branch.id}/merge`;
  const queryKey=['branch-merge',profile.user.id,branch.id];
  const query=useQuery({queryKey,queryFn:()=>api<MergeView>(path),gcTime:0,staleTime:Infinity,retry:false});
  const [title,setTitle]=useState(()=>pullRequestTitle(task));
  const [chosen,setChosen]=useState<Method|null>(null);
  const [busy,setBusy]=useState<Change['path']|null>(null);
  const [notice,setNotice]=useState<MessageKey|null>(null);
  const [error,setError]=useState<Error|null>(null);
  const [stalled,setStalled]=useState(false);
  const pending=useRef(false);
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
  const state=!view?'loading':unresolved?'unresolved':pull?.state==='merged'?'merged':pull?.state==='open'?'open':'none';
  const checking=state==='open'&&view?.mergeability==='checking';
  const method=chosen&&view?.methods.includes(chosen)?chosen:view?.methods[0];
  const link=githubURL(pull?.html_url);
  const checks=state==='open'?view?.checks:null;
  const checksDenied=checks?.state==='unavailable'&&checks.denied;
  const local=switchCommand(current);

  // Reading the view can discover a change made on GitHub, so the lists behind the dialog need it too.
  useEffect(()=>{
    if(!view||view.branch.pull_request?.state===known.current)return;
    known.current=view.branch.pull_request?.state;
    void changed.current();
  },[view]);

  // Swapping the content can remove the focused button. Keep keyboard users inside, at the new state.
  useEffect(()=>{if(state!=='loading'&&document.activeElement===document.body)status.current?.focus();},[state]);

  const key=queryKey.join('/');
  useEffect(()=>{
    if(!checking||stalled)return;
    let active=true,running=false;
    const started=Date.now();
    const timer=setInterval(async()=>{
      if(running)return;
      if(Date.now()-started>pollLimit){setStalled(true);return;}
      running=true;
      try{
        const next=await api<MergeView>(`${path}?changes=false`);
        if(!active)return;
        const previous=client.getQueryData<MergeView>(key.split('/'));
        if(previous?.head_sha===next.head_sha)client.setQueryData<MergeView>(key.split('/'),{...next,changes:previous.changes,checks:previous.checks});
        else{
          // The shown CI result belongs to the previous head.
          client.setQueryData<MergeView>(key.split('/'),old=>old&&{...old,checks:null});
          await client.invalidateQueries({queryKey:key.split('/')});
        }
      }catch{if(active)setStalled(true);}
      finally{running=false;}
    },pollInterval);
    return ()=>{active=false;clearInterval(timer);};
  },[checking,stalled,path,key,client]);

  // Follows running CI in the background, without disabling the buttons.
  const following=checks?.state==='running'&&!checking&&!stalled&&!busy;
  useEffect(()=>{
    if(!following)return;
    let active=true,running=false;
    const started=Date.now();
    const timer=setInterval(async()=>{
      if(running||document.hidden)return;
      if(Date.now()-started>checksLimit){setStalled(true);return;}
      running=true;
      try{
        const next=await api<MergeView>(path);
        if(!active)return;
        if(client.getQueryData<MergeView>(key.split('/'))?.head_sha!==next.head_sha)setNotice('merge.headChanged');
        client.setQueryData<MergeView>(key.split('/'),next);
      }catch{if(active)setStalled(true);}
      finally{running=false;}
    },checksInterval);
    return ()=>{active=false;clearInterval(timer);};
  },[following,path,key,client]);

  async function reload(){
    setError(null);setNotice(null);setStalled(false);
    const {data}=await query.refetch();
    if(!unresolved||!data?.action||data.action.status==='pending'||data.action.status==='unknown')return;
    // The attempt has a final result, so the next click is a new one.
    attempt.current=null;
    if(data.action.status==='failed')setError(failure(data.action.error_code));
  }

  async function submit(change:Change) {
    if(pending.current)return;
    pending.current=true;setBusy(change.path);setError(null);setNotice(null);
    const input=JSON.stringify(change);
    if(attempt.current?.input!==input)attempt.current={input,key:crypto.randomUUID()};
    const {key:idempotencyKey}=attempt.current;
    try{
      const result=await withCurrentSession(profile,onProfile,csrf=>api<ActionResult>(`branches/${branch.id}/${change.path}`,{method:'POST',body:change.body,csrf,idempotencyKey}));
      const {action}=result;
      if(action.status==='failed'||action.status==='succeeded')attempt.current=null;
      if(action.status==='failed')setError(failure(action.error_code));
      known.current=result.branch.pull_request?.state;
      await onChanged();
      if(change.path==='merge'&&action.status==='succeeded')client.setQueryData<MergeView>(queryKey,old=>old&&{...old,branch:result.branch,action,mergeability:'none',methods:[],changes:null,checks:null});
      else if(action.status==='unknown'||action.status==='pending')client.setQueryData<MergeView>(queryKey,old=>old&&{...old,branch:result.branch,action});
      else{setStalled(false);await query.refetch();}
    }catch(reason){
      // The API answers 4xx before it starts an attempt, so the next click is a new one.
      if(reason instanceof APIError&&reason.status<500){
        attempt.current=null;
        if(reason.status===409){
          setStalled(false);await query.refetch();
          if(reason.code==='head_changed'){setNotice('merge.headChanged');return;}
        }
      }
      setError(explain(reason));
    }finally{pending.current=false;setBusy(null);}
  }

  const spinner=<span className="button-spinner" aria-hidden="true"/>;
  const summary=state==='unresolved'?t('merge.unconfirmed')
    :state==='merged'?t('merge.merged',{base})
    :view?.mergeability==='retargeted'?t('merge.retargeted',{base})
    :view?.mergeability==='base_missing'?t('merge.baseMissing',{base})
    :state==='none'&&!view?.head_sha?t('merge.branchGone')
    :state==='none'&&view?.changes?.total_commits===0?t('merge.noCommits',{base})
    :state==='none'?t(pull?'merge.closed':'merge.notOpened',{base})
    :checking?t(stalled?'merge.checkStalled':'merge.checking')
    :state==='open'?t(view?.mergeability==='conflict'?'merge.conflict':'merge.clean',{base}):'';

  return <Dialog title={t('merge.title',{base})} busy={!!busy} onDismiss={onDismiss} className="merge-dialog">
    <p className="branch-name"><Icon name="branch"/><code>{branch.branch_name}</code></p>
    {query.isPending&&<LoadingState inline label={t('merge.loading')}/>}
    {!view&&<RequestError error={query.error&&explain(query.error)} onRetry={()=>void reload()}/>}
    {!view&&mayNeedApproval(query.error)&&<AppApproval branch={branch} userId={profile.user.id}/>}
    {view&&<div className="merge-state" key={state}>
      <p role="status" ref={status} tabIndex={-1} className="merge-summary" data-tone={state==='merged'||view.mergeability==='clean'?'success':view.mergeability==='conflict'?'danger':undefined}>{checking&&!stalled&&spinner}<span>{notice&&`${t(notice)} `}{summary}</span></p>
      {state==='merged'&&remaining>0&&<p className="item-meta">{t(remaining===1?'merge.remaining.one':'merge.remaining.many',{count:remaining})}</p>}
      {state==='open'&&view.mergeability==='conflict'&&<div className="merge-conflict">
        <p>{t('merge.conflictHelp')}</p>
        {local&&isSafeName(base)&&<><p className="item-meta">{t('merge.conflictLocal')}</p><pre className="branch-command"><code>{`${local}\ngit merge origin/${base}`}</code></pre></>}
      </div>}
      {view.changes&&view.changes.total_commits>0&&<Changes changes={view.changes}/>}
      {checks&&<CheckResults checks={checks} canMerge={canWrite&&view.mergeability==='clean'&&!!view.methods.length}/>}
      {checksDenied&&<AppApproval branch={current} userId={profile.user.id}/>}
      {canWrite&&state==='none'&&view.mergeability==='none'&&!!view.head_sha&&view.changes?.total_commits!==0&&<form onSubmit={event=>{event.preventDefault();if(title.trim())void submit({path:'pull-request',body:{title:title.trim()}});}}>
        <label htmlFor="pull-request-title">{t('merge.prTitle')}</label>
        <input id="pull-request-title" value={title} maxLength={256} disabled={!!busy} autoComplete="off" onChange={event=>setTitle(event.target.value)}/>
        <div className="dialog-actions"><button type="submit" className="primary-button" aria-busy={!!busy} disabled={!!busy||!title.trim()}>{busy&&spinner}{t(busy?'merge.opening':'merge.open')}</button></div>
      </form>}
      {canWrite&&state==='open'&&!!view.methods.length&&<><label htmlFor="merge-method">{t('merge.method')}</label>
        <select id="merge-method" value={method} disabled={!!busy} onChange={event=>setChosen(event.target.value as Method)}>{view.methods.map(value=><option key={value} value={value}>{t(methodKeys[value])}</option>)}</select></>}
      {canWrite&&state==='open'&&!view.methods.length&&<p className="item-meta">{t('merge.noMethods')}</p>}
      <RequestError error={error??(query.error&&explain(query.error))}/>
      {mayNeedApproval(error??query.error)&&!checksDenied&&<AppApproval branch={current} userId={profile.user.id}/>}
      <div className="dialog-actions">
        {link&&<a className="secondary-button" href={link.href} target="_blank" rel="noreferrer"><Icon name="external"/>{t(view.mergeability==='conflict'?'merge.resolveOnGithub':'merge.viewPullRequest')}</a>}
        {(state==='unresolved'||stalled||view.mergeability==='conflict'||checks?.state==='running')&&<button type="button" className="secondary-button" disabled={query.isFetching} onClick={()=>void reload()}>{query.isFetching&&spinner}{t(state==='unresolved'?'branchOp.check':'merge.checkAgain')}</button>}
        {canWrite&&state==='open'&&<button type="button" className="primary-button" aria-busy={!!busy} disabled={!!busy||query.isFetching||view.mergeability!=='clean'||!method} onClick={()=>{if(method)void submit({path:'merge',body:{method,head_sha:view.head_sha}});}}>{busy&&spinner}{busy?t('merge.merging'):t('merge.confirm',{base})}</button>}
        {canWrite&&state==='merged'&&task.status!=='done'&&<button type="button" className="primary-button" onClick={onDone}><Icon name="check"/>{t('merge.moveDone')}</button>}
      </div>
    </div>}
  </Dialog>;
}

// Only the owner of the App installation can approve, so the link must also be easy to pass on.
function AppApproval({branch,userId}:{branch:BranchOperation;userId:string}) {
  const t=useT();
  const [copied,setCopied]=useState<boolean|null>(null);
  const install=useQuery({queryKey:['app-approval-url',userId],retry:false,queryFn:async()=>{
    const link=githubURL((await api<{url:string}>('workspaces/github/installation-url')).url);
    if(!link)throw new Error('error.generic');
    return link.href;
  }});
  const repository=githubURL(branch.html_url)?.pathname.split('/').slice(1,3).join('/')??t('merge.approval.thisRepository');
  async function copy(url:string){
    try{await navigator.clipboard.writeText(url);setCopied(true);}
    catch{setCopied(false);}
  }
  return <div className="merge-approval">
    <p>{t('merge.approval.help',{repository})}</p>
    {install.isFetching&&<LoadingState inline label={t('common.loading')}/>}
    {!install.isFetching&&<RequestError error={install.error} onRetry={()=>void install.refetch()}/>}
    {install.data&&<div className="branch-operation-actions">
      <a className="secondary-button" href={install.data} target="_blank" rel="noreferrer"><Icon name="external"/>{t('merge.approval.open')}</a>
      <button type="button" className="secondary-button" onClick={()=>void copy(install.data)}><Icon name={copied?'check':'copy'}/>{t('merge.approval.copy')}</button>
    </div>}
    {copied!==null&&<p role="status" className="item-meta">{t(copied?'merge.approval.copied':'merge.approval.copyManual')}</p>}
    {copied===false&&<pre className="branch-command"><code>{install.data}</code></pre>}
  </div>;
}

function secureLink(value:string|null) {
  if(!value)return null;
  try{const url=new URL(value);return url.protocol==='https:'&&!url.username&&!url.password?url.href:null;}
  catch{return null;}
}

// CI informs the decision. Whether it is required is up to the branch protection on GitHub.
function CheckResults({checks,canMerge}:{checks:MergeChecks;canMerge:boolean}) {
  const t=useT();
  const {state,total,items}=checks;
  const text=t(checkKeys[state],{failed:items.filter(item=>item.state==='failed').length,total});
  const hint=canMerge&&(state==='failed'?'merge.ci.failedHint':state==='running'&&'merge.ci.runningHint');
  const summary=<span className="merge-checks-summary" data-tone={state==='failed'?'danger':state==='passed'?'success':undefined}><Icon name={checkIcons[state]}/><span>{hint?`${text} ${t(hint)}`:text}</span></span>;
  return <div className="merge-checks" aria-live="polite" key={state}>
    {!items.length?<p>{summary}</p>:<div className="merge-changes"><p>{summary}</p>
      <ul>{items.map((item,index)=>{const href=secureLink(item.url);return <li key={index}><span className="merge-check-name">{item.provider?<CheckLogo provider={item.provider}/>:<Icon name="box"/>}{href?<a href={href} target="_blank" rel="noreferrer">{item.name}</a>:<span>{item.name}</span>}</span><span className="item-meta merge-check-state">{item.state==='running'&&<span className="button-spinner" aria-hidden="true"/>}{t(checkItemKeys[item.state])}</span></li>;})}</ul>
      {total>items.length&&<p className="item-meta">{t('merge.truncated',{shown:items.length})}</p>}
    </div>}
  </div>;
}

function Changes({changes}:{changes:MergeChanges}) {
  const t=useT();
  const {commits,files,total_commits,total_files,files_truncated}=changes;
  return <>
    <details className="merge-changes" open><summary>{t(total_commits===1?'merge.commits.one':'merge.commits.many',{count:total_commits})}</summary>
      <ul>{commits.map(commit=><li key={commit.sha}><span>{commit.title}</span><span className="item-meta">{commit.author&&`${commit.author} · `}<code>{commit.sha.slice(0,7)}</code></span></li>)}</ul>
      {total_commits>commits.length&&<p className="item-meta">{t('merge.truncated',{shown:commits.length})}</p>}
    </details>
    <details className="merge-changes"><summary>{t(total_files===1&&!files_truncated?'merge.files.one':'merge.files.many',{count:`${total_files}${files_truncated&&total_files<=files.length?'+':''}`})}</summary>
      <ul>{files.map(file=><li key={file.path}><code>{file.path}</code><span className="item-meta"><span className="diff-added">+{file.additions}</span> <span className="diff-removed">−{file.deletions}</span></span></li>)}</ul>
      {files_truncated&&<p className="item-meta">{t('merge.truncated',{shown:files.length})}</p>}
    </details>
  </>;
}
