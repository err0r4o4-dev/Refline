'use client';

import Link from 'next/link';
import { useId,useRef,useState,type ReactNode } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useLocale,useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { usePages } from '@/lib/use-pages';
import { api,type Member,type Repository } from '../auth/api';
import { formatTimestamp } from '../tasks/task-model';
import { branchGroup,branchState,branchSteps,byNewest,isMerged,mergedAt,type BranchStep } from './branch-state';
import { BranchGlyph } from './branch-drawing';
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

export function mergeable(branch:BranchOperation) {return branch.status==='created'&&!branch.deleted_at&&!isMerged(branch);}

// GitHub has the final say. An open pull request must be closed there first, and an archived task restored here.
function deletable(branch:BranchOperation) {return branch.status==='created'&&!branch.deleted_at&&!branch.task_archived&&branch.pull_request?.state!=='open';}

// A branch without a known commit gets an explanation instead of the button.
function restorable(branch:BranchOperation) {return branch.status==='created'&&!!branch.deleted_at&&!branch.task_archived;}

function githubLink(branch:BranchOperation) {return switchCommand(branch)?githubURL(branch.html_url):null;}

// What people do with a branch next. In the details of a task these stay at the bottom while it is the only unmerged one.
export function BranchMainActions({branch,canWrite,onMerge,compact=false}:{branch:BranchOperation;canWrite:boolean;onMerge?:()=>void;compact?:boolean}) {
  const t=useT();
  const [notice,setNotice]=useState('');
  const [copyFailed,setCopyFailed]=useState(false);
  const link=githubLink(branch);
  // A merged branch is finished, so there is nothing left to check out.
  const command=isMerged(branch)?null:switchCommand(branch);
  async function copy(){
    if(!command)return;
    try{await navigator.clipboard.writeText(command);setCopyFailed(false);setNotice(t('branchOp.switchCopied'));}
    catch{setCopyFailed(true);setNotice(t('branchOp.copyManual'));}
  }
  return <>
    {onMerge&&mergeable(branch)&&<button type="button" className={canWrite?'primary-button':'secondary-button'} onClick={onMerge}><Icon name="branch"/>{t(canWrite?'branchOp.merge':'branchOp.viewChanges')}</button>}
    {command&&<button type="button" className={compact?'icon-button':'secondary-button'} title={compact?t('branchOp.copyCommand'):undefined} onClick={copy}><Icon name="copy"/><span className={compact?'sr-only':undefined}>{t('branchOp.copyCommand')}</span></button>}
    {link&&<a className={compact?'icon-button':'secondary-button'} title={compact?t('branches.openOnGithub'):undefined} href={link.href} target="_blank" rel="noreferrer"><Icon name="external"/><span className={compact?'sr-only':undefined}>{t('branches.openOnGithub')}</span></a>}
    {notice&&<p role="status" className="item-meta">{notice}</p>}
    {compact&&copyFailed&&command&&<pre className="branch-command branch-copy-fallback"><code>{command}</code></pre>}
  </>;
}

