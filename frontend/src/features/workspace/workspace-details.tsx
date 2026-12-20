'use client';

import Link from 'next/link';
import { useEffect,useRef,useState } from 'react';
import { useMutation,useQueryClient,type InfiniteData } from '@tanstack/react-query';
import { ConfirmDialog } from '@/components/dialog';
import { api,APIError,withCurrentSession,type Profile,type WorkspacePage } from '../auth/api';
import { useWorkspaceSettings } from './use-workspace-settings';

export function WorkspaceDetails({id,profile,onProfile,onClose,onArchived}:{id:string;profile:Profile;onProfile:(profile:Profile)=>void;onClose:()=>void;onArchived:()=>void}) {
  const dialog=useRef<HTMLDialogElement>(null);
  const client=useQueryClient();
  const [confirming,setConfirming]=useState(false);
  const {detail,form:settings,update,submit,editable}=useWorkspaceSettings({id,profile,onProfile,onSaved:()=>dialog.current?.close()});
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
    <h2 id="details-title">Workspace details</h2>
    {detail.isPending && <p role="status">Loading workspace…</p>}
    {expired && <div role="alert"><p className="form-error">Session expired. Sign in again to continue.</p><Link className="primary-button" href="/login">Sign in</Link></div>}
    {detail.error && !expired && <div role="alert"><p className="form-error">{detail.error.message}</p><button className="secondary-button" onClick={()=>detail.refetch()}>Retry</button></div>}
    {detail.data && !expired && <form onSubmit={submit}>
      <p className="workspace-meta">{detail.data.role} · {detail.data.slug} · {detail.data.task_prefix}</p>
      <label htmlFor="detail-name">Name</label><input id="detail-name" readOnly={!editable} {...settings.register('name')} aria-invalid={!!settings.formState.errors.name}/>
      {settings.formState.errors.name && <p role="alert" className="form-error">{settings.formState.errors.name.message}</p>}
      <label htmlFor="detail-template">Branch naming template</label><input id="detail-template" readOnly={!editable} {...settings.register('branch_template')} aria-invalid={!!settings.formState.errors.branch_template}/>
      {settings.formState.errors.branch_template && <p role="alert" className="form-error">{settings.formState.errors.branch_template.message}</p>}
      {update.error && <p role="alert" className="form-error">{update.error.message}</p>}
      {editable && <button className="primary-button" disabled={update.isPending||!isDirty} type="submit">{update.isPending?'Saving…':'Save changes'}</button>}
    </form>}
    <div className="dialog-actions">
      {detail.data?.role==='owner'&&!expired&&<button type="button" className="danger-button" disabled={update.isPending||archive.isPending} onClick={()=>{archive.reset();setConfirming(true);}}>Delete workspace</button>}
      <button className="secondary-button" disabled={update.isPending||archive.isPending} onClick={()=>dialog.current?.close()}>Close</button>
    </div>
  </dialog>
  {confirming&&detail.data&&<ConfirmDialog title="Delete workspace" message={`Delete ${detail.data.name} from Refline? Tasks and activity history will be retained.`} action="Delete" busy={archive.isPending} error={archive.error} onConfirm={()=>archive.mutate()} onDismiss={()=>setConfirming(false)}/>}
  </>;
}
