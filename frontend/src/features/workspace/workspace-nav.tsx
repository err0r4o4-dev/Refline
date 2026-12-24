import Image from 'next/image';
import Link from 'next/link';
import type { ReactNode } from 'react';
import { Avatar } from '@/components/avatar';
import { Icon } from '@/components/icon';
import { LinkPending,NavigationStatus } from '@/components/link-pending';
import { useT } from '@/lib/i18n/provider';
import type { Profile,Workspace } from '../auth/api';
import type { Account } from './account-header';
import { keepFocus } from './keep-focus';
import { sectionGroups,type Section } from './sections';

export function WorkspaceNav({id,workspace,section,profile,account,repository,workspaces,onNavigate}:{id:string;workspace?:Workspace;section:Section;profile:Profile;account:Account;repository:string;workspaces?:ReactNode;onNavigate?:()=>void}) {
  const t=useT();
  // Another section replaces the page and this menu with it, so the menu stays to show the pending link.
  // The onNavigate of next/link, unlike onClick, skips links opened in a new tab.
  return <>
    <NavigationStatus/>
    <Link href="/workspaces" className="sidebar-brand" onNavigate={onNavigate}><Image src="/refline-mark.svg" alt="" width={24} height={24}/><span>refline</span></Link>
    {workspaces}
    {workspace&&<nav className="sidebar-nav" aria-label={t('workspace.one')}>{sectionGroups.map(group=><div key={group.label} role="group" aria-label={t(group.labelKey)} data-group={group.label}>
      <p className="sidebar-label" aria-hidden="true">{t(group.labelKey)}</p>
      {group.items.map(item=><Link key={item.id} href={`/workspaces/${id}/${item.id}${repository?`?repository=${encodeURIComponent(repository)}`:''}`} aria-current={item.id===section?'page':undefined} onNavigate={()=>{keepFocus(id,item.id);if(item.id===section)onNavigate?.();}}><Icon name={item.icon}/>{t(item.labelKey)}<LinkPending/></Link>)}
    </div>)}</nav>}
    <div className="sidebar-profile"><Avatar id={profile.user.id} name={profile.user.username} imageUrl={profile.user.avatar_url}/><strong>{profile.user.username}</strong><button type="button" className="icon-button" title={t('account.signOut')} disabled={account.logout.isPending} onClick={()=>account.logout.mutate()}><Icon name="signOut"/><span className="sr-only">{t('account.signOut')}</span></button></div>
  </>;
}
