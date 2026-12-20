'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Invitation,type Member,type Profile } from '../auth/api';
import { formatDate,roleLabels } from './labels';

export function MyInvitations({profile,onProfile}:{profile:Profile;onProfile:(profile:Profile)=>void}) {
  const client=useQueryClient();
  const key=['my-invitations',profile.user.id];
  const list=usePages<Invitation>(key,'invitations');
  const accept=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<Member>(`invitations/${id}/accept`,{method:'POST',csrf})),onSuccess:()=>Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:['workspaces',profile.user.id]})])});
  if (list.isPending || (list.isSuccess && list.items.length===0)) return null;
  return <section aria-labelledby="my-invitations-title" className="sub-section">
    <h2 id="my-invitations-title">Invitations for you</h2>
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.items.length>0 && <p className="item-meta">Accept the repository invitations that GitHub sent you first, then join here.</p>}
    <ul className="item-list">{list.items.map(item=><li key={item.id}>
      <div><strong>Join a workspace as {roleLabels[item.role]}</strong><p className="item-meta">{item.repositories.length} {item.repositories.length===1?'repository':'repositories'} · Expires {formatDate(item.expires_at)}</p>
        {accept.variables===item.id && <RequestError error={accept.error}/>}</div>
      <button className="primary-button" disabled={accept.isPending} onClick={()=>accept.mutate(item.id)}>{accept.isPending&&accept.variables===item.id?'Joining…':'Join workspace'}</button>
    </li>)}</ul>
    <LoadMore query={list}/>
  </section>;
}
