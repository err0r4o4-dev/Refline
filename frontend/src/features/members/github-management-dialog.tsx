'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useEffect,useState } from 'react';
import { Avatar } from '@/components/avatar';
import { Dialog } from '@/components/dialog';
import { RequestError } from '@/components/request-error';
import { toast } from '@/components/toast';
import { api,withCurrentSession,type PanelProps } from '../auth/api';
import { useT } from '@/lib/i18n/provider';
import { roleKeys } from './labels';

type Change={user_id:string;username:string;role:string;new_role:string|null};
type Added={username:string;new_role:string};
type Preview={applied:boolean;removed:Change[];changed:Change[];added:Added[];pending_invitations:number;sent_invitations:number};

// An owner opts an existing workspace into GitHub-managed membership. The preview lists who loses access first.
export function GitHubManagementDialog({workspaceId,profile,onProfile,onClose}:Pick<PanelProps,'workspaceId'|'profile'|'onProfile'>&{onClose:()=>void}) {
  const t=useT();
  const roleName=(role:string)=>role in roleKeys?t(roleKeys[role as keyof typeof roleKeys]):role;
  const client=useQueryClient();
  const [preview,setPreview]=useState<Preview|null>(null);
  const refresh=()=>Promise.all([client.invalidateQueries({queryKey:['workspaces',profile.user.id]}),client.invalidateQueries({queryKey:['workspace',profile.user.id,workspaceId]}),client.invalidateQueries({queryKey:['members',profile.user.id,workspaceId]})]);
  const request=useMutation({mutationFn:(apply:boolean)=>withCurrentSession(profile,onProfile,csrf=>api<Preview>(`workspaces/${workspaceId}/github-management`,{method:'POST',body:{apply},csrf})),
    onSuccess:async result=>{if(result.applied){await refresh();onClose();toast.success(t('ghm.enabled'));}else setPreview(result);},
    // A lost response followed by a retry finds the workspace already managed; refreshing lets the panel close this dialog.
    // A failed apply drops the shown list: the next attempt must start from a fresh preview, not a stale one.
    onError:(_error,apply)=>{if(apply)setPreview(null);void refresh();}});
  const {mutate}=request;
  useEffect(()=>{mutate(false);},[mutate]);
  const busy=request.isPending;
  return <Dialog title={t('ghm.title')} busy={busy} onDismiss={onClose}>
    <p>{t('ghm.intro')}</p>
    {busy&&!preview&&<p role="status">{t('ghm.checking')}</p>}
    <RequestError error={request.error} onRetry={()=>request.mutate(false)}/>
    {preview&&<>
      {!preview.removed.length&&!preview.changed.length&&!preview.added.length&&<p className="management-note" role="status">{t('ghm.noChange')}</p>}
      {!!preview.removed.length&&<section className="management-changes" data-tone="danger" aria-label={t('ghm.removed.label')}><h3>{t('ghm.removed.title',{count:preview.removed.length})}</h3><ul>{preview.removed.map(item=><li key={item.user_id}><Avatar id={item.user_id} name={item.username} decorative/>{item.username} · {roleName(item.role)}</li>)}</ul></section>}
      {!!preview.added.length&&<section className="management-changes" aria-label={t('ghm.added.label')}><h3>{t('ghm.added.title',{count:preview.added.length})}</h3><ul>{preview.added.map(item=><li key={item.username}><Avatar id={item.username} name={item.username} decorative/>{item.username} · {roleName(item.new_role)}</li>)}</ul></section>}
      {!!preview.changed.length&&<section className="management-changes" aria-label={t('ghm.changed.label')}><h3>{t('ghm.changed.title',{count:preview.changed.length})}</h3><ul>{preview.changed.map(item=><li key={item.user_id}><Avatar id={item.user_id} name={item.username} decorative/>{item.username} · {roleName(item.role)} → {roleName(item.new_role??item.role)}</li>)}</ul></section>}
      {preview.pending_invitations>0&&<p className="management-note" role="status">{t(preview.pending_invitations===1?'ghm.pending.one':'ghm.pending.many',{count:preview.pending_invitations})}</p>}
      {preview.sent_invitations>0&&<p className="management-note" role="status">{t('ghm.sent',{count:preview.sent_invitations})}</p>}
      <div className="dialog-actions">
        <button type="button" className="secondary-button" disabled={busy} autoFocus onClick={onClose}>{t('common.cancel')}</button>
        <button type="button" className={preview.removed.length?'danger-button':'primary-button'} disabled={busy} onClick={()=>request.mutate(true)}>{busy?t('common.working'):t('ghm.enable')}</button>
      </div>
    </>}
  </Dialog>;
}
