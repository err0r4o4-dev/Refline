'use client';

import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { SearchField } from '@/components/search-field';
import { Tabs } from '@/components/tabs';
import type { components } from '@/lib/api-types';
import { useDebounced } from '@/lib/use-debounced';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import type { PanelProps,Repository } from '../auth/api';
import { BranchOperations,type BranchOperation } from './branch-operation';
import { BranchGlyph } from './branch-drawing';
import { denial,useBranchRules } from './branch-rules';
import { DeleteBranchDialog } from './delete-branch-dialog';
import { RestoreBranchDialog } from './restore-branch-dialog';
import { useFirstCommits } from './use-first-commits';

type RemoteBranch=components['schemas']['RemoteBranch'];

export function BranchesPanel(props:PanelProps&{repository?:Repository}) {
  const {workspaceId,profile,repository}=props;
  const t=useT();
  const [tab,setTab]=useState<'github'|'refline'>('refline');
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const selected=repository?.state==='active'?repository:undefined;
  return <section aria-labelledby="branches-title">
    <div className="workspace-heading"><h1 id="branches-title">{t('nav.branches')}</h1></div>
    {repositories.isPending&&<LoadingState inline label={t('workspace.loadingRepositories')}/>}
    <RequestError error={repositories.error} onRetry={()=>repositories.refetch()}/>
    {repositories.isSuccess&&!selected&&!repositories.hasNextPage&&<div className="workspace-state"><h2>{repository?t('repo.unavailable'):t('branches.noRepositories')}</h2><p>{t('branches.connectHint')}</p></div>}
    {selected&&<Tabs name="branches" label={t('nav.branches')} tabs={[{id:'refline',label:t('branches.tab.refline'),icon:'branch'},{id:'github',label:t('branches.tab.github'),icon:'github'}]} value={tab} onChange={setTab}>
      {tab==='github'?<BranchList key={selected.id} repository={selected} userId={profile.user.id}/>
        :<ReflineBranches key={selected.id} {...props} repository={selected}/>}
    </Tabs>}
    {!selected&&<LoadMore query={repositories}/>}
  </section>;
}

function ReflineBranches({workspaceId,profile,onProfile,role,repository}:PanelProps&{repository:Repository}) {
  const t=useT();
  const client=useQueryClient();
  const [deleting,setDeleting]=useState<{branch:BranchOperation;creator?:string}|null>(null);
  const [restoring,setRestoring]=useState<BranchOperation|null>(null);
  const user=profile.user.id,writable=role!=='viewer';
  const rules=useBranchRules(user,deleting?repository.id:undefined);
  // A hint only: without an answer, or beyond this page, GitHub itself refuses and the dialog explains it.
  const guarded=usePages<RemoteBranch>(['remote-branches',user,repository.id,{protected:true}],`repositories/${repository.id}/remote-branches?protected=true&limit=100`,writable);
  // The same request as the list below, so it is sent once.
  const path=`workspaces/${workspaceId}/branches?repository_id=${encodeURIComponent(repository.id)}`,queryKey=['branch-operations',user,workspaceId,'workspace',repository.id];
  const list=usePages<BranchOperation>(queryKey,path);
  useFirstCommits({workspaceId,profile,onProfile,role,branches:list.items,repositories:{items:[repository],complete:false},paused:!!deleting||!!restoring});
  async function refresh(){
    await Promise.all([['branch-operations',user,workspaceId],['activity',user,workspaceId],['remote-branches',user,repository.id]].map(queryKey=>client.invalidateQueries({queryKey})));
  }
  return <>
    <BranchOperations path={path} queryKey={queryKey} workspaceId={workspaceId} userId={user} repositories={[repository]} emptyMessage={t('branches.refline.none')} taskHref={task=>`/workspaces/${workspaceId}/board?task=${encodeURIComponent(task)}`} canWrite={writable} protectedNames={guarded.items.map(item=>item.name)} onDelete={(branch,creator)=>setDeleting({branch,creator})} onRestore={setRestoring}/>
    {deleting&&<DeleteBranchDialog branch={deleting.branch} creator={deleting.creator} denied={denial(t,rules.data,deleting.branch.branch_name,'delete')} profile={profile} onProfile={onProfile} onChanged={refresh} onDismiss={()=>setDeleting(null)}/>}
    {restoring&&<RestoreBranchDialog branch={restoring} profile={profile} onProfile={onProfile} onChanged={refresh} onDismiss={()=>setRestoring(null)}/>}
  </>;
}

function BranchList({repository,userId}:{repository:Repository;userId:string}) {
  const t=useT();
  const [search,setSearch]=useState('');
  const [notice,setNotice]=useState('');
  const query=useDebounced(search.trim());
  const list=usePages<RemoteBranch>(['remote-branches',userId,repository.id,query],`repositories/${repository.id}/remote-branches${query?`?q=${encodeURIComponent(query)}`:''}`);
  async function copy(name:string){
    try {await navigator.clipboard.writeText(name);setNotice(t('branches.copied',{name}));}
    catch {setNotice(t('branches.copyManual'));}
  }
  return <>
    <div className="panel-toolbar"><SearchField label={t('branches.search')} value={search} onChange={setSearch}/>
      <span className="item-meta">{repository.owner_name}/{repository.repo_name}</span>
    </div>
    {list.isPending?<LoadingState inline label={t('branches.loading')}/>:<p role="status" className="task-notice">{notice}</p>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    {list.isSuccess&&!list.items.length&&!list.hasNextPage&&<div className="workspace-state"><h2>{t('branches.none')}</h2><p>{query?t('branches.tryOther'):t('branches.noneYet')}</p></div>}
    {list.items.length>0&&<div className="remote-branch-list">
      <p className="sr-only">{t(list.items.length===1&&!list.hasNextPage?'branches.count.one':'branches.count.many',{count:`${list.items.length}${list.hasNextPage?'+':''}`})}</p>
      <ul className="data-rows">{list.items.map(branch=><li key={branch.name}>
        <BranchGlyph tone="branch" shape={branch.name===repository.default_branch?'base':'out'}/>
        <div className="branch-name"><code>{branch.name}</code>{branch.name===repository.default_branch&&<span className="chip">{t('branches.default')}</span>}{branch.protected&&<span className="chip" data-tone="accent"><Icon name="lock"/>{t('branches.protected')}</span>}</div>
        <span className="item-meta" title={t('branches.authorTitle')}>{branch.author?.name??t('branches.unknownAuthor')} · <code>{branch.sha.slice(0,7)}</code></span>
        <div className="row-actions"><button type="button" className="icon-button" title={t('branches.copyName')} onClick={()=>copy(branch.name)}><Icon name="copy"/><span className="sr-only">{t('branches.copyNamed',{name:branch.name})}</span></button><a className="icon-button" title={t('branches.openOnGithub')} href={`${repository.html_url}/tree/${branch.name.split('/').map(encodeURIComponent).join('/')}`} target="_blank" rel="noreferrer"><Icon name="external"/><span className="sr-only">{t('branches.openNamedOnGithub',{name:branch.name})}</span></a></div>
      </li>)}</ul>
    </div>}
    <LoadMore query={list}/>
  </>;
}
