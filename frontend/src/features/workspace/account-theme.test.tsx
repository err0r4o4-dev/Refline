// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,waitFor } from '@testing-library/react';
import { ThemeProvider } from 'next-themes';
import { useState } from 'react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { ThemeToggle } from '@/components/theme-toggle';
import { useAccount } from './account-header';
import type { Profile } from '../auth/api';

vi.mock('next/navigation',()=>({useRouter:()=>({replace:vi.fn(),refresh:vi.fn()})}));

const profile:Profile={user:{id:'019abc00-0000-7000-8000-000000000001',github_id:'123',username:'title',avatar_url:null},csrf_token:'fixture-csrf',theme:'dark'};

function Account(){
  const [current,setProfile]=useState(profile);
  const {changeTheme}=useAccount({profile:current,onProfile:setProfile});
  return <ThemeToggle disabled={changeTheme.isPending} onChange={theme=>changeTheme.mutate(theme)}/>;
}

function mount(){
  const client=new QueryClient();
  render(<ThemeProvider attribute="data-theme"><QueryClientProvider client={client}><Account/></QueryClientProvider></ThemeProvider>);
}

beforeEach(()=>{
  vi.stubGlobal('matchMedia',()=>({matches:true,addListener:()=>{},removeListener:()=>{}}));
  localStorage.setItem('theme','dark');
});
afterEach(()=>{cleanup();localStorage.clear();document.documentElement.removeAttribute('data-theme');document.documentElement.style.colorScheme='';vi.unstubAllGlobals();});

it('does not overwrite a theme change from another tab with its stale profile',async()=>{
  mount();
  await waitFor(()=>expect(document.documentElement.dataset.theme).toBe('dark'));
  act(()=>{
    localStorage.setItem('theme','light');
    window.dispatchEvent(new StorageEvent('storage',{key:'theme',oldValue:'dark',newValue:'light'}));
  });
  expect(document.documentElement.dataset.theme).toBe('light');
  expect(localStorage.getItem('theme')).toBe('light');
});

it.each([true,false])('previews the new theme and handles a save result (success: %s)',async(success)=>{
  let finish:(response:Response)=>void=()=>{};
  vi.stubGlobal('fetch',vi.fn(()=>new Promise<Response>(resolve=>{finish=resolve;})));
  mount();
  const button=screen.getByRole('button',{name:'Switch between light and dark themes'});
  fireEvent.click(button);
  await waitFor(()=>expect(document.documentElement.dataset.theme).toBe('light'));
  expect(button.getAttribute('aria-disabled')).toBe('true');
  finish(success?Response.json({...profile,theme:'light'}):Response.json({message:'Theme unavailable'},{status:503}));
  await waitFor(()=>expect(button.getAttribute('aria-disabled')).toBe('false'));
  await waitFor(()=>expect(document.documentElement.dataset.theme).toBe(success?'light':'dark'));
});
