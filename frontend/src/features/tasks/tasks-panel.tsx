'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useEffect,useEffectEvent,useState,useSyncExternalStore,type MouseEvent } from 'react';
import { AvatarGroup } from '@/components/avatar';
import { ConfirmDialog,Dialog } from '@/components/dialog';
import { Icon,type IconName } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { toast } from '@/components/toast';
import { msg } from '@/lib/i18n/locale';
import { useLocale,useT } from '@/lib/i18n/provider';
import { useActive } from '@/lib/use-active';
import { usePages } from '@/lib/use-pages';
import { api,APIError,withCurrentSession,type Member,type PanelProps,type Repository } from '../auth/api';
import { BranchNameDialog,type Suggestion,type SuggestionInput } from '../branches/branch-name-dialog';
import { BranchOperations,type BranchCreate,type BranchOperation } from '../branches/branch-operation';
import { DeleteBranchDialog } from '../branches/delete-branch-dialog';
import { RestoreBranchDialog } from '../branches/restore-branch-dialog';
import { MergeDialog } from '../branches/merge-dialog';
import { WorkspaceMembers } from '../workspace/workspace-members';
import { ArchivedTasks,RestoreButton } from './archived-tasks';
import { MergeState } from './merge-state';
import { MoveTaskDialog } from './move-task-dialog';
import { PriorityBadge,StatusIcon,TaskTypeBadge } from './task-badges';
import { TaskDialog } from './task-dialog';
import { noFilters,type TaskFilters } from './task-filters';
import { formatCardDate,formatDueDate,groupTasks,inactiveRepositoryKeys,localDay,needsDoneConfirmation,sortKeys,sortTasks,taskChanges,priorities,priorityKeys,statuses,taskStatusKeys,type Priority,type Sort,type Status,type Task,type TaskFormInput,type TaskGroup,type TaskUpdate } from './task-model';
import { useMergeChecks } from './use-merge-checks';

type View='board'|'list'|'archived';
type Editor={task?:Task;status?:Status};
const versionConflict=(error:Error|null)=>error instanceof APIError&&error.code==='version_conflict';
type Confirming={task:Task;run:()=>void};

const detailBreakpoint='(max-width: 1279px)';
function subscribeDetail(callback:()=>void){const media=window.matchMedia(detailBreakpoint);media.addEventListener('change',callback);return ()=>media.removeEventListener('change',callback);}
function mobileDetail(){return window.matchMedia(detailBreakpoint).matches;}
function serverDetail(){return false;}

const groupIcons:Record<TaskGroup['id'],IconName>={overdue:'info',today:'calendar',upcoming:'clock',unscheduled:'circle',completed:'check'};

