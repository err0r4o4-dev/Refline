'use client';

import { useQuery } from '@tanstack/react-query';
import { useRouter } from 'next/navigation';
import { useEffect,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import { ThemeToggle } from '@/components/theme-toggle';
import { usePages } from '@/lib/use-pages';
import { ActivityPanel } from '../activity/activity-panel';
import { api,type Profile,type Repository,type Workspace } from '../auth/api';
import { BranchesPanel } from '../branches/branches-panel';
import { MembersPanel } from '../members/members-panel';
import { OverviewPanel } from '../overview/overview-panel';
import { TasksPanel } from '../tasks/tasks-panel';
import type { Task } from '../tasks/task-model';
import { useAccount } from './account-header';
import { recordOpened } from './last-opened';
import type { Section } from './sections';
import { SettingsPanel } from './settings-panel';
import { WorkspaceNav } from './workspace-nav';

export function WorkspaceHub({initialProfile,id,section,taskId,settingsTab,initialRepository}:{initialProfile:Profile;id:string;section:Section;taskId?:string;settingsTab?:'integrations';initialRepository?:string}) {
  const [profile,setProfile]=useState(initialProfile);
  const [collapsed,setCollapsed]=useState(false);
  const [menuOpen,setMenuOpen]=useState(false);
  const [search,setSearch]=useState('');
  const [chosenRepository,setRepository]=useState('');
  const account=useAccount({profile,onProfile:setProfile});
  const router=useRouter();
  const workspaceList=usePages<Workspace>(['workspaces',profile.user.id],'workspaces');
  const workspace=useQuery({queryKey:['workspace',profile.user.id,id],queryFn:()=>api<Workspace>(`workspaces/${id}`)});
  const loaded=workspace.isSuccess;
  const userId=profile.user.id;
  useEffect(()=>{if(loaded)recordOpened(userId,id);},[loaded,userId,id]);
  const props={workspaceId:id,githubManaged:workspace.data?.github_managed,role:workspace.data?.role??'viewer',profile,onProfile:setProfile};
  const tasks=section==='board'||section==='my-tasks';
  const repositories=usePages<Repository>(['repositories',userId,id],`workspaces/${id}/repositories`);
  const linkedTask=useQuery({queryKey:['linked-task',userId,id,taskId],queryFn:()=>api<Task>(`tasks/${encodeURIComponent(taskId!)}`),enabled:tasks&&!!taskId});
  const linkedRepository=linkedTask.data?.workspace_id===id?linkedTask.data.repository_id:undefined;
  const requestedRepository=chosenRepository||linkedRepository||initialRepository;
  const listedRepository=repositories.items.find(item=>item.id===requestedRepository);
  const requestedDetail=useQuery({queryKey:['repository-selection',userId,id,requestedRepository],queryFn:()=>api<Repository>(`repositories/${encodeURIComponent(requestedRepository!)}`),enabled:repositories.isSuccess&&!!requestedRepository&&!listedRepository});
  const extra=requestedDetail.data?.workspace_id===id&&requestedDetail.data.id===requestedRepository&&!listedRepository?requestedDetail.data:undefined;
  const options=extra?[...repositories.items,extra]:repositories.items;
  const selectedRepository=options.find(item=>item.id===requestedRepository)??options.find(item=>item.state==='active')??options[0];
  const repository=selectedRepository?.id??'';
  const selecting=repositories.isPending||(tasks&&!!taskId&&linkedTask.isPending)||requestedDetail.isFetching&&!listedRepository&&!extra;
  const nav={id,workspace:workspace.data,section,profile,account,repository,workspaces:<WorkspaceSelect items={workspaceList.items} current={workspace.data} id={id} onChange={next=>router.push(`/workspaces/${next}/${section}`)}/>};
  return <div className="hub">
    {!collapsed&&<aside className="sidebar" aria-label="Sidebar"><WorkspaceNav {...nav}/></aside>}
    <div className="hub-body">
      <header className="topbar">
        <div className="breadcrumb">
          <button type="button" className="icon-button sidebar-toggle" aria-expanded={!collapsed} onClick={()=>setCollapsed(value=>!value)}><Icon name="menu"/><span className="sr-only">Toggle sidebar</span></button>
          <button type="button" className="icon-button menu-toggle" aria-haspopup="dialog" onClick={()=>setMenuOpen(true)}><Icon name="menu"/><span className="sr-only">Open menu</span></button>
          {workspace.data&&<span className="breadcrumb-workspace">{workspace.data.name}</span>}
        </div>
        <div className="topbar-actions">
          {tasks&&<TaskSearch value={search} onChange={setSearch}/>}
          <ThemeToggle disabled={account.changeTheme.isPending} onChange={theme=>account.changeTheme.mutate(theme)}/>
        </div>
        <RequestError error={account.changeTheme.error}/><RequestError error={account.logout.error}/>
      </header>
      <main className="hub-main">
        {workspace.isPending&&<LoadingState label="Loading workspace…"/>}
        {workspace.error&&<div className="hub-page"><RequestError error={workspace.error} onRetry={()=>workspace.refetch()}/></div>}
        {workspace.data&&((tasks||section==='branches')&&selecting?<LoadingState label="Loading repositories…"/>:tasks
          ?<TasksPanel {...props} branchTemplate={workspace.data.branch_template} key={section} mine={section==='my-tasks'} search={search} onSearch={setSearch} repository={repository} selectedRepository={selectedRepository} onRepositoryChange={setRepository} initialTask={taskId}/>
          :<div className="hub-page">
            {section==='overview'&&<OverviewPanel {...props}/>}
            {section==='branches'&&<BranchesPanel {...props} repository={selectedRepository}/>}
            {section==='settings'&&<SettingsPanel key={settingsTab} {...props} account={account} initialTab={settingsTab}/>}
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

function WorkspaceSelect({items,current,id,onChange}:{items:Workspace[];current?:Workspace;id:string;onChange:(id:string)=>void}) {
  const options=current&&!items.some(item=>item.id===current.id)?[current,...items]:items;
  return <select className="sidebar-repository" aria-label="Workspace" value={options.some(item=>item.id===id)?id:''} disabled={!options.length} onChange={event=>onChange(event.target.value)}>{!options.some(item=>item.id===id)&&<option value="">Loading workspace…</option>}{options.map(item=><option key={item.id} value={item.id}>{item.name}</option>)}</select>;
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
