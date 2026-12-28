// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import { toast,Toaster } from '@/components/toast';
import type { components } from '@/lib/api-types';
import type { Profile } from '../auth/api';
import { NotificationSettings } from './notification-settings';

type Channel=components['schemas']['NotificationChannel'];
type Reply={status?:number;body?:unknown};
const channel:Channel={provider:'discord',events:['merged'],enabled:true,disabled_reason:null,url_saved_at:'2026-12-24T00:00:00Z'};
const url=`https://discord.com/api/webhooks/${'1'.repeat(18)}/${'a'.repeat(24)}`;
let items:Channel[],replies:Reply[],client:QueryClient;
const fetcher=vi.fn<typeof fetch>();

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
beforeEach(()=>{
  vi.clearAllMocks();items=[];replies=[];
  fetcher.mockImplementation(async(_,options)=>{
    if(options?.method==='GET')return Response.json({items});
    const reply=replies.shift();
    if(!reply)throw new Error('unexpected request');
    return reply.body===undefined?new Response(null,{status:reply.status??204}):Response.json(reply.body,{status:reply.status??200});
  });
  vi.stubGlobal('fetch',fetcher);
});
const toasted=()=>[...document.querySelectorAll<HTMLElement>('.toast')].map(item=>item.querySelector('p')!.textContent);
afterEach(()=>{act(()=>toast.clear());cleanup();vi.unstubAllGlobals();});

