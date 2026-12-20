'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useDeferredValue,useState,useSyncExternalStore } from 'react';
import { AvatarGroup } from '@/components/avatar';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { Icon,type IconName } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { api,APIError,withCurrentSession,type Member,type PanelProps,type Repository } from '../auth/api';
import { BranchNameDialog,type Suggestion,type SuggestionInput } from '../branches/branch-name-dialog';
import { BranchOperations,type BranchCreate,type BranchOperation } from '../branches/branch-operation';
import { LabelsDialog } from './labels-dialog';
import { MoveTaskDialog } from './move-task-dialog';
import { LabelPills,PriorityBadge,StatusIcon,TaskTypeBadge } from './task-badges';
import { TaskDialog } from './task-dialog';
import { formatCardDate,formatDueDate,groupTasks,inactiveRepositoryNames,localDay,sortNames,sortTasks,taskChanges,priorities,priorityNames,statuses,statusNames,type Label,type Sort,type Status,type Task,type TaskFormInput,type TaskGroup,type TaskUpdate } from './task-model';

type Editor={task?:Task;status?:Status};

const detailBreakpoint='(max-width: 1279px)';
function subscribeDetail(callback:()=>void){const media=window.matchMedia(detailBreakpoint);media.addEventListener('change',callback);return ()=>media.removeEventListener('change',callback);}
function mobileDetail(){return window.matchMedia(detailBreakpoint).matches;}
function serverDetail(){return false;}

const groupIcons:Record<TaskGroup['id'],IconName>={overdue:'info',today:'calendar',upcoming:'clock',unscheduled:'circle',completed:'check'};

