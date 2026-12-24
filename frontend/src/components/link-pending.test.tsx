// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,render,screen } from '@testing-library/react';
import Link from 'next/link';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { Workspace } from '@/features/auth/api';
import { FeaturedWorkspace,WorkspaceCard } from '@/features/workspace/workspace-cards';
import { LinkPending,NavigationStatus } from './link-pending';

const status=vi.hoisted(()=>({pending:false}));
vi.mock('next/link',async importOriginal=>({...await importOriginal<typeof import('next/link')>(),useLinkStatus:()=>status}));
beforeEach(()=>{status.pending=false;});
afterEach(()=>{cleanup();vi.useRealTimers();vi.unstubAllGlobals();});

it('keeps one decorative element in the link and marks it only while the navigation is pending',()=>{
  const view=()=><Link href="/next">Next<LinkPending/></Link>;
  const {rerender}=render(view());
  const link=screen.getByRole('link',{name:'Next'});
  const spinner=link.firstElementChild!;
  expect(link.childElementCount).toBe(1);
  expect(spinner.getAttribute('aria-hidden')).toBe('true');
  expect(spinner.hasAttribute('data-pending')).toBe(false);
  status.pending=true;rerender(view());
  expect(link.firstElementChild).toBe(spinner);
  expect(spinner.hasAttribute('data-pending')).toBe(true);
  status.pending=false;rerender(view());
  expect(link.firstElementChild).toBe(spinner);
  expect(spinner.hasAttribute('data-pending')).toBe(false);
});

it('shows the pending state in the Open workspace link',()=>{
  status.pending=true;
  vi.stubGlobal('fetch',async()=>Response.json({items:[],next_cursor:null}));
  const workspace:Workspace={id:'workspace-1',name:'CodeEnd Studio',slug:'codeend-studio',task_prefix:'REF',branch_template:'{type}/{task_number}-{slug}',role:'owner',created_at:'2026-12-20T00:00:00Z'};
  render(<QueryClientProvider client={new QueryClient()}><FeaturedWorkspace workspace={workspace} userId="user-1"/></QueryClientProvider>);
  expect(screen.getByRole('link',{name:'Open workspace'}).querySelectorAll('[data-pending]')).toHaveLength(1);
});

it('shows the pending state in the link of a workspace card',()=>{
  status.pending=true;
  vi.stubGlobal('fetch',async()=>Response.json({items:[],next_cursor:null}));
  const workspace:Workspace={id:'workspace-1',name:'CodeEnd Studio',slug:'codeend-studio',task_prefix:'REF',branch_template:'{type}/{task_number}-{slug}',role:'owner',created_at:'2026-12-20T00:00:00Z'};
  render(<QueryClientProvider client={new QueryClient()}><WorkspaceCard workspace={workspace} userId="user-1" onDetails={()=>{}}/></QueryClientProvider>);
  expect(screen.getByRole('link',{name:'Open CodeEnd Studio'}).querySelectorAll('[data-pending]')).toHaveLength(1);
});

it('announces a slow page load once and stays silent for a fast one',()=>{
  vi.useFakeTimers();
  const view=()=><><Link href="/next">Next<LinkPending/></Link><NavigationStatus/></>;
  const {rerender}=render(view());
  const region=screen.getByRole('status');
  status.pending=true;rerender(view());
  act(()=>{vi.advanceTimersByTime(499);});
  expect(region.textContent).toBe('');
  status.pending=false;rerender(view());
  act(()=>{vi.advanceTimersByTime(1000);});
  expect(region.textContent).toBe('');
  status.pending=true;rerender(view());
  act(()=>{vi.advanceTimersByTime(500);});
  expect(region.textContent).toBe('Loading page…');
  status.pending=false;rerender(view());
  expect(region.textContent).toBe('');
});
