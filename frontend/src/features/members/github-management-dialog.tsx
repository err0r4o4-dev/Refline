'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useEffect,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { RequestError } from '@/components/request-error';
import { api,withCurrentSession,type PanelProps } from '../auth/api';
import { roleLabels } from './labels';

type Change={user_id:string;username:string;role:string;new_role:string|null};
type Added={username:string;new_role:string};
type Preview={applied:boolean;removed:Change[];changed:Change[];added:Added[];pending_invitations:number;sent_invitations:number};
const roleName=(role:string)=>roleLabels[role as keyof typeof roleLabels]??role;

// An owner opts an existing workspace into GitHub-managed membership. The preview lists who loses access first.
export function GitHubManagementDialog({workspaceId,profile,onProfile,onClose}:Pick<PanelProps,'workspaceId'|'profile'|'onProfile'>&{onClose:()=>void}) {
  const client=useQueryClient();
  const [preview,setPreview]=useState<Preview|null>(null);
  const refresh=()=>Promise.all([client.invalidateQueries({queryKey:['workspaces',profile.user.id]}),client.invalidateQueries({queryKey:['workspace',profile.user.id,workspaceId]}),client.invalidateQueries({queryKey:['members',profile.user.id,workspaceId]})]);
  const request=useMutation({mutationFn:(apply:boolean)=>withCurrentSession(profile,onProfile,csrf=>api<Preview>(`workspaces/${workspaceId}/github-management`,{method:'POST',body:{apply},csrf})),
    onSuccess:async result=>{if(result.applied){await refresh();onClose();}else setPreview(result);},
    // A lost response followed by a retry finds the workspace already managed; refreshing lets the panel close this dialog.
    // A failed apply drops the shown list: the next attempt must start from a fresh preview, not a stale one.
    onError:(_error,apply)=>{if(apply)setPreview(null);void refresh();}});
  const {mutate}=request;
  useEffect(()=>{mutate(false);},[mutate]);
  const busy=request.isPending;
  return <Dialog title="Use GitHub for membership" busy={busy} onDismiss={onClose}>
    <p>Members and roles will follow the collaborators of the connected GitHub repositories. Manual invitations and role changes stop working for this workspace.</p>
    {busy&&!preview&&<p role="status">Checking who would be affected…</p>}
    <RequestError error={request.error} onRetry={()=>request.mutate(false)}/>
    {preview&&<>
      {!preview.removed.length&&!preview.changed.length&&!preview.added.length&&<p className="management-note" role="status">No member is added, removed or changes role.</p>}
      {preview.pending_invitations>0&&<p className="management-note" role="status">{preview.pending_invitations} open {preview.pending_invitations===1?'invitation':'invitations'} will be revoked here. Invitations already sent on GitHub are not withdrawn.</p>}
      {preview.sent_invitations>0&&<p className="management-note" role="status">{preview.sent_invitations} of them may already be live on GitHub. Review and cancel them in each repository&apos;s access settings on GitHub.</p>}
      {!!preview.removed.length&&<section className="management-changes" aria-label="Members who lose access"><h3>Lose access ({preview.removed.length})</h3><ul>{preview.removed.map(item=><li key={item.user_id}>{item.username} · {roleName(item.role)}</li>)}</ul></section>}
      {!!preview.added.length&&<section className="management-changes" aria-label="Collaborators who join"><h3>Will be added or reinstated ({preview.added.length})</h3><ul>{preview.added.map(item=><li key={item.username}>{item.username} · {roleName(item.new_role)}</li>)}</ul></section>}
      {!!preview.changed.length&&<section className="management-changes" aria-label="Members whose role changes"><h3>Role changes ({preview.changed.length})</h3><ul>{preview.changed.map(item=><li key={item.user_id}>{item.username} · {roleName(item.role)} → {roleName(item.new_role??item.role)}</li>)}</ul></section>}
      <div className="dialog-actions">
        <button type="button" className="secondary-button" disabled={busy} autoFocus onClick={onClose}>Cancel</button>
        <button type="button" className="primary-button" disabled={busy} onClick={()=>request.mutate(true)}>{busy?'Working…':'Enable GitHub membership'}</button>
      </div>
    </>}
  </Dialog>;
}
