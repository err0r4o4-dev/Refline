// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeAll,expect,it,vi } from 'vitest';
import { BranchNameDialog } from './branch-name-dialog';
import type { Repository } from '../auth/api';
import type { Task } from '../tasks/task-model';

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
afterEach(cleanup);
const task={id:'task',display_id:'REF-024',task_number:24,repository_id:'repo'} as Task;
const repo={id:'repo',state:'active',owner_name:'acme',repo_name:'api',default_branch:'main'} as Repository;
const options={items:[repo],isPending:false,error:null,refetch:vi.fn(),hasNextPage:false,isFetchingNextPage:false,fetchNextPage:vi.fn()};

it('allows manual input when the provider fails and validates the workspace convention',()=>{
  render(<BranchNameDialog task={task} template="{type}/{task_number}-{slug}" repositories={options} busy={false} error={new Error('AI unavailable')} onDismiss={vi.fn()} onGenerate={vi.fn()}/>);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/024-login'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Copy name'}).disabled).toBe(false);
  fireEvent.change(screen.getByLabelText('Branch name'),{target:{value:'fix/025-login'}});
  expect(screen.getByRole<HTMLButtonElement>('button',{name:'Copy name'}).disabled).toBe(true);
});

it('generates for the selected type and repository without creating a branch',()=>{
  const onGenerate=vi.fn();
  render(<BranchNameDialog task={task} template="{type}/{task_number}-{slug}" repositories={options} busy={false} error={null} onDismiss={vi.fn()} onGenerate={onGenerate}/>);
  fireEvent.change(screen.getByLabelText('Branch type'),{target:{value:'fix'}});
  fireEvent.click(screen.getByRole('button',{name:'Generate name'}));
  expect(onGenerate).toHaveBeenCalledExactlyOnceWith({repository_id:'repo',base_branch:'main',type:'fix'});
});
