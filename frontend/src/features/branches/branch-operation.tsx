'use client';

import Link from 'next/link';
import { useId,useRef,useState } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { usePages } from '@/lib/use-pages';
import { api,type Member,type Repository } from '../auth/api';
import { githubURL } from './github-url';
import { MergedChecks } from './merged-checks';

export type BranchOperation=components['schemas']['Branch'];
export type BranchCreate=components['schemas']['BranchCreate'];
const statusKeys:Record<BranchOperation['status'],MessageKey>={pending:'branchStatus.pending',created:'branchStatus.created',failed:'branchStatus.failed',conflict:'branchStatus.conflict',unknown:'branchStatus.unknown'};
const safeName=/^[a-z0-9]+(?:[-_]+[a-z0-9]+)*(?:\/[a-z0-9]+(?:[-_]+[a-z0-9]+)*)*$/;

const pullKeys:Record<NonNullable<BranchOperation['pull_request']>['state'],MessageKey>={open:'pullStatus.open',merged:'pullStatus.merged',closed:'pullStatus.closed'};

// Names that are safe to paste into a shell command.
export function isSafeName(name:string) {return name.length<=128&&safeName.test(name)&&name!=='head'&&!name.startsWith('refs/');}

export function switchCommand(branch:BranchOperation) {
  const name=branch.branch_name;
  if(branch.status!=='created'||branch.deleted_at||!branch.remote_sha||!isSafeName(name))return null;
  return `git fetch origin\ngit switch ${name}`;
}

export function mergeable(branch:BranchOperation) {return branch.status==='created'&&!branch.deleted_at&&branch.pull_request?.state!=='merged';}

// GitHub has the final say. An open pull request must be closed there first, and an archived task restored here.
function deletable(branch:BranchOperation) {return branch.status==='created'&&!branch.deleted_at&&!branch.task_archived&&branch.pull_request?.state!=='open';}

// A branch without a known commit gets an explanation instead of the button.
function restorable(branch:BranchOperation) {return branch.status==='created'&&!!branch.deleted_at&&!branch.task_archived;}

function githubLink(branch:BranchOperation) {return switchCommand(branch)?githubURL(branch.html_url):null;}

export function BranchOperationCard({branch,repository,creator,userId,canWrite=false,isProtected=false,onRefresh,onMerge,onDelete,onRestore,taskHref}:{branch:BranchOperation;taskHref?:string;repository?:string;creator?:string;userId?:string;canWrite?:boolean;isProtected?:boolean;onRefresh?:()=>Promise<void>;onMerge?:()=>void;onDelete?:()=>void;onRestore?:()=>void}) {
  const t=useT();
  const [notice,setNotice]=useState('');
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState<Error|null>(null);
  const pending=useRef(false);
  const protectedNote=useId();
  const link=githubLink(branch);
  const canDelete=!!onDelete&&canWrite&&deletable(branch);
  const canRestore=!!onRestore&&canWrite&&restorable(branch);
  const context=repository??link?.pathname.split('/').slice(1,3).join('/')??t('repo.unavailable');
  const pull=branch.pull_request;
  const merged=pull?.state==='merged';
  // A merged branch is finished, so there is nothing left to check out.
  const command=merged?null:switchCommand(branch);
  const pullLink=githubURL(pull?.html_url);
  const pullLabel=pull&&`#${pull.number} ${t(pullKeys[pull.state])}`;
  const pullTone=pull?.state==='merged'?'success':pull?.state==='open'?'accent':undefined;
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
    <div className="branch-operation-heading"><span className="branch-name"><Icon name="branch"/><code>{branch.branch_name}</code></span><span className="chip" data-tone={branch.deleted_at?undefined:branch.status==='created'?'success':unresolved?'accent':'danger'}>{t(branch.deleted_at?'branchStatus.deleted':statusKeys[branch.status])}</span>{isProtected&&!branch.deleted_at&&<span className="chip" data-tone="accent"><Icon name="lock"/>{t('branches.protected')}</span>}{pull&&(pullLink?<a className="chip" data-tone={pullTone} href={pullLink.href} target="_blank" rel="noreferrer">{pullLabel}</a>:<span className="chip" data-tone={pullTone}>{pullLabel}</span>)}</div>
    <p className="item-meta">{t('branchOp.meta',{context,base:branch.base_branch})}{creator&&` · ${t('branchOp.createdBy',{name:creator})}`}</p>
    {branch.status==='unknown'&&<p role="status" className="item-meta">{branch.error_code==='ref_present_unconfirmed'?t('branchOp.refPresent'):branch.error_code==='ref_absent_unconfirmed'?t('branchOp.refAbsent'):t('branchOp.unconfirmed')}</p>}
    {branch.status==='pending'&&<p role="status" className="item-meta">{t('branchOp.pending')}</p>}
    {branch.status==='conflict'&&<p className="form-error">{t('branchOp.conflict')}</p>}
    {branch.status==='failed'&&<p className="form-error">{t('branchOp.failed')}</p>}
    {command&&<><p className="item-meta">{t('branchOp.runLocal')}</p><pre className="branch-command"><code>{command}</code></pre></>}
    {merged&&userId&&<MergedChecks branch={branch} userId={userId} canWrite={canWrite} onMerge={onMerge}/>}
    {canDelete&&isProtected&&<p id={protectedNote} className="item-meta">{t('deleteBranch.protected')}</p>}
    {canRestore&&!branch.restorable_sha&&<p className="item-meta">{t('restoreBranch.unavailable')}</p>}
    <div className="branch-operation-actions">
      {taskHref&&<Link className="secondary-button" href={taskHref}><Icon name="checkSquare"/>{t('branchOp.openTask')}</Link>}
      {onMerge&&mergeable(branch)&&<button type="button" className={canWrite?'primary-button':'secondary-button'} onClick={onMerge}><Icon name="branch"/>{t(canWrite?'branchOp.merge':'branchOp.viewChanges')}</button>}
      {unresolved&&onRefresh&&<button type="button" className="secondary-button" disabled={busy} onClick={refresh}>{busy?t('branchOp.checking'):t('branchOp.check')}</button>}
      {command&&<button type="button" className="secondary-button" onClick={copy}><Icon name="copy"/>{t('branchOp.copyCommand')}</button>}
      {canDelete&&<button type="button" className="secondary-button" data-tone="danger" disabled={isProtected} aria-describedby={isProtected?protectedNote:undefined} onClick={onDelete}><Icon name="trash"/>{t('deleteBranch.action')}</button>}
      {canRestore&&branch.restorable_sha&&<button type="button" className="secondary-button" onClick={onRestore}><Icon name="branch"/>{t('restoreBranch.action')}</button>}
      {link&&<a className="secondary-button" href={link.href} target="_blank" rel="noreferrer"><Icon name="external"/>{t('branches.openOnGithub')}</a>}
    </div>
    {notice&&<p role="status" className="item-meta">{notice}</p>}<RequestError error={error}/>
  </article>;
}

