'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { toast } from '@/components/toast';
import { useLocale,useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Invitation,type Member,type Profile } from '../auth/api';
import { formatDate,roleKeys } from './labels';

export function MyInvitations({profile,onProfile}:{profile:Profile;onProfile:(profile:Profile)=>void}) {
  const t=useT();
  const {locale}=useLocale();
  const client=useQueryClient();
  const key=['my-invitations',profile.user.id];
  const list=usePages<Invitation>(key,'invitations');
  const accept=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<Member>(`invitations/${id}/accept`,{method:'POST',csrf})),onSuccess:()=>{toast.success(t('myInvites.joined'));return Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:['workspaces',profile.user.id]})]);}});
  if (list.isPending || (list.isSuccess && list.items.length===0)) return null;
  return <section aria-labelledby="my-invitations-title" className="sub-section invitation-section">
    <h2 id="my-invitations-title">{t('myInvites.title')}</h2>
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.items.length>0 && <p className="item-meta">{t('myInvites.hint')}</p>}
    <ul className="item-list">{list.items.map(item=><li key={item.id}>
      <div><strong>{t('myInvites.join',{role:t(roleKeys[item.role])})}</strong><p className="item-meta">{t('myInvites.meta',{repositories:t(item.repositories.length===1?'count.repository.one':'count.repository.many',{count:item.repositories.length}),date:formatDate(item.expires_at,locale)})}</p>
        {accept.variables===item.id && <RequestError error={accept.error}/>}</div>
      <button className="primary-button" disabled={accept.isPending} onClick={()=>accept.mutate(item.id)}>{accept.isPending&&accept.variables===item.id?t('myInvites.joining'):t('myInvites.joinButton')}</button>
    </li>)}</ul>
    <LoadMore query={list}/>
  </section>;
}
