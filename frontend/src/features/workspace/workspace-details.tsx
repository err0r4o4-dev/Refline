'use client';

import Link from 'next/link';
import { useEffect,useRef,useState } from 'react';
import { useMutation,useQueryClient,type InfiniteData } from '@tanstack/react-query';
import { ConfirmDialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { toast } from '@/components/toast';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import { roleKeys } from '../members/labels';
import { api,APIError,signInAgain,withCurrentSession,type Profile,type WorkspacePage } from '../auth/api';
import { useWorkspaceSettings } from './use-workspace-settings';

export function WorkspaceDetails({id,profile,onProfile,onClose,onArchived}:{id:string;profile:Profile;onProfile:(profile:Profile)=>void;onClose:()=>void;onArchived:()=>void}) {
  const t=useT();
  const dialog=useRef<HTMLDialogElement>(null);
  const client=useQueryClient();
  const [confirming,setConfirming]=useState(false);
  const {detail,form:settings,update,submit,editable}=useWorkspaceSettings({id,profile,onProfile,onSaved:()=>{dialog.current?.close();toast.success(t('settings.saved'));}});
  const archive=useMutation({
    mutationFn:()=>withCurrentSession(profile,onProfile,csrf=>api<void>(`workspaces/${id}`,{method:'DELETE',csrf})),
    onSuccess:async()=>{
      const listKey=['workspaces',profile.user.id];
      await client.cancelQueries({queryKey:listKey});
      client.setQueryData<InfiniteData<WorkspacePage>>(listKey,data=>data&&({...data,pages:data.pages.map(page=>({...page,items:page.items.filter(item=>item.id!==id)}))}));
      setConfirming(false);
      onArchived();
      await client.invalidateQueries({queryKey:listKey});
    },
  });
  const {isDirty}=settings.formState;
  useEffect(()=>{dialog.current?.showModal();},[]);
  const expired=[detail.error,update.error].some(err=>err instanceof APIError && err.status===401);
  return <><dialog ref={dialog} className="workspace-dialog" aria-labelledby="details-title" onClose={onClose} onCancel={event=>{if(update.isPending||archive.isPending)event.preventDefault();}}>
    <h2 id="details-title">{t('details.title')}</h2>
    {detail.isPending && <LoadingState inline label={t('workspace.loading')}/>}
    {expired && <div role="alert"><p className="form-error">{t('details.expired')}</p><Link className="primary-button" href={signInAgain}>{t('common.signIn')}</Link></div>}
    {detail.error && !expired && <div role="alert"><p className="form-error">{msg(t,detail.error.message)}</p><button className="secondary-button" onClick={()=>detail.refetch()}>{t('common.retry')}</button></div>}
    {detail.data && !expired && <form onSubmit={submit}>
      <p className="workspace-meta">{t(roleKeys[detail.data.role])} · {detail.data.slug} · {detail.data.task_prefix}</p>
      <label htmlFor="detail-name">{t('common.name')}</label><input id="detail-name" readOnly={!editable} {...settings.register('name')} aria-invalid={!!settings.formState.errors.name}/>
      {settings.formState.errors.name && <p role="alert" className="form-error">{msg(t,settings.formState.errors.name.message)}</p>}
      {update.error && <p role="alert" className="form-error">{msg(t,update.error.message)}</p>}
      {editable && <button className="primary-button" disabled={update.isPending||!isDirty} type="submit">{update.isPending?t('common.saving'):t('common.save')}</button>}
    </form>}
    <div className="dialog-actions">
      {detail.data?.role==='owner'&&!expired&&<button type="button" className="secondary-button" data-tone="danger" disabled={update.isPending||archive.isPending} onClick={()=>{archive.reset();setConfirming(true);}}>{t('details.delete')}</button>}
      <button className="secondary-button" disabled={update.isPending||archive.isPending} onClick={()=>dialog.current?.close()}>{t('common.close')}</button>
    </div>
  </dialog>
  {confirming&&detail.data&&<ConfirmDialog title={t('details.delete')} message={t('details.deleteConfirm',{name:detail.data.name})} action={t('common.delete')} busy={archive.isPending} error={archive.error} onConfirm={()=>archive.mutate()} onDismiss={()=>setConfirming(false)}/>}
  </>;
}
