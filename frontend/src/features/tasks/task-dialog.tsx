'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import { Controller,useForm } from 'react-hook-form';
import { z } from 'zod';
import { Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import { LoadMore } from '@/components/load-more';
import type { Member,Repository } from '../auth/api';
import { priorities,priorityNames,statuses,statusNames,taskTypes,taskTypeNames,type Label,type Task,type TaskFormInput } from './task-model';

const schema=z.object({repository_id:z.uuid(),title:z.string().trim().min(1,'Enter a title').max(160),description:z.string().max(6000),status:z.enum(statuses),priority:z.enum(priorities),task_type:z.union([z.enum(taskTypes),z.literal('')]),assignee_ids:z.array(z.string()).max(50),label_ids:z.array(z.string()).max(50),due_date:z.string()});
type Values=z.infer<typeof schema>;
export type Options<T>={items:T[];isPending:boolean;error:Error|null;refetch:()=>unknown;hasNextPage:boolean;isFetchingNextPage:boolean;fetchNextPage:()=>unknown};

const today=()=>{const d=new Date();return `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`;};

export function TaskDialog({task,currentUserId,initialStatus,initialRepository,repositories,members,labels,busy,error,onDismiss,onSave}:{task?:Task;currentUserId:string;initialStatus?:Task['status'];initialRepository?:string;repositories:Options<Repository>;members:Options<Member>;labels:Options<Label>;busy:boolean;error:Error|null;onDismiss:()=>void;onSave:(data:TaskFormInput)=>void}) {
  const form=useForm<Values>({resolver:zodResolver(schema.refine(values=>!!task&&!task.task_type||!!values.task_type,{path:['task_type'],message:'Select a task type.'})),defaultValues:{repository_id:task?.repository_id??initialRepository??'',title:task?.title??'',description:task?.description??'',status:task?.status??initialStatus??'todo',priority:task?.priority??'medium',task_type:task?.task_type??'',assignee_ids:task?.assignee_ids??[currentUserId],label_ids:task?.label_ids??[],due_date:task?task.due_date??'':today()}});
  const errors=form.formState.errors;
  const selectedRepo=task && !repositories.items.some(repo=>repo.id===task.repository_id)?task.repository_id:null;
  return <Dialog title={task?`Edit ${task.display_id}`:'New task'} className="task-dialog" busy={busy} onDismiss={onDismiss}>
    <form onSubmit={form.handleSubmit(({task_type,...values})=>onSave({...values,...(task_type?{task_type}:{}),due_date:values.due_date||null}))}>
      <fieldset disabled={busy} className="task-form-fields">
        <label htmlFor="task-title">Title</label><input id="task-title" autoFocus maxLength={160} {...form.register('title')} aria-invalid={!!errors.title}/>{errors.title&&<p className="form-error" role="alert">{errors.title.message}</p>}
        <label htmlFor="task-description">Description</label><textarea id="task-description" rows={4} maxLength={6000} {...form.register('description')}/>
        <label htmlFor="task-type">Task type</label><select id="task-type" {...form.register('task_type')} aria-required={!task||!!task.task_type} aria-invalid={!!errors.task_type} aria-describedby={errors.task_type?'task-type-error':undefined}>{!task?.task_type&&<option value="">{task?'Unclassified':'Select task type'}</option>}{taskTypes.map(type=><option key={type} value={type}>{taskTypeNames[type]}</option>)}</select>
        {errors.task_type&&<p id="task-type-error" className="form-error" role="alert">{errors.task_type.message}</p>}
        <div className="task-form-row"><div><label htmlFor="task-status">Status</label><select id="task-status" {...form.register('status')}>{statuses.map(status=><option key={status} value={status}>{statusNames[status]}</option>)}</select></div><div><label htmlFor="task-priority">Priority</label><select id="task-priority" {...form.register('priority')}>{priorities.map(priority=><option key={priority} value={priority}>{priorityNames[priority]}</option>)}</select></div></div>
        <div className="task-form-row"><div><label htmlFor="task-due">Due date</label><input id="task-due" type="date" {...form.register('due_date')}/></div><div>
        <label htmlFor="task-repo">Repository</label><select id="task-repo" {...form.register('repository_id')} aria-invalid={!!errors.repository_id}><option value="">Select a repository</option>{selectedRepo&&<option value={selectedRepo}>Current repository</option>}{repositories.items.filter(repo=>repo.state==='active').map(repo=><option key={repo.id} value={repo.id}>{repo.owner_name}/{repo.repo_name}</option>)}</select>
        {errors.repository_id&&<p className="form-error" role="alert">Select a repository.</p>}
        <RequestError error={repositories.error} onRetry={repositories.refetch}/><LoadMore query={repositories}/>
        </div></div>
        <div className="task-form-row">
        <div><label htmlFor="task-assignee">Assignee</label><Controller control={form.control} name="assignee_ids" render={({field})=><select id="task-assignee" value={field.value[0]??''} onChange={event=>field.onChange(event.target.value?[event.target.value,...field.value.slice(1).filter(id=>id!==event.target.value)]:[])}><option value="">Unassigned</option>{members.items.map(member=><option key={member.user.id} value={member.user.id}>{member.user.username}{member.user.id===currentUserId?' (you)':''}</option>)}{field.value[0]&&!members.items.some(member=>member.user.id===field.value[0])&&<option value={field.value[0]}>Previous assignee</option>}</select>}/>{members.isPending&&<LoadingState inline label="Loading members…"/>}<RequestError error={members.error} onRetry={members.refetch}/><LoadMore query={members}/>{errors.assignee_ids&&<p role="alert" className="form-error">Choose up to 50 assignees.</p>}</div>
        <fieldset><legend>Labels</legend><div className="task-options">{labels.items.map(label=><label key={label.id}><input type="checkbox" value={label.id} {...form.register('label_ids')}/><span className="task-label-dot" style={{backgroundColor:label.color}}/>{label.name}</label>)}{task?.label_ids.filter(id=>!labels.items.some(label=>label.id===id)).map(id=><label key={id}><input type="checkbox" value={id} {...form.register('label_ids')}/>Existing label</label>)}{labels.isPending&&<LoadingState inline label="Loading labels…"/>}</div><RequestError error={labels.error} onRetry={labels.refetch}/><LoadMore query={labels}/>{errors.label_ids&&<p role="alert" className="form-error">Choose up to 50 labels.</p>}</fieldset>
        </div>
      </fieldset>
      <RequestError error={error}/>
      <div className="dialog-actions"><button type="button" className="secondary-button" disabled={busy} onClick={onDismiss}>Cancel</button><button type="submit" className="primary-button" disabled={busy}>{busy?'Saving…':task?'Save changes':'Create task'}</button></div>
    </form>
  </Dialog>;
}
