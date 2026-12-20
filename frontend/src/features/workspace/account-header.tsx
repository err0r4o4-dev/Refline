'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useTheme } from 'next-themes';
import Image from 'next/image';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect,useId,useRef,useState } from 'react';
import { Icon } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import { api,withCurrentSession,type Profile,type Theme } from '../auth/api';

type AccountProps={profile:Profile;onProfile:(profile:Profile)=>void};

// Theme preference and sign out, shared by the workspace list header and the workspace shell.
export function useAccount({profile,onProfile}:AccountProps) {
  const client=useQueryClient();
  const router=useRouter();
  const {setTheme}=useTheme();
  useEffect(()=>{setTheme(profile.theme)},[profile.theme,setTheme]);
  const changeTheme=useMutation({mutationFn:(theme:Theme)=>withCurrentSession(profile,onProfile,csrf=>api<Profile>('me',{method:'PATCH',body:{theme},csrf})),onSuccess:onProfile});
  const logout=useMutation({mutationFn:()=>withCurrentSession(profile,onProfile,csrf=>api<void>('auth/logout',{method:'POST',csrf})),onSuccess:()=>{client.clear();router.replace('/login');router.refresh();}});
  return {changeTheme,logout};
}
export type Account=ReturnType<typeof useAccount>;

export function ThemeSelect({theme,account}:{theme:Theme;account:Account}) {
  return <select aria-label="Theme" value={theme} disabled={account.changeTheme.isPending} onChange={event=>account.changeTheme.mutate(event.target.value as Theme)}><option value="system">System</option><option value="light">Light</option><option value="dark">Dark</option></select>;
}

export function AccountHeader(props:AccountProps) {
  const account=useAccount(props);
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
    <div ref={container} className="workspace-account" onBlur={event=>{if(!event.currentTarget.contains(event.relatedTarget))setOpen(false);}} onKeyDown={event=>{if(open&&event.key==='Escape'){event.stopPropagation();setOpen(false);trigger.current?.focus();}}}>
      <button ref={trigger} type="button" className="workspace-account-trigger" aria-expanded={open} aria-controls={panelId} onClick={()=>setOpen(value=>!value)}>
        <Icon name="user"/><span>{props.profile.user.username}</span><Icon name="chevron"/>
      </button>
      <div id={panelId} className="workspace-account-panel" hidden={!open}>
        <label className="theme-label">Theme<ThemeSelect theme={props.profile.theme} account={account}/></label>
        <button type="button" className="workspace-account-signout" disabled={logout.isPending} onClick={()=>logout.mutate()}><Icon name="signOut"/>{logout.isPending?'Signing out…':'Sign out'}</button>
      </div>
    </div>
    <RequestError error={changeTheme.error}/>
    <RequestError error={logout.error}/>
  </header>;
}
