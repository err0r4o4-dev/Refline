// @vitest-environment jsdom
import { act,cleanup,renderHook } from '@testing-library/react';
import { afterEach,expect,it } from 'vitest';
import { parseCollapsed,sidebarCookie } from './sidebar-choice';
import { useSidebarChoice } from './use-sidebar-choice';

afterEach(()=>{cleanup();document.cookie=`${sidebarCookie}=;path=/;max-age=0`;});

it('reads only a stored collapsed sidebar as collapsed',()=>{
  expect(parseCollapsed('collapsed')).toBe(true);
  for(const value of [undefined,'','open','x'])expect(parseCollapsed(value)).toBe(false);
});

it('keeps what the server read until the user chooses',()=>{
  expect(renderHook(()=>useSidebarChoice(true)).result.current[0]).toBe(true);
  expect(renderHook(()=>useSidebarChoice(false)).result.current[0]).toBe(false);
});

it('stores the choice, so a cached page that is opened again shows it',()=>{
  const first=renderHook(()=>useSidebarChoice(false));
  act(()=>first.result.current[1](true));
  expect(first.result.current[0]).toBe(true);
  expect(document.cookie).toContain('refline-sidebar=collapsed');
  first.unmount();
  const again=renderHook(()=>useSidebarChoice(false));
  expect(again.result.current[0]).toBe(true);
  act(()=>again.result.current[1](false));
  // The page was rendered while the sidebar was collapsed, and the newer choice wins.
  expect(renderHook(()=>useSidebarChoice(true)).result.current[0]).toBe(false);
});

it('tells every mounted user of the choice',()=>{
  const one=renderHook(()=>useSidebarChoice(false)),other=renderHook(()=>useSidebarChoice(false));
  act(()=>one.result.current[1](true));
  expect(other.result.current[0]).toBe(true);
});
