'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useEffect,useRef } from 'react';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { api,APIError,withCurrentSession,type Profile,type Workspace } from '../auth/api';

const schema=z.object({name:z.string().trim().min(1,'Enter a workspace name').max(80),branch_template:z.string().min(1,'Enter a branch template').max(128)});
type Values=z.infer<typeof schema>;

export function WorkspaceDetails({id,profile,onProfile,onClose}:{id:string;profile:Profile;onProfile:(profile:Profile)=>void;onClose:()=>void}) {
  const dialog=useRef<HTMLDialogElement>(null);
  const client=useQueryClient();
  const detail=useQuery({queryKey:['workspace',profile.user.id,id],queryFn:()=>api<Workspace>(`workspaces/${id}`)});
  const settings=useForm<Values>({resolver:zodResolver(schema),values:{name:detail.data?.name??'',branch_template:detail.data?.branch_template??''},resetOptions:{keepDirtyValues:true}});
  const {dirtyFields,isDirty}=settings.formState;
  const update=useMutation({mutationFn:(values:Partial<Values>)=>withCurrentSession(profile,onProfile,csrf=>api<Workspace>(`workspaces/${id}`,{method:'PATCH',body:values,csrf})),onSuccess:async result=>{client.setQueryData(['workspace',profile.user.id,id],result);await client.invalidateQueries({queryKey:['workspaces',profile.user.id]});dialog.current?.close();}});
  useEffect(()=>{dialog.current?.showModal();},[]);
  const editable=detail.data?.role==='owner'||detail.data?.role==='admin';
  const expired=[detail.error,update.error].some(err=>err instanceof APIError && err.status===401);
  return <dialog ref={dialog} className="workspace-dialog" aria-labelledby="details-title" onClose={onClose} onCancel={event=>{if(update.isPending)event.preventDefault();}}>
    <h2 id="details-title">Workspace details</h2>
    {detail.isPending && <p role="status">Loading workspace…</p>}
    {expired && <div role="alert"><p className="form-error">Session expired. Sign in again to continue.</p><Link className="primary-button" href="/login">Sign in</Link></div>}
    {detail.error && !expired && <div role="alert"><p className="form-error">{detail.error.message}</p><button className="secondary-button" onClick={()=>detail.refetch()}>Retry</button></div>}
    {detail.data && !expired && <form onSubmit={settings.handleSubmit(values=>update.mutate({...(dirtyFields.name && {name:values.name}),...(dirtyFields.branch_template && {branch_template:values.branch_template})}))}>
      <p className="workspace-meta">{detail.data.role} · {detail.data.slug} · {detail.data.task_prefix}</p>
      <label htmlFor="detail-name">Name</label><input id="detail-name" readOnly={!editable} {...settings.register('name')} aria-invalid={!!settings.formState.errors.name}/>
      {settings.formState.errors.name && <p role="alert" className="form-error">{settings.formState.errors.name.message}</p>}
      <label htmlFor="detail-template">Branch naming template</label><input id="detail-template" readOnly={!editable} {...settings.register('branch_template')} aria-invalid={!!settings.formState.errors.branch_template}/>
      {settings.formState.errors.branch_template && <p role="alert" className="form-error">{settings.formState.errors.branch_template.message}</p>}
      {update.error && <p role="alert" className="form-error">{update.error.message}</p>}
      {editable && <button className="primary-button" disabled={update.isPending||!isDirty} type="submit">{update.isPending?'Saving…':'Save changes'}</button>}
    </form>}
    <div className="dialog-actions"><button className="secondary-button" disabled={update.isPending} onClick={()=>dialog.current?.close()}>Close</button></div>
  </dialog>;
}
