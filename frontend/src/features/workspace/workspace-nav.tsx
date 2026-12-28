import Image from 'next/image';
import Link from 'next/link';
import { Fragment,type ReactNode } from 'react';
import { Avatar } from '@/components/avatar';
import { Icon } from '@/components/icon';
import { LinkPending,NavigationStatus } from '@/components/link-pending';
import { useT } from '@/lib/i18n/provider';
import type { Profile,Workspace } from '../auth/api';
import type { Account } from './account-header';
import { keepFocus } from './keep-focus';
import { sectionGroups,type Section } from './sections';

export function WorkspaceNav({id,workspace,section,profile,account,repository,workspaces,collapsed,onNavigate}:{id:string;workspace?:Workspace;section:Section;profile:Profile;account:Account;repository:string;workspaces?:ReactNode;collapsed?:boolean;onNavigate?:()=>void}) {
  const t=useT();
  // Another section replaces the page and this menu with it, so the menu stays to show the pending link.
  // The onNavigate of next/link, unlike onClick, skips links opened in a new tab.
  return <>
    <NavigationStatus/>
    <Link href="/workspaces" className="sidebar-brand" data-label="refline" onNavigate={onNavigate}><Image src="/refline-mark.svg" alt="" width={24} height={24}/><span>refline</span></Link>
    {workspaces}
    {workspace&&<nav className="sidebar-nav" aria-label={t('workspace.one')}>{sectionGroups.map(group=><Fragment key={group.label}>{group.label==='Configuration'&&<BranchLines/>}<div role="group" aria-label={t(group.labelKey)} data-group={group.label}>
      <p className="sidebar-label" aria-hidden="true">{t(group.labelKey)}</p>
      {group.items.map(item=><Link key={item.id} href={`/workspaces/${id}/${item.id}${repository?`?repository=${encodeURIComponent(repository)}`:''}`} aria-current={item.id===section?'page':undefined} data-label={t(item.labelKey)} onNavigate={()=>{keepFocus(id,item.id);if(item.id===section)onNavigate?.();}}><Icon name={item.icon}/><span>{t(item.labelKey)}</span><LinkPending/></Link>)}
    </div></Fragment>)}</nav>}
    <div className="sidebar-profile"><Avatar id={profile.user.id} name={profile.user.username} imageUrl={profile.user.avatar_url}/><strong>{profile.user.username}</strong><button type="button" className="icon-button" title={collapsed?undefined:t('account.signOut')} data-label={t('account.signOut')} disabled={account.logout.isPending} onClick={()=>account.logout.mutate()}><Icon name="signOut"/><span className="sr-only">{t('account.signOut')}</span></button></div>
  </>;
}

// Decoration for the free space above Settings. It does not show real branches.
function BranchLines() {
  return <div className="sidebar-lines" aria-hidden="true"><svg viewBox="0 0 184 300" focusable="false"><path className="sidebar-main" d="M20 0V300"/><g><path d="M20 36Q20 52 36 52H52Q68 52 68 68V176Q68 192 52 192H36Q20 192 20 208"/><path d="M68 84Q68 100 84 100H100Q116 100 116 116V300"/><path d="M20 226Q20 242 36 242H52Q68 242 68 258V300"/><circle cx="68" cy="136" r="4"/><circle cx="116" cy="172" r="4"/><circle cx="116" cy="236" r="4"/></g></svg></div>;
}
