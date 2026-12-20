'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useDeferredValue,useState,useSyncExternalStore } from 'react';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { api,APIError,withCurrentSession,type Member,type PanelProps,type Repository } from '../auth/api';
import { BranchNameDialog,type Suggestion,type SuggestionInput } from '../branches/branch-name-dialog';
import { LabelsDialog } from './labels-dialog';
import { MoveTaskDialog } from './move-task-dialog';
import { TaskDialog } from './task-dialog';
import { compareTaskPosition,inactiveRepositoryNames,taskChanges,priorities,priorityNames,statuses,statusNames,type Label,type Status,type Task,type TaskCreate,type TaskUpdate } from './task-model';

type Editor={task?:Task;status?:Status};

const detailBreakpoint='(max-width: 1279px)';
function subscribeDetail(callback:()=>void){const media=window.matchMedia(detailBreakpoint);media.addEventListener('change',callback);return ()=>media.removeEventListener('change',callback);}
function mobileDetail(){return window.matchMedia(detailBreakpoint).matches;}
function serverDetail(){return false;}

export function TasksPanel(props:PanelProps&{mine:boolean;branchTemplate:string}) {
  const {workspaceId,profile,onProfile,role,mine}=props;
  const writable=role!=='viewer';
  const overlay=useSyncExternalStore(subscribeDetail,mobileDetail,serverDetail);
  const client=useQueryClient();
  const [view,setView]=useState<'board'|'list'>('board');
  const [search,setSearch]=useState('');
  const [filtersOpen,setFiltersOpen]=useState(false);
  const [repo,setRepo]=useState('');
  const [priority,setPriority]=useState('');
  const [status,setStatus]=useState('');
  const [assignee,setAssignee]=useState('');
  const [label,setLabel]=useState('');
  const [editor,setEditor]=useState<Editor|null>(null);
  const [selected,setSelected]=useState<string|null>(null);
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
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`workspaces/${workspaceId}/members`);
  const labels=usePages<Label>(['labels',profile.user.id,workspaceId],`workspaces/${workspaceId}/labels`);
  const active=tasks.items.find(task=>task.id===selected);
  // The overlay would open above these dialogs when the window crosses the breakpoint.
  const dialogOpen=!!(editor||archiving||relocating||manageLabels||naming);
  const refresh=()=>client.invalidateQueries({queryKey:key});
  const save=useMutation({mutationFn:({task,input}:{task?:Task;input:TaskCreate})=>withCurrentSession(profile,onProfile,csrf=>api<Task>(task?`tasks/${task.id}`:`workspaces/${workspaceId}/tasks`,{method:task?'PATCH':'POST',body:task?taskChanges(task,input):input,csrf})),onSuccess:async()=>{setEditor(null);setNotice('Task saved');await refresh();},onError:async error=>{if(error instanceof APIError&&error.status===409){setEditor(null);setNotice('Task changed. Review the refreshed task before editing again.');await refresh();}}});
  const move=useMutation({mutationFn:({task,input}:{task:Task;input:TaskUpdate})=>withCurrentSession(profile,onProfile,csrf=>api<Task>(`tasks/${task.id}`,{method:'PATCH',body:input,csrf})),onSuccess:()=>{setRelocating(null);setNotice('Task moved');},onError:error=>{if(relocating&&error instanceof APIError&&error.status===409){setRelocating(null);move.reset();setNotice('The task or a repository changed. Review the refreshed task before moving it.');void repositories.refetch();}},onSettled:async()=>{await refresh();}});
  const suggestion=useMutation({mutationFn:({task,input}:{task:Task;input:SuggestionInput})=>api<Suggestion>(`tasks/${task.id}/branch-suggestions`,{method:'POST',body:input,csrf:profile.csrf_token}),retry:false});
  const archive=useMutation({mutationFn:(task:Task)=>withCurrentSession(profile,onProfile,csrf=>api<void>(`tasks/${task.id}?version=${task.version}`,{method:'DELETE',csrf})),onSuccess:async()=>{setArchiving(null);setSelected(null);setNotice('Task archived');await refresh();},onError:async error=>{if(error instanceof APIError&&error.status===409){setArchiving(null);setNotice('Task changed. Review the refreshed task before archiving.');await refresh();}}});
  // The API rejects every change to a task in an inactive repository except a move to an active one.
  function editable(task:Task){return writable&&task.repository_state==='active';}
  function repositoryNotice(task:Task){return task.repository_state==='active'?null:inactiveRepositoryNames[task.repository_state];}
  function startEdit(task?:Task,status?:Status){save.reset();setEditor({task,status});}
  function moveTask(task:Task,next:Status,before?:Task){
    if(move.isPending||!editable(task)||before?.id===task.id)return;
    move.reset();setNotice('');move.mutate({task,input:{version:task.version,status:next,before_task_id:before?.id??null}});
  }
  function drop(next:Status,before?:Task){
    const task=tasks.items.find(item=>item.id===dragged);setDragged(null);
    if(task)moveTask(task,next,before?.repository_id===task.repository_id?before:undefined);
  }
  function taskRepo(task:Task){const found=repositories.items.find(item=>item.id===task.repository_id);return found?`${found.owner_name}/${found.repo_name}`:'Repository';}
  function card(task:Task){return <article key={task.id} className="task-card" draggable={editable(task)&&!move.isPending} onDragStart={event=>{event.dataTransfer.setData('text/plain',task.id);event.dataTransfer.effectAllowed='move';setDragged(task.id);}} onDragEnd={()=>setDragged(null)} onDragOver={event=>{if(dragged){event.preventDefault();event.stopPropagation();}}} onDrop={event=>{event.preventDefault();event.stopPropagation();drop(task.status,task);}}>
    <div className="task-card-meta"><code>{task.display_id}</code><span data-priority={task.priority}>{priorityNames[task.priority]}</span></div>
    <button type="button" className="task-title-button" aria-label={`Open ${task.display_id} ${task.title}`} onClick={()=>setSelected(task.id)}>{task.title}</button>
    <p className="item-meta">{repositoryNotice(task)??taskRepo(task)}</p>
    <div className="task-tags">{task.label_ids.map(id=>{const found=labels.items.find(item=>item.id===id);return found?<span key={id}><i className="task-label-dot" style={{backgroundColor:found.color}}/>{found.name}</span>:null;})}</div>
    <div className="task-card-footer"><span>{task.assignee_ids.map(id=>members.items.find(item=>item.user.id===id)?.user.username??'Assignee').join(', ')||'Unassigned'}</span>{task.due_date&&<time dateTime={task.due_date}>{task.due_date}</time>}</div>
    {editable(task)&&<label className="task-status-control"><span>Status</span><select aria-label={`Status of ${task.display_id}`} value={task.status} disabled={move.isPending} onChange={event=>moveTask(task,event.target.value as Status)}>{statuses.map(value=><option key={value} value={value}>{statusNames[value]}</option>)}</select></label>}
    {!editable(task)&&view==='list'&&<span>{statusNames[task.status]}</span>}
  </article>;}
  const ordered=[...tasks.items].sort(compareTaskPosition);
  const detail=active&&<><div className="task-card-meta"><code>{active.display_id}</code><button className="secondary-button" onClick={()=>setSelected(null)}>Close</button></div><h3>{active.title}</h3><p className="item-meta">{repositoryNotice(active)??taskRepo(active)}</p>{active.repository_state!=='active'&&<p role="note">This task is read-only.{writable?' Move it to an active repository to continue working on it.':''}</p>}<dl><dt>Status</dt><dd>{statusNames[active.status]}</dd><dt>Priority</dt><dd>{priorityNames[active.priority]}</dd><dt>Due date</dt><dd>{active.due_date??'None'}</dd></dl><h4>Description</h4><p className="task-description">{active.description||'No description'}</p><h4>Assignees</h4><p>{active.assignee_ids.map(id=>members.items.find(item=>item.user.id===id)?.user.username??'Assignee').join(', ')||'Unassigned'}</p>{writable&&!editable(active)&&<div className="item-actions"><button className="primary-button" onClick={()=>{move.reset();setRelocating(active);}}>Move to another repository</button></div>}{editable(active)&&<div className="item-actions"><button className="primary-button" onClick={()=>startEdit(active)}>Edit task</button><button className="secondary-button" onClick={()=>{suggestion.reset();setNaming(active);}}>Branch name</button><button className="secondary-button" onClick={()=>{archive.reset();setArchiving(active);}}>Archive</button></div>}</>;
  return <section className="tasks-panel" aria-labelledby="tasks-title">
    <div className="workspace-heading"><h2 id="tasks-title">{mine?'My tasks':'Project board'}</h2>{writable&&<div className="item-actions"><button className="secondary-button" onClick={()=>setManageLabels(true)}>Manage labels</button><button className="primary-button" onClick={()=>startEdit()}>+ New task</button></div>}</div>
    <div className="task-toolbar"><div className="task-view-toggle" aria-label="Task view"><button aria-pressed={view==='board'} onClick={()=>setView('board')}>Board</button><button aria-pressed={view==='list'} onClick={()=>setView('list')}>List</button></div><label className="task-search"><span>Search</span><input type="search" placeholder="Search tasks" value={search} maxLength={160} onChange={event=>setSearch(event.target.value)}/></label></div>
    <button type="button" className="secondary-button mobile-filter-toggle" aria-expanded={filtersOpen} aria-controls="task-filters" onClick={()=>setFiltersOpen(open=>!open)}>Filters{repo||priority||status||assignee||label?' (active)':''}</button>
    <div id="task-filters" className={`task-filters${filtersOpen?' filters-open':''}`}><label>Repository<select value={repo} onChange={event=>setRepo(event.target.value)}><option value="">All repositories</option>{repositories.items.map(item=><option key={item.id} value={item.id}>{item.owner_name}/{item.repo_name}</option>)}</select></label><label>Status<select value={status} onChange={event=>setStatus(event.target.value)}><option value="">All statuses</option>{statuses.map(value=><option key={value} value={value}>{statusNames[value]}</option>)}</select></label><label>Priority<select value={priority} onChange={event=>setPriority(event.target.value)}><option value="">All priorities</option>{priorities.map(value=><option key={value} value={value}>{priorityNames[value]}</option>)}</select></label>{!mine&&<label>Assignee<select value={assignee} onChange={event=>setAssignee(event.target.value)}><option value="">All assignees</option>{members.items.map(item=><option key={item.user.id} value={item.user.id}>{item.user.username}</option>)}</select></label>}<label>Label<select value={label} onChange={event=>setLabel(event.target.value)}><option value="">All labels</option>{labels.items.map(item=><option key={item.id} value={item.id}>{item.name}</option>)}</select></label><button className="secondary-button" onClick={()=>{setRepo('');setPriority('');setStatus('');setAssignee('');setLabel('');setSearch('');}}>Clear filters</button></div>
    <RequestError error={repositories.error} onRetry={repositories.refetch}/><RequestError error={members.error} onRetry={members.refetch}/><RequestError error={labels.error} onRetry={labels.refetch}/>
    {repositories.hasNextPage&&<button className="secondary-button" onClick={()=>repositories.fetchNextPage()}>Load more repositories</button>}{members.hasNextPage&&<button className="secondary-button" onClick={()=>members.fetchNextPage()}>Load more members</button>}{labels.hasNextPage&&<button className="secondary-button" onClick={()=>labels.fetchNextPage()}>Load more labels</button>}
    <p role="status" className="task-notice">{tasks.isPending?'Loading tasks…':move.isPending?'Moving task…':notice}</p>
    <RequestError error={tasks.error} onRetry={tasks.refetch}/>{!relocating&&<RequestError error={move.error}/>}
    {tasks.incomplete&&<div role="status" className="task-notice"><p>Some repositories could not be checked on GitHub, so their tasks are not shown. If this keeps happening, limit the GitHub App installation to selected repositories.</p><button className="secondary-button" disabled={tasks.isFetching} onClick={()=>tasks.refetch()}>Try again</button></div>}
    {tasks.isSuccess&&!tasks.items.length&&!tasks.hasNextPage&&!tasks.incomplete&&<div className="workspace-state"><h3>No tasks found</h3><p>{mine?'Tasks assigned to you will appear here.':'Create a task or adjust your filters.'}</p></div>}
    <div className={`task-workspace${active?' has-detail':''}`}>
      {view==='board'?<div className="task-board">{statuses.filter(value=>!status||status===value).map(value=>{const items=ordered.filter(task=>task.status===value);return <section key={value} className="task-column" aria-label={statusNames[value]} onDragOver={event=>{if(dragged)event.preventDefault();}} onDrop={event=>{event.preventDefault();drop(value);}}><header><h3><span className="status-indicator" data-status={value}/>{statusNames[value]} <span className="item-meta">{items.length}</span></h3>{writable&&<button type="button" className="task-add" aria-label={`Add ${statusNames[value]} task`} onClick={()=>startEdit(undefined,value)}>+</button>}</header><div className="task-column-cards">{items.map(card)}{!items.length&&<p className="task-empty">No tasks</p>}</div></section>;})}</div>:<div className="task-list">{ordered.map(card)}</div>}
      {active&&!overlay&&<aside className="task-detail" aria-label={`Details of ${active.display_id}`}>{detail}</aside>}
    </div>
    <LoadMore query={tasks}/>
    {active&&overlay&&!dialogOpen&&<Dialog title="Task details" className="task-details-dialog" onDismiss={()=>setSelected(null)}>{notice&&<p role="status" className="task-notice">{notice}</p>}{detail}</Dialog>}
    {editor&&<TaskDialog task={editor.task} initialStatus={editor.status} initialRepository={repo||undefined} repositories={repositories} members={members} labels={labels} busy={save.isPending} error={save.error} onDismiss={()=>setEditor(null)} onSave={input=>{if(editor.task&&Object.keys(taskChanges(editor.task,input)).length===1){setEditor(null);return;}save.mutate({task:editor.task,input});}}/>}
    {archiving&&<ConfirmDialog title="Archive task" message={`Archive ${archiving.display_id}? Its history will be retained.`} action="Archive" busy={archive.isPending} error={archive.error} onConfirm={()=>archive.mutate(archiving)} onDismiss={()=>setArchiving(null)}/>}
    {relocating&&<MoveTaskDialog task={relocating} repositories={repositories} busy={move.isPending} error={move.error} onDismiss={()=>{move.reset();setRelocating(null);}} onMove={repository_id=>{setNotice('');move.mutate({task:relocating,input:{version:relocating.version,repository_id}});}}/>}
    {naming&&<BranchNameDialog task={naming} template={props.branchTemplate} repositories={repositories} busy={suggestion.isPending} error={suggestion.error} onDismiss={()=>{suggestion.reset();setNaming(null);}} onGenerate={input=>suggestion.mutateAsync({task:naming,input})}/>}
    {manageLabels&&<LabelsDialog {...props} onDismiss={()=>setManageLabels(false)}/>}
  </section>;
}
