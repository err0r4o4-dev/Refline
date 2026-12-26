// @vitest-environment jsdom
import { act,cleanup,fireEvent,renderHook } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { useActive } from './use-active';

beforeEach(()=>{vi.useFakeTimers();});
afterEach(()=>{cleanup();vi.restoreAllMocks();vi.useRealTimers();});

const wait=(ms:number)=>act(()=>vi.advanceTimersByTime(ms));
function start(idleAfter?:number){
  const renders=vi.fn();
  const hook=renderHook(()=>{const active=useActive(idleAfter);renders(active);return active;});
  return {...hook,renders};
}

it('becomes idle after five minutes without input',()=>{
  const {result}=start();
  expect(result.current).toBe(true);
  wait(299_999);
  expect(result.current).toBe(true);
  wait(1);
  expect(result.current).toBe(false);
});

it.each(['pointermove','pointerdown','keydown','touchstart','scroll'])('restarts the time and ends the idle state on %s',type=>{
  const {result}=start(1000);
  wait(900);
  // A scroll event of an element does not bubble, so only a capturing listener sees it.
  const input=()=>act(()=>{document.body.dispatchEvent(new Event(type));});
  input();
  wait(900);
  expect(result.current).toBe(true);
  wait(100);
  expect(result.current).toBe(false);
  input();
  expect(result.current).toBe(true);
  wait(1000);
  expect(result.current).toBe(false);
});

it('renders only when the state changes',()=>{
  const {renders}=start(1000);
  for(let i=0;i<5;i++)fireEvent.pointerMove(window);
  expect(renders.mock.calls).toEqual([[true]]);
  wait(1000);
  for(let i=0;i<5;i++)fireEvent.pointerMove(window);
  expect(renders.mock.calls).toEqual([[true],[false],[true]]);
});

it('listens passively and leaves no listener or timer after unmount',()=>{
  const add=vi.spyOn(window,'addEventListener'),remove=vi.spyOn(window,'removeEventListener');
  const {unmount}=start();
  const inputs=['pointermove','pointerdown','keydown','touchstart','scroll'];
  const added=add.mock.calls.filter(([type])=>inputs.includes(type));
  expect(added.map(([type])=>type)).toEqual(inputs);
  expect(added.every(([,,options])=>typeof options==='object'&&options.passive&&options.capture)).toBe(true);
  unmount();
  for(const [type,listener] of added)expect(remove.mock.calls.some(call=>call[0]===type&&call[1]===listener&&(call[2]===true||typeof call[2]==='object'&&call[2].capture))).toBe(true);
  expect(vi.getTimerCount()).toBe(0);
});
