'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Candidate,type PanelProps,type Repository } from '../auth/api';

const stateLabels={active:'Connected',unavailable:'Unavailable on GitHub',disconnected:'Disconnected'} as const;

export function RepositoriesPanel(props:PanelProps) {
  const {workspaceId,role,profile,onProfile}=props;
  const client=useQueryClient();
  const manager=role==='owner'||role==='admin';
  const [connecting,setConnecting]=useState(false);
  const [removing,setRemoving]=useState<Repository|null>(null);
  const key=['repositories',profile.user.id,workspaceId];
  const list=usePages<Repository>(key,`workspaces/${workspaceId}/repositories`);
  const disconnect=useMutation({mutationFn:(id:string)=>withCurrentSession(profile,onProfile,csrf=>api<Repository>(`repositories/${id}`,{method:'DELETE',csrf})),onSuccess:async()=>{setRemoving(null);await client.invalidateQueries({queryKey:key});}});
  return <section aria-labelledby="repositories-title">
    <div className="workspace-heading"><h2 id="repositories-title">Repositories</h2>{manager && <button className="primary-button" onClick={()=>setConnecting(true)}>Connect repository</button>}</div>
    {list.isPending && <p role="status">Loading repositories…</p>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess && list.items.length===0 && !list.hasNextPage && <div className="workspace-state"><h3>No repositories to show</h3><p>{manager?'Connect a GitHub repository to use it in this workspace.':'You can see connected repositories that your GitHub account can access.'}</p></div>}
    <ul className="item-list">{list.items.map(repository=><li key={repository.id}>
      <div><a href={repository.html_url} target="_blank" rel="noreferrer">{repository.owner_name}/{repository.repo_name}</a><p className="item-meta">{stateLabels[repository.state]}{repository.default_branch && <> · <code>{repository.default_branch}</code></>}</p></div>
      {manager && <button className="secondary-button" aria-label={`Disconnect ${repository.owner_name}/${repository.repo_name}`} onClick={()=>{disconnect.reset();setRemoving(repository);}}>Disconnect</button>}
    </li>)}</ul>
    <LoadMore query={list}/>
    {connecting && <ConnectDialog {...props} onClose={()=>setConnecting(false)}/>}
    {removing && <ConfirmDialog title="Disconnect repository" message={`${removing.owner_name}/${removing.repo_name} can no longer be used in this workspace. History stays, and nothing changes on GitHub.`} action="Disconnect" busy={disconnect.isPending} error={disconnect.error} onConfirm={()=>disconnect.mutate(removing.id)} onDismiss={()=>setRemoving(null)}/>}
  </section>;
}

function ConnectDialog({workspaceId,profile,onProfile,onClose}:PanelProps&{onClose:()=>void}) {
  const client=useQueryClient();
  const [search,setSearch]=useState('');
  const key=['available',profile.user.id,workspaceId];
  const list=usePages<Candidate>(key,`workspaces/${workspaceId}/repositories/available`);
  const install=useQuery({queryKey:['installation-url',profile.user.id,workspaceId],queryFn:()=>api<{url:string}>(`workspaces/${workspaceId}/github/installation-url`)});
  const connect=useMutation({mutationFn:(item:Candidate)=>withCurrentSession(profile,onProfile,csrf=>api<Repository>(`workspaces/${workspaceId}/repositories`,{method:'POST',body:{github_repo_id:item.github_repo_id,github_installation_id:item.github_installation_id},csrf})),
    onSuccess:()=>Promise.all([client.invalidateQueries({queryKey:key}),client.invalidateQueries({queryKey:['repositories',profile.user.id,workspaceId]})])});
  const shown=list.items.filter(item=>`${item.owner_name}/${item.repo_name}`.toLowerCase().includes(search.trim().toLowerCase()));
  return <Dialog title="Connect repository" busy={connect.isPending} onDismiss={onClose}>
    <p className="item-meta">Only repositories where the Refline GitHub App is installed are listed.</p>
    <label htmlFor="repository-search">Search loaded repositories</label><input id="repository-search" type="search" value={search} onChange={event=>setSearch(event.target.value)}/>
    {list.isPending && <p role="status">Loading repositories…</p>}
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
