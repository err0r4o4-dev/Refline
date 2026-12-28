'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useRef,useState } from 'react';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { Dialog } from '@/components/dialog';
import { DiscardGuard,useDiscardGuard } from '@/components/discard-guard';
import { Icon } from '@/components/icon';
import { NavigationStatus } from '@/components/link-pending';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import { toast } from '@/components/toast';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { api,APIError,signInAgain,withCurrentSession,type Candidate,type Profile,type Workspace } from '../auth/api';
import { MyInvitations } from '../members/my-invitations';
import { AccountHeader } from './account-header';
import { useLastOpened } from './last-opened';
import { FeaturedWorkspace,WorkspaceCard } from './workspace-cards';
import { WorkspaceDetails } from './workspace-details';

const createSchema=z.object({name:z.string().trim().min(1,'validation.workspaceName').max(80),github_repo_id:z.string().min(1,'validation.selectRepository')});
type CreateValues=z.infer<typeof createSchema>;
const defaultValues:CreateValues={name:'',github_repo_id:''};

function workspaceIdentifiers(name:string) {
  const words=name.normalize('NFKD').replace(/\p{M}/gu,'').toLowerCase().match(/[a-z0-9]+/g)??[];
  const base=words.join('-').slice(0,63).replace(/-$/,'')||'workspace';
  const suffix=crypto.randomUUID().replaceAll('-','').slice(-16);
  const letters=words.map(word=>word.replace(/^[0-9]+/,'')).filter(Boolean);
  const prefix=(letters.length>1?letters.map(word=>word[0]).join('').slice(0,10):(letters[0]??'').slice(0,3)).toUpperCase();
  return {slug:`${base}-${suffix}`,task_prefix:prefix.length>=2?prefix:'REF'};
}

