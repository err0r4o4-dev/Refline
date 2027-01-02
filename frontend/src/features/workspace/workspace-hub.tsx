'use client';

import { useQuery } from '@tanstack/react-query';
import { useEffect,useEffectEvent,useRef,useState } from 'react';
import { Dialog } from '@/components/dialog';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LocaleToggle } from '@/components/locale-toggle';
import { RequestError } from '@/components/request-error';
import { ThemeToggle } from '@/components/theme-toggle';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { ActivityPanel } from '../activity/activity-panel';
import { api,type Profile,type Repository,type Workspace } from '../auth/api';
import { BranchesPanel } from '../branches/branches-panel';
import { MembersPanel } from '../members/members-panel';
import { OverviewPanel } from '../overview/overview-panel';
import { TasksPanel } from '../tasks/tasks-panel';
import type { Task } from '../tasks/task-model';
import { useTaskFilters } from '../tasks/use-task-filters';
import { useAccount } from './account-header';
import { useKeptFocus } from './keep-focus';
import { recordOpened } from './last-opened';
import type { Section,SettingsTab } from './sections';
import { SettingsPanel } from './settings-panel';
import { useSidebarChoice } from './use-sidebar-choice';
import { WorkspaceNav } from './workspace-nav';
import { WorkspaceSwitcher } from './workspace-switcher';
import { WorkspaceMembers } from './workspace-members';

export function WorkspaceHub({initialProfile,id,section,taskId,settingsTab,membersTab,initialCollapsed=false}:{initialProfile:Profile;id:string;section:Section;taskId?:string;settingsTab?:SettingsTab;membersTab?:'invites';initialCollapsed?:boolean}) {
  const t=useT();
  const [profile,setProfile]=useState(initialProfile);
  const [collapsed,setCollapsed]=useSidebarChoice(initialCollapsed);
  const [menuOpen,setMenuOpen]=useState(false);
  const {filters,repository:namedRepository,change:changeFilters}=useTaskFilters(section==='my-tasks');
  const [repositoryChosen,setRepositoryChosen]=useState(false);
  const account=useAccount({profile,onProfile:setProfile});
  const workspaceList=usePages<Workspace>(['workspaces',profile.user.id],'workspaces');
  const workspace=useQuery({queryKey:['workspace',profile.user.id,id],queryFn:()=>api<Workspace>(`workspaces/${id}`)});
  const main=useKeptFocus(id,section);
  const loaded=workspace.isSuccess;
  const userId=profile.user.id;
  useEffect(()=>{if(loaded)recordOpened(userId,id);},[loaded,userId,id]);
  const props={workspaceId:id,githubManaged:workspace.data?.github_managed,role:workspace.data?.role??'viewer',profile,onProfile:setProfile};
  const tasks=section==='board'||section==='my-tasks';
  const repositories=usePages<Repository>(['repositories',userId,id],`workspaces/${id}/repositories`);
  // The key starts like the task lists, so every task change also refreshes the linked task.
  const linkedTask=useQuery({queryKey:['tasks',userId,id,'linked',taskId],queryFn:()=>api<Task>(`tasks/${encodeURIComponent(taskId!)}`),enabled:tasks&&!!taskId});
  const linkedRepository=linkedTask.data?.workspace_id===id?linkedTask.data.repository_id:undefined;
  // A linked task may have moved since the link was made, so it decides until the user selects a repository.
  const requestedRepository=repositoryChosen?namedRepository||linkedRepository:linkedRepository||namedRepository;
  const listedRepository=repositories.items.find(item=>item.id===requestedRepository);
  const requestedDetail=useQuery({queryKey:['repository-selection',userId,id,requestedRepository],queryFn:()=>api<Repository>(`repositories/${encodeURIComponent(requestedRepository!)}`),enabled:repositories.isSuccess&&!!requestedRepository&&!listedRepository});
  const extra=requestedDetail.data?.workspace_id===id&&requestedDetail.data.id===requestedRepository&&!listedRepository?requestedDetail.data:undefined;
  const options=extra?[...repositories.items,extra]:repositories.items;
  const selectedRepository=options.find(item=>item.id===requestedRepository)??options.find(item=>item.state==='active')??options[0];
  const repository=selectedRepository?.id??'';
  // A cached copy can be older than the archiving of the task, and the panel chooses its view only once.
  const selecting=repositories.isPending||(tasks&&!!taskId&&(linkedTask.isPending||linkedTask.isFetching&&!linkedTask.isFetchedAfterMount))||requestedDetail.isFetching&&!listedRepository&&!extra;
  function selectRepository(id:string){setRepositoryChosen(true);changeFilters({},id);}
  const nav={id,workspace:workspace.data,section,profile,account,repository,workspaces:<WorkspaceSwitcher items={workspaceList.items} current={workspace.data} id={id} section={section}>
    {workspace.data&&(tasks||section==='overview'||section==='activity')&&<WorkspaceMembers workspaceId={id} profile={profile}/>}
  </WorkspaceSwitcher>};
  return <div className="hub">
    <aside className="sidebar" aria-label={t('nav.sidebar')} data-collapsed={collapsed||undefined}><WorkspaceNav {...nav} collapsed={collapsed}/></aside>
    <div className="hub-body">
      <header className="topbar">
        <div className="breadcrumb">
          <button type="button" className="icon-button sidebar-toggle" aria-expanded={!collapsed} onClick={()=>setCollapsed(!collapsed)}><Icon name="sidebar"/><span className="sr-only">{t('nav.toggleSidebar')}</span></button>
          <button type="button" className="icon-button menu-toggle" aria-haspopup="dialog" onClick={()=>setMenuOpen(true)}><Icon name="menu"/><span className="sr-only">{t('nav.openMenu')}</span></button>
          {workspace.data&&<span className="breadcrumb-workspace">{workspace.data.name}{selectedRepository&&<><span className="breadcrumb-divider" aria-hidden="true"> / </span><code>{selectedRepository.repo_name}</code></>}</span>}
        </div>
        <div className="topbar-actions">
          {tasks&&<TaskSearch value={filters.q} onChange={q=>changeFilters({q},repository)}/>}
          <span className="topbar-locale"><LocaleToggle/></span>
          <ThemeToggle disabled={account.changeTheme.isPending} onChange={theme=>account.changeTheme.mutate(theme)}/>
        </div>
        <RequestError error={account.changeTheme.error}/><RequestError error={account.logout.error}/>
      </header>
      <main ref={main} tabIndex={-1} className="hub-main">
        {workspace.isPending&&<LoadingState label={t('workspace.loading')}/>}
        {workspace.error&&<div className="hub-page"><RequestError error={workspace.error} onRetry={()=>workspace.refetch()}/></div>}
        {workspace.data&&((tasks||section==='branches')&&selecting?<LoadingState label={t('workspace.loadingRepositories')}/>:tasks
          ?<TasksPanel {...props} key={section} mine={section==='my-tasks'} filters={filters} onFilter={change=>changeFilters(change,repository)} repository={repository} selectedRepository={selectedRepository} onRepositoryChange={selectRepository} initialTask={taskId} linkedTask={linkedTask.data?.workspace_id===id?linkedTask.data:undefined}/>
          :<div className="hub-page">
            {section==='overview'&&<OverviewPanel {...props}/>}
            {section==='branches'&&<BranchesPanel {...props} repository={selectedRepository}/>}
            {section==='settings'&&<SettingsPanel key={settingsTab} {...props} account={account} initialTab={settingsTab}/>}
            {section==='members'&&<MembersPanel key={membersTab} {...props} initialTab={membersTab}/>}
            {section==='activity'&&<ActivityPanel {...props}/>}
          </div>)}
      </main>
    </div>
    {menuOpen&&<Dialog title={t('nav.menu')} className="nav-drawer" closable={false} onDismiss={()=>setMenuOpen(false)}>
      <button type="button" className="icon-button nav-drawer-close" onClick={()=>setMenuOpen(false)}><Icon name="close"/><span className="sr-only">{t('nav.closeMenu')}</span></button>
      <WorkspaceNav {...nav} onNavigate={()=>setMenuOpen(false)}/>
      <div className="nav-drawer-locale"><span>{t('account.language')}</span><LocaleToggle/></div>
    </Dialog>}
  </div>;
}

