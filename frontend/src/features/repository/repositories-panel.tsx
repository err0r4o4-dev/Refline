'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { Icon } from '@/components/icon';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import { toast } from '@/components/toast';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Candidate,type PanelProps,type Repository } from '../auth/api';

const stateKeys={active:'repo.state.active',unavailable:'repo.state.unavailable',disconnected:'repo.state.disconnected'} as const;

export function RepositoriesPanel(props:PanelProps) {
  const {workspaceId,role,profile,onProfile,githubManaged}=props;
  const t=useT();
  const client=useQueryClient();
  const manager=role==='owner'||role==='admin';
  const [search,setSearch]=useState('');
  const [connectedOnly,setConnectedOnly]=useState(false);
  const [connecting,setConnecting]=useState(false);
  const [removing,setRemoving]=useState<Repository|null>(null);
  const key=['repositories',profile.user.id,workspaceId];
  const list=usePages<Repository>(key,`workspaces/${workspaceId}/repositories`);
  const availableKey=['available',profile.user.id,workspaceId];
  const available=usePages<Candidate>(availableKey,`workspaces/${workspaceId}/repositories/available`,manager&&list.isSuccess&&list.items.length>0);
  const multiple=list.items.length>1||list.hasNextPage;
  const activeCount=list.items.filter(item=>item.state==='active').length;
  const canReconnect=manager&&list.isSuccess&&((list.items.length===0&&!list.hasNextPage)||list.items.some(item=>item.state!=='active')||available.items.length>0||available.hasNextPage);
  const reconnectLabel=githubManaged||list.items.length>0?t('repo.reconnect'):t('repo.connect');
  const disconnect=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<Repository>(`repositories/${id}`,{method:'DELETE',csrf})),onSuccess:async result=>{setRemoving(null);toast.success(t('repo.disconnected',{name:`${result.owner_name}/${result.repo_name}`}));await Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:availableKey})]);}});
  const shown=multiple?list.items.filter(item=>(!connectedOnly||item.state==='active')&&`${item.owner_name}/${item.repo_name}`.toLowerCase().includes(search.trim().toLowerCase())):list.items;
  return <section aria-labelledby="repositories-title">
    <div className="workspace-heading"><h2 id="repositories-title">{multiple?t('repo.title.many'):t('repo.title.one')}</h2>{canReconnect&&<button className="primary-button" onClick={()=>setConnecting(true)}>{reconnectLabel}</button>}</div>
    {multiple&&<div className="panel-toolbar"><SearchField label={t('repo.search')} value={search} onChange={setSearch}/><div className="task-view-toggle" role="group" aria-label={t('repo.stateGroup')}><button type="button" aria-pressed={!connectedOnly} onClick={()=>setConnectedOnly(false)}>{t('repo.all')}</button><button type="button" aria-pressed={connectedOnly} onClick={()=>setConnectedOnly(true)}>{t('repo.state.active')}</button></div></div>}
    {list.isPending && <LoadingState inline label={t('workspace.loadingRepositories')}/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && list.items.length===0 && !list.hasNextPage && <div className="workspace-state"><h2>{t('repo.empty.title')}</h2><p>{manager?t('repo.empty.manager'):t('repo.empty.viewer')}</p></div>}
    {list.items.length>0&&!shown.length&&<p role="status" className="item-meta">{t('repo.noMatch')}</p>}
    <ul className="repository-grid">{shown.map(repository=><li key={repository.id} className="settings-repository">
      <div className="repository-heading"><Icon name="github"/><h3><a href={repository.html_url} target="_blank" rel="noreferrer">{repository.repo_name}</a></h3><span className="chip" data-tone={repository.state==='active'?'success':undefined}><i aria-hidden="true"/>{t(stateKeys[repository.state])}</span></div>
      <p className="item-meta">{repository.owner_name}</p>
      <div className="repository-footer">{repository.default_branch?<span className="chip"><Icon name="branch"/><code>{repository.default_branch}</code></span>:<span/>}{manager&&(!githubManaged||activeCount>1||repository.state!=='active'&&activeCount>0)&&<button type="button" className="secondary-button" data-tone="danger" aria-label={t('repo.disconnectLabel',{name:`${repository.owner_name}/${repository.repo_name}`})} onClick={()=>{disconnect.reset();setRemoving(repository);}}>{t('repo.disconnect')}</button>}</div>
    </li>)}</ul>
    <LoadMore query={list}/>
    {connecting && <ConnectDialog {...props} title={reconnectLabel} onClose={()=>setConnecting(false)}/>}
    {removing && <ConfirmDialog title={t('repo.disconnect.title')} message={t('repo.disconnect.message',{name:`${removing.owner_name}/${removing.repo_name}`})} action={t('repo.disconnect')} busy={disconnect.isPending} error={disconnect.error} onConfirm={()=>disconnect.mutate(removing.id)} onDismiss={()=>setRemoving(null)}/>}
  </section>;
}

