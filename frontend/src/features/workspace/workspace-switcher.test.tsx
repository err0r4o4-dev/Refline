// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { RouterContext } from 'next/dist/shared/lib/router-context.shared-runtime';
import type { NextRouter } from 'next/router';
import { afterEach,expect,it,vi } from 'vitest';
import type { Workspace } from '../auth/api';
import { WorkspaceSwitcher } from './workspace-switcher';

const workspace=(id:string,name:string):Workspace=>({id,name,slug:id,task_prefix:'REF',branch_template:'{type}/{slug}',role:'owner',created_at:'2026-12-20T00:00:00Z'});
const items=[workspace('one','First'),workspace('two','Second')];
const push=vi.fn();
// Without a router, next/link ignores clicks.
function open(){
  render(<RouterContext.Provider value={{push} as unknown as NextRouter}><WorkspaceSwitcher items={items} current={items[0]} id="one" section="board"/></RouterContext.Provider>);
  const trigger=screen.getByRole('button',{name:'Workspace'});
  fireEvent.click(trigger);
  return trigger;
}
afterEach(()=>{cleanup();push.mockClear();});

it('stays open with the pending feedback while another workspace loads',()=>{
  const trigger=open();
  const link=screen.getByRole('link',{name:'Second'});
  fireEvent.click(link);
  expect(push).toHaveBeenCalledTimes(1);
  expect(trigger.getAttribute('aria-expanded')).toBe('true');
  expect(link.querySelectorAll('.link-pending')).toHaveLength(1);
});

it('keeps its name in the collapsed sidebar and returns the focus on Escape',()=>{
  render(<aside className="sidebar" data-collapsed><WorkspaceSwitcher items={items} current={items[0]} id="one" section="board"/></aside>);
  const trigger=screen.getByRole('button',{name:'Workspace'});
  // The tooltip names the open workspace, because the rail shows only the icon.
  expect(trigger.getAttribute('data-label')).toBe('First');
  fireEvent.click(trigger);
  const link=screen.getByRole('link',{name:'Second'});
  link.focus();
  fireEvent.keyDown(link,{key:'Escape'});
  expect(trigger.getAttribute('aria-expanded')).toBe('false');
  expect(document.activeElement).toBe(trigger);
});

it('closes at once after selecting the current workspace',()=>{
  const trigger=open();
  fireEvent.click(screen.getByRole('link',{name:'First'}));
  expect(trigger.getAttribute('aria-expanded')).toBe('false');
});
