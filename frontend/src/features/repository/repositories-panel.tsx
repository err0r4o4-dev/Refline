'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { Icon } from '@/components/icon';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Candidate,type PanelProps,type Repository } from '../auth/api';

const stateLabels={active:'Connected',unavailable:'Unavailable on GitHub',disconnected:'Disconnected'} as const;

export function RepositoriesPanel(props:PanelProps) {
  const {workspaceId,role,profile,onProfile,githubManaged}=props;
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
  const reconnectLabel=githubManaged||list.items.length>0?'Reconnect repository':'Connect repository';
  const disconnect=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<Repository>(`repositories/${id}`,{method:'DELETE',csrf})),onSuccess:async()=>{setRemoving(null);await Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:availableKey})]);}});
  const shown=multiple?list.items.filter(item=>(!connectedOnly||item.state==='active')&&`${item.owner_name}/${item.repo_name}`.toLowerCase().includes(search.trim().toLowerCase())):list.items;
  return <section aria-labelledby="repositories-title">
    <div className="workspace-heading"><h2 id="repositories-title">{multiple?'Repositories':'Repository'}</h2>{canReconnect&&<button className="primary-button" onClick={()=>setConnecting(true)}>{reconnectLabel}</button>}</div>
    {multiple&&<div className="panel-toolbar"><SearchField label="Search repositories" value={search} onChange={setSearch}/><div className="task-view-toggle" role="group" aria-label="Repository state"><button type="button" aria-pressed={!connectedOnly} onClick={()=>setConnectedOnly(false)}>All</button><button type="button" aria-pressed={connectedOnly} onClick={()=>setConnectedOnly(true)}>Connected</button></div></div>}
    {list.isPending && <LoadingState inline label="Loading repositories…"/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && list.items.length===0 && !list.hasNextPage && <div className="workspace-state"><h2>No repositories to show</h2><p>{manager?'Reconnect the repository associated with this workspace.':'You can see connected repositories that your GitHub account can access.'}</p></div>}
    {list.items.length>0&&!shown.length&&<p role="status" className="item-meta">No loaded repository matches.</p>}
    <ul className="repository-grid">{shown.map(repository=><li key={repository.id} className="panel-card">
      <div className="repository-heading"><Icon name="github"/><h3><a href={repository.html_url} target="_blank" rel="noreferrer">{repository.repo_name}</a></h3><span className="chip" data-tone={repository.state==='active'?'success':undefined}><i aria-hidden="true"/>{stateLabels[repository.state]}</span></div>
      <p className="item-meta">{repository.owner_name}</p>
      <div className="repository-footer">{repository.default_branch?<span className="chip"><Icon name="branch"/><code>{repository.default_branch}</code></span>:<span/>}{manager&&(!githubManaged||activeCount>1||repository.state!=='active'&&activeCount>0)&&<button type="button" className="secondary-button" aria-label={`Disconnect ${repository.owner_name}/${repository.repo_name}`} onClick={()=>{disconnect.reset();setRemoving(repository);}}>Disconnect</button>}</div>
    </li>)}</ul>
    <LoadMore query={list}/>
    {connecting && <ConnectDialog {...props} title={reconnectLabel} onClose={()=>setConnecting(false)}/>}
    {removing && <ConfirmDialog title="Disconnect repository" message={`${removing.owner_name}/${removing.repo_name} can no longer be used in this workspace. History stays, and nothing changes on GitHub.`} action="Disconnect" busy={disconnect.isPending} error={disconnect.error} onConfirm={()=>disconnect.mutate(removing.id)} onDismiss={()=>setRemoving(null)}/>}
  </section>;
}

function ConnectDialog({workspaceId,profile,onProfile,onClose,title}:PanelProps&{onClose:()=>void;title:string}) {
  const client=useQueryClient();
  const [search,setSearch]=useState('');
  const key=['available',profile.user.id,workspaceId];
  const list=usePages<Candidate>(key,`workspaces/${workspaceId}/repositories/available`);
  const install=useQuery({queryKey:['installation-url',profile.user.id,workspaceId],queryFn:()=>api<{url:string}>(`workspaces/${workspaceId}/github/installation-url`)});
  const connect=useMutation({mutationFn:(item:Candidate)=>withCurrentSession(profile,onProfile,csrf=>api<Repository>(`workspaces/${workspaceId}/repositories`,{method:'POST',body:{github_repo_id:item.github_repo_id,github_installation_id:item.github_installation_id},csrf})),
    onSuccess:()=>Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:['repositories',profile.user.id,workspaceId]})])});
  const shown=list.items.filter(item=>`${item.owner_name}/${item.repo_name}`.toLowerCase().includes(search.trim().toLowerCase()));
  return <Dialog title={title} busy={connect.isPending} onDismiss={onClose}>
    <p className="item-meta">Repositories already associated with this workspace can be reconnected when the Refline GitHub App is installed.</p>
    <label htmlFor="repository-search">Search loaded repositories</label><input id="repository-search" type="search" value={search} onChange={event=>setSearch(event.target.value)}/>
    {list.isPending && <LoadingState inline label="Loading repositories…"/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && shown.length===0 && <p role="status" className="item-meta">{list.items.length===0?'No repositories are available. Install the GitHub App or choose more repositories, then refresh.':'No loaded repository matches.'}</p>}
    <ul className="item-list">{shown.map(item=>{const name=`${item.owner_name}/${item.repo_name}`;return <li key={item.github_repo_id}><span>{name}</span><button type="button" className="secondary-button" aria-label={`Connect ${name}`} disabled={connect.isPending} onClick={()=>connect.mutate(item)}>{connect.isPending&&connect.variables.github_repo_id===item.github_repo_id?'Connecting…':'Connect'}</button></li>;})}</ul>
    <LoadMore query={list}/>
    <RequestError error={connect.error}/>
    <RequestError error={install.error}/>
    <div className="dialog-actions">
      {install.data && <a className="secondary-button" href={install.data.url} target="_blank" rel="noreferrer">Manage GitHub App</a>}
      <button type="button" className="secondary-button" disabled={list.isFetching} onClick={()=>list.refetch()}>Refresh</button>
      <button type="button" className="primary-button" disabled={connect.isPending} onClick={onClose}>Done</button>
    </div>
  </Dialog>;
}