// With taskHref the list spans many tasks: each card links to its task, which has the merge, and CI is not read from GitHub per card.
export function BranchOperations({path,taskHref,queryKey,workspaceId,userId,repositories,emptyMessage,canWrite,protectedNames,onMerge,onDelete,onRestore}:{path:string;taskHref?:(taskId:string)=>string;canWrite?:boolean;protectedNames?:readonly string[];onDelete?:(branch:BranchOperation,creator?:string)=>void;onRestore?:(branch:BranchOperation)=>void;onMerge?:(branch:BranchOperation,remaining:number)=>void;queryKey:readonly unknown[];workspaceId:string;userId:string;repositories:Repository[];emptyMessage?:string}) {
  const t=useT();
  const list=usePages<BranchOperation>(queryKey,path);
  const members=usePages<Member>(['members',userId,workspaceId],`workspaces/${workspaceId}/members`);
  return <div className="branch-operations">
    {list.isPending&&<LoadingState inline label={t('branchOp.loading')}/>}
    <RequestError error={list.error} onRetry={list.refetch}/>
    {list.isSuccess&&!list.items.length&&!list.hasNextPage&&<p className="item-meta">{emptyMessage??t('branchOp.empty')}</p>}
    {list.items.map(branch=>{const repo=repositories.find(item=>item.id===branch.repository_id),member=members.items.find(item=>item.user.id===branch.created_by)?.user.username,creator=member??t('branchOp.formerMember');return <BranchOperationCard key={branch.id} branch={branch} taskHref={taskHref?.(branch.task_id)} userId={taskHref?undefined:userId} repository={repo?`${repo.owner_name}/${repo.repo_name}`:undefined} creator={creator} canWrite={canWrite} isProtected={protectedNames?.includes(branch.branch_name)} onMerge={onMerge&&(()=>onMerge(branch,list.items.filter(item=>item.id!==branch.id&&mergeable(item)).length))} onDelete={onDelete&&(()=>onDelete(branch,branch.created_by===userId?undefined:member??(members.isSuccess&&!members.hasNextPage?creator:undefined)))} onRestore={onRestore&&(()=>onRestore(branch))} onRefresh={async()=>{await api<BranchOperation>(`branches/${branch.id}`);await list.refetch();}}/>;})}
    <LoadMore query={list}/>
  </div>;
}
