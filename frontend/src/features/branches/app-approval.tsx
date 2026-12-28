'use client';

import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import { isMessageKey } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import { api,APIError } from '../auth/api';
import type { BranchOperation } from './branch-operation';
import { githubURL } from './github-url';

// Stable API codes are explained in the current language. Anything else keeps the server's message.
export function explain(error:unknown):Error {
  if(!(error instanceof Error))return new Error('error.generic');
  const key=error instanceof APIError?`merge.error.${error.code}`:'';
  return error instanceof APIError&&isMessageKey(key)?new APIError(error.status,key,error.code):error;
}

// The API answers 4xx before it starts an attempt. After any other failure the change may have been made.
export function answerLost(error?:Error|null) {return !!error&&!(error instanceof APIError&&error.status<500);}

// GitHub answers these when the App lacks a permission that the owner of its installation has not approved yet.
export function mayNeedApproval(error?:Error|null) {return error instanceof APIError&&(error.code==='github_permission_required'||error.code==='github_denied');}

// Only the owner of the App installation can approve, so the link must also be easy to pass on.
export function AppApproval({branch,userId}:{branch:BranchOperation;userId:string}) {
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
