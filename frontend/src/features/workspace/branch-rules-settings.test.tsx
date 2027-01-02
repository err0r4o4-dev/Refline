// @vitest-environment jsdom
import { QueryClient,QueryClientProvider } from '@tanstack/react-query';
import { act,cleanup,fireEvent,render,screen,waitFor,within } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import { toast,Toaster } from '@/components/toast';
import type { components } from '@/lib/api-types';
import type { Profile } from '../auth/api';
import type { BranchRules } from '../branches/branch-rules';
import { BranchRulesSettings } from './branch-rules-settings';

type Update=components['schemas']['BranchRulesUpdate'];
type Right=BranchRules['default']['base'];
type Person=Right['people'][number];
const person=(id:string,role:Person['role']):Person=>({id,username:id,avatar_url:null,role});
const people=[person('olivia','owner'),person('alice','member'),person('bob','member'),person('vera','viewer')];
const right=(role:Right['role']='member',...named:Person[]):Right=>({role,people:named,allowed:true});
const rights=()=>({base:right(),merge:right(),delete:right()});
let rules:BranchRules,replies:{status?:number;body:unknown}[],client:QueryClient,repositories:unknown[];
const fetcher=vi.fn<typeof fetch>();
const page=(items:unknown[])=>Response.json({items,next_cursor:null});
const repository={id:'repo',workspace_id:'space',owner_name:'acme',repo_name:'api',default_branch:'main',state:'active',html_url:'https://github.com/acme/api'};

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
beforeEach(()=>{
  vi.clearAllMocks();replies=[];repositories=[repository];
  rules={version:3,editable:true,default:rights(),branches:[{name:'main',github:'none',...rights(),delete:right('none')}]};
  fetcher.mockImplementation(async(input,options)=>{
    const path=String(input).replace('/api/v1/','');
    if(options?.method==='PUT'){
      const reply=replies.shift();
      if(!reply)throw new Error('unexpected request');
      return Response.json(reply.body,{status:reply.status??200});
    }
    if(path==='workspaces/space/repositories')return page(repositories);
    if(/^repositories\/(repo|other)\/branch-rules\?github=true$/.test(path))return Response.json(rules);
    if(path==='workspaces/space/members')return page(people.map(({role,...user})=>({workspace_id:'space',user,role,joined_at:'2026-12-01T00:00:00Z'})));
    if(path.endsWith('/remote-branches'))return page(['main','develop','release/2'].map(name=>({name,sha:'a'.repeat(40),protected:false,author:null})));
    throw new Error(`unexpected request ${path}`);
  });
  vi.stubGlobal('fetch',fetcher);
});
afterEach(()=>{act(()=>toast.clear());cleanup();vi.unstubAllGlobals();});

const tick=()=>act(async()=>{await new Promise(resolve=>setTimeout(resolve,5));});
async function settle() {await tick();await waitFor(()=>expect(client.isFetching()+client.isMutating()).toBe(0));await tick();}
async function show() {
  client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  render(<QueryClientProvider client={client}><BranchRulesSettings workspaceId="space" role={rules.editable?'owner':'member'} profile={{user:{id:'olivia'},csrf_token:'csrf'} as Profile} onProfile={vi.fn()}/><Toaster/></QueryClientProvider>);
  await settle();
}
const button=(name:string|RegExp)=>screen.getByRole<HTMLButtonElement>('button',{name});
const click=async(name:string|RegExp)=>{fireEvent.click(button(name));await settle();};
const row=(name:string)=>within(screen.getByRole('rowheader',{name:new RegExp(`^${name}`)}).closest('tr')!);
const puts=()=>fetcher.mock.calls.filter(([,options])=>options?.method==='PUT');
const sent=(index=0)=>JSON.parse(String(puts()[index][1]?.body)) as Update;
const plain={role:'member',people:[]};
async function restrictMerge() {
  await click('Merge into, main: Owner, Admin and Member');
  fireEvent.click(screen.getByRole('radio',{name:/^Owner and Admin/}));
  fireEvent.click(screen.getByRole('checkbox',{name:'alice'}));
  await click('Apply');
}

it('shows a Member the rules and people without controls',async()=>{
  rules={...rules,editable:false,branches:[{...rules.branches[0],merge:right('admin',people[1],people[2])}]};
  await show();
  expect(row('main').getByText('Owner and Admin, alice, bob')).toBeTruthy();
  expect(row('main').getByText('no one')).toBeTruthy();
  expect(row('Other branches').getAllByText('Owner, Admin and Member')).toHaveLength(3);
  expect(screen.queryAllByRole('button')).toEqual([]);
  expect(screen.queryAllByRole('combobox')).toEqual([]);
  expect(screen.getByText('Only the owner can change these rules.')).toBeTruthy();
});

