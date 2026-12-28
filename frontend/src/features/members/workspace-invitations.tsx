'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ConfirmDialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { toast } from '@/components/toast';
import { useLocale,useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Invitation,type PanelProps,type Repository } from '../auth/api';
import { accessKeys,formatDate,roleKeys,statusKeys } from './labels';

// A revoked invitation can still have GitHub invitations that were not confirmed as withdrawn.
function unresolved(item:Invitation):boolean {
  return item.status==='revoked' && item.repositories.some(repository=>repository.state==='pending'||repository.state==='unknown');
}

export function WorkspaceInvitations({workspaceId,role,profile,onProfile}:PanelProps) {
  const t=useT();
  const {locale}=useLocale();
  const client=useQueryClient();
  const [revoking,setRevoking]=useState<Invitation|null>(null);
  const listKey=['workspace-invitations',profile.user.id,workspaceId];
  const list=usePages<Invitation>(listKey,`workspaces/${workspaceId}/invitations`);
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const revoke=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<Invitation>(`workspaces/${workspaceId}/invitations/${id}`,{method:'DELETE',csrf})),onSuccess:async result=>{
    setRevoking(null);
    const key=`invitation-${result.id}`,name=result.github_username;
    if(unresolved(result))toast.error(t('invites.revokedUnconfirmed',{name}),key);else toast.success(t('invites.revoked',{name}),key);
    await client.invalidateQueries({queryKey:listKey});
  }});
  const name=(id:string)=>{const found=repositories.items.find(item=>item.id===id);return found?`${found.owner_name}/${found.repo_name}`:t('invites.unknownRepository');};
  const allowed=(item:Invitation)=>(role==='owner'||item.role!=='admin') && (item.status==='pending'||unresolved(item));
  return <section aria-labelledby="invitations-title" className="sub-section invitation-section">
    <h2 id="invitations-title">{t('invites.title')}</h2>
    {list.isPending && <LoadingState inline label={t('invites.loading')}/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && list.items.length===0 && <p className="item-meta">{t('invites.none')}</p>}
    <ul className="item-list">{list.items.map(item=><li key={item.id}>
      <div><strong>{item.github_username}</strong><p className="item-meta">{t(roleKeys[item.role])} · {t(statusKeys[item.status])}{item.status==='pending' && <> · {t('invites.expires',{date:formatDate(item.expires_at,locale)})}</>}</p>
        <ul className="access-list">{item.repositories.map(repository=><li key={repository.repository_id}>{name(repository.repository_id)} · {repository.requested_permission==='push'?t('invites.write'):t('invites.read')} · {t(accessKeys[repository.state])}</li>)}</ul></div>
      {allowed(item) && <button className="secondary-button" data-tone="danger" aria-label={t(item.status==='pending'?'invites.revokeLabel':'invites.retryLabel',{name:item.github_username})} onClick={()=>{revoke.reset();setRevoking(item);}}>{item.status==='pending'?t('invites.revoke'):t('invites.retryWithdrawal')}</button>}
    </li>)}</ul>
    <LoadMore query={list}/>
    {revoking && <ConfirmDialog title={t('invites.revoke.title')} message={t('invites.revoke.message',{name:revoking.github_username})} action={t('invites.revoke')} busy={revoke.isPending} error={revoke.error} onConfirm={()=>revoke.mutate(revoking.id)} onDismiss={()=>setRevoking(null)}/>}
  </section>;
}