export function WorkspaceScreen({initialProfile}:{initialProfile:Profile}) {
  const t=useT();
  const queryClient=useQueryClient();
  const [profile,setProfile]=useState(initialProfile);
  const [search,setSearch]=useState('');
  const [view,setView]=useState<'grid'|'list'>('grid');
  const opened=useLastOpened(profile.user.id);
  const [selected,setSelected]=useState<string|null>(null);
  const [creating,setCreating]=useState(false);
  const detailOpener=useRef<HTMLButtonElement|null>(null);
  const opener=useRef<HTMLButtonElement>(null);
  const form=useForm<CreateValues>({resolver:zodResolver(createSchema),defaultValues});
  const list=usePages<Workspace>(['workspaces',profile.user.id],'workspaces');
  const candidates=usePages<Candidate>(['onboarding-repositories',profile.user.id],'workspaces/github/repositories',creating);
  const install=useQuery({queryKey:['onboarding-installation-url',profile.user.id],queryFn:()=>api<{url:string}>('workspaces/github/installation-url'),enabled:creating});
  const featured=list.items.find(item=>item.id===opened?.id)??list.items[0];
  const term=search.trim().toLowerCase();
  const shown=list.items.filter(item=>`${item.name} ${item.slug} ${item.task_prefix}`.toLowerCase().includes(term));
  const create=useMutation({mutationFn:(values:CreateValues)=>{const repository=candidates.items.find(item=>item.github_repo_id===values.github_repo_id);if(!repository)throw new Error('workspaces.create.unavailableRepository');const body={...values,...workspaceIdentifiers(values.name),github_installation_id:repository.github_installation_id};return withCurrentSession(profile,setProfile,csrf=>api<Workspace>('workspaces',{method:'POST',body,csrf}));},onSuccess:async({name})=>{closeDialog();toast.success(t('workspaces.created',{name}));form.reset(defaultValues);await queryClient.invalidateQueries({queryKey:['workspaces',profile.user.id]});}});
  const expired=[list.error,create.error].some(err=>err instanceof APIError && err.status===401);
  function openDialog(){create.reset();form.reset(defaultValues);setCreating(true);}
  // Safari does not focus a clicked button, so the browser alone would not return the focus to it.
  function closeDialog(){setCreating(false);requestAnimationFrame(()=>opener.current?.focus());}
  const guard=useDiscardGuard(form.formState.isDirty,closeDialog);
  if (expired) return <main className="foundation"><section className="foundation-panel"><h1 className="screen-title">{t('workspaces.expired.title')}</h1><p className="foundation-description">{t('workspaces.expired.body')}</p><Link className="primary-button" href={signInAgain}>{t('common.signIn')}</Link></section></main>;
  return <main className="workspace-screen">
    <NavigationStatus/>
    <AccountHeader profile={profile} onProfile={setProfile}/>
    <section className="workspace-content" aria-labelledby="workspace-title">
      <div className="workspace-heading"><h1 id="workspace-title">{t('workspaces.heading')}</h1><button ref={opener} className="secondary-button" onClick={openDialog}><Icon name="plus"/>{t('workspaces.new')}</button></div>
      {featured&&<FeaturedWorkspace workspace={featured} userId={profile.user.id} openedAt={featured.id===opened?.id?opened.at:undefined}/>}
      <MyInvitations profile={profile} onProfile={setProfile}/>
      {list.isPending && <LoadingState label={t('workspaces.loading')}/>}
      {list.error && <div role="alert" className="workspace-state"><p>{t('workspaces.loadFailed')}</p><button className="secondary-button" onClick={()=>list.refetch()}>{t('common.retry')}</button></div>}
      {list.incomplete && <div role="status" className="task-notice"><p>{t('workspaces.incomplete')}</p><button type="button" className="secondary-button" disabled={list.isFetching} onClick={()=>list.refetch()}>{t('common.retry')}</button></div>}
      {list.isSuccess && !list.items.length && !list.hasNextPage && !list.incomplete && <div className="workspace-state"><h2>{t('workspaces.empty.title')}</h2><p>{t('workspaces.empty.body')}</p></div>}
      {featured && <>
        <div className="workspace-list-bar"><h2>{t('workspaces.all')}<span className="count">{list.items.length}{list.hasNextPage?'+':''}</span></h2><SearchField label={t('workspaces.search')} value={search} onChange={setSearch}/>
          <div className="task-view-toggle" role="group" aria-label={t('workspaces.view')}><button type="button" title={t('workspaces.view.grid')} aria-label={t('workspaces.view.grid')} aria-pressed={view==='grid'} onClick={()=>setView('grid')}><Icon name="grid"/></button><button type="button" title={t('workspaces.view.list')} aria-label={t('workspaces.view.list')} aria-pressed={view==='list'} onClick={()=>setView('list')}><Icon name="list"/></button></div></div>
        {!shown.length && <p role="status" className="item-meta">{t('workspaces.noMatch')}</p>}
        {shown.length>0 && <div className="workspace-grid" data-view={view}>{shown.map(workspace=><WorkspaceCard key={workspace.id} workspace={workspace} userId={profile.user.id} onDetails={button=>{detailOpener.current=button;setSelected(workspace.id);}}/>)}</div>}
      </>}
      <LoadMore query={list}/>
    </section>
    {creating&&<Dialog title={t('workspaces.create.title')} busy={create.isPending} onDismiss={guard.dismiss}>
      <form onSubmit={form.handleSubmit(values=>create.mutate(values))}>
        <label htmlFor="workspace-name">{t('common.name')}</label><input id="workspace-name" autoFocus {...form.register('name')} aria-invalid={!!form.formState.errors.name}/>
        {form.formState.errors.name && <p className="form-error" role="alert">{msg(t,form.formState.errors.name.message)}</p>}
        <label htmlFor="workspace-repository">{t('workspaces.create.repository')}</label>
        <select id="workspace-repository" {...form.register('github_repo_id')} aria-invalid={!!form.formState.errors.github_repo_id} aria-describedby="workspace-repository-help" disabled={create.isPending||candidates.isPending}>
          <option value="">{t('workspaces.create.choose')}</option>
          {candidates.items.map(item=><option key={item.github_repo_id} value={item.github_repo_id}>{item.owner_name}/{item.repo_name}</option>)}
        </select>
        {form.formState.errors.github_repo_id&&<p className="form-error" role="alert">{msg(t,form.formState.errors.github_repo_id.message)}</p>}
        <p id="workspace-repository-help" className="field-help">{t('workspaces.create.repositoryHelp')}</p>
        {candidates.isPending&&<LoadingState inline label={t('workspace.loadingRepositories')}/>}
        <RequestError error={candidates.error} onRetry={()=>candidates.refetch()}/>
        {candidates.isSuccess&&!candidates.items.length&&<p className="item-meta">{t('workspaces.create.install')}</p>}
        <LoadMore query={candidates}/>
        <RequestError error={install.error} onRetry={()=>install.refetch()}/>
        <p className="item-meta">{t('workspaces.create.sync')}</p>
        {create.error && <p className="form-error" role="alert">{msg(t,create.error.message)}</p>}
        <DiscardGuard guard={guard}>{install.data&&<a className="secondary-button" href={install.data.url} target="_blank" rel="noreferrer"><Icon name="external"/>{t('workspaces.create.manageApp')}</a>}<button type="button" className="secondary-button" disabled={create.isPending} onClick={guard.dismiss}>{t('common.cancel')}</button><button className="primary-button" type="submit" disabled={create.isPending}>{create.isPending?t('workspaces.create.creating'):t('workspaces.create.title')}</button></DiscardGuard>
      </form>
    </Dialog>}
    {selected && <WorkspaceDetails id={selected} profile={profile} onProfile={setProfile} onClose={()=>{setSelected(null);requestAnimationFrame(()=>detailOpener.current?.focus());}} onArchived={()=>{setSelected(null);requestAnimationFrame(()=>opener.current?.focus());}}/>}
  </main>;
}
