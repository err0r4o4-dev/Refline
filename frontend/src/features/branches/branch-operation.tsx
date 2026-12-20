'use client';

import { useRef,useState } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { usePages } from '@/lib/use-pages';
import { api,type Member,type Repository } from '../auth/api';

export type BranchOperation=components['schemas']['Branch'];
export type BranchCreate=components['schemas']['BranchCreate'];
const statusKeys:Record<BranchOperation['status'],MessageKey>={pending:'branchStatus.pending',created:'branchStatus.created',failed:'branchStatus.failed',conflict:'branchStatus.conflict',unknown:'branchStatus.unknown'};
const safeName=/^[a-z0-9]+(?:[-_]+[a-z0-9]+)*(?:\/[a-z0-9]+(?:[-_]+[a-z0-9]+)*)*$/;

export function switchCommand(branch:BranchOperation) {
  const name=branch.branch_name;
  if(branch.status!=='created'||!branch.remote_sha||name.length>128||!safeName.test(name)||name==='head'||name.startsWith('refs/'))return null;
  return `git fetch origin\ngit switch ${name}`;
}

function githubLink(branch:BranchOperation) {
  if(!switchCommand(branch)||!branch.html_url)return null;
  try {const url=new URL(branch.html_url);return url.origin==='https://github.com'&&!url.username&&!url.password?url:null;}
  catch {return null;}
}

export function BranchOperationCard({branch,repository,creator,onRefresh}:{branch:BranchOperation;repository?:string;creator?:string;onRefresh?:()=>Promise<void>}) {
  const t=useT();
  const [notice,setNotice]=useState('');
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState<Error|null>(null);
  const pending=useRef(false);
  const link=githubLink(branch);
  const context=repository??link?.pathname.split('/').slice(1,3).join('/')??t('repo.unavailable');
  const command=switchCommand(branch);
  const unresolved=branch.status==='pending'||branch.status==='unknown';
  async function refresh(){
    if(!onRefresh||pending.current)return;
    pending.current=true;setBusy(true);setError(null);
    try{await onRefresh();}catch(err){setError(err instanceof Error?err:new Error('branchOp.checkFailed'));}
    finally{pending.current=false;setBusy(false);}
  }
  async function copy(){
    if(!command)return;
    try{await navigator.clipboard.writeText(command);setNotice(t('branchOp.switchCopied'));}
    catch{setNotice(t('branchOp.copyManual'));}
  }
  return <article className="branch-operation">
    <div className="branch-operation-heading"><span className="branch-name"><Icon name="branch"/><code>{branch.branch_name}</code></span><span className="chip" data-tone={branch.status==='created'?'success':unresolved?'accent':undefined}>{t(statusKeys[branch.status])}</span></div>
    <p className="item-meta">{t('branchOp.meta',{context,base:branch.base_branch})}{creator&&` · ${t('branchOp.createdBy',{name:creator})}`}</p>
    {branch.status==='unknown'&&<p role="status" className="item-meta">{branch.error_code==='ref_present_unconfirmed'?t('branchOp.refPresent'):branch.error_code==='ref_absent_unconfirmed'?t('branchOp.refAbsent'):t('branchOp.unconfirmed')}</p>}
    {branch.status==='pending'&&<p role="status" className="item-meta">{t('branchOp.pending')}</p>}
    {branch.status==='conflict'&&<p className="form-error">{t('branchOp.conflict')}</p>}
    {branch.status==='failed'&&<p className="form-error">{t('branchOp.failed')}</p>}
    {command&&<><p className="item-meta">{t('branchOp.runLocal')}</p><pre className="branch-command"><code>{command}</code></pre></>}
    <div className="branch-operation-actions">
      {unresolved&&onRefresh&&<button type="button" className="secondary-button" disabled={busy} onClick={refresh}>{busy?t('branchOp.checking'):t('branchOp.check')}</button>}
      {command&&<button type="button" className="secondary-button" onClick={copy}><Icon name="copy"/>{t('branchOp.copyCommand')}</button>}
      {link&&<a className="secondary-button" href={link.href} target="_blank" rel="noreferrer"><Icon name="external"/>{t('branches.openOnGithub')}</a>}
    </div>
    {notice&&<p role="status" className="item-meta">{notice}</p>}<RequestError error={error}/>
  </article>;
}

export function BranchOperations({path,queryKey,workspaceId,userId,repositories,emptyMessage}:{path:string;queryKey:readonly unknown[];workspaceId:string;userId:string;repositories:Repository[];emptyMessage?:string}) {
  const t=useT();
  const list=usePages<BranchOperation>(queryKey,path);
  const members=usePages<Member>(['members',userId,workspaceId],`workspaces/${workspaceId}/members`);
  return <div className="branch-operations">
    {list.isPending&&<LoadingState inline label={t('branchOp.loading')}/>}
    <RequestError error={list.error} onRetry={list.refetch}/>
    {list.isSuccess&&!list.items.length&&!list.hasNextPage&&<p className="item-meta">{emptyMessage??t('branchOp.empty')}</p>}
    {list.items.map(branch=>{const repo=repositories.find(item=>item.id===branch.repository_id);return <BranchOperationCard key={branch.id} branch={branch} repository={repo?`${repo.owner_name}/${repo.repo_name}`:undefined} creator={members.items.find(item=>item.user.id===branch.created_by)?.user.username??t('branchOp.formerMember')} onRefresh={async()=>{await api<BranchOperation>(`branches/${branch.id}`);await list.refetch();}}/>;})}
    <LoadMore query={list}/>
  </div>;
}
