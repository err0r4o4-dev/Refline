'use client';

import { useState } from 'react';
import { Icon,type IconName } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import type { Activity,Member,PanelProps } from '../auth/api';
import { NewTaskButton } from '../tasks/new-task-button';
import { WorkspaceMembers } from '../workspace/workspace-members';
import { ActivityItem,groupByDay } from './activity-feed';

const filters:{id:string;label:string;icon?:IconName}[]=[{id:'',label:'All activity'},{id:'task',label:'Tasks',icon:'checkSquare'},{id:'repository',label:'Repositories',icon:'database'},{id:'branch',label:'Branches',icon:'branch'},{id:'member',label:'Members',icon:'users'}];

export function ActivityPanel(props:PanelProps) {
  const {workspaceId,profile}=props;
  const [type,setType]=useState('');
  const list=usePages<Activity>(['activity',profile.user.id,workspaceId,type],`workspaces/${workspaceId}/activity${type?`?resource_type=${type}`:''}`);
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`workspaces/${workspaceId}/members`);
  return <section aria-labelledby="activity-title">
    <div className="workspace-heading"><h1 id="activity-title">Activity</h1><div className="heading-actions"><WorkspaceMembers workspaceId={workspaceId} profile={profile}/><NewTaskButton {...props}/></div></div>
    <div className="filter-chips" role="group" aria-label="Activity type">{filters.map(filter=><button key={filter.id} type="button" aria-pressed={type===filter.id} onClick={()=>setType(filter.id)}>{filter.icon&&<Icon name={filter.icon}/>}{filter.label}</button>)}</div>
    {list.isPending && <LoadingState inline label="Loading activity…"/>}
    <RequestError error={list.error} onRetry={()=>list.refetch()}/>
    <RequestError error={members.error} onRetry={()=>members.refetch()}/>
    {list.isSuccess && list.items.length===0 && !list.hasNextPage && <div className="workspace-state"><h2>No activity to show</h2><p>Changes to tasks, repositories, branches and members appear here.</p></div>}
    {list.items.length>0 && <div className="panel-card timeline">{groupByDay(list.items).map(group=><section key={group.day} aria-label={group.label||group.day}>
      <h2>{group.label||group.day}{group.label&&<span>{group.day}</span>}</h2>
      <ol>{group.items.map(item=><ActivityItem key={item.id} item={item} members={members.items}/>)}</ol>
    </section>)}</div>}
    <LoadMore query={list}/>
  </section>;
}
