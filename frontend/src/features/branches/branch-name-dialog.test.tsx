// @vitest-environment jsdom
import { act,cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeAll,beforeEach,expect,it,vi } from 'vitest';
import { BranchNameDialog,type Suggestion } from './branch-name-dialog';
import { APIError,type Repository } from '../auth/api';
import type { Task } from '../tasks/task-model';
import { usePages } from '@/lib/use-pages';
import { useBranchNameStart } from './use-branch-name-start';
import { useBranchRules,type BranchRules } from './branch-rules';
import type { components } from '@/lib/api-types';

vi.mock('@/lib/use-pages',()=>({usePages:vi.fn()}));
vi.mock('./use-branch-name-start',()=>({useBranchNameStart:vi.fn()}));
vi.mock('./branch-rules',async original=>({...await original<typeof import('./branch-rules')>(),useBranchRules:vi.fn()}));

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
afterEach(cleanup);
const task={id:'task',display_id:'REF-024',task_number:24,repository_id:'repo'} as Task;
const repo={id:'repo',state:'active',owner_name:'acme',repo_name:'api',default_branch:'main'} as Repository;
const options={items:[repo],isPending:false,error:null,refetch:vi.fn(),hasNextPage:false,isFetchingNextPage:false,fetchNextPage:vi.fn()};
const remoteOptions={...options,items:[{name:'main',sha:'abc',protected:true},{name:'develop',sha:'def',protected:false}]};
const answer=(data?:BranchRules)=>vi.mocked(useBranchRules).mockReturnValue({data,refetch:vi.fn()} as unknown as ReturnType<typeof useBranchRules>);
beforeEach(()=>{answer();vi.mocked(useBranchNameStart).mockReturnValue(undefined);vi.mocked(usePages).mockReturnValue(remoteOptions as unknown as ReturnType<typeof usePages>);});

it('allows manual input when the provider fails and accepts any git-safe name, not only the workspace template',()=>{
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={new Error('AI unavailable')} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(false);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'my-own-name'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(false);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'Bad Name'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(true);
});

