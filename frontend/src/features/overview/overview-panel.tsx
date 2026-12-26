'use client';

import Link from 'next/link';
import type { ReactNode } from 'react';
import { LoadingState } from '@/components/loading-state';
import { Icon,type IconName } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { ActivityItem } from '../activity/activity-feed';
import type { Activity,Member,PanelProps,Repository } from '../auth/api';
import { NewTaskButton } from '../tasks/new-task-button';
import { WorkspaceMembers } from '../workspace/workspace-members';
import { PriorityBadge,StatusIcon } from '../tasks/task-badges';
import { sortTasks,taskStatusKeys,type Status,type Task } from '../tasks/task-model';

const shown=5;

export function OverviewPanel(props:PanelProps) {
  const {workspaceId,profile}=props;
  const t=useT();
  const base=`workspaces/${workspaceId}`;
  const tasks=usePages<Task>(['tasks',profile.user.id,workspaceId,'overview'],`${base}/tasks?limit=100`);
  const mine=usePages<Task>(['tasks',profile.user.id,workspaceId,'overview-mine'],`${base}/tasks?assigned_to_me=true&limit=100`);
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`${base}/repositories`);
  const activity=usePages<Activity>(['activity',profile.user.id,workspaceId,''],`${base}/activity`);
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`${base}/members`);
  // Only loaded pages can be counted, so a count that may be higher carries a plus sign.
  const count=(query:{isSuccess:boolean;hasNextPage:boolean;incomplete:boolean},value:number)=>query.isSuccess?`${value}${query.hasNextPage||query.incomplete?'+':''}`:'–';
  const status=(value:Status)=>count(tasks,tasks.items.filter(task=>task.status===value).length);
  const open=sortTasks(mine.items.filter(task=>task.status!=='done'),'due_date').slice(0,shown);
  const link=(section:string)=>`/workspaces/${workspaceId}/${section}`;
  return <section aria-labelledby="overview-title">
    <div className="workspace-heading"><h1 id="overview-title">{t('nav.overview')}</h1><div className="heading-actions"><WorkspaceMembers workspaceId={workspaceId} profile={profile}/><NewTaskButton {...props}/></div></div>
    <RequestError error={tasks.error} onRetry={()=>tasks.refetch()}/>
    <dl className="stats">
      <Stat label={t('overview.completed')} value={status('done')}><StatusIcon status="done"/></Stat>
      <Stat label={t('status.merged')} value={status('merged')}><StatusIcon status="merged"/></Stat>
      <Stat label={t('status.in_progress')} value={status('in_progress')}><StatusIcon status="in_progress"/></Stat>
      <Stat label={t('status.todo')} value={status('todo')}><StatusIcon status="todo"/></Stat>
      <Stat label={t('overview.repositories')} value={count(repositories,repositories.items.filter(item=>item.state==='active').length)}><Icon name="database"/></Stat>
    </dl>
    {(tasks.incomplete||mine.incomplete)&&<p role="status" className="task-notice">{t('overview.incomplete')}</p>}
    <div className="overview-grid">
      <Card title={t('overview.recent')} icon="activity" href={link('activity')}>
        {activity.isPending&&<LoadingState inline label={t('overview.loadingActivity')}/>}<RequestError error={activity.error} onRetry={()=>activity.refetch()}/>
        {activity.isSuccess&&!activity.items.length&&<p className="item-meta">{t('overview.noActivity')}</p>}
        <ol>{activity.items.slice(0,shown).map(item=><ActivityItem key={item.id} item={item} members={members.items} showDate/>)}</ol>
      </Card>
      <Card title={t('nav.myTasks')} icon="checkSquare" href={link('my-tasks')}>
        {mine.isPending&&<LoadingState inline label={t('overview.loadingTasks')}/>}<RequestError error={mine.error} onRetry={()=>mine.refetch()}/>
        {mine.isSuccess&&!open.length&&<p className="item-meta">{t('overview.noOpen')}</p>}
        <ul className="overview-tasks">{open.map(task=><li key={task.id}><span className="item-meta">{task.display_id}</span><Link href={`${link('my-tasks')}?task=${task.id}`}>{task.title}</Link><PriorityBadge priority={task.priority}/><span className="chip"><StatusIcon status={task.status}/>{t(taskStatusKeys[task.status])}</span></li>)}</ul>
      </Card>
    </div>
  </section>;
}

function Stat({label,value,children}:{label:string;value:string;children:ReactNode}) {
  return <div className="panel-card stat">{children}<dt>{label}</dt><dd>{value}</dd></div>;
}

function Card({title,icon,href,children}:{title:string;icon:IconName;href:string;children:ReactNode}) {
  const t=useT();
  return <section className="panel-card" aria-label={title}><header className="card-header"><h2><Icon name={icon}/>{title}</h2><Link href={href}>{t('overview.viewAll')}<span className="sr-only"> {title.toLowerCase()}</span><Icon name="arrowRight"/></Link></header>{children}</section>;
}
