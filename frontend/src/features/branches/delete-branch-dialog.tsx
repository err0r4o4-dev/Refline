'use client';

import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { api,APIError,withCurrentSession,type Profile } from '../auth/api';
import { AppApproval,explain,mayNeedApproval } from './app-approval';
import type { BranchOperation } from './branch-operation';
import { githubURL } from './github-url';

type ActionResult=components['schemas']['BranchActionResult'];

export function DeleteBranchDialog({branch,profile,onProfile,onChanged,onDismiss}:{branch:BranchOperation;profile:Profile;onProfile:(profile:Profile)=>void;onChanged:()=>Promise<void>;onDismiss:()=>void}) {
  const t=useT();
  const [state,setState]=useState<'confirm'|'unresolved'|'deleted'>('confirm');
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState<Error|null>(null);
  const pending=useRef(false);
  // A request without an answer may have been applied, so repeating it must reuse its key.
  const attempt=useRef<string|null>(null);
  const status=useRef<HTMLParagraphElement>(null);
  const pull=branch.pull_request;
  const link=githubURL(pull?.html_url);

  // Swapping the content removes the focused button. Keep keyboard users inside, at the new state.
  useEffect(()=>{if(state!=='confirm')status.current?.focus();},[state]);

  async function submit() {
    if(pending.current||!pull)return;
    pending.current=true;setBusy(true);setError(null);
    attempt.current??=crypto.randomUUID();
    const idempotencyKey=attempt.current;
    try{
      const {action}=await withCurrentSession(profile,onProfile,csrf=>api<ActionResult>(`branches/${branch.id}/delete`,{method:'POST',body:{head_sha:pull.head_sha},csrf,idempotencyKey}));
      if(action.status==='failed'||action.status==='succeeded')attempt.current=null;
      if(action.status==='failed')setError(explain(new APIError(409,'merge.error.github_rejected',action.error_code??'')));
      setState(action.status==='succeeded'?'deleted':action.status==='failed'?'confirm':'unresolved');
      await onChanged();
    }catch(reason){
      // The API answers 4xx before it starts an attempt, so the next click is a new one.
      if(reason instanceof APIError&&reason.status<500&&state==='confirm'){
        attempt.current=null;
        // The branch may have changed on GitHub, or was deleted already.
        if(reason.status===409)await onChanged();
      }
      setError(explain(reason));
    }finally{pending.current=false;setBusy(false);}
  }

  const spinner=<span className="button-spinner" aria-hidden="true"/>;
  return <Dialog title={t('deleteBranch.title')} busy={busy} onDismiss={onDismiss} className="merge-dialog">
    <p className="branch-name"><Icon name="branch"/><code>{branch.branch_name}</code></p>
    <div className="merge-state" key={state}>
      {state==='confirm'?<><p>{t('deleteBranch.message',{base:branch.base_branch})}</p><p className="item-meta">{t('deleteBranch.restore')}</p></>
        :<p role="status" ref={status} tabIndex={-1} className="merge-summary" data-tone={state==='deleted'?'success':undefined}>{t(state==='deleted'?'deleteBranch.deleted':'merge.unconfirmed')}</p>}
      <RequestError error={error}/>
      {mayNeedApproval(error)&&<AppApproval branch={branch} userId={profile.user.id}/>}
      <div className="dialog-actions">
        {link&&<a className="secondary-button" href={link.href} target="_blank" rel="noreferrer"><Icon name="external"/>{t('merge.viewPullRequest')}</a>}
        <button type="button" className={state==='deleted'?'primary-button':'secondary-button'} disabled={busy} onClick={onDismiss}>{t(state==='confirm'?'common.cancel':state==='deleted'?'common.done':'common.close')}</button>
        {state==='confirm'&&<button type="button" className="danger-button" aria-busy={busy} disabled={busy} onClick={()=>void submit()}>{busy&&spinner}{t(busy?'deleteBranch.deleting':'deleteBranch.action')}</button>}
        {state==='unresolved'&&<button type="button" className="primary-button" aria-busy={busy} disabled={busy} onClick={()=>void submit()}>{busy&&spinner}{t('branchOp.check')}</button>}
      </div>
    </div>
  </Dialog>;
}
