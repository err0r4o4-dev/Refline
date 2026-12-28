'use client';

import Link from 'next/link';
import { useState } from 'react';
import { useMutation,useQueryClient,type InfiniteData } from '@tanstack/react-query';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { DiscardGuard,useDiscardGuard } from '@/components/discard-guard';
import { LoadingState } from '@/components/loading-state';
import { toast } from '@/components/toast';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import { roleKeys } from '../members/labels';
import { api,APIError,signInAgain,withCurrentSession,type Profile,type WorkspacePage } from '../auth/api';
import { useWorkspaceSettings } from './use-workspace-settings';

export function WorkspaceDetails({id,profile,onProfile,onClose,onArchived}:{id:string;profile:Profile;onProfile:(profile:Profile)=>void;onClose:()=>void;onArchived:()=>void}) {
  const t=useT();
  const client=useQueryClient();
  const [confirming,setConfirming]=useState(false);
  const {detail,form:settings,update,submit,editable}=useWorkspaceSettings({id,profile,onProfile,onSaved:()=>{onClose();toast.success(t('settings.saved'));}});
  const archive=useMutation({
    mutationFn:()=>withCurrentSession(profile,onProfile,csrf=>api<void>(`workspaces/${id}`,{method:'DELETE',csrf})),
    onSuccess:async()=>{
      const listKey=['workspaces',profile.user.id];
      await client.cancelQueries({queryKey:listKey});
      client.setQueryData<InfiniteData<WorkspacePage>>(listKey,data=>data&&({...data,pages:data.pages.map(page=>({...page,items:page.items.filter(item=>item.id!==id)}))}));
      setConfirming(false);
      onArchived();
      toast.success(t('details.deleted',{name:detail.data?.name??t('workspace.one')}));
      await client.invalidateQueries({queryKey:listKey});
    },
  });
  const {isDirty}=settings.formState;
  const guard=useDiscardGuard(isDirty,onClose);
  const busy=update.isPending||archive.isPending;
  const expired=[detail.error,update.error].some(err=>err instanceof APIError && err.status===401);
  return <><Dialog title={t('details.title')} busy={busy} onDismiss={guard.dismiss}>
    {detail.isPending && <LoadingState inline label={t('workspace.loading')}/>}
    {expired && <div role="alert"><p className="form-error">{t('details.expired')}</p><Link className="primary-button" href={signInAgain}>{t('common.signIn')}</Link></div>}
    {detail.error && !expired && <div role="alert"><p className="form-error">{msg(t,detail.error.message)}</p><button className="secondary-button" onClick={()=>detail.refetch()}>{t('common.retry')}</button></div>}
    {detail.data && !expired && <form id="workspace-details-form" onSubmit={submit}>
      <p className="workspace-meta">{t(roleKeys[detail.data.role])} · {detail.data.slug} · {detail.data.task_prefix}</p>
      <label htmlFor="detail-name">{t('common.name')}</label><input id="detail-name" readOnly={!editable} {...settings.register('name')} aria-invalid={!!settings.formState.errors.name}/>
      {settings.formState.errors.name && <p role="alert" className="form-error">{msg(t,settings.formState.errors.name.message)}</p>}
      {update.error && <p role="alert" className="form-error">{msg(t,update.error.message)}</p>}
    </form>}
    <DiscardGuard guard={guard}>
      {detail.data?.role==='owner'&&!expired&&<button type="button" className="secondary-button" data-tone="danger" disabled={busy} onClick={()=>{archive.reset();setConfirming(true);}}>{t('details.delete')}</button>}
      <button type="button" className="secondary-button" disabled={busy} onClick={guard.dismiss}>{t('common.close')}</button>
      {detail.data&&!expired&&editable&&<button type="submit" form="workspace-details-form" className="primary-button" disabled={busy||!isDirty}>{update.isPending?t('common.saving'):t('common.save')}</button>}
    </DiscardGuard>
  </Dialog>
  {confirming&&detail.data&&<ConfirmDialog title={t('details.delete')} message={t('details.deleteConfirm',{name:detail.data.name})} action={t('common.delete')} busy={archive.isPending} error={archive.error} onConfirm={()=>archive.mutate()} onDismiss={()=>setConfirming(false)}/>}
  </>;
}
