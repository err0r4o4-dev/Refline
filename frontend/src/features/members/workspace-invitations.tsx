'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ConfirmDialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Invitation,type PanelProps,type Repository } from '../auth/api';
import { accessLabels,formatDate,roleLabels,statusLabels } from './labels';

// A revoked invitation can still have GitHub invitations that were not confirmed as withdrawn.
function unresolved(item:Invitation):boolean {
  return item.status==='revoked' && item.repositories.some(repository=>repository.state==='pending'||repository.state==='unknown');
}

export function WorkspaceInvitations({workspaceId,role,profile,onProfile}:PanelProps) {
  const client=useQueryClient();
  const [revoking,setRevoking]=useState<Invitation|null>(null);
  const key=['workspace-invitations',profile.user.id,workspaceId];
  const list=usePages<Invitation>(key,`workspaces/${workspaceId}/invitations`);
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const revoke=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<Invitation>(`workspaces/${workspaceId}/invitations/${id}`,{method:'DELETE',csrf})),onSuccess:async()=>{setRevoking(null);await client.invalidateQueries({queryKey:key});}});
  const name=(id:string)=>{const found=repositories.items.find(item=>item.id===id);return found?`${found.owner_name}/${found.repo_name}`:'Repository not in your list';};
  const allowed=(item:Invitation)=>(role==='owner'||item.role!=='admin') && (item.status==='pending'||unresolved(item));
  return <section aria-labelledby="invitations-title" className="sub-section">
    <h2 id="invitations-title">Invitations</h2>
    {list.isPending && <LoadingState inline label="Loading invitations…"/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && list.items.length===0 && <p className="item-meta">No invitations yet.</p>}
    <ul className="item-list">{list.items.map(item=><li key={item.id}>
      <div><strong>{item.github_username}</strong><p className="item-meta">{roleLabels[item.role]} · {statusLabels[item.status]}{item.status==='pending' && <> · Expires {formatDate(item.expires_at)}</>}</p>
        <ul className="access-list">{item.repositories.map(repository=><li key={repository.repository_id}>{name(repository.repository_id)} · {repository.requested_permission==='push'?'Write':'Read'} · {accessLabels[repository.state]}</li>)}</ul></div>
      {allowed(item) && <button className="secondary-button" aria-label={`${item.status==='pending'?'Revoke':'Retry withdrawal of'} invitation for ${item.github_username}`} onClick={()=>{revoke.reset();setRevoking(item);}}>{item.status==='pending'?'Revoke':'Retry withdrawal'}</button>}
    </li>)}</ul>
    <LoadMore query={list}/>
    {revoking && <ConfirmDialog title="Revoke invitation" message={`${revoking.github_username} will not be able to join with this invitation. Open GitHub invitations are withdrawn. Access already granted on GitHub stays.`} action="Revoke" busy={revoke.isPending} error={revoke.error} onConfirm={()=>revoke.mutate(revoking.id)} onDismiss={()=>setRevoking(null)}/>}
  </section>;
}
