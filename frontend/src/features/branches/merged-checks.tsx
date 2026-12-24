'use client';

import { useQuery } from '@tanstack/react-query';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { limited,limitedPause } from '@/lib/rate-limit';
import { useActive } from '@/lib/use-active';
import { api } from '../auth/api';
import { AppApproval,explain,mayNeedApproval } from './app-approval';
import type { BranchOperation } from './branch-operation';
import { CheckResults } from './check-results';

const interval=10_000,startLimit=2*60_000,unreadableLimit=30*60_000;

// CI of the merge commit on the base branch. It starts after the merge, so an early empty result is not final.
export function MergedChecks({branch,userId}:{branch:BranchOperation;userId:string}) {
  const t=useT();
  const present=useActive();
  const mergedAt=branch.pull_request?.merged_at;
  const query=useQuery({
    queryKey:['merged-checks',userId,branch.id],
    queryFn:async()=>{
      const {checks}=await api<components['schemas']['MergeView']>(`branches/${branch.id}/merge`);
      const age=mergedAt?Date.now()-Date.parse(mergedAt):Infinity;
      const waiting=checks?.state==='none'&&age<startLimit;
      return {checks,waiting,following:waiting||checks?.state==='running'||(checks?.state==='unavailable'&&!checks.denied&&age<unreadableLimit)};
    },
    retry:false,
    // The interval pauses in a hidden tab and for an idle user, and continues after a failure.
    refetchInterval:({state})=>!present?false:limited(state.error)?limitedPause:state.status==='error'||state.data?.following?interval:false,
  });
  const {data,error}=query;
  if(data&&!data.checks&&!error)return null;
  const checks=data?.checks;
  return <div className="merged-checks">
    <p className="item-meta">{t('merge.ci.merged',{base:branch.base_branch})}</p>
    {query.isPending&&<LoadingState inline label={t('common.loading')}/>}
    {data?.waiting?<p role="status" className="merge-checks-summary"><span className="button-spinner" aria-hidden="true"/>{t('merge.ci.waiting')}</p>:checks&&<CheckResults checks={checks} merged/>}
    <RequestError error={error&&explain(error)} onRetry={()=>void query.refetch()}/>
    {(mayNeedApproval(error)||(checks?.state==='unavailable'&&checks.denied))&&<AppApproval branch={branch} userId={userId}/>}
  </div>;
}
