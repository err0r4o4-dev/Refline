// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeAll,expect,it,vi } from 'vitest';
import type { Repository } from '../auth/api';
import { MoveTaskDialog } from './move-task-dialog';
import type { Task } from './task-model';

beforeAll(()=>{HTMLDialogElement.prototype.showModal=function(){this.open=true;};HTMLDialogElement.prototype.close=function(){this.open=false;};});
afterEach(cleanup);

const repository=(id:string,state:Repository['state'])=>({id,state,owner_name:'acme',repo_name:id}) as Repository;
const options=(items:Repository[])=>({items,isPending:false,error:null,refetch:vi.fn(),hasNextPage:false,isFetchingNextPage:false,fetchNextPage:vi.fn()});
const task={id:'task',display_id:'REF-001',repository_id:'current'} as Task;

it('offers only other active repositories and moves to the selected one',()=>{
  const onMove=vi.fn();
  render(<MoveTaskDialog task={task} repositories={options([repository('current','active'),repository('paused','unavailable'),repository('target','active')])} busy={false} error={null} onDismiss={vi.fn()} onMove={onMove}/>);
  expect(screen.getAllByRole('option').map(option=>option.textContent)).toEqual(['Select a repository','acme/target']);
  const submit=screen.getByRole<HTMLButtonElement>('button',{name:'Move task'});
  expect(submit.disabled).toBe(true);
  fireEvent.change(screen.getByLabelText('Move to repository'),{target:{value:'target'}});
  fireEvent.click(submit);
  expect(onMove).toHaveBeenCalledExactlyOnceWith('target');
});

it('explains when there is no destination',()=>{
  render(<MoveTaskDialog task={task} repositories={options([])} busy={false} error={null} onDismiss={vi.fn()} onMove={vi.fn()}/>);
  expect(screen.getByText(/No active repository is available/)).toBeTruthy();
});
