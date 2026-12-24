// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { cleanup,render,screen } from '@testing-library/react';
import Link from 'next/link';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import type { Workspace } from '@/features/auth/api';
import { FeaturedWorkspace } from '@/features/workspace/workspace-cards';
import { LinkPending } from './link-pending';

const status=vi.hoisted(()=>({pending:false}));
vi.mock('next/link',async importOriginal=>({...await importOriginal<typeof import('next/link')>(),useLinkStatus:()=>status}));
beforeEach(()=>{status.pending=false;});
afterEach(()=>{cleanup();vi.unstubAllGlobals();});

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
