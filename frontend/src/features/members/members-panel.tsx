'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ConfirmDialog } from '@/components/dialog';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type InvitedRole,type Member,type PanelProps } from '../auth/api';
import { InviteDialog } from './invite-dialog';
import { formatDate,roleLabels } from './labels';
import { WorkspaceInvitations } from './workspace-invitations';

export function MembersPanel(props:PanelProps) {
  const {workspaceId,role,profile,onProfile}=props;
  const client=useQueryClient();
  const manager=role==='owner'||role==='admin';
  const roles:InvitedRole[]=role==='owner'?['admin','member','viewer']:['member','viewer'];
  const [inviting,setInviting]=useState(false);
  const [removing,setRemoving]=useState<Member|null>(null);
  const key=['members',profile.user.id,workspaceId];
  const members=usePages<Member>(key,`workspaces/${workspaceId}/members`);
  const changeRole=useMutation({mutationFn:({id,next}:{id:string;next:InvitedRole})=>withCurrentSession(profile,onProfile,csrf=>api<Member>(`workspaces/${workspaceId}/members/${id}`,{method:'PATCH',body:{role:next},csrf})),
    onSettled:()=>client.invalidateQueries({queryKey:key})});
  const remove=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<void>(`workspaces/${workspaceId}/members/${id}`,{method:'DELETE',csrf})),onSuccess:async()=>{setRemoving(null);await client.invalidateQueries({queryKey:key});}});
  const manageable=(member:Member)=>manager && roles.some(item=>item===member.role);
  return <section aria-labelledby="members-title">
    <div className="workspace-heading"><h1 id="members-title">Members</h1>{manager && <button className="primary-button" onClick={()=>setInviting(true)}>Invite member</button>}</div>
    {members.isPending && <p role="status">Loading members…</p>}
    <RequestError error={members.error} onRetry={()=>members.refetch()}/>
    <RequestError error={changeRole.error}/>
    <ul className="item-list">{members.items.map(member=><li key={member.user.id}>
      <div><strong>{member.user.username}</strong><p className="item-meta">{roleLabels[member.role]} · Joined {formatDate(member.joined_at)}</p></div>
      {manageable(member) && <div className="item-actions">
        <select aria-label={`Role of ${member.user.username}`} value={member.role} disabled={changeRole.isPending} onChange={event=>changeRole.mutate({id:member.user.id,next:event.target.value as InvitedRole})}>{roles.map(item=><option key={item} value={item}>{roleLabels[item]}</option>)}</select>
        <button className="secondary-button" aria-label={`Remove ${member.user.username}`} onClick={()=>{remove.reset();setRemoving(member);}}>Remove</button>
      </div>}
    </li>)}</ul>
    <LoadMore query={members}/>
    {manager && <WorkspaceInvitations {...props}/>}
    {inviting && <InviteDialog {...props} roles={roles} onClose={()=>setInviting(false)}/>}
    {removing && <ConfirmDialog title="Remove member" message={`${removing.user.username} will lose access to this workspace. Repository access on GitHub does not change.`} action="Remove" busy={remove.isPending} error={remove.error} onConfirm={()=>remove.mutate(removing.user.id)} onDismiss={()=>setRemoving(null)}/>}
  </section>;
}
