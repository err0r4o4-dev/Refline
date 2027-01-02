// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,expect,it,vi } from 'vitest';
import { BranchOperationCard,switchCommand,type BranchOperation } from './branch-operation';

afterEach(cleanup);
const branch:BranchOperation={id:'branch',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:'sha',branch_name:'fix/024-login',status:'created',remote_sha:'sha',has_commits:true,has_new_commits:false,merged_at:null,html_url:'https://github.com/acme/api/tree/fix/024-login',error_code:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z',pull_request:null,deleted_at:null,restorable_sha:null,task_archived:false};

it('shows repository context and checkout guidance for a confirmed creation',()=>{
  render(<BranchOperationCard branch={branch}/>);
  expect(screen.getByText('acme/api · Base main')).toBeTruthy();
  expect(screen.getByRole('link',{name:'Open on GitHub'})).toBeTruthy();
  expect(switchCommand(branch)).toBe('git fetch origin\ngit switch fix/024-login');
});

it('shows who created the branch',()=>{
  render(<BranchOperationCard branch={branch} creator="alice"/>);
  expect(screen.getByText('acme/api · Base main · Created by alice')).toBeTruthy();
});

it('provides no checkout command for pending, failed, conflicting or unknown operations or unsafe names',()=>{
  for(const status of ['pending','failed','conflict','unknown'] as const)expect(switchCommand({...branch,status})).toBeNull();
  expect(switchCommand({...branch,branch_name:'fix/024-$(touch x)'})).toBeNull();
  expect(switchCommand({...branch,remote_sha:null})).toBeNull();
  render(<BranchOperationCard branch={{...branch,html_url:'javascript:alert(1)'}}/>);
  expect(screen.queryByRole('link',{name:'Open on GitHub'})).toBeNull();
});

it('links the pull request and opens the merge dialog until the branch is merged',()=>{
  const pull={number:7,state:'open' as const,head_sha:'sha',html_url:'https://github.com/acme/api/pull/7',merged_at:null,merged_by:null};
  const onMerge=vi.fn();
  const {rerender}=render(<BranchOperationCard branch={{...branch,pull_request:pull}} canWrite onMerge={onMerge}/>);
  expect(screen.getByRole('link',{name:'#7 Open'}).getAttribute('href')).toBe('https://github.com/acme/api/pull/7');
  fireEvent.click(screen.getByRole('button',{name:'Merge'}));
  expect(onMerge).toHaveBeenCalledOnce();
  rerender(<BranchOperationCard branch={{...branch,pull_request:pull}} onMerge={onMerge}/>);
  expect(screen.getByRole('button',{name:'View changes'})).toBeTruthy();
  rerender(<BranchOperationCard branch={{...branch,pull_request:{...pull,state:'merged',html_url:'javascript:alert(1)'}}} canWrite onMerge={onMerge}/>);
  expect(screen.getByText('#7 Merged')).toBeTruthy();
  expect(screen.queryByRole('link',{name:'#7 Merged'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Merge'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Copy switch command'})).toBeNull();
  expect(screen.queryByText(/git switch/)).toBeNull();
  expect(screen.getByRole('link',{name:'Open on GitHub'})).toBeTruthy();
  rerender(<BranchOperationCard branch={{...branch,has_new_commits:true,pull_request:{...pull,state:'merged'}}} canWrite onMerge={onMerge}/>);
  expect(screen.getByRole('button',{name:'Copy switch command'})).toBeTruthy();
  expect(screen.getByText(/git switch/)).toBeTruthy();
  rerender(<BranchOperationCard branch={{...branch,status:'failed'}} canWrite onMerge={onMerge}/>);
  expect(screen.queryByRole('button',{name:'Merge'})).toBeNull();
});

it('offers deletion to writers unless a pull request is open and marks a deleted branch',()=>{
  const pull={number:7,state:'merged' as const,head_sha:'sha',html_url:'https://github.com/acme/api/pull/7',merged_at:null,merged_by:null};
  const onDelete=vi.fn(),merged={...branch,pull_request:pull};
  const {rerender}=render(<BranchOperationCard branch={merged} canWrite onDelete={onDelete}/>);
  fireEvent.click(screen.getByRole('button',{name:'Delete branch'}));
  expect(onDelete).toHaveBeenCalledOnce();
  for(const allowed of [branch,{...branch,pull_request:{...pull,state:'closed' as const}}]){
    rerender(<BranchOperationCard branch={allowed} canWrite onDelete={onDelete}/>);
    expect(screen.getByRole('button',{name:'Delete branch'})).toBeTruthy();
  }
  for(const props of [{branch:merged},{branch},{branch:{...branch,pull_request:{...pull,state:'open' as const}},canWrite:true},...(['pending','failed','conflict','unknown'] as const).map(status=>({branch:{...branch,status},canWrite:true}))]){
    rerender(<BranchOperationCard {...props} onDelete={onDelete}/>);
    expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
  }
  rerender(<BranchOperationCard branch={{...merged,deleted_at:'2026-12-22T00:00:00Z'}} canWrite onDelete={onDelete}/>);
  expect(screen.getByText('Deleted')).toBeTruthy();
  expect(screen.queryByText('Created')).toBeNull();
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
  expect(screen.queryByRole('link',{name:'Open on GitHub'})).toBeNull();
});

it('marks a protected branch and explains why it cannot be deleted here',()=>{
  const onDelete=vi.fn();
  const {rerender}=render(<BranchOperationCard branch={branch} canWrite isProtected onDelete={onDelete}/>);
  const button=screen.getByRole<HTMLButtonElement>('button',{name:'Delete branch'});
  expect(screen.getByText('Protected')).toBeTruthy();
  expect(button.disabled).toBe(true);
  expect(document.getElementById(button.getAttribute('aria-describedby')!)?.textContent).toContain('protected on GitHub');
  fireEvent.click(button);
  expect(onDelete).not.toHaveBeenCalled();
  // Without a deletion there is nothing to explain.
  rerender(<BranchOperationCard branch={branch} isProtected onDelete={onDelete}/>);
  expect(screen.getByText('Protected')).toBeTruthy();
  expect(screen.queryByText(/protected on GitHub/)).toBeNull();
  rerender(<BranchOperationCard branch={{...branch,deleted_at:'2026-12-22T00:00:00Z'}} canWrite isProtected onDelete={onDelete}/>);
  expect(screen.queryByText('Protected')).toBeNull();
});

it('offers no deletion while the task is archived',()=>{
  render(<BranchOperationCard branch={{...branch,task_archived:true}} canWrite onDelete={vi.fn()}/>);
  expect(screen.queryByRole('button',{name:'Delete branch'})).toBeNull();
});

it('offers to restore a deleted branch only at a known commit and to people who can write',()=>{
  const onRestore=vi.fn(),name={name:'Restore branch'},unknown=/last commit of this branch is unknown/;
  const gone={...branch,deleted_at:'2026-12-22T00:00:00Z',restorable_sha:'1'.repeat(40)};
  const {rerender}=render(<BranchOperationCard branch={gone} canWrite onRestore={onRestore}/>);
  fireEvent.click(screen.getByRole('button',name));
  expect(onRestore).toHaveBeenCalledOnce();
  expect(screen.queryByText(unknown)).toBeNull();
  rerender(<BranchOperationCard branch={{...gone,restorable_sha:null}} canWrite onRestore={onRestore}/>);
  expect(screen.queryByRole('button',name)).toBeNull();
  expect(screen.getByText(unknown)).toBeTruthy();
  for(const card of [<BranchOperationCard key="viewer" branch={gone} onRestore={onRestore}/>,<BranchOperationCard key="unknown" branch={{...gone,restorable_sha:null}} onRestore={onRestore}/>,<BranchOperationCard key="archived" branch={{...gone,task_archived:true}} canWrite onRestore={onRestore}/>,<BranchOperationCard key="present" branch={branch} canWrite onRestore={onRestore}/>]){
    rerender(card);
    expect(screen.queryByRole('button',name)).toBeNull();
    expect(screen.queryByText(unknown)).toBeNull();
  }
});

it('shows failures and the delete action in the danger tone',()=>{
  const pull={number:7,state:'merged' as const,head_sha:'sha',html_url:'https://github.com/acme/api/pull/7',merged_at:null,merged_by:null};
  const {rerender}=render(<BranchOperationCard branch={{...branch,pull_request:pull}} canWrite onDelete={vi.fn()}/>);
  expect(screen.getByRole('button',{name:'Delete branch'}).dataset.tone).toBe('danger');
  for(const [status,label] of [['failed','Failed'],['conflict','Name conflict']] as const){
    rerender(<BranchOperationCard branch={{...branch,status}}/>);
    expect(screen.getByText(label).dataset.tone).toBe('danger');
  }
});
