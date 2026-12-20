import Image from 'next/image';
import Link from 'next/link';
import { Avatar } from '@/components/avatar';
import { Icon } from '@/components/icon';
import type { Profile,Workspace } from '../auth/api';
import type { Account } from './account-header';
import { sectionGroups,type Section } from './sections';

export function WorkspaceNav({id,workspace,section,profile,account,onNavigate}:{id:string;workspace?:Workspace;section:Section;profile:Profile;account:Account;onNavigate?:()=>void}) {
  return <>
    <Link href="/workspaces" className="sidebar-brand" onClick={onNavigate}><Image src="/refline-mark.svg" alt="" width={24} height={24}/><span>refline</span></Link>
    <Link href="/workspaces" className="sidebar-workspace" onClick={onNavigate}><Icon name="box"/><strong>{workspace?.name??'Workspaces'}</strong><span className="sr-only">, switch workspace</span><Icon name="chevron"/></Link>
    {workspace&&<nav className="sidebar-nav" aria-label="Workspace">{sectionGroups.map(group=><div key={group.label} role="group" aria-label={group.label} data-group={group.label}>
      <p className="sidebar-label" aria-hidden="true">{group.label}</p>
      {group.items.map(item=><Link key={item.id} href={`/workspaces/${id}/${item.id}`} aria-current={item.id===section?'page':undefined} onClick={onNavigate}><Icon name={item.icon}/>{item.label}</Link>)}
    </div>)}</nav>}
    <div className="sidebar-profile"><Avatar id={profile.user.id} name={profile.user.username}/><strong>{profile.user.username}</strong><button type="button" className="icon-button" title="Sign out" disabled={account.logout.isPending} onClick={()=>account.logout.mutate()}><Icon name="signOut"/><span className="sr-only">Sign out</span></button></div>
  </>;
}