export function TasksPanel(props:PanelProps&{mine:boolean;branchTemplate:string;search:string;onSearch:(search:string)=>void;repository:string;selectedRepository?:Repository;onRepositoryChange:(id:string)=>void;initialTask?:string}) {
  const {workspaceId,profile,onProfile,role,mine,search,onSearch,repository:repo}=props;
  const writable=role!=='viewer';
  const overlay=useSyncExternalStore(subscribeDetail,mobileDetail,serverDetail);
  const client=useQueryClient();
  const [view,setView]=useState<'board'|'list'>(mine?'list':'board');
  const [sort,setSort]=useState<Sort>(mine?'due_date':'position');
  const [mobileStatus,setMobileStatus]=useState<Status>('todo');
  const [filtersOpen,setFiltersOpen]=useState(false);
  const [priority,setPriority]=useState('');
  const [status,setStatus]=useState<Status|''>('');
  const [assignee,setAssignee]=useState('');
  const [label,setLabel]=useState('');
  const [editor,setEditor]=useState<Editor|null>(null);
  const [selected,setSelected]=useState<string|null>(props.initialTask??null);
  const [expanded,setExpanded]=useState(false);
  const [archiving,setArchiving]=useState<Task|null>(null);
  const [relocating,setRelocating]=useState<Task|null>(null);
  const [manageLabels,setManageLabels]=useState(false);
  const [naming,setNaming]=useState<Task|null>(null);
  const [dragged,setDragged]=useState<string|null>(null);
  const [notice,setNotice]=useState('');
  const deferred=useDeferredValue(search.trim());
  const query=new URLSearchParams();
  if(deferred)query.set('q',deferred);
  if(repo)query.set('repository_id',repo);
  if(priority)query.set('priority',priority);
  if(status)query.set('status',status);
  if(assignee&&!mine)query.set('assignee_id',assignee);
  if(label)query.set('label_id',label);
  if(mine)query.set('assigned_to_me','true');
  const key=['tasks',profile.user.id,workspaceId];
  const tasks=usePages<Task>([...key,query.toString()],`workspaces/${workspaceId}/tasks?${query}`);
  const repositoryQuery=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const repositories={...repositoryQuery,items:props.selectedRepository&&!repositoryQuery.items.some(item=>item.id===props.selectedRepository?.id)?[...repositoryQuery.items,props.selectedRepository]:repositoryQuery.items};
  const canCreate=writable&&repositories.items.some(item=>item.id===repo&&item.state==='active');
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`workspaces/${workspaceId}/members`);
  const labels=usePages<Label>(['labels',profile.user.id,workspaceId],`workspaces/${workspaceId}/labels`);
  const active=tasks.items.find(task=>task.id===selected);
  // The overlay would open above these dialogs when the window crosses the breakpoint.
  const dialogOpen=!!(editor||archiving||relocating||manageLabels||naming);
  const refresh=()=>client.invalidateQueries({queryKey:key});
  const save=useMutation({mutationFn:({task,input}:{task?:Task;input:TaskFormInput})=>withCurrentSession(profile,onProfile,csrf=>api<Task>(task?`tasks/${task.id}`:`workspaces/${workspaceId}/tasks`,{method:task?'PATCH':'POST',body:task?taskChanges(task,input):input,csrf})),onSuccess:async result=>{setEditor(null);setNotice('Task saved');if(result.repository_id!==repo)props.onRepositoryChange(result.repository_id);await refresh();},onError:async error=>{if(error instanceof APIError&&error.status===409){setEditor(null);setNotice('Task changed. Review the refreshed task before editing again.');await refresh();}}});
  const move=useMutation({mutationFn:({task,input}:{task:Task;input:TaskUpdate})=>withCurrentSession(profile,onProfile,csrf=>api<Task>(`tasks/${task.id}`,{method:'PATCH',body:input,csrf})),onSuccess:result=>{setRelocating(null);setNotice('Task moved');if(result.repository_id!==repo)props.onRepositoryChange(result.repository_id);},onError:error=>{if(relocating&&error instanceof APIError&&error.status===409){setRelocating(null);move.reset();setNotice('The task or a repository changed. Review the refreshed task before moving it.');void repositories.refetch();}},onSettled:async()=>{await refresh();}});
  const suggestion=useMutation({mutationFn:({task,input}:{task:Task;input:SuggestionInput})=>api<Suggestion>(`tasks/${task.id}/branch-suggestions`,{method:'POST',body:input,csrf:profile.csrf_token}),retry:false});
  async function refreshBranches(repositoryId?:string){
    await Promise.all([client.invalidateQueries({queryKey:['branch-operations',profile.user.id,workspaceId]}),client.invalidateQueries({queryKey:['activity',profile.user.id,workspaceId]}),...(repositoryId?[client.invalidateQueries({queryKey:['remote-branches',profile.user.id,repositoryId]})]:[])]);
  }
  async function createBranch(task:Task,input:BranchCreate,idempotencyKey:string){
    try{return await withCurrentSession(profile,onProfile,csrf=>api<BranchOperation>(`tasks/${task.id}/branches`,{method:'POST',body:input,csrf,idempotencyKey}));}
    finally{await refreshBranches(input.repository_id);}
  }
  const archive=useMutation({mutationFn:(task:Task)=>withCurrentSession(profile,onProfile,csrf=>api<void>(`tasks/${task.id}?version=${task.version}`,{method:'DELETE',csrf})),onSuccess:async()=>{setArchiving(null);setSelected(null);setNotice('Task archived');await refresh();},onError:async error=>{if(error instanceof APIError&&error.status===409){setArchiving(null);setNotice('Task changed. Review the refreshed task before archiving.');await refresh();}}});
  // The API rejects every change to a task in an inactive repository except a move to an active one.
  function editable(task:Task){return writable&&task.repository_state==='active';}
  function repositoryNotice(task:Task){return task.repository_state==='active'?null:inactiveRepositoryNames[task.repository_state];}
  function startEdit(task?:Task,status?:Status){if(!task&&!canCreate)return;save.reset();setEditor({task,status});}
  function moveTask(task:Task,next:Status,before?:Task){
    if(move.isPending||!editable(task)||before?.id===task.id)return;
    move.reset();setNotice('');move.mutate({task,input:{version:task.version,status:next,before_task_id:before?.id??null}});
  }
  function drop(next:Status,before?:Task){
    const task=tasks.items.find(item=>item.id===dragged);setDragged(null);
    // A sorted board does not show positions, so only a drop in another column has a clear meaning.
    if(!task||(sort!=='position'&&task.status===next))return;
    moveTask(task,next,sort==='position'&&before?.repository_id===task.repository_id?before:undefined);
  }
  function taskRepo(task:Task){const found=repositories.items.find(item=>item.id===task.repository_id);return found?`${found.owner_name}/${found.repo_name}`:'Repository';}
  function people(task:Task){return task.assignee_ids.map(id=>{const user=members.items.find(item=>item.user.id===id)?.user;return {id,name:user?.username??'Assignee',imageUrl:user?.avatar_url};});}
  function closeDetail(id:string){setSelected(null);setExpanded(false);document.getElementById(`task-${id}`)?.focus();}
  function statusSelect(task:Task,name:string){return <select aria-label={name} value={task.status} disabled={move.isPending} onChange={event=>moveTask(task,event.target.value as Status)}>{statuses.map(value=><option key={value} value={value}>{statusNames[value]}</option>)}</select>;}
  function card(task:Task){return <article key={task.id} className="task-card" data-task-type={task.task_type??undefined} data-selected={task.id===selected||undefined} draggable={editable(task)&&!move.isPending} onDragStart={event=>{event.dataTransfer.setData('text/plain',task.id);event.dataTransfer.effectAllowed='move';setDragged(task.id);}} onDragEnd={()=>setDragged(null)} onDragOver={event=>{if(dragged){event.preventDefault();event.stopPropagation();}}} onDrop={event=>{event.preventDefault();event.stopPropagation();drop(task.status,task);}}>
    <div className="task-card-meta"><span>{task.display_id}</span><PriorityBadge priority={task.priority}/></div>
    <button type="button" id={`task-${task.id}`} className="task-title-button" aria-label={`Open ${task.display_id} ${task.title}`} aria-current={task.id===selected||undefined} onClick={()=>setSelected(task.id)}>{task.title}</button>
    {task.task_type&&<TaskTypeBadge type={task.task_type}/>}
    <LabelPills ids={task.label_ids} labels={labels.items}/>
    <p className="task-repository"><Icon name="database"/><span>{repositoryNotice(task)??taskRepo(task)}</span></p>
    <div className="task-card-footer">
      <span className="task-status-control"><StatusIcon status={task.status}/>{editable(task)?statusSelect(task,`Status of ${task.display_id}`):statusNames[task.status]}</span>
      {task.due_date&&<time dateTime={task.due_date} title={formatDueDate(task.due_date)}>{formatCardDate(task.due_date)}</time>}
      {task.assignee_ids.length?<AvatarGroup people={people(task)} max={3} label="Assignees"/>:<span>Unassigned</span>}
    </div>
  </article>;}
  function row(task:Task){return <li key={task.id} className="task-card task-row" data-selected={task.id===selected||undefined} data-done={task.status==='done'||undefined}>
    <span className="item-meta">{task.display_id}</span>
    <div className="row-title"><button type="button" id={`task-${task.id}`} className="task-title-button" aria-label={`Open ${task.display_id} ${task.title}`} aria-current={task.id===selected||undefined} onClick={()=>setSelected(task.id)}>{task.title}</button>{task.task_type&&<TaskTypeBadge type={task.task_type}/>}<span className="item-meta">{repositoryNotice(task)??taskRepo(task)}</span></div>
    <LabelPills ids={task.label_ids} labels={labels.items}/>
    <span className="task-status-control chip"><StatusIcon status={task.status}/>{editable(task)?statusSelect(task,`Status of ${task.display_id}`):statusNames[task.status]}</span>
    <span>{task.assignee_ids.length?<AvatarGroup people={people(task)} max={3} label="Assignees"/>:<span className="item-meta">Unassigned</span>}</span>
    <PriorityBadge priority={task.priority}/>
    {task.due_date?<time className="row-due" dateTime={task.due_date} title={formatDueDate(task.due_date)} data-due={task.status!=='done'&&task.due_date<=today?'now':undefined}><Icon name="calendar"/>{formatCardDate(task.due_date)}</time>:<span className="item-meta row-due">No due date</span>}
  </li>;}
  function table(items:Task[]){return <div className="task-table"><div className="task-row task-row-head" aria-hidden="true"><span>ID</span><span>Task</span><span>Labels</span><span>Status</span><span>Assignee</span><span>Priority</span><span>Due date</span></div><ul>{items.map(row)}</ul></div>;}
  const today=localDay();
  const ordered=sortTasks(tasks.items,sort);
  const shownStatus=status||mobileStatus;
  const activeFilters=[priority,status,assignee,label].filter(Boolean).length;
  const full=!!active&&expanded&&!overlay;
  const properties=active&&<dl className="detail-properties">
      <div><dt><Icon name="circle"/>Status</dt><dd>{editable(active)?statusSelect(active,'Task status'):statusNames[active.status]}</dd></div>
      <div><dt><Icon name="priority"/>Priority</dt><dd><PriorityBadge priority={active.priority}/></dd></div>
      <div><dt><Icon name="tag"/>Task type</dt><dd>{active.task_type?<TaskTypeBadge type={active.task_type}/>:'Unclassified'}</dd></div>
      <div><dt><Icon name="tag"/>Labels</dt><dd>{active.label_ids.length?<LabelPills ids={active.label_ids} labels={labels.items}/>:'None'}</dd></div>
      <div><dt><Icon name="user"/>Assignee</dt><dd>{active.assignee_ids.length?<><AvatarGroup people={people(active)} label="Assignees"/><span>{people(active).map(person=>person.name).join(', ')}</span></>:'Unassigned'}</dd></div>
      <div><dt><Icon name="calendar"/>Due date</dt><dd>{active.due_date?<time dateTime={active.due_date}>{formatDueDate(active.due_date)}</time>:'No due date'}</dd></div>
      <div><dt><Icon name="database"/>Repository</dt><dd><span>{repositoryNotice(active)??taskRepo(active)}</span></dd></div>
    </dl>;
  const readOnlyNote=active&&active.repository_state!=='active'&&<p role="note" className="detail-note">This task is read-only.{writable?' Move it to an active repository to continue working on it.':''}</p>;
  const branch=active&&<><BranchOperations path={`tasks/${active.id}/branches`} queryKey={['branch-operations',profile.user.id,workspaceId,active.id]} workspaceId={workspaceId} userId={profile.user.id} repositories={repositories.items}/>
        {editable(active)&&<button type="button" className="primary-button" onClick={()=>{suggestion.reset();setNaming(active);}}><Icon name="branch"/>Create branch</button>}</>;
  const actions=active&&<>
    {writable&&!editable(active)&&<div className="item-actions"><button type="button" className="primary-button" onClick={()=>{move.reset();setRelocating(active);}}>Move to another repository</button></div>}
    {editable(active)&&<div className="item-actions"><button type="button" className="secondary-button" onClick={()=>{archive.reset();setArchiving(active);}}>Archive</button></div>}
  </>;
  const editButton=active&&editable(active)&&<button type="button" className="icon-button" title="Edit task" onClick={()=>startEdit(active)}><Icon name="edit"/><span className="sr-only">Edit task</span></button>;
  const detail=active&&<>
    <div className="detail-top"><strong>{active.display_id}</strong><div>{!overlay&&<button type="button" className="icon-button" title="Open full view" onClick={()=>setExpanded(true)}><Icon name="expand"/><span className="sr-only">Open full view</span></button>}{editButton}<button type="button" className="icon-button" title="Close" onClick={()=>closeDetail(active.id)}><Icon name="close"/><span className="sr-only">Close</span></button></div></div>
    <h2 className="detail-title">{active.title}</h2>
    <p className="task-description">{active.description||'No description'}</p>
    {readOnlyNote}{properties}
    {branch&&<section className="detail-branch" aria-labelledby="detail-branch-title"><h3 id="detail-branch-title"><Icon name="branch"/>Git Branch</h3>{branch}</section>}
    {actions}
  </>;
  const fullPage=full&&<div className="task-page">
    <button type="button" className="back-link" onClick={()=>setExpanded(false)}><Icon name="arrowLeft"/>{mine?'Back to my tasks':'Back to board'}</button>
    <div className="task-page-heading"><span className="chip">{active.display_id}</span><h1 id="tasks-title">{active.title}</h1>{editButton}</div>
    <p role="status" className="task-notice">{move.isPending?'Moving task…':notice}</p>{!relocating&&<RequestError error={move.error}/>}
    {readOnlyNote}
    <div className="task-page-grid">
      <section className="panel-card" aria-label="Description"><header className="card-header"><h2><Icon name="text"/>Description</h2></header><p className="task-description">{active.description||'No description'}</p></section>
      <div><section className="panel-card" aria-label="Properties"><header className="card-header"><h2><Icon name="info"/>Properties</h2></header>{properties}{actions}</section>
      {branch&&<section className="panel-card task-page-branch" aria-label="Development"><header className="card-header"><h2><Icon name="branch"/>Development</h2></header>{branch}</section>}</div>
    </div>
  </div>;
  return <section className={`tasks-panel${active&&!overlay&&!full?' has-detail':''}`} aria-labelledby="tasks-title">
    {full?fullPage:<div className="tasks-main">
    <div className="workspace-heading"><h1 id="tasks-title">{mine?'My tasks':'Project board'}</h1><div className="heading-actions">{!mine&&members.items.length>0&&<AvatarGroup people={members.items.map(item=>({id:item.user.id,name:item.user.username,imageUrl:item.user.avatar_url}))} label="Workspace members"/>}{writable&&<button type="button" className="primary-button" disabled={!canCreate} onClick={()=>startEdit()}><Icon name="plus"/>New task</button>}</div></div>
    {writable&&!canCreate&&<p className="item-meta" role="status">Select an active repository from the sidebar to create a task.</p>}
    <div className="task-toolbar">
      {!mine&&<div className="task-view-toggle" role="group" aria-label="Task view"><button type="button" aria-pressed={view==='board'} onClick={()=>setView('board')}><Icon name="board"/>Board</button><button type="button" aria-pressed={view==='list'} onClick={()=>setView('list')}><Icon name="list"/>List</button></div>}
      <div className="task-toolbar-actions">
        {writable&&<button type="button" className="toolbar-button" onClick={()=>setManageLabels(true)}><Icon name="tag"/>Manage labels</button>}
        <button type="button" className="toolbar-button filter-toggle" aria-expanded={filtersOpen} aria-controls="task-filters" onClick={()=>setFiltersOpen(open=>!open)}><Icon name="filter"/>Filter{activeFilters>0&&<span className="count">{activeFilters}<span className="sr-only"> active</span></span>}<Icon name="chevron"/></button>
        <label className="toolbar-button"><Icon name="sort"/><select aria-label="Sort tasks" value={sort} onChange={event=>setSort(event.target.value as Sort)}>{Object.entries(sortNames).map(([value,name])=><option key={value} value={value}>{name}</option>)}</select></label>
      </div>
    </div>
    <div id="task-filters" className="task-filters" hidden={!filtersOpen}><label>Status<select value={status} onChange={event=>setStatus(event.target.value as Status|'')}><option value="">All statuses</option>{statuses.map(value=><option key={value} value={value}>{statusNames[value]}</option>)}</select></label><label>Priority<select value={priority} onChange={event=>setPriority(event.target.value)}><option value="">All priorities</option>{priorities.map(value=><option key={value} value={value}>{priorityNames[value]}</option>)}</select></label>{!mine&&<label>Assignee<select value={assignee} onChange={event=>setAssignee(event.target.value)}><option value="">All assignees</option>{members.items.map(item=><option key={item.user.id} value={item.user.id}>{item.user.username}</option>)}</select></label>}<label>Label<select value={label} onChange={event=>setLabel(event.target.value)}><option value="">All labels</option>{labels.items.map(item=><option key={item.id} value={item.id}>{item.name}</option>)}</select></label><button type="button" className="secondary-button" onClick={()=>{setPriority('');setStatus('');setAssignee('');setLabel('');onSearch('');}}>Clear filters</button></div>
    <RequestError error={repositories.error} onRetry={repositories.refetch}/><RequestError error={members.error} onRetry={members.refetch}/><RequestError error={labels.error} onRetry={labels.refetch}/>
    {repositories.hasNextPage&&<button className="secondary-button" onClick={()=>repositories.fetchNextPage()}>Load more repositories</button>}{members.hasNextPage&&<button className="secondary-button" onClick={()=>members.fetchNextPage()}>Load more members</button>}{labels.hasNextPage&&<button className="secondary-button" onClick={()=>labels.fetchNextPage()}>Load more labels</button>}
    {tasks.isPending?<LoadingState inline label="Loading tasks…"/>:<p role="status" className="task-notice">{move.isPending?'Moving task…':notice}</p>}
    <RequestError error={tasks.error} onRetry={tasks.refetch}/>{!relocating&&<RequestError error={move.error}/>}
    {tasks.incomplete&&<div role="status" className="task-notice"><p>Some repositories could not be checked on GitHub, so their tasks are not shown. If this keeps happening, limit the GitHub App installation to selected repositories.</p><button className="secondary-button" disabled={tasks.isFetching} onClick={()=>tasks.refetch()}>Try again</button></div>}
    {tasks.isSuccess&&!tasks.items.length&&!tasks.hasNextPage&&!tasks.incomplete&&<div className="workspace-state"><h3>No tasks found</h3><p>{mine?'Tasks assigned to you will appear here.':'Create a task or adjust your filters.'}</p></div>}
    {view==='board'&&!status&&<div className="status-tabs" role="group" aria-label="Board status">{statuses.map(value=><button key={value} type="button" aria-pressed={mobileStatus===value} onClick={()=>setMobileStatus(value)}>{statusNames[value]}<span className="count">{ordered.filter(task=>task.status===value).length}</span></button>)}</div>}
    {view==='board'?<div className="task-board">{statuses.filter(value=>!status||status===value).map(value=>{const items=ordered.filter(task=>task.status===value);return <section key={value} className="task-column" data-mobile-active={value===shownStatus||undefined} aria-label={statusNames[value]} onDragOver={event=>{if(dragged)event.preventDefault();}} onDrop={event=>{event.preventDefault();drop(value);}}>
      <header><StatusIcon status={value}/><h2>{statusNames[value]}</h2><span className="count">{items.length}</span>{writable&&<button type="button" className="icon-button" aria-label={`Add ${statusNames[value]} task`} disabled={!canCreate} onClick={()=>startEdit(undefined,value)}><Icon name="plus"/></button>}</header>
      {items.map(card)}{!items.length&&<p className="task-empty">No tasks</p>}
      {writable&&<button type="button" className="task-add" disabled={!canCreate} onClick={()=>startEdit(undefined,value)}><Icon name="plus"/>Add task<span className="sr-only"> to {statusNames[value]}</span></button>}
    </section>;})}</div>:ordered.length>0&&<div className="task-list">{mine?groupTasks(ordered,today).map(group=><section key={group.id} className="panel-card" data-group={group.id} aria-label={group.label}><header className="card-header"><h2><Icon name={groupIcons[group.id]}/>{group.label}<span className="item-meta">({group.tasks.length})</span></h2></header>{table(group.tasks)}</section>):<div className="panel-card">{table(ordered)}</div>}</div>}
    <LoadMore query={tasks}/>
    </div>}
    {active&&!overlay&&!full&&<aside className="task-detail" aria-label={`Details of ${active.display_id}`}>{detail}</aside>}
    {active&&overlay&&!dialogOpen&&<Dialog title="Task details" className="task-details-dialog" closable={false} onDismiss={()=>setSelected(null)}>{notice&&<p role="status" className="task-notice">{notice}</p>}<RequestError error={move.error}/>{detail}</Dialog>}
    {editor&&<TaskDialog currentUserId={profile.user.id} task={editor.task} initialStatus={editor.status} initialRepository={repo||undefined} repositories={repositories} members={members} labels={labels} busy={save.isPending} error={save.error} onDismiss={()=>setEditor(null)} onSave={input=>{if(editor.task&&Object.keys(taskChanges(editor.task,input)).length===1){setEditor(null);return;}save.mutate({task:editor.task,input});}}/>}
    {archiving&&<ConfirmDialog title="Archive task" message={`Archive ${archiving.display_id}? Its history will be retained.`} action="Archive" busy={archive.isPending} error={archive.error} onConfirm={()=>archive.mutate(archiving)} onDismiss={()=>setArchiving(null)}/>}
    {relocating&&<MoveTaskDialog task={relocating} repositories={repositories} busy={move.isPending} error={move.error} onDismiss={()=>{move.reset();setRelocating(null);}} onMove={repository_id=>{setNotice('');move.mutate({task:relocating,input:{version:relocating.version,repository_id}});}}/>}
    {naming&&<BranchNameDialog task={naming} template={props.branchTemplate} repositories={repositories} userId={profile.user.id} busy={suggestion.isPending} error={suggestion.error} onDismiss={()=>{suggestion.reset();setNaming(null);}} onGenerate={input=>suggestion.mutateAsync({task:naming,input})} onCreate={(input,key)=>createBranch(naming,input,key)} onRefresh={async id=>{const result=await api<BranchOperation>(`branches/${id}`);await refreshBranches();return result;}}/>}
    {manageLabels&&<LabelsDialog {...props} onDismiss={()=>setManageLabels(false)}/>}
  </section>;
}
