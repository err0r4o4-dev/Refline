// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,expect,it,vi } from 'vitest';
import { LocaleProvider,useT } from '@/lib/i18n/provider';
import { LocaleToggle } from './locale-toggle';

const refresh=vi.fn();
vi.mock('next/navigation',()=>({useRouter:()=>({refresh})}));
afterEach(()=>{cleanup();document.cookie='refline-locale=; max-age=0; path=/';document.documentElement.lang='en';refresh.mockClear();});

function Probe(){const t=useT();return <p>{t('nav.overview')}</p>;}

it('falls back to English without a provider',()=>{
  render(<Probe/>);
  expect(screen.getByText('Overview')).toBeTruthy();
});

it('switches language, stores a cookie, updates html lang and refreshes server content',()=>{
  render(<LocaleProvider initial="en"><LocaleToggle/><Probe/></LocaleProvider>);
  fireEvent.click(screen.getByRole('button',{name:'Switch language to ไทย'}));
  expect(document.cookie).toContain('refline-locale=th');
  expect(document.documentElement.lang).toBe('th');
  expect(screen.queryByText('Overview')).toBeNull();
  expect(screen.getByRole('button',{name:'เปลี่ยนภาษาเป็น English'})).toBeTruthy();
  expect(refresh).toHaveBeenCalled();
});