export function BranchOperationCard({branch,repository,creator,userId,canWrite=false,isProtected=false,isMain=false,showSteps=false,mergedBy,onRefresh,onMerge,onDelete,onRestore,taskHref}:{branch:BranchOperation;isMain?:boolean;showSteps?:boolean;mergedBy?:string;taskHref?:string;repository?:string;creator?:string;userId?:string;canWrite?:boolean;isProtected?:boolean;onRefresh?:()=>Promise<void>;onMerge?:()=>void;onDelete?:()=>void;onRestore?:()=>void}) {
  const t=useT();
  const {locale}=useLocale();
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState<Error|null>(null);
  const pending=useRef(false);
  const protectedNote=useId();
  const link=githubLink(branch);
  const canDelete=!!onDelete&&canWrite&&deletable(branch);
  const canRestore=!!onRestore&&canWrite&&restorable(branch);
  const context=repository??link?.pathname.split('/').slice(1,3).join('/')??t('repo.unavailable');
  const pull=branch.pull_request;
  const merged=isMerged(branch);
  // CI and new commits after a merge are known only through its pull request.
  const showChecks=pull?.state==='merged'&&!!userId;
  // A merged branch is finished, so there is nothing left to check out.
  const command=merged?null:switchCommand(branch);
  const pullLink=githubURL(pull?.html_url);
  const pullLabel=pull&&`#${pull.number} ${t(pullKeys[pull.state])}`;
  const pullTone=pull?.state==='merged'?'merged':pull?.state==='open'?'open':undefined;
  const unresolved=branch.status==='pending'||branch.status==='unknown';
  async function refresh(){
    if(!onRefresh||pending.current)return;
    pending.current=true;setBusy(true);setError(null);
    try{await onRefresh();}catch(err){setError(err instanceof Error?err:new Error('branchOp.checkFailed'));}
    finally{pending.current=false;setBusy(false);}
  }
  const steps=showSteps?branchSteps(branch):[];
  const pullChip=pull&&(pullLink?<a className="chip" data-tone={pullTone} href={pullLink.href} target="_blank" rel="noreferrer">{pullLabel}</a>:<span className="chip" data-tone={pullTone}>{pullLabel}</span>);
  const by=(date:string|null|undefined,name?:string)=>[date&&formatTimestamp(date,locale),name].filter(Boolean).join(' · ');
  const stepText:Record<BranchStep['id'],()=>ReactNode>={
    base:()=><><b>{t('steps.base',{base:branch.base_branch})}</b><p>{by(branch.created_at,context)}</p></>,
    branch:()=><><code>{branch.branch_name}</code>{creator&&<p>{t('branchOp.createdBy',{name:creator})}</p>}</>,
    pull:()=><><b>{t('steps.pull')}</b> {pullChip}</>,
    merged:()=><><b>{t('steps.merged',{base:branch.base_branch})}</b><p>{by(mergedAt(branch),mergedBy)}</p></>,
    next:()=><><b>{t('steps.next',{base:branch.base_branch})}</b><p>{t(pull?.state==='open'?'steps.nextStep':'steps.nextPull')}</p></>,
  };
  const protectedChip=isProtected&&!branch.deleted_at&&<span className="chip" data-tone="accent"><Icon name="lock"/>{t('branches.protected')}</span>;
  const glyphTone=branch.deleted_at?'branch':branch.status==='created'?branchState(branch).tone:unresolved?'branch':'failed';
  const listState=branchState(branch);
  const status=<span className="chip" data-tone={branch.deleted_at?undefined:branch.status==='created'?'success':unresolved?'warning':'danger'}>{t(branch.deleted_at?'branchStatus.deleted':statusKeys[branch.status])}</span>;
  const actions=<div className="branch-operation-actions">
    {!isMain&&<BranchMainActions branch={branch} canWrite={canWrite} onMerge={onMerge} compact={!!taskHref}/>}
    {unresolved&&onRefresh&&<button type="button" className="secondary-button" disabled={busy} onClick={refresh}>{busy?t('branchOp.checking'):t('branchOp.check')}</button>}
    {canDelete&&<button type="button" className="secondary-button" data-tone="danger" disabled={isProtected} aria-describedby={isProtected?protectedNote:undefined} onClick={onDelete}><Icon name="trash"/>{t('deleteBranch.action')}</button>}
    {canRestore&&branch.restorable_sha&&<button type="button" className="secondary-button" onClick={onRestore}><Icon name="branch"/>{t('restoreBranch.action')}</button>}
  </div>;
  return <article className="branch-operation" data-list-row={taskHref?true:undefined} aria-label={steps.length?branch.branch_name:undefined}>
    {taskHref&&<>
      <BranchGlyph tone={glyphTone} shape={merged&&!branch.deleted_at?'back':branch.status==='created'&&!branch.deleted_at?'out':'gone'}/>
      <code className="branch-row-name" title={t('branchOp.meta',{context,base:branch.base_branch})}>{branch.branch_name}</code>
      <Link className="branch-row-task" href={taskHref}>{t('branchOp.openTask')}</Link>
      <span className="branch-row-state" data-tone={glyphTone}>{branch.status==='created'&&!branch.deleted_at
        ?pullLink&&pull?<a href={pullLink.href} target="_blank" rel="noreferrer">{t(listState.key,{number:listState.number??0})}</a>:t(listState.key,{number:listState.number??0})
        :status}{protectedChip}</span>
      {actions}
    </>}
    {steps.length>0&&<>
      {(branch.deleted_at||protectedChip)&&<div className="branch-operation-heading">{branch.deleted_at&&<span className="chip">{t('branchStatus.deleted')}</span>}{protectedChip}</div>}
      <ol className="branch-steps">{steps.map(step=><li key={step.id} data-tone={step.tone} data-done={step.done||undefined}>{stepText[step.id]()}</li>)}{showChecks&&<MergedChecks step branch={branch} userId={userId} canWrite={canWrite} onMerge={onMerge}/>}</ol>
    </>}
    {!taskHref&&!steps.length&&<><div className="branch-operation-heading"><span className="branch-name"><Icon name="branch"/><code>{branch.branch_name}</code></span>{status}{protectedChip}{pullChip}</div>
    <p className="item-meta">{t('branchOp.meta',{context,base:branch.base_branch})}{creator&&` · ${t('branchOp.createdBy',{name:creator})}`}</p></>}
    {branch.status==='unknown'&&<p role="status" className="item-meta">{branch.error_code==='ref_present_unconfirmed'?t('branchOp.refPresent'):branch.error_code==='ref_absent_unconfirmed'?t('branchOp.refAbsent'):t('branchOp.unconfirmed')}</p>}
    {branch.status==='pending'&&<p role="status" className="item-meta">{t('branchOp.pending')}</p>}
    {branch.status==='conflict'&&<p className="form-error">{t('branchOp.conflict')}</p>}
    {branch.status==='failed'&&<p className="form-error">{t('branchOp.failed')}</p>}
    {!taskHref&&command&&<><p className="item-meta">{t('branchOp.runLocal')}</p><pre className="branch-command"><code>{command}</code></pre></>}
    {!steps.length&&showChecks&&<MergedChecks branch={branch} userId={userId} canWrite={canWrite} onMerge={onMerge}/>}
    {canDelete&&isProtected&&<p id={protectedNote} className="item-meta">{t('deleteBranch.protected')}</p>}
    {canRestore&&!branch.restorable_sha&&<p className="item-meta">{t('restoreBranch.unavailable')}</p>}
    {!taskHref&&actions}
    <RequestError error={error}/>
  </article>;
}

