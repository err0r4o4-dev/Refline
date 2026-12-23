'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useTheme } from 'next-themes';
import Image from 'next/image';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect,useEffectEvent,useId,useRef,useState } from 'react';
import { Avatar } from '@/components/avatar';
import { Icon } from '@/components/icon';
import { LocaleToggle } from '@/components/locale-toggle';
import { RequestError } from '@/components/request-error';
import { ThemeToggle } from '@/components/theme-toggle';
import { toast } from '@/components/toast';
import { useT } from '@/lib/i18n/provider';
import { api,withCurrentSession,type Profile,type Theme } from '../auth/api';

type AccountProps={profile:Profile;onProfile:(profile:Profile)=>void};

// Theme preference and sign out, shared by the workspace list header and the workspace shell.
export function useAccount({profile,onProfile}:AccountProps) {
  const client=useQueryClient();
  const router=useRouter();
  const {setTheme}=useTheme();
  const changeTheme=useMutation({mutationFn:(theme:Theme)=>withCurrentSession(profile,onProfile,csrf=>api<Profile>('me',{method:'PATCH',body:{theme},csrf})),onSuccess:onProfile});
  const activeTheme=changeTheme.isPending?changeTheme.variables:profile.theme;
  // next-themes replaces setTheme when another tab changes the theme. Do not
  // mistake that callback change for an updated account preference.
  const applyTheme=useEffectEvent((theme:Theme)=>setTheme(theme));
  useEffect(()=>{applyTheme(activeTheme)},[activeTheme,changeTheme.isPending]);
  const logout=useMutation({mutationFn:()=>withCurrentSession(profile,onProfile,csrf=>api<void>('auth/logout',{method:'POST',csrf})),onSuccess:()=>{client.clear();toast.clear();router.replace('/login');router.refresh();}});
  return {changeTheme,logout};
}
export type Account=ReturnType<typeof useAccount>;

export function AccountHeader(props:AccountProps) {
  const account=useAccount(props);
  const t=useT();
  const {changeTheme,logout}=account;
  const [open,setOpen]=useState(false);
  const container=useRef<HTMLDivElement>(null);
  const trigger=useRef<HTMLButtonElement>(null);
  const panelId=useId();

  useEffect(()=>{
    if(!open)return;
    function dismiss(event:PointerEvent){
      if(event.target instanceof Node&&!container.current?.contains(event.target))setOpen(false);
    }
    document.addEventListener('pointerdown',dismiss);
    return ()=>document.removeEventListener('pointerdown',dismiss);
  },[open]);

  return <header className="workspace-header">
    <Link href="/workspaces" className="foundation-brand"><Image src="/refline-mark.svg" alt="" width={26} height={26}/><span className="brand-text">refline</span></Link>
    <div className="workspace-header-actions">
    <div ref={container} className="workspace-account" onBlur={event=>{if(!event.currentTarget.contains(event.relatedTarget))setOpen(false);}} onKeyDown={event=>{if(open&&event.key==='Escape'){event.stopPropagation();setOpen(false);trigger.current?.focus();}}}>
      <button ref={trigger} type="button" className="workspace-account-trigger" aria-expanded={open} aria-controls={panelId} onClick={()=>setOpen(value=>!value)}>
        <Avatar decorative id={props.profile.user.id} name={props.profile.user.username} imageUrl={props.profile.user.avatar_url}/><span>{props.profile.user.username}</span><Icon name="chevron"/>
      </button>
      <div id={panelId} className="workspace-account-panel" hidden={!open}>
        <div className="workspace-account-option"><span>{t('account.language')}</span><LocaleToggle/></div>
        <div className="workspace-account-option"><span>{t('account.theme')}</span><ThemeToggle disabled={changeTheme.isPending} onChange={theme=>changeTheme.mutate(theme)}/></div>
        <button type="button" className="workspace-account-signout" disabled={logout.isPending} onClick={()=>logout.mutate()}><Icon name="signOut"/>{logout.isPending?t('account.signingOut'):t('account.signOut')}</button>
      </div>
    </div>
    </div>
    <RequestError error={changeTheme.error}/>
    <RequestError error={logout.error}/>
  </header>;
}
