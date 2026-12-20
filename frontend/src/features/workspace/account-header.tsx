'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useTheme } from 'next-themes';
import Image from 'next/image';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect } from 'react';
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
  return <header className="workspace-header">
    <Link href="/workspaces" className="foundation-brand"><Image src="/refline-mark.svg" alt="" width={26} height={26}/><span className="brand-text">refline</span></Link>
    <div className="workspace-account"><span>{props.profile.user.username}</span><label className="theme-label">Theme<ThemeSelect theme={props.profile.theme} account={account}/></label><button type="button" className="secondary-button" disabled={logout.isPending} onClick={()=>logout.mutate()}>Sign out</button></div>
    <RequestError error={changeTheme.error}/>
    <RequestError error={logout.error}/>
  </header>;
}