function ConnectDialog({workspaceId,profile,onProfile,onClose,title}:PanelProps&{onClose:()=>void;title:string}) {
  const t=useT();
  const client=useQueryClient();
  const [search,setSearch]=useState('');
  const key=['available',profile.user.id,workspaceId];
  const list=usePages<Candidate>(key,`workspaces/${workspaceId}/repositories/available`);
  const install=useQuery({queryKey:['installation-url',profile.user.id,workspaceId],queryFn:()=>api<{url:string}>(`workspaces/${workspaceId}/github/installation-url`)});
  const connect=useMutation({mutationFn:(item:Candidate)=>withCurrentSession(profile,onProfile,csrf=>api<Repository>(`workspaces/${workspaceId}/repositories`,{method:'POST',body:{github_repo_id:item.github_repo_id,github_installation_id:item.github_installation_id},csrf})),
    onSuccess:(_,item)=>{toast.success(t('repo.connected',{name:`${item.owner_name}/${item.repo_name}`}));return Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:['repositories',profile.user.id,workspaceId]})]);}});
  const shown=list.items.filter(item=>`${item.owner_name}/${item.repo_name}`.toLowerCase().includes(search.trim().toLowerCase()));
  return <Dialog title={title} busy={connect.isPending} onDismiss={onClose}>
    <p className="item-meta">{t('repo.connect.intro')}</p>
    <label htmlFor="repository-search">{t('repo.connect.search')}</label><input id="repository-search" type="search" value={search} onChange={event=>setSearch(event.target.value)}/>
    {list.isPending && <LoadingState inline label={t('workspace.loadingRepositories')}/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && shown.length===0 && <p role="status" className="item-meta">{list.items.length===0?t('repo.connect.none'):t('repo.noMatch')}</p>}
    <ul className="item-list">{shown.map(item=>{const name=`${item.owner_name}/${item.repo_name}`;return <li key={item.github_repo_id}><span>{name}</span><button type="button" className="secondary-button" aria-label={t('repo.connectNamed',{name})} disabled={connect.isPending} onClick={()=>connect.mutate(item)}>{connect.isPending&&connect.variables.github_repo_id===item.github_repo_id?t('repo.connecting'):t('repo.connectButton')}</button></li>;})}</ul>
    <LoadMore query={list}/>
    <RequestError error={connect.error}/>
    <RequestError error={install.error}/>
    <div className="dialog-actions">
      {install.data && <a className="secondary-button" href={install.data.url} target="_blank" rel="noreferrer">{t('workspaces.create.manageApp')}</a>}
      <button type="button" className="secondary-button" disabled={list.isFetching} onClick={()=>list.refetch()}>{t('common.refresh')}</button>
      <button type="button" className="primary-button" disabled={connect.isPending} onClick={onClose}>{t('common.done')}</button>
    </div>
  </Dialog>;
}
