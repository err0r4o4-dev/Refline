'use client';

import { useQuery } from '@tanstack/react-query';
import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { ActivityPanel } from '../activity/activity-panel';
import { api,type Profile,type Repository,type Workspace } from '../auth/api';
import { MembersPanel } from '../members/members-panel';
import { RepositoriesPanel } from '../repository/repositories-panel';
import { TasksPanel } from '../tasks/tasks-panel';
import { ThemeSelect,useAccount } from './account-header';
import type { Section } from './sections';
import { WorkspaceNav } from './workspace-nav';

export function WorkspaceHub({initialProfile,id,section}:{initialProfile:Profile;id:string;section:Section}) {
  const [profile,setProfile]=useState(initialProfile);
  const [collapsed,setCollapsed]=useState(false);
  const [menuOpen,setMenuOpen]=useState(false);
  const [search,setSearch]=useState('');
  const [repository,setRepository]=useState('');
  const account=useAccount({profile,onProfile:setProfile});
  const workspace=useQuery({queryKey:['workspace',profile.user.id,id],queryFn:()=>api<Workspace>(`workspaces/${id}`)});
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
          {workspace.data&&tasks&&<><span className="breadcrumb-divider" aria-hidden="true">/</span><RepositorySelect workspaceId={id} profile={profile} value={repository} onChange={setRepository}/></>}
        </div>
        <div className="topbar-actions">
          {tasks&&<TaskSearch value={search} onChange={setSearch}/>}
          <div className="theme-control"><Icon name="sun"/><ThemeSelect theme={profile.theme} account={account}/></div>
        </div>
        <RequestError error={account.changeTheme.error}/><RequestError error={account.logout.error}/>
      </header>
      <main className="hub-main">
        {workspace.isPending&&<p role="status" className="hub-page">Loading workspace…</p>}
        {workspace.error&&<div className="hub-page"><RequestError error={workspace.error} onRetry={()=>workspace.refetch()}/></div>}
        {workspace.data&&(tasks
          ?<TasksPanel {...props} branchTemplate={workspace.data.branch_template} key={section} mine={section==='my-tasks'} search={search} onSearch={setSearch} repository={repository}/>
          :<div className="hub-page">
            {section==='repositories'&&<RepositoriesPanel {...props}/>}
            {section==='members'&&<MembersPanel {...props}/>}
            {section==='activity'&&<ActivityPanel {...props}/>}
          </div>)}
      </main>
    </div>
    {menuOpen&&<Dialog title="Menu" className="nav-drawer" onDismiss={()=>setMenuOpen(false)}>
      <button type="button" className="icon-button nav-drawer-close" onClick={()=>setMenuOpen(false)}><Icon name="close"/><span className="sr-only">Close menu</span></button>
      <WorkspaceNav {...nav} onNavigate={()=>setMenuOpen(false)}/>
    </Dialog>}
  </div>;
}

// Uses the same query as the panel, which reports its errors and loads further pages.
function RepositorySelect({workspaceId,profile,value,onChange}:{workspaceId:string;profile:Profile;value:string;onChange:(id:string)=>void}) {
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  return <select className="breadcrumb-repository" aria-label="Repository" value={value} onChange={event=>onChange(event.target.value)}><option value="">All repositories</option>{repositories.items.map(item=><option key={item.id} value={item.id}>{item.owner_name}/{item.repo_name}</option>)}</select>;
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