export function TasksPanel(props:PanelProps&{mine:boolean;filters:TaskFilters;onFilter:(change:Partial<TaskFilters>)=>void;repository:string;selectedRepository?:Repository;onRepositoryChange:(id:string)=>void;initialTask?:string;linkedTask?:Task}) {
  const {workspaceId,profile,onProfile,role,mine,onFilter,repository:repo}=props;
  const {q,status,priority,assignee}=props.filters;
  const t=useT();
  const {locale}=useLocale();
  const writable=role!=='viewer';
  const overlay=useSyncExternalStore(subscribeDetail,mobileDetail,serverDetail);
  const client=useQueryClient();
  const [view,setView]=useState<View>(mine?'list':'board');
  const [sort,setSort]=useState<Sort>(mine?'due_date':'newest');
  const [mobileStatus,setMobileStatus]=useState<Status>('todo');
  const [filtersOpen,setFiltersOpen]=useState(false);
  const [editor,setEditor]=useState<Editor|null>(null);
  const [selected,setSelected]=useState<string|null>(props.initialTask??null);
  const [expanded,setExpanded]=useState(false);
  const [archiving,setArchiving]=useState<Task|null>(null);
  const [restoring,setRestoring]=useState<string|null>(null);
  const [confirming,setConfirming]=useState<Confirming|null>(null);
  const [relocating,setRelocating]=useState<Task|null>(null);
  const [naming,setNaming]=useState<Task|null>(null);
  const [merging,setMerging]=useState<{branch:BranchOperation;remaining:number}|null>(null);
  const [deleting,setDeleting]=useState<{branch:BranchOperation;creator?:string}|null>(null);
  const [recovering,setRecovering]=useState<BranchOperation|null>(null);
  const [dragged,setDragged]=useState<string|null>(null);
  const [retrying,setRetrying]=useState('');
  const present=useActive();
  const inArchive=view==='archived';
  const query=new URLSearchParams({limit:'100'});
  if(inArchive)query.set('archived','true');
  if(q)query.set('q',q);
  if(repo)query.set('repository_id',repo);
  if(priority)query.set('priority',priority);
  if(status)query.set('status',status);
  if(assignee&&!mine)query.set('assignee_id',assignee);
  if(mine)query.set('assigned_to_me','true');
  const key=['tasks',profile.user.id,workspaceId];
  const repositoryQuery=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const repositories={...repositoryQuery,items:props.selectedRepository&&!repositoryQuery.items.some(item=>item.id===props.selectedRepository?.id)?[...repositoryQuery.items,props.selectedRepository]:repositoryQuery.items};
  const canCreate=writable&&repositories.items.some(item=>item.id===repo&&item.state==='active');
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`workspaces/${workspaceId}/members`);
  const refresh=()=>client.invalidateQueries({queryKey:key});
  const save=useMutation({mutationFn:({task,input}:{task?:Task;input:TaskFormInput})=>withCurrentSession(profile,onProfile,csrf=>api<Task>(task?`tasks/${task.id}`:`workspaces/${workspaceId}/tasks`,{method:task?'PATCH':'POST',body:task?taskChanges(task,input):input,csrf})),onSuccess:async (result,{task})=>{setEditor(null);toast.success(task?t('tasks.saved'):t('task.createdNotice',{id:result.display_id}),'task');if(result.repository_id!==repo)props.onRepositoryChange(result.repository_id);await refresh();},onError:async (error,{task})=>{
    if(!(error instanceof APIError)||error.status!==409)return;
    if(task&&versionConflict(error)){
      // CI can move a task at any time. The form keeps the typed values and continues on the newest version.
      const latest=await api<Task>(`tasks/${task.id}`).catch(()=>task);
      if(!latest.archived_at){setEditor(current=>current?.task?.id===latest.id?{...current,task:latest}:current);await refresh();return;}
    }
    setEditor(null);toast.error(t('tasks.changedEdit'),'task');await refresh();
  }});
  const move=useMutation({mutationFn:({task,input}:{task:Task;input:TaskUpdate})=>withCurrentSession(profile,onProfile,csrf=>api<Task>(`tasks/${task.id}`,{method:'PATCH',body:input,csrf})),onSuccess:result=>{setRelocating(null);toast.success(t('tasks.moved'),'task');if(result.repository_id!==repo)props.onRepositoryChange(result.repository_id);},onError:error=>{if(relocating&&error instanceof APIError&&error.status===409){setRelocating(null);move.reset();toast.error(t('tasks.moveConflict'),'task');void repositories.refetch();}},onSettled:async()=>{await refresh();}});
  const suggestion=useMutation({mutationFn:({task,input}:{task:Task;input:SuggestionInput})=>withCurrentSession(profile,onProfile,csrf=>api<Suggestion>(`tasks/${task.id}/branch-suggestions`,{method:'POST',body:input,csrf})),retry:false});
  async function refreshBranches(repositoryId?:string){
    await Promise.all([client.invalidateQueries({queryKey:['branch-operations',profile.user.id,workspaceId]}),client.invalidateQueries({queryKey:['activity',profile.user.id,workspaceId]}),...(repositoryId?[client.invalidateQueries({queryKey:['remote-branches',profile.user.id,repositoryId]})]:[])]);
  }
  async function createBranch(task:Task,input:BranchCreate,idempotencyKey:string){
    try{return await withCurrentSession(profile,onProfile,csrf=>api<BranchOperation>(`tasks/${task.id}/branches`,{method:'POST',body:input,csrf,idempotencyKey}));}
    finally{await refreshBranches(input.repository_id);}
  }
  const archive=useMutation({mutationFn:(task:Task)=>withCurrentSession(profile,onProfile,csrf=>api<void>(`tasks/${task.id}?version=${task.version}`,{method:'DELETE',csrf})),onSuccess:async()=>{setArchiving(null);setSelected(null);toast.success(t('tasks.archived'),'task');await refresh();},onError:async error=>{if(error instanceof APIError&&error.status===409){setArchiving(null);toast.error(t('tasks.changedArchive'),'task');await refresh();}}});
  // The overlay would open above these dialogs when the window crosses the breakpoint.
  const dialogOpen=!!(editor||confirming||archiving||relocating||naming||merging||deleting||recovering);
  const path=`workspaces/${workspaceId}/tasks?${query}`;
  const listKey=[...key,query.toString()];
  const linked=props.linkedTask?.id===selected&&!props.linkedTask.archived_at?props.linkedTask:undefined;
  // On narrow screens the details are a dialog too. A selected task that is not listed shows none.
  const covered=overlay&&!!(linked??client.getQueryData<{pages:{items:Task[]}[]}>(listKey)?.pages.some(page=>page.items.some(task=>task.id===selected)));
  // Other people's changes wait until the user has finished.
  const working=!!dragged||dialogOpen||save.isPending||move.isPending||archive.isPending||!!restoring;
  const tasks=usePages<Task>(listKey,path,true,present&&!working&&!covered&&30_000);
  useMergeChecks({workspaceId,profile,onProfile,tasks:tasks.items,enabled:writable&&!inArchive&&present&&!working&&!covered&&tasks.isSuccess&&!tasks.error,onChanged:()=>void client.invalidateQueries({queryKey:key,refetchType:working?'none':'active'})});
  // A link can name a task that is not in the loaded pages.
  const active=tasks.items.find(task=>task.id===selected)??linked;
  const restore=useMutation({mutationFn:(task:Task)=>withCurrentSession(profile,onProfile,csrf=>api<Task>(`tasks/${task.id}/restore`,{method:'POST',body:{version:task.version},csrf})),
    onSuccess:async (result,task)=>{
      const others=neighbours(task.id);
      if(selected===task.id)closeDetails();
      toast.success(t('tasks.restored',{id:result.display_id,status:t(taskStatusKeys[result.status])}),'task');
      await refresh();
      focusAfterRestore(task.id,others);
    },
    onError:async (error,task)=>{
      const others=neighbours(task.id);
      if(versionConflict(error)){if(selected===task.id)closeDetails();restore.reset();toast.error(t('tasks.changedRestore'),'task');}
      // The message beside the list is not visible from another view.
      else if(!inArchive)toast.error(msg(t,error.message),'task');
      if(!(error instanceof APIError)||error.status!==409)return;
      await refresh();
      focusAfterRestore(task.id,[task.id,...others]);
    },
    onSettled:()=>setRestoring(null)});
  // A refresh that is already running could remove the card or the dialog in use.
  // The request can also carry the user's own change, so the list is marked as old and requested again afterwards.
  const stopRefresh=useEffectEvent(()=>{
    if(!tasks.data||!tasks.isFetching||tasks.isFetchingNextPage)return;
    void client.cancelQueries({queryKey:listKey,exact:true});
    void client.invalidateQueries({queryKey:listKey,exact:true,refetchType:'none'});
  });
  useEffect(()=>{if(working)stopRefresh();},[working]);
  const resume=useEffectEvent(()=>{
    if(!tasks.data||(tasks.error instanceof APIError&&tasks.error.status===401)||tasks.paused())return;
    if(client.getQueryState(listKey)?.isInvalidated||(!covered&&tasks.repeatable&&Date.now()-tasks.dataUpdatedAt>10_000))void tasks.refetch({cancelRefetch:false});
  });
  // On mount the query already requests an old list, and this joins that request.
  // Details that cover the list pause only the timer, so a cancelled request is repeated behind them.
  useEffect(()=>{if(present&&!working)resume();},[present,working,covered]);
  // The list answers 404 only when the user cannot open the workspace any more. The tasks also leave the cache,
  // so a later error, another filter or the linked task cannot show them again. Without data the refresh stops.
  const lost=tasks.error instanceof APIError&&tasks.error.status===404;
  const forget=useEffectEvent(()=>{
    for(const query of client.getQueryCache().findAll({queryKey:key}))query.setState({data:undefined,status:'error',error:tasks.error});
  });
  useEffect(()=>{if(lost)forget();},[lost]);
  // dragend never arrives if the dragged card was removed. The browser sends no pointer input during a native drag.
  useEffect(()=>{
    if(!dragged)return;
    const end=(event:PointerEvent)=>{if(event.type==='pointerdown'||!event.buttons)setDragged(null);};
    window.addEventListener('pointermove',end,true);window.addEventListener('pointerdown',end,true);
    return ()=>{window.removeEventListener('pointermove',end,true);window.removeEventListener('pointerdown',end,true);};
  },[dragged]);
  // The API rejects every change to a task in an inactive repository except a move to an active one.
  function editable(task:Task){return !task.archived_at&&canRestore(task);}
  function canRestore(task:Task){return writable&&task.repository_state==='active';}
  function restoreTask(task:Task){if(restoring)return;setRestoring(task.id);restore.mutate(task);}
  function closeDetails(){setSelected(null);setExpanded(false);}
  function changeView(next:View){if(next===view)return;setView(next);closeDetails();if(!restoring)restore.reset();}
  // The following rows, then the earlier ones, the closest first.
  function neighbours(id:string){
    const ids=tasks.items.map(item=>item.id),index=Math.max(ids.indexOf(id),0);
    return [...ids.slice(index+1),...ids.slice(0,index).reverse()];
  }
  // Continues at the closest row when the task has left the list with its button. A user who already moved on keeps the focus there.
  function focusAfterRestore(id:string,candidates:string[]){
    if(!inArchive)return;
    const focused=document.activeElement;
    if(focused&&focused!==document.body&&focused.id!==`task-${id}`&&focused.getAttribute('data-restore')!==id)return;
    const listed=new Set(client.getQueryData<{pages:{items:Task[]}[]}>(listKey)?.pages.flatMap(page=>page.items.map(item=>item.id)));
    const next=candidates.find(item=>listed.has(item));
    if(next===id&&focused!==document.body)return;
    document.getElementById(next?`task-${next}`:'tasks-title')?.focus();
  }
  function repositoryNotice(task:Task){return task.repository_state==='active'?null:t(inactiveRepositoryKeys[task.repository_state]);}
  function startEdit(task?:Task,status?:Status){if(!task&&!canCreate)return;save.reset();setEditor({task,status});}
  function moveTask(task:Task,next:Status,before?:Task){
    if(move.isPending||!editable(task)||before?.id===task.id)return;
    const run=()=>{move.reset();move.mutate({task,input:{version:task.version,status:next,before_task_id:before?.id??null}});};
    if(next==='done'&&needsDoneConfirmation(task))setConfirming({task,run});
    else run();
  }
  function saveTask(task:Task|undefined,input:TaskFormInput){
    if(task&&Object.keys(taskChanges(task,input)).length===1){setEditor(null);return;}
    const run=()=>save.mutate({task,input});
    if(task&&input.status==='done'&&needsDoneConfirmation(task))setConfirming({task,run});
    else run();
  }
  function drop(next:Status,before?:Task){
    const task=tasks.items.find(item=>item.id===dragged);setDragged(null);
    // A sorted board does not show positions, so only a drop in another column has a clear meaning.
    if(!task||(sort!=='position'&&task.status===next))return;
    moveTask(task,next,sort==='position'&&before?.repository_id===task.repository_id?before:undefined);
  }
  function taskRepo(task:Task){const found=repositories.items.find(item=>item.id===task.repository_id);return found?`${found.owner_name}/${found.repo_name}`:t('branchDlg.repository');}
  function people(task:Task){return task.assignee_ids.map(id=>{const user=members.items.find(item=>item.user.id===id)?.user;return {id,name:user?.username??t('task.assignee'),imageUrl:user?.avatar_url};});}
  function closeDetail(id:string){closeDetails();document.getElementById(`task-${id}`)?.focus();}
  // The title button stays the keyboard and screen reader target; this only widens the pointer area.
  function openFromCard(event:MouseEvent<HTMLElement>,id:string){
    if((event.target as Element).closest('button,select')||window.getSelection()?.isCollapsed===false)return;
    setSelected(id);
  }
  function statusSelect(task:Task,name:string){return <select aria-label={name} value={task.status} disabled={move.isPending} onChange={event=>moveTask(task,event.target.value as Status)}>{statuses.map(value=><option key={value} value={value}>{t(taskStatusKeys[value])}</option>)}</select>;}
  function card(task:Task){return <article key={task.id} className="task-card" data-task-type={task.task_type??undefined} data-selected={task.id===selected||undefined} data-dragging={task.id===dragged||undefined} draggable={editable(task)&&!move.isPending} onClick={event=>openFromCard(event,task.id)} onDragStart={event=>{event.dataTransfer.setData('text/plain',task.id);event.dataTransfer.effectAllowed='move';setDragged(task.id);}} onDragEnd={()=>setDragged(null)} onDragOver={event=>{if(dragged){event.preventDefault();event.stopPropagation();}}} onDrop={event=>{event.preventDefault();event.stopPropagation();drop(task.status,task);}}>
    <div className="task-card-meta"><span>{task.display_id}</span><PriorityBadge priority={task.priority}/></div>
    <button type="button" id={`task-${task.id}`} className="task-title-button" aria-label={t('tasks.openLabel',{id:task.display_id,title:task.title})} aria-current={task.id===selected||undefined} onClick={()=>setSelected(task.id)}>{task.title}</button>
    {task.task_type&&<TaskTypeBadge type={task.task_type}/>}
    <p className="task-repository"><Icon name="database"/><span>{repositoryNotice(task)??taskRepo(task)}</span></p>
    {task.status==='merged'&&<MergeState task={task} onDone={editable(task)?()=>moveTask(task,'done'):undefined}/>}
    <div className="task-card-footer">
      <span className="task-status-control"><StatusIcon status={task.status}/>{editable(task)?statusSelect(task,t('tasks.statusOf',{id:task.display_id})):t(taskStatusKeys[task.status])}</span>
      {task.due_date&&<time dateTime={task.due_date} title={formatDueDate(task.due_date,locale)}>{formatCardDate(task.due_date,new Date(),locale)}</time>}
      {task.assignee_ids.length?<AvatarGroup people={people(task)} max={3} label={t('tasks.assignees')}/>:<span>{t('task.unassigned')}</span>}
    </div>
  </article>;}
  function row(task:Task){return <li key={task.id} className="task-card task-row" data-selected={task.id===selected||undefined} data-done={task.status==='done'||undefined} onClick={event=>openFromCard(event,task.id)}>
    <span className="item-meta">{task.display_id}</span>
    <div className="row-title"><button type="button" id={`task-${task.id}`} className="task-title-button" aria-label={t('tasks.openLabel',{id:task.display_id,title:task.title})} aria-current={task.id===selected||undefined} onClick={()=>setSelected(task.id)}>{task.title}</button>{task.task_type&&<TaskTypeBadge type={task.task_type}/>}<span className="item-meta">{repositoryNotice(task)??taskRepo(task)}</span>{task.status==='merged'&&<MergeState task={task}/>}</div>
    <span className="task-status-control chip"><StatusIcon status={task.status}/>{editable(task)?statusSelect(task,t('tasks.statusOf',{id:task.display_id})):t(taskStatusKeys[task.status])}</span>
    <span>{task.assignee_ids.length?<AvatarGroup people={people(task)} max={3} label={t('tasks.assignees')}/>:<span className="item-meta">{t('task.unassigned')}</span>}</span>
    <PriorityBadge priority={task.priority}/>
    {task.due_date?<time className="row-due" dateTime={task.due_date} title={formatDueDate(task.due_date,locale)} data-due={task.status!=='done'&&task.due_date<=today?'now':undefined}><Icon name="calendar"/>{formatCardDate(task.due_date,new Date(),locale)}</time>:<span className="item-meta row-due">{t('tasks.noDueDate')}</span>}
  </li>;}
  function table(items:Task[]){return <div className="task-table"><div className="task-row task-row-head" aria-hidden="true"><span>{t('tasks.col.id')}</span><span>{t('tasks.col.task')}</span><span>{t('task.status')}</span><span>{t('task.assignee')}</span><span>{t('task.priority')}</span><span>{t('task.dueDate')}</span></div><ul>{items.map(row)}</ul></div>;}
  const today=localDay();
  // My tasks lists work still to do, so finished tasks stay out unless the status filter asks for them.
  const visible=mine&&!status?tasks.items.filter(task=>task.status!=='done'):tasks.items;
  const ordered=sortTasks(visible,sort);
  const shownStatus=status||mobileStatus;
  const activeFilters=[priority,status,assignee].filter(Boolean).length;
  const full=!!active&&expanded&&!overlay;
  const properties=active&&<dl className="detail-properties">
      <div><dt><Icon name="circle"/>{t('task.status')}</dt><dd>{editable(active)?statusSelect(active,t('tasks.taskStatus')):t(taskStatusKeys[active.status])}</dd></div>
      {active.merge_checks&&<div><dt><Icon name="branch"/>{t('mergeState.label')}</dt><dd><MergeState task={active} onDone={editable(active)?()=>moveTask(active,'done'):undefined}/></dd></div>}
      <div><dt><Icon name="priority"/>{t('task.priority')}</dt><dd><PriorityBadge priority={active.priority}/></dd></div>
      <div><dt><Icon name="tag"/>{t('task.type')}</dt><dd>{active.task_type?<TaskTypeBadge type={active.task_type}/>:t('task.unclassified')}</dd></div>
      <div><dt><Icon name="user"/>{t('task.assignee')}</dt><dd>{active.assignee_ids.length?<><AvatarGroup people={people(active)} label={t('tasks.assignees')}/><span>{people(active).map(person=>person.name).join(', ')}</span></>:t('task.unassigned')}</dd></div>
      <div><dt><Icon name="calendar"/>{t('task.dueDate')}</dt><dd>{active.due_date?<time dateTime={active.due_date}>{formatDueDate(active.due_date,locale)}</time>:t('tasks.noDueDate')}</dd></div>
      <div><dt><Icon name="database"/>{t('branchDlg.repository')}</dt><dd><span>{repositoryNotice(active)??taskRepo(active)}</span></dd></div>
    </dl>;
  const readOnlyNote=active?.archived_at?<p role="note" className="detail-note">{t('tasks.archivedNote')}{writable&&active.repository_state!=='active'?` ${t('tasks.archivedInactive')}`:''}</p>:active&&active.repository_state!=='active'&&<p role="note" className="detail-note">{t('tasks.readOnly')}{writable?` ${t('tasks.readOnlyMove')}`:''}</p>;
  const branch=active&&<><BranchOperations path={`tasks/${active.id}/branches`} queryKey={['branch-operations',profile.user.id,workspaceId,active.id]} workspaceId={workspaceId} userId={profile.user.id} repositories={repositories.items} canWrite={editable(active)} onMerge={(branch,remaining)=>setMerging({branch,remaining})} onDelete={(branch,creator)=>setDeleting({branch,creator})} onRestore={setRecovering}/>
        {editable(active)&&<button type="button" className="primary-button" onClick={()=>{suggestion.reset();setNaming(active);}}><Icon name="branch"/>{t('branchDlg.create')}</button>}</>;
  const actions=active&&<>
    {active.archived_at&&canRestore(active)&&<div className="item-actions"><RestoreButton task={active} restoring={restoring} onRestore={restoreTask}/></div>}
    {writable&&!active.archived_at&&!editable(active)&&<div className="item-actions"><button type="button" className="primary-button" onClick={()=>{move.reset();setRelocating(active);}}>{t('tasks.moveAnother')}</button></div>}
    {editable(active)&&<div className="item-actions"><button type="button" className="secondary-button" onClick={()=>{archive.reset();setArchiving(active);}}>{t('tasks.archive')}</button></div>}
  </>;
  const editButton=active&&editable(active)&&<button type="button" className="icon-button" title={t('tasks.edit')} onClick={()=>startEdit(active)}><Icon name="edit"/><span className="sr-only">{t('tasks.edit')}</span></button>;
  const detail=active&&<>
    <div className="detail-top"><strong>{active.display_id}</strong><div>{!overlay&&<button type="button" className="icon-button" title={t('tasks.fullView')} onClick={()=>setExpanded(true)}><Icon name="expand"/><span className="sr-only">{t('tasks.fullView')}</span></button>}{editButton}<button type="button" className="icon-button" title={t('common.close')} onClick={()=>closeDetail(active.id)}><Icon name="close"/><span className="sr-only">{t('common.close')}</span></button></div></div>
    <h2 className="detail-title">{active.title}</h2>
    <p className="task-description">{active.description||t('tasks.noDescription')}</p>
    {readOnlyNote}{properties}
    {branch&&<section className="detail-branch" aria-labelledby="detail-branch-title"><h3 id="detail-branch-title"><Icon name="branch"/>{t('tasks.gitBranch')}</h3>{branch}</section>}
    {actions}
  </>;
  const fullPage=full&&<div className="task-page">
    <button type="button" className="back-link" onClick={()=>setExpanded(false)}><Icon name="arrowLeft"/>{mine?t('tasks.backMine'):t('tasks.backBoard')}</button>
    <div className="task-page-heading"><span className="chip">{active.display_id}</span><h1 id="tasks-title">{active.title}</h1>{editButton}</div>
    <p role="status" className="task-notice">{move.isPending&&t('tasks.moving')}</p><RequestError error={tasks.error} onRetry={tasks.refetch}/>{!relocating&&<RequestError error={move.error}/>}{inArchive&&<RequestError error={restore.error}/>}
    {readOnlyNote}
    <div className="task-page-grid">
      <section className="panel-card" aria-label={t('task.description')}><header className="card-header"><h2><Icon name="text"/>{t('task.description')}</h2></header><p className="task-description">{active.description||t('tasks.noDescription')}</p></section>
      <div><section className="panel-card" aria-label={t('tasks.properties')}><header className="card-header"><h2><Icon name="info"/>{t('tasks.properties')}</h2></header>{properties}{actions}</section>
      {branch&&<section className="panel-card task-page-branch" aria-label={t('nav.group.development')}><header className="card-header"><h2><Icon name="branch"/>{t('nav.group.development')}</h2></header>{branch}</section>}</div>
    </div>
  </div>;
  return <section className={`tasks-panel${active&&!overlay&&!full?' has-detail':''}`} aria-labelledby="tasks-title">
    {full?fullPage:<div className="tasks-main">
    <div className="workspace-heading"><h1 id="tasks-title" tabIndex={-1}>{mine?t('nav.myTasks'):t('nav.board')}</h1><div className="heading-actions"><WorkspaceMembers workspaceId={workspaceId} profile={profile}/>{writable&&<button type="button" className="primary-button" disabled={!canCreate} onClick={()=>startEdit()}><Icon name="plus"/>{t('task.new')}</button>}</div></div>
    {writable&&!canCreate&&<p className="item-meta" role="status">{t('tasks.selectRepoHint')}</p>}
    <div className="task-toolbar">
      {!mine&&<div className="task-view-toggle" role="group" aria-label={t('tasks.view')}><button type="button" aria-pressed={view==='board'} onClick={()=>changeView('board')}><Icon name="board"/>{t('tasks.view.board')}</button><button type="button" aria-pressed={view==='list'} onClick={()=>changeView('list')}><Icon name="list"/>{t('tasks.view.list')}</button><button type="button" aria-pressed={inArchive} onClick={()=>changeView('archived')}><Icon name="box"/>{t('tasks.view.archived')}</button></div>}
      <div className="task-toolbar-actions">
        <button type="button" className="toolbar-button filter-toggle" aria-expanded={filtersOpen} aria-controls="task-filters" onClick={()=>setFiltersOpen(open=>!open)}><Icon name="filter"/>{t('tasks.filter')}{activeFilters>0&&<span className="count">{activeFilters}<span className="sr-only">{t('tasks.filter.active')}</span></span>}<Icon name="chevron"/></button>
        {!inArchive&&<label className="toolbar-button"><Icon name="sort"/><select aria-label={t('tasks.sort')} value={sort} onChange={event=>setSort(event.target.value as Sort)}>{Object.entries(sortKeys).map(([value,key])=><option key={value} value={value}>{t(key)}</option>)}</select></label>}
      </div>
    </div>
    <div id="task-filters" className="task-filters" hidden={!filtersOpen}><label>{t('task.status')}<select value={status} onChange={event=>onFilter({status:event.target.value as Status|''})}><option value="">{t('tasks.allStatuses')}</option>{statuses.map(value=><option key={value} value={value}>{t(taskStatusKeys[value])}</option>)}</select></label><label>{t('task.priority')}<select value={priority} onChange={event=>onFilter({priority:event.target.value as Priority|''})}><option value="">{t('tasks.allPriorities')}</option>{priorities.map(value=><option key={value} value={value}>{t(priorityKeys[value])}</option>)}</select></label>{!mine&&<label>{t('task.assignee')}<select value={assignee} onChange={event=>onFilter({assignee:event.target.value})}><option value="">{t('tasks.allAssignees')}</option>{assignee&&!members.items.some(item=>item.user.id===assignee)&&<option value={assignee}>{t('tasks.unknownMember')}</option>}{members.items.map(item=><option key={item.user.id} value={item.user.id}>{item.user.username}</option>)}</select></label>}<button type="button" className="secondary-button" onClick={()=>onFilter(noFilters)}>{t('tasks.clearFilters')}</button></div>
    <RequestError error={repositories.error} onRetry={repositories.refetch}/><RequestError error={members.error} onRetry={members.refetch}/>
    {repositories.hasNextPage&&<button className="secondary-button" onClick={()=>repositories.fetchNextPage()}>{t('tasks.loadMoreRepositories')}</button>}{members.hasNextPage&&<button className="secondary-button" onClick={()=>members.fetchNextPage()}>{t('tasks.loadMoreMembers')}</button>}
    {tasks.isPending?<LoadingState inline label={t('overview.loadingTasks')}/>:<p role="status" className="task-notice">{move.isPending&&t('tasks.moving')}</p>}
    <RequestError error={tasks.error} onRetry={tasks.refetch}/>{!relocating&&<RequestError error={move.error}/>}
    {inArchive&&<RequestError error={restore.error}/>}
    {tasks.incomplete&&<div role="status" className="task-notice"><p>{t('tasks.incomplete')}</p><button className="secondary-button" disabled={retrying===path} onClick={()=>{setRetrying(path);void tasks.refetch().finally(()=>setRetrying(current=>current===path?'':current));}}>{t('tasks.tryAgain')}</button></div>}
    {tasks.isSuccess&&!visible.length&&!tasks.hasNextPage&&!tasks.incomplete&&<div className="workspace-state"><h3>{t('tasks.none.title')}</h3><p>{mine?t('tasks.none.mine'):t(inArchive?'tasks.none.archived':'tasks.none.board')}</p></div>}
    {view==='board'&&!status&&<div className="status-tabs" role="group" aria-label={t('tasks.boardStatus')}>{statuses.map(value=><button key={value} type="button" aria-pressed={mobileStatus===value} onClick={()=>setMobileStatus(value)}>{t(taskStatusKeys[value])}<span className="count">{ordered.filter(task=>task.status===value).length}</span></button>)}</div>}
    {view==='board'?<div className="task-board">{statuses.filter(value=>!status||status===value).map(value=>{const items=ordered.filter(task=>task.status===value);return <section key={value} className="task-column" data-mobile-active={value===shownStatus||undefined} aria-label={t(taskStatusKeys[value])} onDragOver={event=>{if(dragged)event.preventDefault();}} onDrop={event=>{event.preventDefault();drop(value);}}>
      <header><StatusIcon status={value}/><h2>{t(taskStatusKeys[value])}</h2><span className="count">{items.length}</span>{writable&&<button type="button" className="icon-button" aria-label={t('tasks.addToColumn',{status:t(taskStatusKeys[value])})} disabled={!canCreate} onClick={()=>startEdit(undefined,value)}><Icon name="plus"/></button>}</header>
      {items.map(card)}{!items.length&&<p className="task-empty">{t('tasks.noTasks')}</p>}
      {writable&&<button type="button" className="task-add" disabled={!canCreate} onClick={()=>startEdit(undefined,value)}><Icon name="plus"/>{t('tasks.add')}<span className="sr-only">{t('tasks.addTo',{status:t(taskStatusKeys[value])})}</span></button>}
    </section>;})}</div>:inArchive?tasks.items.length>0&&<div className="task-list"><div className="panel-card"><ArchivedTasks tasks={tasks.items} selected={selected} restoring={restoring} canRestore={canRestore} repository={task=>repositoryNotice(task)??taskRepo(task)} onOpen={setSelected} onRowClick={openFromCard} onRestore={restoreTask}/></div></div>:ordered.length>0&&<div className="task-list">{mine?groupTasks(ordered,today).map(group=><section key={group.id} className="panel-card" data-group={group.id} aria-label={t(group.labelKey)}><header className="card-header"><h2><Icon name={groupIcons[group.id]}/>{t(group.labelKey)}<span className="item-meta">({group.tasks.length})</span></h2></header>{table(group.tasks)}</section>):<div className="panel-card">{table(ordered)}</div>}</div>}
    <LoadMore query={tasks}/>
    </div>}
    {active&&!overlay&&!full&&<aside className="task-detail" aria-label={t('tasks.detailsOf',{id:active.display_id})}>{detail}</aside>}
    {active&&overlay&&!dialogOpen&&<Dialog title={t('tasks.details')} className="task-details-dialog" closable={false} onDismiss={()=>setSelected(null)}><RequestError error={move.error}/>{inArchive&&<RequestError error={restore.error}/>}{detail}</Dialog>}
    {editor&&<TaskDialog currentUserId={profile.user.id} task={editor.task} initialStatus={editor.status} initialRepository={repo||undefined} repositories={repositories} members={members} busy={save.isPending} error={editor.task&&versionConflict(save.error)?new APIError(409,'task.conflict'):save.error} onDismiss={()=>setEditor(null)} onSave={input=>saveTask(editor.task,input)}/>}
    {confirming&&<ConfirmDialog title={t('mergeState.confirmTitle')} message={t(confirming.task.merge_checks==='failed'?'mergeState.confirmFailed':'mergeState.confirmWaiting',{id:confirming.task.display_id})} action={t('mergeState.moveDone')} busy={false} onConfirm={()=>{setConfirming(null);confirming.run();}} onDismiss={()=>setConfirming(null)}/>}
    {archiving&&<ConfirmDialog title={t('tasks.archive.title')} message={t('tasks.archive.message',{id:archiving.display_id})} action={t('tasks.archive')} busy={archive.isPending} error={archive.error} onConfirm={()=>archive.mutate(archiving)} onDismiss={()=>setArchiving(null)}/>}
    {relocating&&<MoveTaskDialog task={relocating} repositories={repositories} busy={move.isPending} error={move.error} onDismiss={()=>{move.reset();setRelocating(null);}} onMove={repository_id=>move.mutate({task:relocating,input:{version:relocating.version,repository_id}})}/>}
    {naming&&<BranchNameDialog task={naming} repositories={repositories} userId={profile.user.id} busy={suggestion.isPending} error={suggestion.error} onDismiss={()=>{suggestion.reset();setNaming(null);}} onGenerate={input=>suggestion.mutateAsync({task:naming,input})} onCreate={(input,key)=>createBranch(naming,input,key)} onRefresh={async id=>{const result=await api<BranchOperation>(`branches/${id}`);await refreshBranches();return result;}}/>}
    {merging&&active&&<MergeDialog branch={merging.branch} task={active} remaining={merging.remaining} canWrite={editable(active)} profile={profile} onProfile={onProfile} onChanged={async()=>{await Promise.all([refreshBranches(merging.branch.repository_id),refresh()]);}} onDone={()=>{setMerging(null);moveTask(active,'done');}} onDelete={branch=>{setMerging(null);setDeleting({branch});}} onDismiss={()=>setMerging(null)}/>}
    {deleting&&<DeleteBranchDialog branch={deleting.branch} creator={deleting.creator} profile={profile} onProfile={onProfile} onChanged={()=>refreshBranches(deleting.branch.repository_id)} onDismiss={()=>setDeleting(null)}/>}
    {recovering&&<RestoreBranchDialog branch={recovering} profile={profile} onProfile={onProfile} onChanged={()=>refreshBranches(recovering.repository_id)} onDismiss={()=>setRecovering(null)}/>}
  </section>;
}
