'use client';

import { useState } from 'react';
import { Icon,type IconName } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { useLocale,useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import type { Activity,Member,PanelProps } from '../auth/api';
import { NewTaskButton } from '../tasks/new-task-button';
import { WorkspaceMembers } from '../workspace/workspace-members';
import { ActivityItem,groupByDay } from './activity-feed';

const filters:{id:string;label:'activity.filter.all'|'activity.filter.tasks'|'activity.filter.repositories'|'activity.filter.branches'|'activity.filter.members';icon?:IconName}[]=[{id:'',label:'activity.filter.all'},{id:'task',label:'activity.filter.tasks',icon:'checkSquare'},{id:'repository',label:'activity.filter.repositories',icon:'database'},{id:'branch',label:'activity.filter.branches',icon:'branch'},{id:'member',label:'activity.filter.members',icon:'users'}];

export function ActivityPanel(props:PanelProps) {
  const {workspaceId,profile}=props;
  const t=useT();
  const {locale}=useLocale();
  const [type,setType]=useState('');
  const list=usePages<Activity>(['activity',profile.user.id,workspaceId,type],`workspaces/${workspaceId}/activity${type?`?resource_type=${type}`:''}`);
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`workspaces/${workspaceId}/members`);
  return <section aria-labelledby="activity-title">
    <div className="workspace-heading"><h1 id="activity-title">{t('nav.activity')}</h1><div className="heading-actions"><WorkspaceMembers workspaceId={workspaceId} profile={profile}/><NewTaskButton {...props}/></div></div>
    <div className="filter-chips" role="group" aria-label={t('activity.type')}>{filters.map(filter=><button key={filter.id} type="button" aria-pressed={type===filter.id} onClick={()=>setType(filter.id)}>{filter.icon&&<Icon name={filter.icon}/>}{t(filter.label)}</button>)}</div>
    {list.isPending && <LoadingState inline label={t('overview.loadingActivity')}/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    <RequestError error={members.error} onRetry={()=>members.refetch()}/>
    {list.isSuccess && list.items.length===0 && !list.hasNextPage && <div className="workspace-state"><h2>{t('activity.emptyTitle')}</h2><p>{t('activity.emptyBody')}</p></div>}
    {list.items.length>0 && <div className="panel-card timeline">{groupByDay(list.items,new Date(),locale).map(group=><section key={group.day} aria-label={group.label||group.day}>
      <h2>{group.label||group.day}{group.label&&<span>{group.day}</span>}</h2>
      <ol>{group.items.map(item=><ActivityItem key={item.id} item={item} members={members.items} timeline/>)}</ol>
    </section>)}</div>}
    <LoadMore query={list}/>
  </section>;
}
