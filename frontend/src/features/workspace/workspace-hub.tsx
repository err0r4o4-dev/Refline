'use client';

import { useQuery } from '@tanstack/react-query';
import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import { ThemeToggle } from '@/components/theme-toggle';
import { usePages } from '@/lib/use-pages';
import { ActivityPanel } from '../activity/activity-panel';
import { api,type Profile,type Repository,type Workspace } from '../auth/api';
import { BranchesPanel } from '../branches/branches-panel';
import { MembersPanel } from '../members/members-panel';
import { OverviewPanel } from '../overview/overview-panel';
import { RepositoriesPanel } from '../repository/repositories-panel';
import { TasksPanel } from '../tasks/tasks-panel';
import { useAccount } from './account-header';
import { recordOpened } from './last-opened';
import type { Section } from './sections';
import { SettingsPanel } from './settings-panel';
import { WorkspaceNav } from './workspace-nav';

export function WorkspaceHub({initialProfile,id,section,taskId}:{initialProfile:Profile;id:string;section:Section;taskId?:string}) {
  const [profile,setProfile]=useState(initialProfile);
  const [collapsed,setCollapsed]=useState(false);
  const [menuOpen,setMenuOpen]=useState(false);
  const [search,setSearch]=useState('');
  const [repository,setRepository]=useState('');
  const account=useAccount({profile,onProfile:setProfile});
  const workspace=useQuery({queryKey:['workspace',profile.user.id,id],queryFn:()=>api<Workspace>(`workspaces/${id}`)});
  const loaded=workspace.isSuccess;
  const userId=profile.user.id;
  useEffect(()=>{if(loaded)recordOpened(userId,id);},[loaded,userId,id]);
  const props={workspaceId:id,role:workspace.data?.role??'viewer',profile,onProfile:setProfile};
  const tasks=section==='board'||section==='my-tasks';
  const nav={id,workspace:workspace.data,section,profile,account};
  return <div className="hub">
    {!collapsed&&<aside className="sidebar" aria-label="Sidebar"><WorkspaceNav {...nav}/></aside>}
    <div className="hub-body">
      <header className="topbar">
        <div className="breadcrumb">
          <button type="button" className="icon-button sidebar-toggle" aria-expanded={!collapsed} onClick={()=>setCollapsed(value=>!value)}><Icon name="menu"/><span className="sr-only">Toggle sidebar</span></button>
          <button type="button" className="icon-button menu-toggle" aria-haspopup="dialog" onClick={()=>setMenuOpen(true)}><Icon name="menu"/><span className="sr-only">Open menu</span></button>
          {workspace.data&&<span className="breadcrumb-workspace">{workspace.data.name}</span>}
          {workspace.data&&(tasks||section==='branches')&&<><span className="breadcrumb-divider" aria-hidden="true">/</span><RepositorySelect all={tasks} workspaceId={id} profile={profile} value={repository} onChange={setRepository}/></>}
        </div>
        <div className="topbar-actions">
          {tasks&&<TaskSearch value={search} onChange={setSearch}/>}
          <ThemeToggle disabled={account.changeTheme.isPending} onChange={theme=>account.changeTheme.mutate(theme)}/>
        </div>
        <RequestError error={account.changeTheme.error}/><RequestError error={account.logout.error}/>
      </header>
      <main className="hub-main">
        {workspace.isPending&&<p role="status" className="hub-page">Loading workspace…</p>}
        {workspace.error&&<div className="hub-page"><RequestError error={workspace.error} onRetry={()=>workspace.refetch()}/></div>}
        {workspace.data&&(tasks
          ?<TasksPanel {...props} branchTemplate={workspace.data.branch_template} key={section} mine={section==='my-tasks'} search={search} onSearch={setSearch} repository={repository} initialTask={taskId}/>
          :<div className="hub-page">
            {section==='overview'&&<OverviewPanel {...props}/>}
            {section==='branches'&&<BranchesPanel {...props} repository={repository}/>}
            {section==='settings'&&<SettingsPanel {...props} account={account}/>}
            {section==='repositories'&&<RepositoriesPanel {...props}/>}
            {section==='members'&&<MembersPanel {...props}/>}
            {section==='activity'&&<ActivityPanel {...props}/>}
          </div>)}
      </main>
    </div>
    {menuOpen&&<Dialog title="Menu" className="nav-drawer" closable={false} onDismiss={()=>setMenuOpen(false)}>
      <button type="button" className="icon-button nav-drawer-close" onClick={()=>setMenuOpen(false)}><Icon name="close"/><span className="sr-only">Close menu</span></button>
      <WorkspaceNav {...nav} onNavigate={()=>setMenuOpen(false)}/>
    </Dialog>}
  </div>;
}

// Uses the same query as the panel, which reports its errors and loads further pages.
function RepositorySelect({all,workspaceId,profile,value,onChange}:{all:boolean;workspaceId:string;profile:Profile;value:string;onChange:(id:string)=>void}) {
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  // Branches belong to one repository, so without a choice the panel shows the first active one.
  const first=repositories.items.find(item=>item.state==='active');
  return <select className="breadcrumb-repository" aria-label="Repository" value={value} onChange={event=>onChange(event.target.value)}>{all?<option value="">All repositories</option>:!value&&<option value="">{first?`${first.owner_name}/${first.repo_name}`:'No repository'}</option>}{repositories.items.filter(item=>all||(item.state==='active'&&(!!value||item.id!==first?.id))).map(item=><option key={item.id} value={item.id}>{item.owner_name}/{item.repo_name}</option>)}</select>;
}

function TaskSearch({value,onChange}:{value:string;onChange:(value:string)=>void}) {
  const input=useRef<HTMLInputElement>(null);
  useEffect(()=>{
    function shortcut(event:KeyboardEvent){
      if(!(event.ctrlKey||event.metaKey)||event.shiftKey||event.altKey||event.key.toLowerCase()!=='k'||document.querySelector('dialog[open]'))return;
      event.preventDefault();input.current?.focus();
    }
    document.addEventListener('keydown',shortcut);
    return ()=>document.removeEventListener('keydown',shortcut);
  },[]);
  return <div className="search-box"><Icon name="search"/><input ref={input} type="search" aria-label="Search tasks" aria-keyshortcuts="Control+K Meta+K" placeholder="Search" value={value} maxLength={160} onChange={event=>onChange(event.target.value)}/><kbd aria-hidden="true">Ctrl K</kbd></div>;
}