function TaskSearch({value,onChange}:{value:string;onChange:(value:string)=>void}) {
  const input=useRef<HTMLInputElement>(null);
  const [draft,setDraft]=useState(value);
  const [seen,setSeen]=useState(value);
  // Cleared filters or a link replace the draft. The user's own search keeps its trailing space.
  if(seen!==value){setSeen(value);if(draft.trim()!==value)setDraft(value);}
  const save=()=>{if(draft.trim()!==value)onChange(draft.trim());};
  const saveLater=useEffectEvent(save);
  // Typing does not send one request per key. Leaving the box saves at once, so no late change follows a click elsewhere.
  useEffect(()=>{const timer=setTimeout(()=>saveLater(),350);return ()=>clearTimeout(timer);},[draft]);
  useEffect(()=>{
    function shortcut(event:KeyboardEvent){
      if(!(event.ctrlKey||event.metaKey)||event.shiftKey||event.altKey||event.key.toLowerCase()!=='k'||document.querySelector('dialog[open]'))return;
      event.preventDefault();input.current?.focus();
    }
    document.addEventListener('keydown',shortcut);
    return ()=>document.removeEventListener('keydown',shortcut);
  },[]);
  const t=useT();
  return <div className="search-box"><Icon name="search"/><input ref={input} type="search" aria-label={t('search.tasks')} aria-keyshortcuts="Control+K Meta+K" placeholder={t('search.placeholder')} value={draft} maxLength={160} onChange={event=>setDraft(event.target.value)} onBlur={save}/><kbd aria-hidden="true">Ctrl K</kbd></div>;
}
