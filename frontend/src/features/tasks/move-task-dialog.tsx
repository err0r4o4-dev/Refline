'use client';

import { useState } from 'react';
import { Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import type { Options } from './task-dialog';
import type { Task } from './task-model';
import type { Repository } from '../auth/api';

export function MoveTaskDialog({task,repositories,busy,error,onDismiss,onMove}:{task:Task;repositories:Options<Repository>;busy:boolean;error:Error|null;onDismiss:()=>void;onMove:(repositoryId:string)=>void}) {
  const [repository,setRepository]=useState('');
  const choices=repositories.items.filter(repo=>repo.state==='active'&&repo.id!==task.repository_id);
  return <Dialog title={`Move ${task.display_id}`} busy={busy} onDismiss={onDismiss}>
    <form onSubmit={event=>{event.preventDefault();if(repository)onMove(repository);}}>
      <label htmlFor="move-task-repo">Move to repository</label>
      <select id="move-task-repo" autoFocus value={repository} disabled={busy} onChange={event=>setRepository(event.target.value)}><option value="">Select a repository</option>{choices.map(repo=><option key={repo.id} value={repo.id}>{repo.owner_name}/{repo.repo_name}</option>)}</select>
      {repositories.isPending&&<LoadingState inline label="Loading repositories…"/>}
      {!repositories.isPending&&!repositories.error&&!repositories.hasNextPage&&!choices.length&&<p>No active repository is available. Connect one first.</p>}
      <RequestError error={repositories.error} onRetry={repositories.refetch}/><LoadMore query={repositories}/>
      <RequestError error={error}/>
      <div className="dialog-actions"><button type="button" className="secondary-button" disabled={busy} onClick={onDismiss}>Cancel</button><button type="submit" className="primary-button" disabled={busy||!repository}>{busy?'Moving…':'Move task'}</button></div>
    </form>
  </Dialog>;
}
