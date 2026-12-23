// @vitest-environment jsdom
import { act,cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import { Dialog } from './dialog';
import { toast,Toaster } from './toast';

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
beforeEach(()=>{vi.useFakeTimers();});
afterEach(()=>{act(()=>toast.clear());cleanup();vi.useRealTimers();});

const card=(text:string)=>screen.queryByText(text)?.closest<HTMLElement>('.toast')??null;
const wait=(ms:number)=>act(()=>{vi.advanceTimersByTime(ms);});

it('announces a success politely and removes it after four seconds',()=>{
  render(<Toaster/>);
  act(()=>toast.success('Saved'));
  expect(card('Saved')!.closest('[aria-live="polite"]')).toBeTruthy();
  wait(3900);
  expect(card('Saved')).toBeTruthy();
  wait(100);
  expect(card('Saved')!.hasAttribute('data-leaving')).toBe(true);
  wait(200);
  expect(card('Saved')).toBeNull();
});

it('keeps an error until the user dismisses it',()=>{
  render(<Toaster/>);
  act(()=>toast.error('Not sent'));
  wait(60_000);
  expect(card('Not sent')!.dataset.tone).toBe('error');
  fireEvent.click(screen.getByRole('button',{name:'Dismiss notification'}));
  wait(200);
  expect(card('Not sent')).toBeNull();
});

it.each([
  ['hovered',(element:HTMLElement)=>fireEvent.pointerEnter(element,{pointerType:'mouse'}),(element:HTMLElement)=>fireEvent.pointerLeave(element,{pointerType:'mouse'})],
  ['focused',(element:HTMLElement)=>fireEvent.focus(element.querySelector('button')!),(element:HTMLElement)=>fireEvent.blur(element.querySelector('button')!)],
])('waits while it is %s',(_,start,end)=>{
  render(<Toaster/>);
  act(()=>toast.success('Saved'));
  start(card('Saved')!);
  wait(10_000);
  expect(card('Saved')).toBeTruthy();
  end(card('Saved')!);
  wait(4000);wait(200);
  expect(card('Saved')).toBeNull();
});

it('shows three at most and drops a success before an error',()=>{
  render(<Toaster/>);
  act(()=>{toast.error('Error');toast.success('One');toast.success('Two');toast.success('Three');});
  expect(card('One')).toBeNull();
  for(const text of ['Error','Two','Three'])expect(card(text)).toBeTruthy();
});

it('replaces the earlier toast in the same slot',()=>{
  render(<Toaster/>);
  act(()=>{toast.error('Failed','test');toast.success('Sent','test');});
  expect(card('Failed')).toBeNull();
  expect(card('Sent')).toBeTruthy();
});

it('shows toasts inside the top modal dialog, where they stay usable',()=>{
  const tree=(outer:boolean,inner:boolean)=><><Toaster/>{outer&&<Dialog title="Outer" onDismiss={()=>{}}>outer</Dialog>}{inner&&<Dialog title="Inner" onDismiss={()=>{}}>inner</Dialog>}</>;
  const {rerender}=render(tree(true,true));
  act(()=>toast.error('Failed'));
  expect(screen.getAllByText('Failed')).toHaveLength(1);
  expect(card('Failed')!.closest('dialog')!.getAttribute('aria-label')).toBe('Inner');
  rerender(tree(true,false));
  expect(card('Failed')!.closest('dialog')!.getAttribute('aria-label')).toBe('Outer');
  rerender(tree(false,false));
  expect(card('Failed')!.closest('dialog')).toBeNull();
});