it('saves the full set with the loaded version only after a change',async()=>{
  await show();
  expect(button('Save changes').disabled).toBe(true);
  await restrictMerge();
  expect(puts()).toHaveLength(0);
  expect(button('Merge into, main: Owner and Admin, alice').textContent).toContain('+1');
  replies=[{body:{...rules,version:4,branches:[{...rules.branches[0],github:null,merge:right('admin',people[1])}]}}];
  rules={...rules,version:4,branches:[{...rules.branches[0],merge:right('admin',people[1])}]};
  await click('Save changes');
  expect(new Headers(puts()[0][1]?.headers).get('X-CSRF-Token')).toBe('csrf');
  expect(sent()).toEqual({version:3,default:{base:plain,merge:plain,delete:plain},branches:[{name:'main',base:plain,merge:{role:'admin',people:['alice']},delete:{role:'none',people:[]}}]});
  expect(document.querySelector('.toast')?.textContent).toContain('Branch rules saved');
  expect(button('Save changes').disabled).toBe(true);
  expect(button('Merge into, main: Owner and Admin, alice')).toBeTruthy();
});

it('returns to the saved rules, by hand or with discard',async()=>{
  await show();
  await restrictMerge();
  await click('Discard changes');
  expect(button('Merge into, main: Owner, Admin and Member')).toBeTruthy();
  await restrictMerge();
  await click('Merge into, main: Owner and Admin, alice');
  fireEvent.click(screen.getByRole('radio',{name:/^Owner, Admin and Member/}));
  fireEvent.click(screen.getByRole('checkbox',{name:'alice'}));
  await click('Apply');
  expect(button('Save changes').disabled).toBe(true);
});

it('does not change anything when the dialog is cancelled',async()=>{
  await show();
  await click('Merge into, main: Owner, Admin and Member');
  fireEvent.click(screen.getByRole('radio',{name:/^Owner and Admin/}));
  await click('Cancel');
  expect(button('Merge into, main: Owner, Admin and Member')).toBeTruthy();
});

it('does not offer a Viewer, but keeps a named one with the reason why the right has no effect',async()=>{
  await show();
  await click('Merge into, main: Owner, Admin and Member');
  expect(screen.getAllByRole('checkbox').map(item=>item.getAttribute('aria-labelledby')&&document.getElementById(item.getAttribute('aria-labelledby')!)?.textContent)).toEqual(['alice','bob','olivia']);
  await click('Cancel');cleanup();
  rules={...rules,branches:[{...rules.branches[0],merge:right('none',people[3])}]};
  await show();
  await click('Merge into, main: no one');
  expect(screen.getByRole<HTMLInputElement>('checkbox',{name:'vera'}).checked).toBe(true);
  expect(screen.getByText('Is a Viewer, so the right has no effect.')).toBeTruthy();
});

it('warns when no one would have the right, and limits the named people',async()=>{
  await show();
  await click('Delete, main: no one');
  expect(screen.getByText('No one can do this, not even the owner. The owner can still change the rules.')).toBeTruthy();
  fireEvent.click(screen.getByRole('checkbox',{name:'bob'}));
  expect(screen.queryByText(/^No one can do this/)).toBeNull();
  await click('Cancel');cleanup();
  rules={...rules,branches:[{...rules.branches[0],delete:right('none',...Array.from({length:20},(_,index)=>person(`user${index}`,'member')))}]};
  await show();
  fireEvent.click(screen.getByRole('button',{name:/^Delete, main: user0/}));await settle();
  expect(screen.getByRole<HTMLInputElement>('checkbox',{name:'bob'}).disabled).toBe(true);
  expect(screen.getByRole<HTMLInputElement>('checkbox',{name:'user0'}).disabled).toBe(false);
  expect(screen.getByText('You can name up to 20 people.')).toBeTruthy();
});

it('adds a branch with the rules of Other branches and removes one',async()=>{
  rules={...rules,default:{...rights(),merge:right('owner')}};
  await show();
  const select=screen.getByRole<HTMLSelectElement>('combobox',{name:'Add branch'});
  expect([...select.options].map(option=>option.value)).toEqual(['','develop','release/2']);
  fireEvent.change(select,{target:{value:'develop'}});
  await click('Add');
  expect(row('develop').getByText('Owner')).toBeTruthy();
  expect([...select.options].map(option=>option.value)).toEqual(['','release/2']);
  await click('Remove the rule for main');
  expect(screen.queryByRole('rowheader',{name:/^main/})).toBeNull();
  replies=[{body:rules}];
  await click('Save changes');
  expect(sent().branches).toEqual([{name:'develop',base:plain,merge:{role:'owner',people:[]},delete:plain}]);
});

