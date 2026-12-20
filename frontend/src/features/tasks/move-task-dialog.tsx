'use client';

import { useState } from 'react';
import { Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { useT } from '@/lib/i18n/provider';
import type { Options } from './task-dialog';
import type { Task } from './task-model';
import type { Repository } from '../auth/api';

export function MoveTaskDialog({task,repositories,busy,error,onDismiss,onMove}:{task:Task;repositories:Options<Repository>;busy:boolean;error:Error|null;onDismiss:()=>void;onMove:(repositoryId:string)=>void}) {
  const t=useT();
  const [repository,setRepository]=useState('');
  const choices=repositories.items.filter(repo=>repo.state==='active'&&repo.id!==task.repository_id);
  return <Dialog title={t('task.move.title',{id:task.display_id})} busy={busy} onDismiss={onDismiss}>
    <form onSubmit={event=>{event.preventDefault();if(repository)onMove(repository);}}>
      <label htmlFor="move-task-repo">{t('task.move.to')}</label>
      <select id="move-task-repo" autoFocus value={repository} disabled={busy} onChange={event=>setRepository(event.target.value)}><option value="">{t('task.move.select')}</option>{choices.map(repo=><option key={repo.id} value={repo.id}>{repo.owner_name}/{repo.repo_name}</option>)}</select>
      {repositories.isPending&&<LoadingState inline label={t('workspace.loadingRepositories')}/>}
      {!repositories.isPending&&!repositories.error&&!repositories.hasNextPage&&!choices.length&&<p>{t('task.move.none')}</p>}
      <RequestError error={repositories.error} onRetry={repositories.refetch}/><LoadMore query={repositories}/>
      <RequestError error={error}/>
      <div className="dialog-actions"><button type="button" className="secondary-button" disabled={busy} onClick={onDismiss}>{t('common.cancel')}</button><button type="submit" className="primary-button" disabled={busy||!repository}>{busy?t('task.move.moving'):t('task.move.submit')}</button></div>
    </form>
  </Dialog>;
}