// With taskHref the list spans many tasks: each card links to its task, which has the merge, and CI is not read from GitHub per card.
export function BranchOperations({path,taskHref,queryKey,workspaceId,userId,repositories,emptyMessage,canWrite,protectedNames,mainId,onMerge,onDelete,onRestore}:{path:string;mainId?:string;taskHref?:(taskId:string)=>string;canWrite?:boolean;protectedNames?:readonly string[];onDelete?:(branch:BranchOperation,creator?:string)=>void;onRestore?:(branch:BranchOperation)=>void;onMerge?:(branch:BranchOperation,remaining:number)=>void;queryKey:readonly unknown[];workspaceId:string;userId:string;repositories:Repository[];emptyMessage?:string}) {
  const t=useT();
  const list=usePages<BranchOperation>(queryKey,path);
  const members=usePages<Member>(['members',userId,workspaceId],`workspaces/${workspaceId}/members`);
  const groups=['check','open','merged','deleted'] as const;
  const renderBranch=(branch:BranchOperation)=>{
    const repo=repositories.find(item=>item.id===branch.repository_id);
    const member=members.items.find(item=>item.user.id===branch.created_by)?.user.username;
    const creator=member??t('branchOp.formerMember');
    return <BranchOperationCard key={branch.id} branch={branch} showSteps={!taskHref} isMain={branch.id===mainId}
      mergedBy={members.items.find(item=>item.user.id===branch.pull_request?.merged_by)?.user.username}
      taskHref={taskHref?.(branch.task_id)} userId={taskHref?undefined:userId} repository={repo?`${repo.owner_name}/${repo.repo_name}`:undefined}
      creator={creator} canWrite={canWrite} isProtected={protectedNames?.includes(branch.branch_name)}
      onMerge={onMerge&&(()=>onMerge(branch,list.items.filter(item=>item.id!==branch.id&&mergeable(item)).length))}
      onDelete={onDelete&&(()=>onDelete(branch,branch.created_by===userId?undefined:member??(members.isSuccess&&!members.hasNextPage?creator:undefined)))}
      onRestore={onRestore&&(()=>onRestore(branch))}
      onRefresh={async()=>{await api<BranchOperation>(`branches/${branch.id}`);await list.refetch();}}/>;
  };
  return <div className="branch-operations" data-grouped={!!taskHref||undefined}>
    {list.isPending&&<LoadingState inline label={t('branchOp.loading')}/>}
    <RequestError error={list.error} onRetry={list.refetch}/>
    {list.isSuccess&&!list.items.length&&!list.hasNextPage&&<p className="item-meta">{emptyMessage??t('branchOp.empty')}</p>}
    {taskHref?groups.map(group=>{
      const items=list.items.filter(branch=>branchGroup(branch)===group);
      return items.length>0&&<section key={group} className="branch-group">
        <h2>{t(`branches.group.${group}`)} <span className="count">{items.length}{list.hasNextPage||list.incomplete?'+':''}</span></h2>
        <div className="branch-group-rows">{items.map(renderBranch)}</div>
      </section>;
    }):[...list.items].sort(byNewest).map(renderBranch)}
    <LoadMore query={list}/>
  </div>;
}
