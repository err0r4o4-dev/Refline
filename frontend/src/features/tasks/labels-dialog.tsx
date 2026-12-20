'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import { LoadMore } from '@/components/load-more';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type PanelProps } from '../auth/api';
import type { Label } from './task-model';

export function LabelsDialog({workspaceId,profile,onProfile,onDismiss}:PanelProps&{onDismiss:()=>void}) {
  const client=useQueryClient();
  const key=['labels',profile.user.id,workspaceId];
  const labels=usePages<Label>(key,`workspaces/${workspaceId}/labels`);
  const [editing,setEditing]=useState<Label|null>(null);
  const [deleting,setDeleting]=useState<Label|null>(null);
  const [name,setName]=useState('');
  const [color,setColor]=useState('#ff6b35');
  const refresh=()=>Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:['tasks',profile.user.id,workspaceId]})]);
  const save=useMutation({mutationFn:()=>withCurrentSession(profile,onProfile,csrf=>api<Label>(`workspaces/${workspaceId}/labels${editing?`/${editing.id}`:''}`,{method:editing?'PATCH':'POST',body:{name:name.trim(),color},csrf})),onSuccess:async()=>{setEditing(null);setName('');await refresh();}});
  const remove=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<void>(`workspaces/${workspaceId}/labels/${id}`,{method:'DELETE',csrf})),onSuccess:async()=>{setDeleting(null);setEditing(null);setName('');await refresh();}});
  return <Dialog title="Manage labels" busy={save.isPending||remove.isPending} onDismiss={onDismiss}>
    <form onSubmit={event=>{event.preventDefault();save.mutate();}}>
      <label htmlFor="label-name">Label name</label><input id="label-name" value={name} onChange={event=>setName(event.target.value)} maxLength={60} required disabled={save.isPending}/>
      <label htmlFor="label-color">Color</label><input id="label-color" type="color" value={color} onChange={event=>setColor(event.target.value)} disabled={save.isPending}/>
      <div className="dialog-actions">{editing&&<button type="button" className="secondary-button" onClick={()=>{setEditing(null);setName('');save.reset();}}>Cancel edit</button>}<button className="primary-button" disabled={save.isPending||!name.trim()}>{save.isPending?'Saving…':editing?'Save label':'Create label'}</button></div>
    </form>
    <RequestError error={save.error}/><RequestError error={labels.error} onRetry={labels.refetch}/>
    {labels.isPending&&<LoadingState inline label="Loading labels…"/>}
    <ul className="item-list">{labels.items.map(label=><li key={label.id}><span><span className="task-label-dot" style={{backgroundColor:label.color}}/>{label.name}</span><div className="item-actions"><button className="secondary-button" disabled={save.isPending} onClick={()=>{setEditing(label);setName(label.name);setColor(label.color);save.reset();}}>Edit</button><button className="secondary-button" disabled={save.isPending} onClick={()=>{setDeleting(label);remove.reset();}}>Remove</button></div></li>)}</ul>
    <LoadMore query={labels}/>
    <div className="dialog-actions"><button className="secondary-button" disabled={save.isPending||remove.isPending} onClick={onDismiss}>Done</button></div>
    {deleting&&<ConfirmDialog title="Remove label" message={`Remove ${deleting.name} from the workspace and its tasks?`} action="Remove" busy={remove.isPending} error={remove.error} onConfirm={()=>remove.mutate(deleting.id)} onDismiss={()=>setDeleting(null)}/>}
  </Dialog>;
}
