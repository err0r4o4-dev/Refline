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
import { toast } from '@/components/toast';
import { useLocale,useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type InvitedRole,type Member,type PanelProps,type Repository } from '../auth/api';
import { GitHubManagementDialog } from './github-management-dialog';
import { InviteDialog } from './invite-dialog';
import { formatDate,roleKeys } from './labels';
import { WorkspaceInvitations } from './workspace-invitations';

export function MembersPanel({initialTab,...props}:PanelProps&{initialTab?:'invites'}) {
  const {workspaceId,role,profile,onProfile,githubManaged}=props;
  const t=useT();
  const {locale}=useLocale();
  const client=useQueryClient();
  const manager=role==='owner'||role==='admin';
  const roles:InvitedRole[]=role==='owner'?['admin','member','viewer']:['member','viewer'];
  const [tab,setTab]=useState<'members'|'invites'>(initialTab??'members');
  const [search,setSearch]=useState('');
  const [roleFilter,setRoleFilter]=useState('');
  const [inviting,setInviting]=useState(false);
  const [enablingGitHub,setEnablingGitHub]=useState(false);
  const [removing,setRemoving]=useState<Member|null>(null);
  const key=['members',profile.user.id,workspaceId];
  const members=usePages<Member>(key,`workspaces/${workspaceId}/members`);
  const changeRole=useMutation({mutationFn:({id,next}:{id:string;next:InvitedRole})=>withCurrentSession(profile,onProfile,csrf=>api<Member>(`workspaces/${workspaceId}/members/${id}`,{method:'PATCH',body:{role:next},csrf})),
    onSuccess:({user,role:next})=>toast.success(t('members.roleChanged',{name:user.username,role:t(roleKeys[next])}),`role-${user.id}`),
    onSettled:()=>client.invalidateQueries({queryKey:key})});
  const remove=useMutation({mutationFn:({user}:Member)=>withCurrentSession(profile,onProfile,csrf=>api<void>(`workspaces/${workspaceId}/members/${user.id}`,{method:'DELETE',csrf})),onSuccess:async(_,{user})=>{setRemoving(null);toast.success(t('members.removed',{name:user.username}));await client.invalidateQueries({queryKey:key});}});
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
  const manageable=(member:Member)=>manager && roles.some(item=>item===member.role);
  const shown=members.items.filter(member=>(!roleFilter||member.role===roleFilter)&&member.user.username.toLowerCase().includes(search.trim().toLowerCase()));
  const groups=(['owner','admin','member','viewer'] as const).map(role=>({role,items:shown.filter(member=>member.role===role)}));
  const list=<>
    <div className="panel-toolbar"><SearchField label={t('members.searchLabel')} value={search} onChange={setSearch}/><select className="toolbar-select" aria-label={t('members.roleFilter')} value={roleFilter} onChange={event=>setRoleFilter(event.target.value)}><option value="">{t('members.allRoles')}</option>{Object.entries(roleKeys).map(([value,key])=><option key={value} value={value}>{t(key)}</option>)}</select></div>
    {members.isPending && <LoadingState inline label={t('members.loading')}/>}
    <RequestError error={members.error} onRetry={()=>members.refetch()}/>
    <RequestError error={changeRole.error}/>
    {members.isSuccess&&!shown.length&&<p role="status" className="item-meta">{t('members.noMatch')}</p>}
    {groups.map(({role,items})=>items.length>0&&<section key={role} className="member-group">
      <h2>{t(roleKeys[role])} <span className="count">{items.length}{members.hasNextPage?'+':''}</span></h2>
      <ul className="data-rows member-rows">{items.map(member=><li key={member.user.id}>
      <div className="member-name"><Avatar id={member.user.id} name={member.user.username} imageUrl={member.user.avatar_url}/><strong>{member.user.username}</strong></div>
      <span className="item-meta">{githubManaged?(member.has_signed_in?t('members.signedIn'):t('members.notSignedIn')):t('members.joined',{date:formatDate(member.joined_at,locale)})}</span>
      {manageable(member) && <div className="item-actions">
        <select aria-label={t('members.roleOf',{name:member.user.username})} value={member.role} disabled={changeRole.isPending} onChange={event=>changeRole.mutate({id:member.user.id,next:event.target.value as InvitedRole})}>{roles.map(item=><option key={item} value={item}>{t(roleKeys[item])}</option>)}</select>
        <button className="secondary-button" data-tone="danger" aria-label={t('members.removeNamed',{name:member.user.username})} onClick={()=>{remove.reset();setRemoving(member);}}>{t('common.remove')}</button>
      </div>}
      </li>)}</ul>
    </section>)}
    <LoadMore query={members}/>
  </>;
  return <section aria-labelledby="members-title">
    <div className="workspace-heading"><h1 id="members-title">{t('members.title')}</h1><div className="heading-actions">{manager && <button className="primary-button" onClick={()=>setInviting(true)}><Icon name="plus"/>{t('members.invite')}</button>}{!githubManaged&&role==='owner'&&<button className="secondary-button" onClick={()=>setEnablingGitHub(true)}>{t('members.useGithub')}</button>}</div></div>
    {manager?<Tabs name="members" label={t('members.title')} tabs={[{id:'members',label:`${t('members.tab.members')}${members.isSuccess?` (${members.items.length}${members.hasNextPage?'+':''})`:''}`},{id:'invites',label:t('members.tab.invitations')}]} value={tab} onChange={setTab}>{tab==='members'?list:<WorkspaceInvitations {...props}/>}</Tabs>:list}
    {sync.isPending&&<p role="status" className="item-meta">{t('members.syncing')}</p>}<RequestError error={sync.error}/>{sync.isError&&<button className="secondary-button" onClick={()=>sync.mutate(true)}>{t('members.syncAgain')}</button>}{sync.isSuccess&&!sync.data.skipped&&<p role="status">{t('members.synced')}</p>}{githubManaged&&manager&&<div className="panel-card"><p>{t('members.followsGithub')}</p>{repositories.items.filter(item=>item.state==='active').map(item=><p key={item.id}><a href={`${item.html_url}/settings/access`} target="_blank" rel="noreferrer">{t('members.manageOnGithub',{repository:`${item.owner_name}/${item.repo_name}`})}</a></p>)}</div>}
    <p className="panel-card permissions-note"><Icon name="info"/><span><strong>{t('members.permissions')}</strong> {t('members.permissions.body')}</span></p>
    {enablingGitHub && !githubManaged && <GitHubManagementDialog workspaceId={workspaceId} profile={profile} onProfile={onProfile} onClose={()=>setEnablingGitHub(false)}/>}
    {inviting && <InviteDialog {...props} roles={roles} onClose={()=>setInviting(false)}/>}
    {removing && <ConfirmDialog title={t('members.remove.title')} message={t(githubManaged?'members.remove.managedMessage':'members.remove.message',{name:removing.user.username})} action={t('common.remove')} busy={remove.isPending} error={remove.error} onConfirm={()=>remove.mutate(removing)} onDismiss={()=>setRemoving(null)}/>}
  </section>;
}
