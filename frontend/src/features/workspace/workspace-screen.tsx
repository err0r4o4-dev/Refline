'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useRef,useState } from 'react';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { Icon } from '@/components/icon';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import { usePages } from '@/lib/use-pages';
import { api,APIError,withCurrentSession,type Candidate,type Profile,type Workspace } from '../auth/api';
import { MyInvitations } from '../members/my-invitations';
import { AccountHeader } from './account-header';
import { useLastOpened } from './last-opened';
import { FeaturedWorkspace,WorkspaceCard } from './workspace-cards';
import { WorkspaceDetails } from './workspace-details';

const createSchema=z.object({name:z.string().trim().min(1,'Enter a workspace name').max(80),slug:z.string().min(1,'Enter a workspace slug').max(80).regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/,'Use lowercase letters, numbers and hyphens'),task_prefix:z.string().regex(/^[A-Z][A-Z0-9]{1,9}$/,'Use 2–10 uppercase letters or numbers'),github_repo_id:z.string().min(1,'Select a GitHub repository')});
type CreateValues=z.infer<typeof createSchema>;
const defaultValues:CreateValues={name:'',slug:'',task_prefix:'REF',github_repo_id:''};

export function WorkspaceScreen({initialProfile}:{initialProfile:Profile}) {
  const queryClient=useQueryClient();
  const [profile,setProfile]=useState(initialProfile);
  const [search,setSearch]=useState('');
  const [view,setView]=useState<'grid'|'list'>('grid');
  const opened=useLastOpened(profile.user.id);
  const [selected,setSelected]=useState<string|null>(null);
  const [creating,setCreating]=useState(false);
  const detailOpener=useRef<HTMLButtonElement|null>(null);
  const dialog=useRef<HTMLDialogElement>(null);
  const opener=useRef<HTMLButtonElement>(null);
  const form=useForm<CreateValues>({resolver:zodResolver(createSchema),defaultValues});
  const list=usePages<Workspace>(['workspaces',profile.user.id],'workspaces');
  const candidates=usePages<Candidate>(['onboarding-repositories',profile.user.id],'workspaces/github/repositories',creating);
  const install=useQuery({queryKey:['onboarding-installation-url',profile.user.id],queryFn:()=>api<{url:string}>('workspaces/github/installation-url'),enabled:creating});
  const featured=list.items.find(item=>item.id===opened?.id)??list.items[0];
  const term=search.trim().toLowerCase();
  const shown=list.items.filter(item=>`${item.name} ${item.slug} ${item.task_prefix}`.toLowerCase().includes(term));
  const create=useMutation({mutationFn:(values:CreateValues)=>{const repository=candidates.items.find(item=>item.github_repo_id===values.github_repo_id);if(!repository)throw new Error('Select an available GitHub repository');return withCurrentSession(profile,setProfile,csrf=>api<Workspace>('workspaces',{method:'POST',body:{...values,github_installation_id:repository.github_installation_id},csrf}));},onSuccess:async()=>{dialog.current?.close();form.reset(defaultValues);await queryClient.invalidateQueries({queryKey:['workspaces',profile.user.id]});}});
  const expired=[list.error,create.error].some(err=>err instanceof APIError && err.status===401);
  function openDialog(){create.reset();form.reset(defaultValues);setCreating(true);dialog.current?.showModal();}
  function closeDialog(){dialog.current?.close();}
  if (expired) return <main className="foundation"><section className="foundation-panel"><h1 className="screen-title">Session expired</h1><p className="foundation-description">Sign in again to continue.</p><Link className="primary-button" href="/login">Sign in</Link></section></main>;
  return <main className="workspace-screen">
    <AccountHeader profile={profile} onProfile={setProfile}/>
    <section className="workspace-content" aria-labelledby="workspace-title">
      <div className="workspace-heading"><h1 id="workspace-title">Workspaces</h1><button ref={opener} className="primary-button" onClick={openDialog}><Icon name="plus"/>New workspace</button></div>
      <MyInvitations profile={profile} onProfile={setProfile}/>
      {list.isPending && <p role="status">Loading workspaces…</p>}
      {list.error && <div role="alert" className="workspace-state"><p>Unable to load workspaces.</p><button className="secondary-button" onClick={()=>list.refetch()}>Retry</button></div>}
      {list.isSuccess && !list.items.length && !list.hasNextPage && <div className="workspace-state"><h2>No workspaces yet</h2><p>Create a workspace to start organizing your team.</p></div>}
      {featured && <>
        <FeaturedWorkspace workspace={featured} userId={profile.user.id} openedAt={featured.id===opened?.id?opened.at:undefined}/>
        <div className="workspace-list-bar"><h2>All workspaces<span className="count">{list.items.length}{list.hasNextPage?'+':''}</span></h2><SearchField label="Search workspaces" value={search} onChange={setSearch}/>
          <div className="task-view-toggle" role="group" aria-label="Workspace view"><button type="button" title="Grid view" aria-label="Grid view" aria-pressed={view==='grid'} onClick={()=>setView('grid')}><Icon name="grid"/></button><button type="button" title="List view" aria-label="List view" aria-pressed={view==='list'} onClick={()=>setView('list')}><Icon name="list"/></button></div></div>
        {!shown.length && <p role="status" className="item-meta">No loaded workspace matches.</p>}
        {shown.length>0 && <div className="workspace-grid" data-view={view}>{shown.map(workspace=><WorkspaceCard key={workspace.id} workspace={workspace} userId={profile.user.id} onDetails={button=>{detailOpener.current=button;setSelected(workspace.id);}}/>)}</div>}
      </>}
      <LoadMore query={list}/>
    </section>
    <dialog className="workspace-dialog" ref={dialog} onClose={()=>{setCreating(false);opener.current?.focus();}} aria-labelledby="create-title" onCancel={event=>{if(create.isPending)event.preventDefault();}}>
      <form onSubmit={form.handleSubmit(values=>create.mutate(values))}>
        <h2 id="create-title">Create workspace</h2>
        <label htmlFor="workspace-name">Name</label><input id="workspace-name" autoFocus {...form.register('name')} aria-invalid={!!form.formState.errors.name}/>
        {form.formState.errors.name && <p className="form-error" role="alert">{form.formState.errors.name.message}</p>}
        <label htmlFor="workspace-slug">Slug</label><input id="workspace-slug" {...form.register('slug')} aria-invalid={!!form.formState.errors.slug}/>
        {form.formState.errors.slug && <p className="form-error" role="alert">{form.formState.errors.slug.message}</p>}
        <label htmlFor="workspace-prefix">Task prefix</label><input id="workspace-prefix" {...form.register('task_prefix')} aria-invalid={!!form.formState.errors.task_prefix}/>
        {form.formState.errors.task_prefix && <p className="form-error" role="alert">{form.formState.errors.task_prefix.message}</p>}
        <label htmlFor="workspace-repository">GitHub repository</label>
        <select id="workspace-repository" {...form.register('github_repo_id')} aria-invalid={!!form.formState.errors.github_repo_id} disabled={create.isPending||candidates.isPending}>
          <option value="">Choose repository</option>
          {candidates.items.map(item=><option key={item.github_repo_id} value={item.github_repo_id}>{item.owner_name}/{item.repo_name}</option>)}
        </select>
        {form.formState.errors.github_repo_id&&<p className="form-error" role="alert">{form.formState.errors.github_repo_id.message}</p>}
        {creating&&candidates.isPending&&<p role="status">Loading repositories…</p>}
        <RequestError error={candidates.error} onRetry={()=>candidates.refetch()}/>
        {candidates.isSuccess&&!candidates.items.length&&<p className="item-meta">Install the GitHub App on a repository you administer, then refresh.</p>}
        <LoadMore query={candidates}/>
        <div className="dialog-actions">
          {install.data&&<a className="secondary-button" href={install.data.url} target="_blank" rel="noreferrer">Manage GitHub App</a>}
          <button type="button" className="secondary-button" disabled={candidates.isFetching||create.isPending} onClick={()=>candidates.refetch()}>Refresh repositories</button>
        </div>
        <RequestError error={install.error} onRetry={()=>install.refetch()}/>
        <p className="item-meta">Members sync automatically from the connected repository&apos;s collaborators and teams.</p>
        {create.error && <p className="form-error" role="alert">{create.error.message}</p>}
        <div className="dialog-actions"><button type="button" className="secondary-button" disabled={create.isPending} onClick={closeDialog}>Cancel</button><button className="primary-button" type="submit" disabled={create.isPending}>{create.isPending?'Creating…':'Create workspace'}</button></div>
      </form>
    </dialog>
    {selected && <WorkspaceDetails id={selected} profile={profile} onProfile={setProfile} onClose={()=>{setSelected(null);detailOpener.current?.focus();}}/>}
  </main>;
}
