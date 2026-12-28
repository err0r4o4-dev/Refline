'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useTheme } from 'next-themes';
import Image from 'next/image';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect,useEffectEvent } from 'react';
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
  return <header className="workspace-header">
    <Link href="/workspaces" className="foundation-brand"><Image src="/refline-mark.svg" alt="" width={24} height={24}/><span className="brand-text">refline</span></Link>
    <div className="workspace-header-actions">
      <LocaleToggle/>
      <ThemeToggle disabled={changeTheme.isPending} onChange={theme=>changeTheme.mutate(theme)}/>
      <button type="button" className="icon-button" title={t('account.signOut')} disabled={logout.isPending} onClick={()=>logout.mutate()}><Icon name="signOut"/><span className="sr-only">{logout.isPending?t('account.signingOut'):t('account.signOut')}</span></button>
    </div>
    <RequestError error={changeTheme.error}/>
    <RequestError error={logout.error}/>
  </header>;
}
