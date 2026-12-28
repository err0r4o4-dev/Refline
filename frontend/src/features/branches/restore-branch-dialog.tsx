'use client';

import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { api,APIError,withCurrentSession,type Profile } from '../auth/api';
import { answerLost,AppApproval,explain,mayNeedApproval } from './app-approval';
import { BranchArt } from './branch-drawing';
import type { BranchOperation } from './branch-operation';

type ActionResult=components['schemas']['BranchActionResult'];
type BranchRestore=components['schemas']['BranchRestore'];

// The deletion that the user saw is over, so another try cannot succeed.
const outdatedCodes=['branch_not_deleted','branch_changed','restore_unavailable'];

function reasonOf(error:unknown) {
  // This code has another meaning when a branch is deleted.
  if(error instanceof APIError&&error.code==='branch_changed')return new APIError(error.status,'restoreBranch.changed',error.code);
  return explain(error);
}

export function RestoreBranchDialog({branch,profile,onProfile,onChanged,onDismiss}:{branch:BranchOperation;profile:Profile;onProfile:(profile:Profile)=>void;onChanged:()=>Promise<void>;onDismiss:()=>void}) {
  const t=useT();
  const [state,setState]=useState<'confirm'|'unresolved'|'restored'>('confirm');
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState<Error|null>(null);
  const pending=useRef(false);
  // A request without an answer may have been applied, so repeating it must reuse its key.
  const attempt=useRef<string|null>(null);
  const status=useRef<HTMLParagraphElement>(null);
  const head=branch.restorable_sha;
  const outdated=state==='confirm'&&error instanceof APIError&&!!error.code&&outdatedCodes.includes(error.code);

  // Swapping the content can remove the focused control. Keep keyboard users inside, at the new state.
  useEffect(()=>{if(outdated||state!=='confirm')status.current?.focus();},[state,outdated]);

  async function submit() {
    if(pending.current||!head||outdated)return;
    const idempotencyKey=attempt.current??=crypto.randomUUID();
    const body:BranchRestore={head_sha:head};
    pending.current=true;setBusy(true);setError(null);
    try{
      const {action}=await withCurrentSession(profile,onProfile,csrf=>api<ActionResult>(`branches/${branch.id}/restore`,{method:'POST',body,csrf,idempotencyKey}));
      if(action.status==='failed'||action.status==='succeeded')attempt.current=null;
      if(action.status==='failed')setError(reasonOf(new APIError(409,'merge.error.github_rejected',action.error_code??'')));
      setState(action.status==='succeeded'?'restored':action.status==='failed'?'confirm':'unresolved');
      await onChanged();
    }catch(reason){
      // The API answers 4xx before it starts an attempt, so the next click is a new one.
      if(reason instanceof APIError&&reason.status<500&&state==='confirm'){
        attempt.current=null;
        if(reason.status===409)await onChanged();
      }
      setError(reasonOf(reason));
    }finally{pending.current=false;setBusy(false);}
  }

  const spinner=<span className="button-spinner" aria-hidden="true"/>;
  return <Dialog title={t('restoreBranch.title')} busy={busy} onDismiss={onDismiss} className="merge-dialog">
    <BranchArt state={state==='restored'?'created':state==='unresolved'||answerLost(error)?'unconfirmed':'planned'} name={branch.branch_name} base={branch.base_branch}/>
    <form className="merge-state" key={state} onSubmit={event=>{event.preventDefault();void submit();}}>
      <p role={state==='confirm'?undefined:'status'} ref={status} tabIndex={-1} className={state==='confirm'?undefined:'merge-summary'} data-tone={state==='restored'?'success':undefined}>{t(state==='unresolved'?'merge.unconfirmed':state==='restored'?'restoreBranch.restored':'restoreBranch.message')}</p>
      {state==='confirm'&&head&&<p className="item-meta">{t('restoreBranch.commit')} <code title={head}>{head.slice(0,7)}</code></p>}
      <RequestError error={error}/>
      {mayNeedApproval(error)&&<AppApproval branch={branch} userId={profile.user.id}/>}
      <div className="dialog-actions">
        <button type="button" className={state==='restored'?'primary-button':'secondary-button'} disabled={busy} onClick={onDismiss}>{t(state==='restored'?'common.done':state==='unresolved'||outdated?'common.close':'common.cancel')}</button>
        {state==='confirm'&&!outdated&&<button type="submit" className="primary-button" aria-busy={busy} disabled={busy||!head}>{busy&&spinner}{t(busy?'restoreBranch.restoring':'restoreBranch.action')}</button>}
        {state==='unresolved'&&<button type="submit" className="primary-button" aria-busy={busy} disabled={busy}>{busy&&spinner}{t('branchOp.check')}</button>}
      </div>
    </form>
  </Dialog>;
}
