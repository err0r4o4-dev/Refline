// @vitest-environment jsdom
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,expect,it,vi } from 'vitest';
import Workspaces from '@/app/workspaces/page';
import WorkspaceSection from '@/app/workspaces/[workspaceId]/[section]/page';
import { loadProfile } from '@/lib/load-profile';

vi.mock('next/headers',()=>({cookies:async()=>({get:()=>undefined})}));
vi.mock('@/lib/load-profile',()=>({loadProfile:vi.fn()}));
afterEach(cleanup);

const wait='Too many requests were sent. Please wait one minute and try again.';
const pages={
  'the workspace list':()=>Workspaces(),
  'a workspace section':()=>WorkspaceSection({params:Promise.resolve({workspaceId:'fixture',section:'board'}),searchParams:Promise.resolve({})}),
};
// Testing Library cannot render the async component inside the page, so render its result.
async function show(page:()=>Promise<React.ReactElement>){
  const element=await page() as React.ReactElement<Record<string,unknown>>;
  render(await (element.type as (props:Record<string,unknown>)=>Promise<React.ReactElement>)(element.props));
}

it.each(Object.entries(pages))('asks a limited user of %s to wait',async(_,page)=>{
  vi.mocked(loadProfile).mockResolvedValue('limited');
  await show(page);
  expect(screen.getByText(wait)).toBeTruthy();
  expect(screen.getByRole('link',{name:'Retry'})).toBeTruthy();
});

it.each(Object.entries(pages))('does not mention a limit on %s when the API is unavailable',async(_,page)=>{
  vi.mocked(loadProfile).mockResolvedValue(undefined);
  await show(page);
  expect(screen.getByText('Please try again.')).toBeTruthy();
  expect(screen.queryByText(wait)).toBeNull();
});
