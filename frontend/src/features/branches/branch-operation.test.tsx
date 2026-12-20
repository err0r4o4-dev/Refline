// @vitest-environment jsdom
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,expect,it } from 'vitest';
import { BranchOperationCard,switchCommand,type BranchOperation } from './branch-operation';

afterEach(cleanup);
const branch:BranchOperation={id:'branch',workspace_id:'space',task_id:'task',repository_id:'repo',base_branch:'main',base_sha:'sha',branch_name:'fix/024-login',status:'created',remote_sha:'sha',html_url:'https://github.com/acme/api/tree/fix/024-login',error_code:null,created_by:'user',created_at:'2026-12-20T00:00:00Z',updated_at:'2026-12-20T00:00:00Z'};

it('shows repository context and checkout guidance for a confirmed creation',()=>{
  render(<BranchOperationCard branch={branch}/>);
  expect(screen.getByText('acme/api · Base main')).toBeTruthy();
  expect(screen.getByRole('link',{name:'Open on GitHub'})).toBeTruthy();
  expect(switchCommand(branch)).toBe('git fetch origin\ngit switch --track origin/fix/024-login');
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
