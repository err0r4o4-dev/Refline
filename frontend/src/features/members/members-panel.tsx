'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useEffect,useRef,useState } from 'react';
import { Avatar } from '@/components/avatar';
import { LoadingState } from '@/components/loading-state';
import { ConfirmDialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import { Tabs } from '@/components/tabs';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type InvitedRole,type Member,type PanelProps,type Repository } from '../auth/api';
import { GitHubManagementDialog } from './github-management-dialog';
import { InviteDialog } from './invite-dialog';
import { formatDate,roleLabels } from './labels';
import { WorkspaceInvitations } from './workspace-invitations';

export function MembersPanel(props:PanelProps) {
  const {workspaceId,role,profile,onProfile,githubManaged}=props;
  const client=useQueryClient();
  const manager=role==='owner'||role==='admin';
  const canManageLocal=manager&&!githubManaged;
  const roles:InvitedRole[]=role==='owner'?['admin','member','viewer']:['member','viewer'];
  const [tab,setTab]=useState<'members'|'invites'>('members');
  const [search,setSearch]=useState('');
  const [roleFilter,setRoleFilter]=useState('');
  const [inviting,setInviting]=useState(false);
  const [enablingGitHub,setEnablingGitHub]=useState(false);
  const [removing,setRemoving]=useState<Member|null>(null);
  const key=['members',profile.user.id,workspaceId];
  const members=usePages<Member>(key,`workspaces/${workspaceId}/members`);
  const changeRole=useMutation({mutationFn:({id,next}:{id:string;next:InvitedRole})=>withCurrentSession(profile,onProfile,csrf=>api<Member>(`workspaces/${workspaceId}/members/${id}`,{method:'PATCH',body:{role:next},csrf})),
    onSettled:()=>client.invalidateQueries({queryKey:key})});
  const remove=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<void>(`workspaces/${workspaceId}/members/${id}`,{method:'DELETE',csrf})),onSuccess:async()=>{setRemoving(null);await client.invalidateQueries({queryKey:key});}});
  // The server imports the roster only when it is stale (a webhook changed access, or the last import is old), so opening this page is cheap.
  // A retry after a failure always imports.
  const sync=useMutation({mutationFn:(force:boolean)=>withCurrentSession(profile,onProfile,csrf=>api<{synced:boolean;skipped?:boolean}>(`workspaces/${workspaceId}/members/sync${force?'':'?if_stale=true'}`,{method:'POST',csrf})),
    onSuccess:data=>data.skipped?undefined:client.invalidateQueries({queryKey:key})});
  const autoSynced=useRef<string|null>(null);
  const {mutate:startSync}=sync;
  useEffect(()=>{
    if (!githubManaged||!manager||autoSynced.current===workspaceId) return;
    autoSynced.current=workspaceId;
    startSync(false);
  },[githubManaged,manager,workspaceId,startSync]);
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`,!!githubManaged);
  const manageable=(member:Member)=>canManageLocal && roles.some(item=>item===member.role);
  const shown=members.items.filter(member=>(!roleFilter||member.role===roleFilter)&&member.user.username.toLowerCase().includes(search.trim().toLowerCase()));
  const list=<>
    <div className="panel-toolbar"><SearchField label="Search members" value={search} onChange={setSearch}/><select className="toolbar-select" aria-label="Role" value={roleFilter} onChange={event=>setRoleFilter(event.target.value)}><option value="">All roles</option>{Object.entries(roleLabels).map(([value,name])=><option key={value} value={value}>{name}</option>)}</select></div>
    {members.isPending && <LoadingState inline label="Loading members…"/>}
    <RequestError error={members.error} onRetry={()=>members.refetch()}/>
    <RequestError error={changeRole.error}/>
    {members.isSuccess&&!shown.length&&<p role="status" className="item-meta">No loaded member matches.</p>}
    <ul className="data-rows panel-card member-rows" hidden={!shown.length}>{shown.map(member=><li key={member.user.id}>
      <div className="member-name"><Avatar id={member.user.id} name={member.user.username} imageUrl={member.user.avatar_url}/><strong>{member.user.username}</strong></div>
      <span className="chip">{roleLabels[member.role]}</span>
      <span className="item-meta">{githubManaged?(member.has_signed_in?'Signed in':'Not signed in yet'):`Joined ${formatDate(member.joined_at)}`}</span>
      {manageable(member) && <div className="item-actions">
        <select aria-label={`Role of ${member.user.username}`} value={member.role} disabled={changeRole.isPending} onChange={event=>changeRole.mutate({id:member.user.id,next:event.target.value as InvitedRole})}>{roles.map(item=><option key={item} value={item}>{roleLabels[item]}</option>)}</select>
        <button className="secondary-button" aria-label={`Remove ${member.user.username}`} onClick={()=>{remove.reset();setRemoving(member);}}>Remove</button>
      </div>}
    </li>)}</ul>
    <LoadMore query={members}/>
  </>;
  return <section aria-labelledby="members-title">
    <div className="workspace-heading"><h1 id="members-title">Members</h1><div className="heading-actions">{canManageLocal && <button className="primary-button" onClick={()=>setInviting(true)}><Icon name="plus"/>Invite member</button>}{!githubManaged&&role==='owner'&&<button className="secondary-button" onClick={()=>setEnablingGitHub(true)}>Use GitHub for membership</button>}</div></div>
    {canManageLocal?<Tabs name="members" label="Members" tabs={[{id:'members',label:`Members${members.isSuccess?` (${members.items.length}${members.hasNextPage?'+':''})`:''}`},{id:'invites',label:'Invitations'}]} value={tab} onChange={setTab}>{tab==='members'?list:<WorkspaceInvitations {...props}/>}</Tabs>:list}
    {sync.isPending&&<p role="status" className="item-meta">Syncing members…</p>}<RequestError error={sync.error}/>{sync.isError&&<button className="secondary-button" onClick={()=>sync.mutate(true)}>Try sync again</button>}{sync.isSuccess&&!sync.data.skipped&&<p role="status">Members synchronized.</p>}{githubManaged&&manager&&<div className="panel-card"><p>Membership and roles follow connected GitHub repositories.</p>{repositories.items.filter(item=>item.state==='active').map(item=><p key={item.id}><a href={`${item.html_url}/settings/access`} target="_blank" rel="noreferrer">Manage access on GitHub · {item.owner_name}/{item.repo_name}</a></p>)}</div>}
    <p className="panel-card permissions-note"><Icon name="info"/><span><strong>Permissions:</strong> Owners and admins manage members, repositories and settings. Members work on tasks. Viewers have read-only access.</span></p>
    {enablingGitHub && !githubManaged && <GitHubManagementDialog workspaceId={workspaceId} profile={profile} onProfile={onProfile} onClose={()=>setEnablingGitHub(false)}/>}
    {inviting && <InviteDialog {...props} roles={roles} onClose={()=>setInviting(false)}/>}
    {removing && <ConfirmDialog title="Remove member" message={`${removing.user.username} will lose access to this workspace. Repository access on GitHub does not change.`} action="Remove" busy={remove.isPending} error={remove.error} onConfirm={()=>remove.mutate(removing.user.id)} onDismiss={()=>setRemoving(null)}/>}
  </section>;
}
