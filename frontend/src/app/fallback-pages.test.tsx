// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,expect,it,vi } from 'vitest';
import { LocaleProvider } from '@/lib/i18n/provider';
import { th } from '@/lib/i18n/messages/th';
import ErrorPage from './error';
import NotFound from './not-found';

const cookie=vi.hoisted(()=>({value:'en'}));
vi.mock('next/headers',()=>({cookies:async()=>({get:()=>cookie})}));
vi.mock('next/navigation',()=>({useRouter:()=>({refresh:vi.fn()})}));
afterEach(()=>{cleanup();cookie.value='en';});

it.each([['en','Page not found','Return to workspaces'],['th',th['notFound.title'],th['notFound.back']]])('explains a missing page in %s and leads back',async(locale,title,back)=>{
  cookie.value=locale;
  render(await NotFound());
  expect(screen.getByRole('heading',{name:title})).toBeTruthy();
  expect(screen.getByRole('link',{name:back}).getAttribute('href')).toBe('/workspaces');
});

it('offers a retry after a page fails, in the current language and without technical details',()=>{
  const retry=vi.fn();
  const page=<ErrorPage error={Object.assign(new Error('secret detail'),{digest:'1'})} retry={retry}/>;
  const {rerender}=render(page);
  expect(screen.getByRole('alert').textContent).not.toContain('secret detail');
  fireEvent.click(screen.getByRole('button',{name:'Retry'}));
  expect(retry).toHaveBeenCalledOnce();
  expect(screen.getByRole('link',{name:'Return to workspaces'}).getAttribute('href')).toBe('/workspaces');
  rerender(<LocaleProvider initial="th">{page}</LocaleProvider>);
  expect(screen.getByRole('heading',{name:th['errorPage.title']})).toBeTruthy();
});
