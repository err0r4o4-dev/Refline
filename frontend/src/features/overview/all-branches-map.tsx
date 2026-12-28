'use client';

import { useState } from 'react';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import { useDebounced } from '@/lib/use-debounced';
import { usePages } from '@/lib/use-pages';
import type { Repository } from '../auth/api';
import type { BranchOperation } from '../branches/branch-operation';
import { byNewest,isLive } from '../branches/branch-state';
import { githubURL } from '../branches/github-url';

type RemoteBranch=components['schemas']['RemoteBranch'];
type BranchLane={name:string;y:number;base?:BranchLane;depth:number;merged:boolean;isDefault:boolean;recorded:boolean;description:string;href:string|null};

export function AllBranchesMap({repository,userId,branches,recordsIncomplete}:{repository:Repository;userId:string;branches:BranchOperation[];recordsIncomplete:boolean}) {
  const t=useT();
  const [search,setSearch]=useState('');
  const query=useDebounced(search.trim());
  const remote=usePages<RemoteBranch>(['remote-branches',userId,repository.id,query],`repositories/${encodeURIComponent(repository.id)}/remote-branches${query?`?q=${encodeURIComponent(query)}`:''}`);
  const operations=new Map<string,BranchOperation>();
  for(const branch of branches.filter(item=>item.repository_id===repository.id).sort(byNewest)){
    if(!operations.has(branch.branch_name))operations.set(branch.branch_name,branch);
  }
  const unique=new Map(remote.items.map(branch=>[branch.name,branch]));
  const names=[...unique.keys()].sort((a,b)=>Number(b===repository.default_branch)-Number(a===repository.default_branch)||a.localeCompare(b));
  const repoUrl=githubURL(repository.html_url)?.href.replace(/\/$/,'');
  const lanes=new Map<string,BranchLane>();
  const visiting=new Set<string>();
  // Place each visible base before its children. A base omitted by search or pagination is still useful as context.
  function addLane(name:string) {
    if(lanes.has(name)||visiting.has(name))return;
    visiting.add(name);
    const branch=unique.get(name);
    const operation=branch?operations.get(name):undefined;
    const baseName=operation&&isLive(operation)&&operation.base_branch!==name?operation.base_branch:null;
    if(baseName)addLane(baseName);
    const base=baseName?lanes.get(baseName):undefined;
    const pull=operation?.pull_request;
    const merged=!!baseName&&pull?.state==='merged'&&pull.head_sha===branch?.sha&&!!pull.merged_at;
    const isDefault=name===repository.default_branch;
    const recorded=!branch;
    const description=baseName?t(merged?'map.mergedInto':'map.base',{base:baseName}):recorded?t('map.recordedBase'):isDefault?t('map.defaultBranch'):t('map.baseUnknown');
    lanes.set(name,{name,y:lanes.size+.5,base,depth:base?base.depth+1:0,merged,isDefault,recorded,description,
      href:repoUrl&&branch?`${repoUrl}/tree/${name.split('/').map(encodeURIComponent).join('/')}`:null});
    visiting.delete(name);
  }
  names.forEach(addLane);
  const rows=[...lanes.values()];
  const step=Math.min(20,60/Math.max(1,...rows.map(row=>row.depth)));

  return <>
    <div className="panel-toolbar all-branch-search"><SearchField label={t('branches.search')} value={search} onChange={setSearch}/></div>
    {remote.isPending&&<LoadingState inline label={t('branches.loading')}/>}
    <RequestError error={remote.error} onRetry={()=>remote.isFetchNextPageError?remote.fetchNextPage():remote.refetch()}/>
    {remote.isSuccess&&!remote.hasNextPage&&!rows.length&&<p role="status" className="item-meta">{t(query?'branches.tryOther':'branches.noneYet')}</p>}
    {rows.length>0&&<div className="all-branch-map">
      <svg aria-hidden="true" focusable="false" className="all-branch-lines" viewBox={`0 0 100 ${rows.length}`} preserveAspectRatio="none">
        {rows.map(({name,y,base,depth,isDefault,recorded,merged},index)=>{
          const x=3+depth*step;
          const start=x-step*(.8-(index%3)*.15);
          const turn=(x+start)/2;
          const path=base?`M${start} ${base.y}C${turn} ${base.y} ${turn} ${y} ${x} ${y}H97`:`M3 ${y}H97`;
          return <g key={name} data-tone={merged?'merged':base?'open':'branch'}>
            <path className={isDefault&&!recorded?'main-line':'lane'} data-branch={name} data-dash={recorded||undefined} data-connection={base?'fork':undefined} vectorEffect="non-scaling-stroke" d={path}/>
            {merged&&base&&<path className="lane" data-connection="merge" vectorEffect="non-scaling-stroke" d={`M72 ${y}C82 ${y} 82 ${base.y} 92 ${base.y}`}/>}
          </g>;
        })}
      </svg>
      <ul aria-label={t('map.all')}>
        {rows.map(({name,href,isDefault,description})=><li className="all-branch-row" key={name} data-default={isDefault||undefined}>
          {href?<a href={href} target="_blank" rel="noreferrer" className="all-branch-label" title={name}><code>{name}</code><small>{description}</small></a>
            :<span className="all-branch-label" title={name}><code>{name}</code><small>{description}</small></span>}
        </li>)}
      </ul>
    </div>}
    {rows.length>0&&recordsIncomplete&&<p role="status" className="item-meta">{t('map.relationshipsIncomplete')}</p>}
    <LoadMore query={remote}/>
  </>;
}
