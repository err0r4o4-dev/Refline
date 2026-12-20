'use client';

import { useState } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import type { components } from '@/lib/api-types';
import { useDebounced } from '@/lib/use-debounced';
import { usePages } from '@/lib/use-pages';
import type { PanelProps,Repository } from '../auth/api';
import { BranchOperations } from './branch-operation';

type RemoteBranch=components['schemas']['RemoteBranch'];

export function BranchesPanel({workspaceId,profile,repository}:PanelProps&{repository?:Repository}) {
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const selected=repository?.state==='active'?repository:undefined;
  const options=repository&&!repositories.items.some(item=>item.id===repository.id)?[...repositories.items,repository]:repositories.items;
  return <section aria-labelledby="branches-title">
    <div className="workspace-heading"><h1 id="branches-title">Branches</h1></div>
    <section className="panel-card branch-history" aria-label="Task-linked branches"><header className="card-header"><h2><Icon name="branch"/>Task-linked branches</h2></header><BranchOperations path={`workspaces/${workspaceId}/branches${repository?`?repository_id=${encodeURIComponent(repository.id)}`:''}`} queryKey={['branch-operations',profile.user.id,workspaceId,'workspace',repository?.id??'']} workspaceId={workspaceId} userId={profile.user.id} repositories={options}/></section>
    {repositories.isPending&&<LoadingState inline label="Loading repositories…"/>}
    <RequestError error={repositories.error} onRetry={()=>repositories.refetch()}/>
    {repositories.isSuccess&&!selected&&!repositories.hasNextPage&&<div className="workspace-state"><h2>{repository?'Repository unavailable':'No connected repositories'}</h2><p>Connect a GitHub repository to see its branches.</p></div>}
    {selected&&<BranchList key={selected.id} repository={selected} userId={profile.user.id}/>}
    {!selected&&<LoadMore query={repositories}/>}
  </section>;
}

function BranchList({repository,userId}:{repository:Repository;userId:string}) {
  const [search,setSearch]=useState('');
  const [notice,setNotice]=useState('');
  const query=useDebounced(search.trim());
  const list=usePages<RemoteBranch>(['remote-branches',userId,repository.id,query],`repositories/${repository.id}/remote-branches${query?`?q=${encodeURIComponent(query)}`:''}`);
  async function copy(name:string){
    try {await navigator.clipboard.writeText(name);setNotice(`Copied ${name}`);}
    catch {setNotice('Select and copy the branch name manually.');}
  }
  return <>
    <div className="panel-toolbar"><SearchField label="Search branches" value={search} onChange={setSearch}/></div>
    {list.isPending?<LoadingState inline label="Loading branches…"/>:<p role="status" className="task-notice">{notice}</p>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess&&!list.items.length&&!list.hasNextPage&&<div className="workspace-state"><h2>No branches found</h2><p>{query?'Try another search.':'This repository has no branches yet.'}</p></div>}
    {list.items.length>0&&<div className="panel-card">
      <header className="card-header"><h2><Icon name="branch"/>{repository.owner_name}/{repository.repo_name}</h2><span className="item-meta">{list.items.length}{list.hasNextPage?'+':''} {list.items.length===1&&!list.hasNextPage?'branch':'branches'}</span></header>
      <ul className="data-rows">{list.items.map(branch=><li key={branch.name}>
        <div className="branch-name"><Icon name="branch"/><code>{branch.name}</code></div>
        <div className="row-chips">{branch.name===repository.default_branch&&<span className="chip">Default</span>}{branch.protected&&<span className="chip" data-tone="accent"><Icon name="lock"/>Protected</span>}</div>
        <span className="item-meta" title="Author of the latest commit">{branch.author?.name??'Unknown author'} · <code>{branch.sha.slice(0,7)}</code></span>
        <div className="row-actions"><button type="button" className="icon-button" title="Copy branch name" onClick={()=>copy(branch.name)}><Icon name="copy"/><span className="sr-only">Copy {branch.name}</span></button><a className="icon-button" title="Open on GitHub" href={`${repository.html_url}/tree/${branch.name.split('/').map(encodeURIComponent).join('/')}`} target="_blank" rel="noreferrer"><Icon name="external"/><span className="sr-only">Open {branch.name} on GitHub</span></a></div>
      </li>)}</ul>
    </div>}
    <LoadMore query={list}/>
  </>;
}
