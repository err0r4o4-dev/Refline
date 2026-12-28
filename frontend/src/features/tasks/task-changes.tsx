import { useQuery } from '@tanstack/react-query';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { limited,limitedPause,paused } from '@/lib/rate-limit';
import { api,APIError } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import { CheckResults } from '../branches/check-results';
import { Changes,changesKey,type MergeChanges } from '../branches/merge-dialog';

export { changesKey };

// GitHub returns a limited number of files, and a sum over some of them would be wrong.
export function lineTotals({files,total_files,files_truncated}:MergeChanges):{added:number;removed:number}|null {
  if(files_truncated||total_files>files.length)return null;
  return files.reduce((sum,file)=>({added:sum.added+file.additions,removed:sum.removed+file.deletions}),{added:0,removed:0});
}

// What the one unmerged branch of a task would bring to its base. Reading it costs several GitHub calls and records the
// state of the pull request, so it runs once when the details open and not again for a minute.
export function TaskChanges({branch,userId,onChanged}:{branch:BranchOperation;userId:string;onChanged:()=>Promise<void>}) {
  const t=useT();
  const known=branch.pull_request?.state;
  const query=useQuery({
    queryKey:changesKey(userId,branch.id),
    queryFn:async()=>{
      const view=await api<components['schemas']['MergeView']>(`branches/${branch.id}/merge`);
      // Reading can discover a change made on GitHub, so the lists need it too. Here it runs once per request.
      if(view.branch.pull_request?.state!==known)void onChanged();
      return view;
    },
    // The unused result, or the failure, stays for the pause after a rate limit.
    staleTime:60_000,gcTime:limitedPause,retry:false,retryOnMount:false,refetchOnWindowFocus:false,refetchOnReconnect:false,
    refetchOnMount:({state})=>!paused(state.error,state.errorUpdatedAt),
  });
  const {data,error}=query,changes=data?.changes;
  const totals=changes&&lineTotals(changes);
  // A sign-in or a rate limit needs its own words. Everything else is only about this section.
  const shown=error&&(limited(error)||(error instanceof APIError&&error.status===401)?error:new Error('detail.changesFailed'));
  const count=changes&&`${changes.total_files}${changes.files_truncated&&changes.total_files<=changes.files.length?'+':''}`;
  return <section className="detail-changes" aria-labelledby="detail-changes-title">
    <h3 id="detail-changes-title">{t('detail.changes')}</h3>
    <div className="detail-box">
      {query.isPending&&<LoadingState inline label={t('common.loading')}/>}
      {changes&&<>
        <p className="changes-sum"><b>{t(count==='1'?'detail.files.one':'detail.files.many',{count:count??''})}</b>{totals&&<span className="changes-totals"><span className="diff-added">+{totals.added}</span> <span className="diff-removed">−{totals.removed}</span></span>}</p>
        {totals&&totals.added+totals.removed>0&&<div className="changes-bar" aria-hidden="true"><i style={{flexGrow:totals.added}}/><i style={{flexGrow:totals.removed}}/></div>}
        <Changes changes={changes} folded/>
      </>}
      {data&&!changes&&!error&&<p className="item-meta">{t('detail.changesFailed')}</p>}
      {data?.checks&&<CheckResults checks={data.checks}/>}
      <RequestError error={shown} onRetry={()=>void query.refetch()}/>
    </div>
  </section>;
}
