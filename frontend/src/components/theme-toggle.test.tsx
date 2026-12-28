// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,expect,it,vi } from 'vitest';
import { ThemeToggle } from './theme-toggle';

afterEach(()=>{cleanup();document.documentElement.removeAttribute('data-theme');vi.unstubAllGlobals();});

it.each([['dark','light'],['light','dark']] as const)('switches from the active %s theme to %s', (current,next)=>{
  document.documentElement.setAttribute('data-theme',current);
  const onChange=vi.fn();
  render(<ThemeToggle onChange={onChange}/>);
  fireEvent.click(screen.getByRole('button',{name:'Switch between light and dark themes'}));
  expect(onChange).toHaveBeenCalledWith(next);
});

it.each([[true,'light'],[false,'dark']] as const)('switches from the system preference (dark: %s)',(matches,next)=>{
  vi.stubGlobal('matchMedia',()=>({matches}));
  const onChange=vi.fn();
  render(<ThemeToggle onChange={onChange}/>);
  fireEvent.click(screen.getByRole('button',{name:'Switch between light and dark themes'}));
  expect(onChange).toHaveBeenCalledWith(next);
});
