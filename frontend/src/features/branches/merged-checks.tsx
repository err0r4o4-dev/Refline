'use client';

import { useQuery,useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { pauseLeft } from '@/lib/rate-limit';
import { useActive } from '@/lib/use-active';
import { api } from '../auth/api';
import { AppApproval,explain,mayNeedApproval } from './app-approval';
import type { BranchOperation } from './branch-operation';
import { CheckResults } from './check-results';

const interval=10_000,startLimit=2*60_000,unreadableLimit=30*60_000;

// CI of the merge commit on the base branch, and commits that were pushed after the merge.
// CI starts after the merge, so an early empty result is not final.
export function MergedChecks({branch,userId,canWrite=false,step=false,onMerge}:{branch:BranchOperation;step?:boolean;userId:string;canWrite?:boolean;onMerge?:()=>void}) {
  const t=useT();
  const present=useActive();
  const client=useQueryClient();
  const mergedAt=branch.pull_request?.merged_at,number=branch.pull_request?.number;
  const query=useQuery({
    // A result from before the new commits does not list them.
    queryKey:['merged-checks',userId,branch.id,number,branch.has_new_commits],
    queryFn:async()=>{
      const {branch:{pull_request:pull},checks,changes}=await api<components['schemas']['MergeView']>(`branches/${branch.id}/merge`);
      // Reading can discover a newer pull request, and then the result belongs to that one.
      if(pull?.state!=='merged'||pull.number!==number)return {checks:null,unmerged:0,waiting:false,following:false,replaced:true};
      const age=mergedAt?Date.now()-Date.parse(mergedAt):Infinity;
      const waiting=checks?.state==='none'&&age<startLimit;
      return {checks,unmerged:changes?.total_commits??0,waiting,following:waiting||checks?.state==='running'||(checks?.state==='unavailable'&&!checks.denied&&age<unreadableLimit)};
    },
    retry:false,
    // The interval pauses in a hidden tab and for an idle user, and continues after a failure.
    refetchInterval:({state})=>present&&(state.status==='error'||!!state.data?.following)&&pauseLeft(state.error,state.errorUpdatedAt,interval),
  });
  const {data,error}=query;
  const replaced=data&&'replaced' in data;
  useEffect(()=>{if(replaced)void client.invalidateQueries({queryKey:['branch-operations',userId]});},[replaced,client,userId]);
  const checks=data?.checks,unmerged=data?.unmerged??0;
  if(data&&!checks&&!unmerged&&!error)return null;
  // As a step it is the last line of the branch, coloured by the result.
  const Root=step?'li':'div',state=checks?.state;
  const tone=state==='failed'?'failed':state==='passed'?'done':data?.waiting||state==='running'?'open':'branch';
  return <Root className="merged-checks" data-tone={step?tone:undefined}>
    {!!unmerged&&<div className="unmerged-commits">
      <p role="status"><Icon name="info"/><span>{t(unmerged===1?'branchOp.newCommits.one':'branchOp.newCommits.many',{count:unmerged})}</span></p>
      {onMerge&&<button type="button" className={canWrite?'primary-button':'secondary-button'} onClick={onMerge}><Icon name="branch"/>{t(canWrite?'branchOp.openAgain':'branchOp.viewChanges')}</button>}
    </div>}
    {(!data||checks)&&<p className="item-meta">{t('merge.ci.merged',{base:branch.base_branch})}</p>}
    {query.isPending&&<LoadingState inline label={t('common.loading')}/>}
    {data?.waiting?<p role="status" className="merge-checks-summary"><span className="button-spinner" aria-hidden="true"/>{t('merge.ci.waiting')}</p>:checks&&<CheckResults checks={checks} merged/>}
    <RequestError error={error&&explain(error)} onRetry={()=>void query.refetch()}/>
    {(mayNeedApproval(error)||(checks?.state==='unavailable'&&checks.denied))&&<AppApproval branch={branch} userId={userId}/>}
  </Root>;
}