it('prefills the task type prefix and generates for it',async()=>{
  const onGenerate=vi.fn();
  render(<BranchNameDialog task={{...task,task_type:'refactor'} as Task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={onGenerate} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  expect(screen.getByLabelText<HTMLInputElement>('Branch name').value).toBe('refactor/');
  expect(screen.getByLabelText('Branch name').getAttribute('aria-invalid')).toBe('false');
  expect(screen.queryByLabelText('Branch type')).toBeNull();
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Generate name'}));});
  expect(onGenerate).toHaveBeenLastCalledWith({repository_id:'repo',base_branch:'main',type:'refactor'});
});

it('fills in the task ID when it arrives, but keeps a name that was typed before',()=>{
  const dialog=(key:string)=><BranchNameDialog key={key} task={{...task,task_type:'feature'} as Task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={vi.fn()} onRefresh={vi.fn()}/>;
  const {rerender}=render(dialog('first'));
  const input=()=>screen.getByLabelText<HTMLInputElement>('Branch name');
  expect(input().value).toBe('feature/');
  vi.mocked(useBranchNameStart).mockReturnValue('feature/REF-024.2-');
  rerender(dialog('first'));
  expect(input().value).toBe('feature/REF-024.2-');
  expect(input().getAttribute('aria-invalid')).toBe('false');
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(true);
  fireEvent.change(input(),{target:{value:'feature/REF-024.2-Login'}});
  expect(input().value).toBe('feature/REF-024.2-login');
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(false);
  vi.mocked(useBranchNameStart).mockReturnValue(undefined);
  rerender(dialog('second'));
  fireEvent.change(input(),{target:{value:'feature/mine'}});
  vi.mocked(useBranchNameStart).mockReturnValue('feature/REF-024.2-');
  rerender(dialog('second'));
  expect(input().value).toBe('feature/mine');
});

it('generates using the selected existing base branch',()=>{
  const onGenerate=vi.fn();
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={onGenerate} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Base branch'),{target:{value:'develop'}});
  fireEvent.click(screen.getByRole('button',{name:'Generate name'}));
  expect(onGenerate).toHaveBeenCalledExactlyOnceWith({repository_id:'repo',base_branch:'develop'});
});

it('names the only repository as text and offers a choice only when there are several',()=>{
  const dialog=(items:Repository[])=><BranchNameDialog task={task} repositories={{...options,items}} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={vi.fn()} onRefresh={vi.fn()}/>;
  const {rerender}=render(dialog([repo]));
  expect(screen.queryByLabelText('Repository')).toBeNull();
  expect(screen.getByText('Repository: acme/api')).toBeTruthy();
  rerender(dialog([repo,{...repo,id:'other',repo_name:'web'}]));
  expect(screen.getByLabelText<HTMLSelectElement>('Repository').value).toBe('repo');
  expect(screen.queryByText('Repository: acme/api')).toBeNull();
});

it('resets the selected base when the repository changes',()=>{
  const other={...repo,id:'other',repo_name:'web',default_branch:'release'};
  vi.mocked(usePages).mockImplementation(key=>(key[2]==='other'?{...remoteOptions,items:[{name:'release',sha:'ghi',protected:false}]}:remoteOptions) as unknown as ReturnType<typeof usePages>);
  const onGenerate=vi.fn();
  render(<BranchNameDialog task={task} repositories={{...options,items:[repo,other]}} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={onGenerate} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Base branch'),{target:{value:'develop'}});
  fireEvent.change(screen.getByLabelText('Repository'),{target:{value:'other'}});
  expect(screen.getByLabelText<HTMLSelectElement>('Base branch').value).toBe('release');
  fireEvent.click(screen.getByRole('button',{name:'Generate name'}));
  expect(onGenerate).toHaveBeenCalledExactlyOnceWith({repository_id:'other',base_branch:'release'});
});

it('blocks generation while branches are unavailable and offers recovery',()=>{
  const refetch=vi.fn();
  vi.mocked(usePages).mockReturnValue({...remoteOptions,items:[],error:new Error('Branches unavailable'),refetch} as unknown as ReturnType<typeof usePages>);
  const onGenerate=vi.fn();
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={onGenerate} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Generate name'}).disabled).toBe(true);
  fireEvent.click(screen.getByRole('button',{name:'Retry'}));
  expect(refetch).toHaveBeenCalledOnce();
  expect(onGenerate).not.toHaveBeenCalled();
});

it('waits for a loaded base branch and supports short pages and empty repositories',()=>{
  const fetchNextPage=vi.fn();
  vi.mocked(usePages).mockReturnValue({...remoteOptions,items:[],isPending:true} as unknown as ReturnType<typeof usePages>);
  const props={task,repositories:options,userId:'user',busy:false,error:null,onDismiss:vi.fn(),onGenerate:vi.fn(),onCreate:vi.fn(),onRefresh:vi.fn()};
  const view=render(<BranchNameDialog {...props}/>);
  expect(screen.getByText('Loading base branches…')).toBeTruthy();
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Generate name'}).disabled).toBe(true);
  vi.mocked(usePages).mockReturnValue({...remoteOptions,items:[],hasNextPage:true,fetchNextPage} as unknown as ReturnType<typeof usePages>);
  view.rerender(<BranchNameDialog {...props}/>);
  fireEvent.click(screen.getByRole('button',{name:'Load more'}));
  expect(fetchNextPage).toHaveBeenCalledOnce();
  vi.mocked(usePages).mockReturnValue({...remoteOptions,items:[]} as unknown as ReturnType<typeof usePages>);
  view.rerender(<BranchNameDialog {...props}/>);
  expect(screen.getByText('No base branches found.')).toBeTruthy();
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Generate name'}).disabled).toBe(true);
});

it('creates directly and keeps the same key after a failed request',async()=>{
  const operation={id:'operation',status:'unknown',repository_id:'repo',branch_name:'fix/024-login',base_branch:'main',html_url:null} as components['schemas']['Branch'];
  const onCreate=vi.fn().mockRejectedValueOnce(new Error('Connection lost')).mockResolvedValueOnce(operation);
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={onCreate} onRefresh={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  fireEvent.click(screen.getByRole('button',{name:'Create branch'}));
  await screen.findByText('Connection lost');
  fireEvent.click(screen.getByRole('button',{name:'Retry the same request'}));
  await screen.findByText('Outcome unknown');
  expect(onCreate).toHaveBeenCalledTimes(2);
  expect(onCreate.mock.calls[0]).toEqual(onCreate.mock.calls[1]);
  expect(onCreate.mock.calls[0][0]).toEqual({repository_id:'repo',base_branch:'main',branch_name:'fix/024-login'});
  expect(screen.queryByRole('button',{name:'Copy switch command'})).toBeNull();
});

it('lowercases typed names and keeps the caret in place',()=>{
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  const input=screen.getByLabelText<HTMLInputElement>('Branch name');
  fireEvent.change(input,{target:{value:'fix/Login-page',selectionStart:5,selectionEnd:5}});
  expect(input.value).toBe('fix/login-page');
  expect(input.selectionStart).toBe(5);
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(false);
});

const reserved=()=>Promise.reject(new APIError(409,'This branch name already has a recorded operation','branch_reserved'));
const conflicting=()=>Promise.resolve({id:'operation',status:'conflict',repository_id:'repo',branch_name:'fix/login',base_branch:'main',html_url:null} as components['schemas']['Branch']);
it.each([['used before in Refline',reserved,/already been used in Refline/],['present on GitHub',conflicting,/already exists on GitHub/]])('returns to the name field when the name is %s',async(_,outcome,text)=>{
  const onCreate=vi.fn(outcome);
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={onCreate} onRefresh={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/login'}});
  fireEvent.click(screen.getByRole('button',{name:'Create branch'}));
  const alert=await screen.findByText(text);
  const input=screen.getByLabelText<HTMLInputElement>('Branch name');
  expect(input.value).toBe('fix/login');
  expect(input.getAttribute('aria-invalid')).toBe('true');
  expect(input.getAttribute('aria-describedby')).toBe(alert.id);
  expect(document.activeElement).toBe(input);
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(true);
  fireEvent.change(input,{target:{value:'fix/login-2'}});
  expect(screen.queryByText(text)).toBeNull();
  fireEvent.click(screen.getByRole('button',{name:'Create branch'}));
  await screen.findByText(text);
  expect(onCreate.mock.calls).toHaveLength(2);
  const keys=(onCreate.mock.calls as unknown as [unknown,string][]).map(call=>call[1]);
  expect(keys[0]).not.toBe(keys[1]);
});

it('asks before a typed or generated name is discarded, but not for the prefilled one',async()=>{
  const onDismiss=vi.fn();
  render(<BranchNameDialog task={{...task,task_type:'fix'} as Task} repositories={options} userId="user" busy={false} error={null} onDismiss={onDismiss} onGenerate={async()=>({id:'s',repository_id:'repo',base_branch:'main',branch_name:'fix/024-login'}) as never} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  const name=screen.getByLabelText<HTMLInputElement>('Branch name');
  fireEvent.click(screen.getByRole('button',{name:'Cancel'}));
  expect(onDismiss).toHaveBeenCalledOnce();
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Generate name'}));});
  fireEvent.keyDown(name,{key:'Escape'});
  expect(onDismiss).toHaveBeenCalledOnce();
  fireEvent.click(screen.getByRole('button',{name:'Continue editing'}));
  expect(name.value).toBe('fix/024-login');
  fireEvent.click(screen.getByRole('button',{name:'Close dialog'}));
  fireEvent.click(screen.getByRole('button',{name:'Discard changes'}));
  expect(onDismiss).toHaveBeenCalledTimes(2);
});

const art=()=>document.querySelector('.branch-art-form')?.getAttribute('data-state');
const operationOf=(status:components['schemas']['Branch']['status'])=>({id:'operation',status,repository_id:'repo',branch_name:'fix/024-login',base_branch:'main',html_url:null}) as components['schemas']['Branch'];

it('draws a branch from main only after GitHub has confirmed it',async()=>{
  let answer:(value:components['schemas']['Branch'])=>void=()=>{};
  const onCreate=vi.fn(()=>new Promise<components['schemas']['Branch']>(resolve=>{answer=resolve;})),onRefresh=vi.fn(async()=>operationOf('created'));
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={onCreate} onRefresh={onRefresh}/>);
  const name=screen.getByLabelText('Branch name');
  expect(art()).toBe('empty');
  fireEvent.change(name,{target:{value:'Bad Name'}});
  expect(art()).toBe('empty');
  fireEvent.change(name,{target:{value:'fix/024-login'}});
  expect(art()).toBe('planned');
  fireEvent.click(screen.getByRole('button',{name:'Create branch'}));
  expect(art()).toBe('planned');
  await act(async()=>answer(operationOf('unknown')));
  expect(art()).toBe('unconfirmed');
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Check status'}));});
  expect(art()).toBe('created');
});

it.each([['pending','unconfirmed'],['failed','empty']] as const)('draws no branch for a creation that is %s',async(status,state)=>{
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={async()=>operationOf(status)} onRefresh={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Create branch'}));});
  expect(art()).toBe(state);
});

it.each([['a lost answer',new Error('Connection lost'),'unconfirmed'],['a refusal',new APIError(403,'Forbidden','forbidden'),'planned']] as const)('says what is known about main after %s',async(_,error,state)=>{
  render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={()=>Promise.reject(error)} onRefresh={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Create branch'}));});
  expect(art()).toBe(state);
});

it('warns about branches of the task that are not merged and still allows another one',()=>{
  const branch=(id:string,extra:object={})=>({id,task_id:'task',repository_id:'repo',branch_name:`fix/${id}`,status:'created',deleted_at:null,pull_request:null,created_at:'2026-12-28T00:00:00Z',...extra});
  const merged=branch('merged',{pull_request:{state:'merged'}}),deleted=branch('deleted',{deleted_at:'2026-12-28T01:00:00Z'}),failed=branch('failed',{status:'failed'});
  let own:object[]=[merged,deleted,failed];
  vi.mocked(usePages).mockImplementation(key=>(key[0]==='branch-operations'?{...remoteOptions,items:own}:remoteOptions) as unknown as ReturnType<typeof usePages>);
  const props={task:{...task,workspace_id:'workspace'} as Task,repositories:options,userId:'user',busy:false,error:null,onDismiss:vi.fn(),onGenerate:vi.fn(),onCreate:vi.fn(),onRefresh:vi.fn()};
  const view=render(<BranchNameDialog {...props}/>);
  // The task details use the same key, so the dialog sends no request of its own.
  expect(usePages).toHaveBeenCalledWith(['branch-operations','user','workspace','task'],'tasks/task/branches');
  expect(screen.queryByRole('note')).toBeNull();
  own=[merged,branch('open')];
  view.rerender(<BranchNameDialog {...props}/>);
  expect(screen.getByRole('note').textContent).toContain('This task already has an unmerged branch');
  expect(screen.getByRole('note').textContent).toContain('fix/open');
  expect(screen.getByRole('note').textContent).not.toContain('fix/merged');
  own=[branch('open'),branch('second',{pull_request:{state:'open'}})];
  view.rerender(<BranchNameDialog {...props}/>);
  expect(screen.getByRole('note').textContent).toContain('This task already has 2 unmerged branches');
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/third'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(false);
});

it('sends valid draft, cleared suggestions, and rejected names in exclude_names when regenerating',async()=>{
  const onGenerate=vi.fn()
    .mockResolvedValueOnce({id:'s1',repository_id:'repo',base_branch:'main',branch_name:'fix/024-login'} as Suggestion)
    .mockResolvedValueOnce({id:'s2',repository_id:'repo',base_branch:'main',branch_name:'fix/024-auth-flow'} as Suggestion);
  const onCreate=vi.fn(reserved);
  render(<BranchNameDialog task={{...task,task_type:'fix'} as Task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={onGenerate} onCreate={onCreate} onRefresh={vi.fn()}/>);
  const input=screen.getByLabelText<HTMLInputElement>('Branch name');
  // Invalid draft is ignored; only valid names are excluded.
  fireEvent.change(input,{target:{value:'Bad Draft'}});
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Generate name'}));});
  expect(onGenerate).toHaveBeenNthCalledWith(1,{repository_id:'repo',base_branch:'main',type:'fix'});
  expect(input.value).toBe('fix/024-login');
  // Clearing the generated name still excludes it on the next generation.
  fireEvent.change(input,{target:{value:''}});
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Generate name'}));});
  expect(onGenerate).toHaveBeenNthCalledWith(2,{repository_id:'repo',base_branch:'main',type:'fix',exclude_names:['fix/024-login']});
  expect(input.value).toBe('fix/024-auth-flow');
  // A rejected creation name and a newly typed manual draft are both excluded.
  fireEvent.click(screen.getByRole('button',{name:'Create branch'}));
  await screen.findByText(/already been used in Refline/);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-manual'}});
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Generate name'}));});
  expect(onGenerate).toHaveBeenNthCalledWith(3,{repository_id:'repo',base_branch:'main',type:'fix',exclude_names:['fix/024-login','fix/024-auth-flow','fix/024-manual']});
});

const right=(allowed:boolean)=>({role:'owner' as const,people:[],allowed});
const rights=(allowed:boolean)=>({base:right(allowed),merge:right(true),delete:right(true)});
const onlyOther:BranchRules={version:1,editable:false,default:rights(true),branches:[{name:'main',github:null,...rights(false)}]};
const ruled=(onCreate=vi.fn())=>render(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={onCreate} onRefresh={vi.fn()}/>);

it('does not preselect or offer a base branch that a rule forbids, and says who can use it',async()=>{
  answer(onlyOther);
  const onCreate=vi.fn(async()=>{throw new Error('offline');});
  ruled(onCreate);
  const base=screen.getByLabelText<HTMLSelectElement>('Base branch');
  expect(base.value).toBe('');
  expect([...base.options].map(option=>[option.value,option.disabled])).toEqual([['',false],['main',true],['develop',false]]);
  const reason='You cannot create a branch from main. Allowed: Owner.';
  expect(screen.getByText(reason)).toBeTruthy();
  expect(base.getAttribute('aria-describedby')?.split(' ').map(id=>document.getElementById(id)?.textContent)).toContain(reason);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(true);
  fireEvent.change(base,{target:{value:'develop'}});
  expect(screen.queryByText(reason)).toBeNull();
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Create branch'}));});
  expect(onCreate).toHaveBeenCalledWith({repository_id:'repo',base_branch:'develop',branch_name:'fix/024-login'},expect.any(String));
});

it('stops a base branch that a rule forbids after it was chosen',()=>{
  const {rerender}=ruled();
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(false);
  answer(onlyOther);
  rerender(<BranchNameDialog task={task} repositories={options} userId="user" busy={false} error={null} onDismiss={vi.fn()} onGenerate={vi.fn()} onCreate={vi.fn()} onRefresh={vi.fn()}/>);
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Create branch'}).disabled).toBe(true);
});

it('explains a branch that a rule refused after the dialog was opened',async()=>{
  ruled(vi.fn(async()=>{throw new APIError(403,'A branch rule does not allow this','branch_rule_denied');}));
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  await act(async()=>{fireEvent.click(screen.getByRole('button',{name:'Create branch'}));});
  expect(screen.getByRole('alert').textContent).toContain('A branch rule does not allow this');
});
