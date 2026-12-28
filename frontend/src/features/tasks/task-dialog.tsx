'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import { useEffect,useEffectEvent } from 'react';
import { Controller,useForm } from 'react-hook-form';
import { z } from 'zod';
import { Dialog } from '@/components/dialog';
import { DiscardGuard,useDiscardGuard } from '@/components/discard-guard';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import { LoadMore } from '@/components/load-more';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import type { Member,Repository } from '../auth/api';
import { priorities,priorityKeys,statuses,taskStatusKeys,taskTypes,taskTypeNames,type Task,type TaskFormInput } from './task-model';

const schema=z.object({repository_id:z.string(),title:z.string().trim().min(1,'validation.title').max(160),description:z.string().max(6000),status:z.enum(statuses),priority:z.enum(priorities),task_type:z.union([z.enum(taskTypes),z.literal('')]),assignee_ids:z.array(z.string()).max(50),due_date:z.string()});
type Values=z.infer<typeof schema>;
export type Options<T>={items:T[];isPending:boolean;error:Error|null;refetch:()=>unknown;hasNextPage:boolean;isFetchingNextPage:boolean;fetchNextPage:()=>unknown};

const taskValues=(task:Task):Values=>({repository_id:task.repository_id,title:task.title,description:task.description,status:task.status,priority:task.priority,task_type:task.task_type??'',assignee_ids:task.assignee_ids,due_date:task.due_date??''});
const today=()=>{const d=new Date();return `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`;};

export function TaskDialog({task,currentUserId,initialStatus,initialRepository,repositories,members,busy,error,onDismiss,onSave}:{task?:Task;currentUserId:string;initialStatus?:Task['status'];initialRepository?:string;repositories:Options<Repository>;members:Options<Member>;busy:boolean;error:Error|null;onDismiss:()=>void;onSave:(data:TaskFormInput)=>void}) {
  const t=useT();
  const form=useForm<Values>({resolver:zodResolver(schema.refine(values=>!!task&&!task.task_type||!!values.task_type,{path:['task_type'],message:'validation.taskType'})),defaultValues:task?taskValues(task):{repository_id:initialRepository??'',title:'',description:'',status:initialStatus??'todo',priority:'medium',task_type:'',assignee_ids:[currentUserId],due_date:today()}});
  // Reading dirtyFields makes the form track them, which keepDirtyValues needs.
  const {errors,isDirty,dirtyFields}=form.formState;
  const rebase=useEffectEvent(()=>{if(task&&dirtyFields)form.reset(taskValues(task),{keepDirtyValues:true});});
  // After a conflict, only the fields that the user changed keep their values.
  useEffect(()=>rebase(),[task?.version]);
  const guard=useDiscardGuard(isDirty,onDismiss);
  return <Dialog title={task?t('task.edit',{id:task.display_id}):t('task.new')} className="task-dialog" busy={busy} onDismiss={guard.dismiss}>
    <form onSubmit={form.handleSubmit(({task_type,...values})=>{const repository_id=values.repository_id||repositories.items.find(repo=>repo.state==='active')?.id;if(!repository_id){form.setError('repository_id',{message:'task.noActiveRepository'});return;}onSave({...values,repository_id,...(task_type?{task_type}:{}),due_date:values.due_date||null});})}>
      <fieldset disabled={busy} className="task-form-fields">
        <label htmlFor="task-title">{t('task.title')}</label><input id="task-title" autoFocus maxLength={160} {...form.register('title')} aria-invalid={!!errors.title}/>{errors.title&&<p className="form-error" role="alert">{msg(t,errors.title.message)}</p>}
        <label htmlFor="task-description">{t('task.description')}</label><textarea id="task-description" rows={4} maxLength={6000} {...form.register('description')}/>
        <fieldset id="task-type" role="radiogroup" aria-labelledby="task-type-label" aria-required={!task||!!task.task_type} aria-invalid={!!errors.task_type} aria-describedby={errors.task_type?'task-type-error':undefined}><legend id="task-type-label">{t('task.type')}</legend>
          <div className="type-choices">{taskTypes.map(type=><label key={type} data-task-type={type}><input type="radio" value={type} {...form.register('task_type')}/>{taskTypeNames[type]}</label>)}</div>
          {errors.task_type&&<p id="task-type-error" className="form-error field-error" role="alert">{msg(t,errors.task_type.message)}</p>}
        </fieldset>
        <div className="task-cells"><div><label htmlFor="task-status">{t('task.status')}</label><select id="task-status" {...form.register('status')}>{statuses.map(status=><option key={status} value={status}>{t(taskStatusKeys[status])}</option>)}</select></div><div><label htmlFor="task-priority">{t('task.priority')}</label><select id="task-priority" {...form.register('priority')}>{priorities.map(priority=><option key={priority} value={priority}>{t(priorityKeys[priority])}</option>)}</select></div>
        <div><label htmlFor="task-assignee">{t('task.assignee')}</label><Controller control={form.control} name="assignee_ids" render={({field})=><select id="task-assignee" value={field.value[0]??''} onChange={event=>field.onChange(event.target.value?[event.target.value,...field.value.slice(1).filter(id=>id!==event.target.value)]:[])}><option value="">{t('task.unassigned')}</option>{members.items.map(member=><option key={member.user.id} value={member.user.id}>{member.user.username}{member.user.id===currentUserId?` ${t('task.you')}`:''}</option>)}{field.value[0]&&!members.items.some(member=>member.user.id===field.value[0])&&<option value={field.value[0]}>{t('task.previousAssignee')}</option>}</select>}/>{members.isPending&&<LoadingState inline label={t('members.loading')}/>}<RequestError error={members.error} onRetry={members.refetch}/><LoadMore query={members}/>{errors.assignee_ids&&<p role="alert" className="form-error">{t('task.assigneeLimit')}</p>}</div>
        <div><label htmlFor="task-due">{t('task.dueDate')}</label><input id="task-due" type="date" {...form.register('due_date')}/></div>
        </div>
        {errors.repository_id&&<p className="form-error" role="alert">{msg(t,errors.repository_id.message)}</p>}
      </fieldset>
      <RequestError error={error}/>
      <DiscardGuard guard={guard}><button type="button" className="secondary-button" disabled={busy} onClick={guard.dismiss}>{t('common.cancel')}</button><button type="submit" className="primary-button" disabled={busy}>{busy?t('common.saving'):task?t('common.save'):t('task.create')}</button></DiscardGuard>
    </form>
  </Dialog>;
}
