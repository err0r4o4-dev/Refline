'use client';

import { useQuery } from '@tanstack/react-query';
import Link from 'next/link';
import { useState } from 'react';
import { RequestError } from '@/components/request-error';
import { ActivityPanel } from '../activity/activity-panel';
import { api,type Profile,type Workspace } from '../auth/api';
import { MembersPanel } from '../members/members-panel';
import { RepositoriesPanel } from '../repository/repositories-panel';
import { TasksPanel } from '../tasks/tasks-panel';
import { AccountHeader } from './account-header';
import { sections,type Section } from './sections';

export function WorkspaceHub({initialProfile,id,section}:{initialProfile:Profile;id:string;section:Section}) {
  const [profile,setProfile]=useState(initialProfile);
  const workspace=useQuery({queryKey:['workspace',profile.user.id,id],queryFn:()=>api<Workspace>(`workspaces/${id}`)});
  const props={workspaceId:id,role:workspace.data?.role??'viewer',profile,onProfile:setProfile};
  return <main className="workspace-screen">
    <AccountHeader profile={profile} onProfile={setProfile}/>
    <div className="workspace-content hub-shell">
      <Link className="secondary-link" href="/workspaces">All workspaces</Link>
      {workspace.isPending && <p role="status">Loading workspace…</p>}
      <RequestError error={workspace.error} onRetry={()=>workspace.refetch()}/>
      {workspace.data && <>
        <h1 className="hub-title">{workspace.data.name}</h1>
        <div className="hub-layout"><nav className="hub-nav" aria-label="Workspace">{sections.map(item=><Link key={item.id} href={`/workspaces/${id}/${item.id}`} aria-current={item.id===section?'page':undefined}>{item.label}</Link>)}</nav>
        <div className="hub-main">
        {(section==='board'||section==='my-tasks') && <TasksPanel {...props} branchTemplate={workspace.data.branch_template} key={section} mine={section==='my-tasks'}/>}
        {section==='repositories' && <RepositoriesPanel {...props}/>}
        {section==='members' && <MembersPanel {...props}/>}
        {section==='activity' && <ActivityPanel {...props}/>}</div></div>
      </>}
    </div>
  </main>;
}
