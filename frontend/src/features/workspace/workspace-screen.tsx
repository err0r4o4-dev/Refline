'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useRef,useState } from 'react';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { api,APIError,withCurrentSession,type Profile,type Workspace,type WorkspacePage } from '../auth/api';
import { MyInvitations } from '../members/my-invitations';
import { AccountHeader } from './account-header';
import { WorkspaceDetails } from './workspace-details';

const createSchema=z.object({name:z.string().trim().min(1,'Enter a workspace name').max(80),slug:z.string().min(1,'Enter a workspace slug').max(80).regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/,'Use lowercase letters, numbers and hyphens'),task_prefix:z.string().regex(/^[A-Z][A-Z0-9]{1,9}$/,'Use 2–10 uppercase letters or numbers')});
type CreateValues=z.infer<typeof createSchema>;
const defaultValues:CreateValues={name:'',slug:'',task_prefix:'REF'};

export function WorkspaceScreen({initialProfile}:{initialProfile:Profile}) {
  const queryClient=useQueryClient();
  const [profile,setProfile]=useState(initialProfile);
  const [cursor,setCursor]=useState<string|null>(null);
  const [previousCursors,setPreviousCursors]=useState<(string|null)[]>([]);
  const [selected,setSelected]=useState<string|null>(null);
  const detailOpener=useRef<HTMLButtonElement|null>(null);
  const dialog=useRef<HTMLDialogElement>(null);
  const opener=useRef<HTMLButtonElement>(null);
  const form=useForm<CreateValues>({resolver:zodResolver(createSchema),defaultValues});
  const list=useQuery({queryKey:['workspaces',profile.user.id,cursor],queryFn:()=>api<WorkspacePage>(`workspaces${cursor?`?cursor=${encodeURIComponent(cursor)}`:''}`)});
  const create=useMutation({mutationFn:(values:CreateValues)=>withCurrentSession(profile,setProfile,csrf=>api<Workspace>('workspaces',{method:'POST',body:values,csrf})),onSuccess:async()=>{dialog.current?.close();form.reset(defaultValues);setCursor(null);setPreviousCursors([]);await queryClient.invalidateQueries({queryKey:['workspaces',profile.user.id]});}});
  const expired=[list.error,create.error].some(err=>err instanceof APIError && err.status===401);
  function openDialog(){create.reset();form.reset(defaultValues);dialog.current?.showModal();}
  function closeDialog(){dialog.current?.close();}
  if (expired) return <main className="foundation"><section className="foundation-panel"><h1 className="screen-title">Session expired</h1><p className="foundation-description">Sign in again to continue.</p><Link className="primary-button" href="/login">Sign in</Link></section></main>;
  return <main className="workspace-screen">
    <AccountHeader profile={profile} onProfile={setProfile}/>
    <section className="workspace-content" aria-labelledby="workspace-title">
      <div className="workspace-heading"><h1 id="workspace-title">Workspaces</h1><button ref={opener} className="primary-button" onClick={openDialog}>New workspace</button></div>
      <MyInvitations profile={profile} onProfile={setProfile}/>
      {list.isPending && <p role="status">Loading workspaces…</p>}
      {list.error && <div role="alert" className="workspace-state"><p>Unable to load workspaces.</p><button className="secondary-button" onClick={()=>list.refetch()}>Retry</button></div>}
      {list.data && list.data.items.length===0 && <div className="workspace-state"><h2>No workspaces yet</h2><p>Create a workspace to start organizing your team.</p></div>}
      {list.data && <div className="workspace-grid">{list.data.items.map(workspace=><article key={workspace.id} className="workspace-card"><h2>{workspace.name}</h2><p>{workspace.slug}</p><p className="workspace-meta">{workspace.role} · {workspace.task_prefix}</p><div className="item-actions"><Link className="primary-button" aria-label={`Open ${workspace.name}`} href={`/workspaces/${workspace.id}/repositories`}>Open</Link><button className="secondary-button" onClick={event=>{detailOpener.current=event.currentTarget;setSelected(workspace.id);}}>View workspace</button></div></article>)}</div>}
      {list.data && (list.data.next_cursor || previousCursors.length>0) && <nav className="workspace-pagination" aria-label="Workspace pages">
        <button className="secondary-button" disabled={previousCursors.length===0} onClick={()=>{setCursor(previousCursors.at(-1)??null);setPreviousCursors(previousCursors.slice(0,-1));}}>Previous</button>
        <button className="secondary-button" disabled={!list.data.next_cursor} onClick={()=>{setPreviousCursors([...previousCursors,cursor]);setCursor(list.data?.next_cursor??null);}}>Next</button>
      </nav>}
    </section>
    <dialog className="workspace-dialog" ref={dialog} onClose={()=>opener.current?.focus()} aria-labelledby="create-title" onCancel={event=>{if(create.isPending)event.preventDefault();}}>
      <form onSubmit={form.handleSubmit(values=>create.mutate(values))}>
        <h2 id="create-title">Create workspace</h2>
        <label htmlFor="workspace-name">Name</label><input id="workspace-name" autoFocus {...form.register('name')} aria-invalid={!!form.formState.errors.name}/>
        {form.formState.errors.name && <p className="form-error" role="alert">{form.formState.errors.name.message}</p>}
        <label htmlFor="workspace-slug">Slug</label><input id="workspace-slug" {...form.register('slug')} aria-invalid={!!form.formState.errors.slug}/>
        {form.formState.errors.slug && <p className="form-error" role="alert">{form.formState.errors.slug.message}</p>}
        <label htmlFor="workspace-prefix">Task prefix</label><input id="workspace-prefix" {...form.register('task_prefix')} aria-invalid={!!form.formState.errors.task_prefix}/>
        {form.formState.errors.task_prefix && <p className="form-error" role="alert">{form.formState.errors.task_prefix.message}</p>}
        {create.error && <p className="form-error" role="alert">{create.error.message}</p>}
        <div className="dialog-actions"><button type="button" className="secondary-button" disabled={create.isPending} onClick={closeDialog}>Cancel</button><button className="primary-button" type="submit" disabled={create.isPending}>{create.isPending?'Creating…':'Create workspace'}</button></div>
      </form>
    </dialog>
    {selected && <WorkspaceDetails id={selected} profile={profile} onProfile={setProfile} onClose={()=>{setSelected(null);detailOpener.current?.focus();}}/>}
  </main>;
}
