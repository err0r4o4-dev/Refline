'use client';

import Link from 'next/link';
import { useState } from 'react';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { Icon } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { ActivityItem } from '../activity/activity-feed';
import type { Activity,Member,PanelProps,Repository } from '../auth/api';
import { useWorkspaceBranches } from '../branches/use-workspace-branches';
import { NewTaskButton } from '../tasks/new-task-button';
import { WorkspaceMembers } from '../workspace/workspace-members';
import { StatusIcon } from '../tasks/task-badges';
import { localDay,taskStatusKeys,type Task } from '../tasks/task-model';
import { attention } from './attention';
import { BranchMap } from './branch-map';
import { mapRows,type MapScope } from './map-rows';

const statusStrip=['done','merged','in_progress','todo'] as const;
const attentionLimit=10;

export function OverviewPanel(props:PanelProps) {
  const {workspaceId,profile}=props;
  const t=useT();
  const base=`workspaces/${workspaceId}`;
  const [scope,setScope]=useState<MapScope>('recent');
  const [openedAt]=useState(Date.now);
  const tasks=usePages<Task>(['tasks',profile.user.id,workspaceId,'overview'],`${base}/tasks?limit=100`);
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`${base}/repositories`);
  const branches=useWorkspaceBranches(workspaceId,profile.user.id);
  const activity=usePages<Activity>(['activity',profile.user.id,workspaceId,''],`${base}/activity`);
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`${base}/members`);
  const now=Math.max(openedAt,tasks.dataUpdatedAt,branches.dataUpdatedAt);
  const taskListIncomplete=tasks.hasNextPage||tasks.incomplete;
  const needs=attention(tasks.items,localDay(new Date(now)));
  const branchesIncomplete=branches.hasNextPage||branches.incomplete;
  const repositoriesIncomplete=repositories.hasNextPage||repositories.incomplete;
  const mapLoading=branches.isPending||tasks.isPending||repositories.isPending;
  const mapError=branches.error??repositories.error;
  const link=(section:string)=>`/workspaces/${workspaceId}/${section}`;
  return <section aria-labelledby="overview-title">
    <div className="workspace-heading"><h1 id="overview-title">{t('nav.overview')}</h1><div className="heading-actions"><WorkspaceMembers workspaceId={workspaceId} profile={profile}/><NewTaskButton {...props}/></div></div>
    <RequestError error={tasks.error} onRetry={()=>tasks.refetch()}/>
    <ul className="stats">
      {statusStrip.map(status=><li key={status}><Link className="panel-card stat" href={`${link('board')}?status=${status}`}>
        <StatusIcon status={status}/>
        <dl><dt>{t(taskStatusKeys[status])}</dt><dd>{tasks.isSuccess?`${tasks.items.filter(task=>task.status===status).length}${taskListIncomplete?'+':''}`:'–'}</dd></dl>
      </Link></li>)}
    </ul>
    {tasks.incomplete&&<p role="status" className="task-notice">{t('overview.incomplete')}</p>}
    <section className="panel-card map-panel" aria-labelledby="branch-map-title">
      <header className="card-header">
        <h2 id="branch-map-title">{t('map.title')}</h2>
        <div className="map-scope">
          {(['recent','open'] as const).map(value=><button key={value} type="button" aria-pressed={scope===value} onClick={()=>setScope(value)}>{t(`map.${value}`)}</button>)}
        </div>
      </header>
      {mapError?<RequestError error={mapError} onRetry={()=>branches.error?branches.refetch():repositories.refetch()}/>
        :mapLoading?<LoadingState inline label={t('common.loading')}/>
        :<>
          <BranchMap data={mapRows({branches:branches.items,tasks:tasks.items,repositories:repositories.items,scope,now,complete:!branchesIncomplete})}
            incomplete={branchesIncomplete} repositoriesIncomplete={repositoriesIncomplete} workspaceId={workspaceId} now={now}/>
          {repositoriesIncomplete&&<div className="map-notes"><p role="status">{t('map.repositoriesIncomplete')}</p><LoadMore query={repositories}/></div>}
        </>}
    </section>
    <div className="overview-grid">
      <section className="panel-card">
        <header className="card-header"><h2>{t('attention.title')}</h2></header>
        {tasks.isPending&&<LoadingState inline label={t('common.loading')}/>}
        {!tasks.isPending&&needs.length===0&&<p className="item-meta">{t(taskListIncomplete||tasks.isError?'attention.noneLoaded':'attention.none')}</p>}
        {needs.length>0&&<ul className="attention-list">{needs.slice(0,attentionLimit).map(({task,reason,days})=><li key={task.id}>
          <Link href={`${link('board')}?task=${encodeURIComponent(task.id)}`} className="attention-row">
            <StatusIcon status={task.status}/><b>{task.title}</b>
            <span className="item-meta">{reason==='ci'?t('attention.ci'):reason==='today'?t('attention.today'):t(days===1?'attention.overdue.one':'attention.overdue.many',{count:days})}</span>
          </Link>
        </li>)}</ul>}
        {needs.length>attentionLimit&&<Link className="map-note" href={link('board')}>{t('attention.more',{count:needs.length-attentionLimit})}</Link>}
      </section>
      <section className="panel-card" aria-labelledby="overview-activity-title">
        <header className="card-header"><h2 id="overview-activity-title">{t('overview.recent')}</h2>
          <Link href={link('activity')}>{t('overview.viewAll')}<span className="sr-only">{` ${t('overview.recent')}`}</span><Icon name="arrowRight"/></Link>
        </header>
        {activity.isPending&&<LoadingState inline label={t('overview.loadingActivity')}/>}<RequestError error={activity.error} onRetry={()=>activity.refetch()}/>
        {activity.isSuccess&&!activity.items.length&&<p className="item-meta">{t('overview.noActivity')}</p>}
        {activity.items.length>0&&<ol>{activity.items.slice(0,5).map(item=><ActivityItem key={item.id} item={item} members={members.items} showDate/>)}</ol>}
      </section>
    </div>
  </section>;
}