const tick=()=>act(async()=>{await new Promise(resolve=>setTimeout(resolve,5));});
// A slow runner needs more than one tick for a request, so wait for React Query and then for its last render.
async function settle() {await tick();await waitFor(()=>expect(client.isFetching()+client.isMutating()).toBe(0));await tick();}
async function show(role:'owner'|'admin'|'member'|'viewer'='owner') {
  client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<QueryClientProvider client={client}><NotificationSettings workspaceId="space" role={role} profile={{user:{id:'user'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()}/><Toaster/></QueryClientProvider>);
  await settle();
}
const form=(name='Discord')=>within(screen.getByRole('form',{name}));
const writes=()=>fetcher.mock.calls.filter(([,options])=>options?.method!=='GET');
const field=()=>form().getByLabelText<HTMLInputElement>('Incoming webhook URL');
async function click(name:string,scope:Pick<typeof screen,'getByRole'>=form()) {fireEvent.click(scope.getByRole('button',{name}));await settle();}

it.each(['member','viewer'] as const)('requests nothing for a %s',async role=>{
  await show(role);
  expect(screen.getByText('Only owners and admins may change these settings.')).toBeTruthy();
  expect(screen.queryByRole('form')).toBeNull();
  expect(fetcher).not.toHaveBeenCalled();
});

it('starts with every event off, checks the URL and never shows it again',async()=>{
  await show();
  expect(screen.getByText(/can be read by everyone in the channel/)).toBeTruthy();
  expect(form().getByText('Not connected')).toBeTruthy();
  for(const name of ['A branch is merged','A merge conflict is detected','CI fails on a branch with an open pull request'])expect(form().getByLabelText<HTMLInputElement>(name).checked).toBe(false);
  expect(field().type).toBe('password');
  fireEvent.change(field(),{target:{value:'https://discord.com.evil.test/api/webhooks/1/x'}});
  await click('Save changes');
  expect(form().getByRole('alert').textContent).toContain('complete webhook URL');
  expect(document.activeElement).toBe(field());
  expect(writes()).toHaveLength(0);
  fireEvent.change(field(),{target:{value:` ${url} `}});
  fireEvent.click(form().getByLabelText('A branch is merged'));
  replies=[{body:channel}];
  await click('Save changes');
  expect(writes()[0][0]).toBe('/api/v1/workspaces/space/notifications/discord');
  expect(JSON.parse(String(writes()[0][1]?.body))).toEqual({url,events:['merged'],enabled:true});
  expect(toasted()).toEqual(['The Discord settings have been saved']);
  expect(field().value).toBe('');
  expect(document.body.innerHTML).not.toContain(url);
  // React Query drops the mutation in the next timer turn.
  await waitFor(()=>expect(JSON.stringify(client.getMutationCache().getAll().map(item=>item.state))).not.toContain(url));
  expect(form('Slack').getByText('Not connected')).toBeTruthy();
});

it('keeps the saved URL when only the choices change',async()=>{
  items=[channel];await show('admin');
  expect(form().getByRole<HTMLButtonElement>('button',{name:'Save changes'}).disabled).toBe(true);
  fireEvent.click(form().getByLabelText('A merge conflict is detected'));
  expect(form().getByRole<HTMLButtonElement>('button',{name:'Send test message'}).disabled).toBe(true);
  replies=[{body:{...channel,events:['merged','conflict']}}];
  await click('Save changes');
  expect(JSON.parse(String(writes()[0][1]?.body))).toEqual({events:['merged','conflict'],enabled:true});
});

it.each([
  ['sent',channel,'A test message has been sent to Discord'],
  ['failed',channel,'Discord did not accept the test message'],
  ['disabled',{...channel,enabled:false,disabled_reason:'gone' as const},'Notifications have been disabled'],
])('reports a test that was %s',async(outcome,next,text)=>{
  items=[channel];await show();
  replies=[{body:{result:outcome,channel:next}}];
  await click('Send test message');
  expect(toasted()).toEqual([expect.stringContaining(text)]);
  expect(document.querySelector<HTMLElement>('.toast')!.dataset.tone).toBe(outcome==='sent'?'success':'error');
  expect(form().queryByText('Disabled')===null).toBe(next.enabled);
});

it('explains why a channel is off and still offers a new URL',async()=>{
  items=[{...channel,enabled:false,disabled_reason:'denied'}];await show();
  expect(form().getByRole('alert').textContent).toContain('refused the saved URL');
  expect(form().getByRole<HTMLButtonElement>('button',{name:'Send test message'}).disabled).toBe(true);
  expect(field().disabled).toBe(false);
});

it('turns a refused channel on again with a new URL, unless the user keeps it off',async()=>{
  items=[{...channel,enabled:false,disabled_reason:'gone'}];await show();
  const toggle=()=>form().getByLabelText<HTMLInputElement>('Send notifications to this channel');
  expect(toggle().checked).toBe(false);
  fireEvent.change(field(),{target:{value:url}});
  expect(toggle().checked).toBe(true);
  replies=[{status:503,body:{code:'unavailable',message:'Service unavailable'}},{body:{...channel,enabled:false}}];
  await click('Save changes');
  expect(JSON.parse(String(writes()[0][1]?.body)).enabled).toBe(true);
  fireEvent.click(toggle());
  await click('Save changes');
  expect(JSON.parse(String(writes()[1][1]?.body)).enabled).toBe(false);
});

it('removes a channel only after confirmation',async()=>{
  items=[channel];await show();
  await click('Remove');
  expect(writes()).toHaveLength(0);
  const dialog=within(screen.getByRole('dialog',{name:'Remove Discord'}));
  replies=[{}];
  await click('Remove',dialog);
  expect(writes()[0][1]?.method).toBe('DELETE');
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(form().getByText('Not connected')).toBeTruthy();
});

it('keeps the entered values when saving fails',async()=>{
  await show();
  fireEvent.change(field(),{target:{value:url}});
  replies=[{status:503,body:{code:'unavailable',message:'Service unavailable'}}];
  await click('Save changes');
  expect(form().getByRole('alert').textContent).toContain('Service unavailable');
  expect(field().value).toBe(url);
  fireEvent.change(field(),{target:{value:''}});await settle();
  expect(form().queryByRole('alert')).toBeNull();
  expect(JSON.stringify(client.getMutationCache().getAll().map(item=>item.state))).not.toContain(url);
});

it('marks Remove as destructive',async()=>{
  items=[channel];await show();
  expect(form().getByRole('button',{name:'Remove'}).dataset.tone).toBe('danger');
});
