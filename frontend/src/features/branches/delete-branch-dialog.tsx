'use client';

import { useQuery } from '@tanstack/react-query';
import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { api,APIError,withCurrentSession,type Profile } from '../auth/api';
import { AppApproval,explain,mayNeedApproval } from './app-approval';
import type { BranchOperation } from './branch-operation';
import { githubURL } from './github-url';
import { Changes } from './merge-dialog';

type ActionResult=components['schemas']['BranchActionResult'];
type MergeView=components['schemas']['MergeView'];
type BranchDelete=components['schemas']['BranchDelete'];

// The branch on GitHub is no longer what the user saw.
const outdatedCodes=['branch_changed','unmerged_commits','branch_has_new_commits','branch_in_use','branch_not_ready'];
const outdated=(code?:string|null)=>!!code&&outdatedCodes.includes(code);

// creator is set only when another member created the branch.
export function DeleteBranchDialog({branch,creator,profile,onProfile,onChanged,onDismiss}:{branch:BranchOperation;creator?:string;profile:Profile;onProfile:(profile:Profile)=>void;onChanged:()=>Promise<void>;onDismiss:()=>void}) {
  const t=useT();
  const [state,setState]=useState<'confirm'|'unresolved'|'deleted'>('confirm');
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState<Error|null>(null);
  const [name,setName]=useState('');
  // A merged branch needs no reading until the server refuses its deletion.
  const [stale,setStale]=useState(false);
  // The head that the server refused because the branch has other commits. Repeating that deletion would be refused again.
  const [refusedHead,setRefusedHead]=useState<string|null>(null);
  const pending=useRef(false);
  // A request without an answer may have been applied, so repeating it must reuse its key and body.
  const attempt=useRef<{body:BranchDelete;key:string}|null>(null);
  const status=useRef<HTMLParagraphElement>(null);
  const known=useRef(branch.pull_request?.state);
  const changed=useRef(onChanged);
  useEffect(()=>{changed.current=onChanged;});

  const query=useQuery({queryKey:['branch-delete',profile.user.id,branch.id],queryFn:()=>api<MergeView>(`branches/${branch.id}/merge`),enabled:branch.pull_request?.state!=='merged',gcTime:0,staleTime:Infinity,retry:false});
  // After a failed reading the earlier commits say nothing about what would be lost.
  const view=query.isError?undefined:query.data;
  const pull=(view?.branch??branch).pull_request;
  const link=githubURL(pull?.html_url);
  const merged=pull?.state==='merged';
  const inUse=!!view&&(pull?.state==='open'||view.mergeability==='retargeted');
  const gone=!!view&&!merged&&!view.head_sha;
  const head=merged?(view||!stale)&&pull.head_sha:view&&(view.head_sha||branch.remote_sha);
  // Commits that cannot be counted are treated as lost.
  const discards=!!view&&!merged&&!inUse&&!gone&&view.changes?.total_commits!==0;
  const total=view?.changes?.total_commits??0;
  const phase=view?.branch.deleted_at?'deleted':state!=='confirm'?state:inUse?'in-use':head?'confirm':'loading';
  const blocked=phase==='confirm'&&merged&&head===refusedHead;
  const ready=phase==='confirm'&&!blocked&&(!discards||name===branch.branch_name);

  // Reading the commits can discover a merge, a pull request or a finished deletion, so the card behind the dialog needs it too.
  useEffect(()=>{
    if(!view||(view.branch.pull_request?.state===known.current&&!view.branch.deleted_at))return;
    known.current=view.branch.pull_request?.state;
    void changed.current();
  },[view]);

  // Swapping the content can remove the focused control. Keep keyboard users inside, at the new state.
  useEffect(()=>{if(blocked||phase==='unresolved'||phase==='deleted'||(phase!=='loading'&&document.activeElement===document.body))status.current?.focus();},[phase,blocked]);

  async function reload() {
    setName('');setStale(true);
    await query.refetch();
  }

  async function follow(code:string|null|undefined,sent:string) {
    if(!outdated(code))return;
    if(code==='branch_has_new_commits')setRefusedHead(sent);
    await reload();
  }

  async function submit() {
    if(pending.current)return;
    if(state!=='unresolved'){
      if(!ready||!head)return;
      const body:BranchDelete=discards?{head_sha:head,confirm_name:name}:{head_sha:head};
      if(JSON.stringify(attempt.current?.body)!==JSON.stringify(body))attempt.current={body,key:crypto.randomUUID()};
    }
    if(!attempt.current)return;
    const {body,key:idempotencyKey}=attempt.current;
    pending.current=true;setBusy(true);setError(null);
    try{
      const {action}=await withCurrentSession(profile,onProfile,csrf=>api<ActionResult>(`branches/${branch.id}/delete`,{method:'POST',body,csrf,idempotencyKey}));
      if(action.status==='failed'||action.status==='succeeded')attempt.current=null;
      if(action.status==='failed')setError(explain(new APIError(409,'merge.error.github_rejected',action.error_code??'')));
      setState(action.status==='succeeded'?'deleted':action.status==='failed'?'confirm':'unresolved');
      await onChanged();
      if(action.status==='failed')await follow(action.error_code,body.head_sha);
    }catch(reason){
      // The API answers 4xx before it starts an attempt, so the next click is a new one.
      if(reason instanceof APIError&&reason.status<500&&state==='confirm'){
        attempt.current=null;
        // The branch may have changed on GitHub, or was deleted already.
        if(reason.status===409)await onChanged();
        await follow(reason.code,body.head_sha);
      }
      setError(explain(reason));
    }finally{pending.current=false;setBusy(false);}
  }

  const spinner=<span className="button-spinner" aria-hidden="true"/>;
  // The refused commits can be merged by now. Then the dialog shows another head, and only the change matters.
  const moved=error instanceof APIError&&error.code==='branch_has_new_commits'&&merged&&!blocked;
  // The states without a deletion already say why it was refused.
  const failure=phase==='loading'?query.isFetching?null:query.error&&explain(query.error):phase==='in-use'||phase==='deleted'?null:moved?explain(new APIError(409,'merge.error.github_rejected','branch_changed')):error;
  const message=phase==='unresolved'?t('merge.unconfirmed')
    :phase==='deleted'?t('deleteBranch.deleted')
    :phase==='in-use'?t('merge.error.branch_in_use')
    :merged?t('deleteBranch.message',{base:branch.base_branch})
    :gone?t('deleteBranch.gone')
    :!discards?t('deleteBranch.empty',{base:branch.base_branch})
    :!view?.changes?t('deleteBranch.baseMissing',{base:branch.base_branch})
    :t(total===1?'deleteBranch.unmerged.one':'deleteBranch.unmerged.many',{count:total,base:branch.base_branch});
  return <Dialog title={t('deleteBranch.title')} busy={busy} onDismiss={onDismiss} className="merge-dialog">
    <p className="branch-name"><Icon name="branch"/><code>{branch.branch_name}</code></p>
    <form className="merge-state" key={phase} onSubmit={event=>{event.preventDefault();void submit();}}>
      {phase==='loading'?query.isFetching&&<LoadingState inline label={t('merge.loading')}/>
        :<p role={phase==='confirm'?undefined:'status'} ref={status} tabIndex={-1} className={phase==='confirm'?undefined:'merge-summary'} data-tone={phase==='deleted'?'success':undefined}>{message}</p>}
      {phase==='deleted'&&discards&&<p className="item-meta">{t('deleteBranch.lastCommit')} <code>{head}</code></p>}
      {phase==='confirm'&&<>
        {!gone&&<p className="item-meta">{t(merged?'deleteBranch.restore':'deleteBranch.noRestore')}</p>}
        {!merged&&creator&&<p>{t('deleteBranch.creator',{name:creator})}</p>}
        {discards&&view?.changes&&<Changes changes={view.changes}/>}
        {discards&&<><label htmlFor="delete-branch-name">{t('deleteBranch.confirmName')}</label>
          <input id="delete-branch-name" value={name} disabled={busy} autoComplete="off" autoCapitalize="none" spellCheck={false} onChange={event=>setName(event.target.value)}/></>}
      </>}
      <RequestError error={failure} onRetry={phase==='loading'?()=>void reload():undefined}/>
      {mayNeedApproval(failure)&&<AppApproval branch={branch} userId={profile.user.id}/>}
      <div className="dialog-actions">
        {link&&<a className="secondary-button" href={link.href} target="_blank" rel="noreferrer"><Icon name="external"/>{t('merge.viewPullRequest')}</a>}
        <button type="button" className={phase==='deleted'?'primary-button':'secondary-button'} disabled={busy} onClick={onDismiss}>{t(phase==='confirm'||phase==='loading'?'common.cancel':phase==='deleted'?'common.done':'common.close')}</button>
        {phase==='confirm'&&<button type="submit" className="danger-button" aria-busy={busy} disabled={busy||!ready}>{busy&&spinner}{t(busy?'deleteBranch.deleting':'deleteBranch.action')}</button>}
        {phase==='unresolved'&&<button type="submit" className="primary-button" aria-busy={busy} disabled={busy}>{busy&&spinner}{t('branchOp.check')}</button>}
      </div>
    </form>
  </Dialog>;
}