it('keeps the changes after a version conflict until the current rules are loaded',async()=>{
  await show();
  await restrictMerge();
  replies=[{status:409,body:{code:'version_conflict',message:'The branch rules changed. Refresh and try again'}}];
  rules={...rules,version:9,default:{...rights(),base:right('owner')}};
  await click('Save changes');
  expect(screen.getByRole('alert').textContent).toContain('Someone else changed the rules.');
  expect(button('Merge into, main: Owner and Admin, alice')).toBeTruthy();
  expect(button('Save changes').disabled).toBe(true);
  await click('Load current rules');
  expect(screen.queryByRole('alert')).toBeNull();
  expect(button('Merge into, main: Owner, Admin and Member')).toBeTruthy();
  expect(button('Use as base, Other branches: Owner')).toBeTruthy();
  await restrictMerge();
  replies=[{body:rules}];
  await click('Save changes');
  expect(sent(1).version).toBe(9);
});

it('does not save a right over rules that changed while its dialog was open',async()=>{
  rules={...rules,branches:[{...rules.branches[0],merge:right('none',people[1],people[2])}]};
  await show();
  await click('Merge into, main: alice, bob');
  rules={...rules,version:4,branches:[{...rules.branches[0],merge:right('none',people[1])}]};
  await act(async()=>{await client.refetchQueries({queryKey:['branch-rules']});});await settle();
  fireEvent.click(screen.getByRole('checkbox',{name:'olivia'}));
  await click('Apply');
  replies=[{status:409,body:{code:'version_conflict',message:'The branch rules changed. Refresh and try again'}}];
  await click('Save changes');
  expect(sent().version).toBe(3);
  expect(screen.getByRole('alert').textContent).toContain('Someone else changed the rules.');
});

it('shows the current rules after a dialog that changed nothing',async()=>{
  await show();
  await click('Merge into, main: Owner, Admin and Member');
  rules={...rules,version:4,branches:[{...rules.branches[0],merge:right('owner')}]};
  await act(async()=>{await client.refetchQueries({queryKey:['branch-rules']});});await settle();
  await click('Apply');
  expect(button('Merge into, main: Owner')).toBeTruthy();
  expect(button('Save changes').disabled).toBe(true);
});

it('reads the state on GitHub again after a save only for a new branch',async()=>{
  const reads=()=>fetcher.mock.calls.filter(([path])=>String(path).includes('github=true')).length;
  await show();
  await restrictMerge();
  const main={...rules.branches[0],github:null,merge:right('admin',people[1])};
  replies=[{body:{...rules,version:4,branches:[main]}}];
  await click('Save changes');
  expect(reads()).toBe(1);
  expect(row('main').getByText('GitHub has no rule for this branch.')).toBeTruthy();
  fireEvent.change(screen.getByRole('combobox',{name:'Add branch'}),{target:{value:'develop'}});
  await click('Add');
  replies=[{body:{...rules,version:5,branches:[{name:'develop',github:null,...rights()},main]}}];
  rules={...rules,version:5,branches:[{name:'develop',github:'present',...rights()},{...main,github:'none'}]};
  await click('Save changes');
  expect(reads()).toBe(2);
  expect(row('develop').getByText(/^GitHub has a rule for this branch/)).toBeTruthy();
});

it('keeps the changes and explains another refusal',async()=>{
  await show();
  await restrictMerge();
  replies=[{status:409,body:{code:'branch_rule_person',message:'A named person is not a member of the workspace'}}];
  await click('Save changes');
  expect(screen.getByRole('alert').textContent).toBe('A named person is not a member of the workspace');
  expect(button('Save changes').disabled).toBe(false);
});

it.each([
  ['none','GitHub has no rule for this branch.'],['present','GitHub has a rule for this branch, but it may not limit direct changes.'],
  ['missing','Not on GitHub'],['unknown','The rules on GitHub could not be read.'],
] as const)('always explains the limits of the rules and shows the state %s on GitHub',async(github,text)=>{
  rules={...rules,branches:[{...rules.branches[0],github}]};
  await show();
  expect(screen.getByText('These rules apply in Refline. People with push access can still change branches on GitHub.')).toBeTruthy();
  expect(row('main').getByText(text)).toBeTruthy();
});

it('asks for the repository only when a workspace has several',async()=>{
  repositories=[repository,{...repository,id:'other',repo_name:'web'}];
  await show();
  const select=screen.getByRole<HTMLSelectElement>('combobox',{name:'Repository'});
  expect(screen.queryByRole('table')).toBeNull();
  fireEvent.change(select,{target:{value:'other'}});await settle();
  expect(screen.getByRole('table')).toBeTruthy();
  expect(fetcher.mock.calls.some(([path])=>String(path)==='/api/v1/repositories/other/branch-rules?github=true')).toBe(true);
});

it('offers a retry when the rules cannot be loaded',async()=>{
  const answer=fetcher.getMockImplementation()!;
  let failing=true;
  fetcher.mockImplementation(async(input,options)=>failing&&String(input).includes('/branch-rules')?Response.json({code:'service_unavailable',message:'Service unavailable'},{status:503}):answer(input,options));
  await show();
  expect(screen.queryByRole('table')).toBeNull();
  failing=false;
  await click('Retry');
  expect(screen.getByRole('table')).toBeTruthy();
});
