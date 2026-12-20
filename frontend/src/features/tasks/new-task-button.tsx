'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Icon } from '@/components/icon';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Member,type PanelProps,type Repository } from '../auth/api';
import { TaskDialog } from './task-dialog';
import type { Label,Task,TaskFormInput } from './task-model';

// Creates a task from pages that do not show the board.
export function NewTaskButton(props:PanelProps) {
  const [open,setOpen]=useState(false);
  const [notice,setNotice]=useState('');
  if(props.role==='viewer')return null;
  return <><span role="status" className="item-meta">{notice}</span><button type="button" className="primary-button" onClick={()=>{setNotice('');setOpen(true);}}><Icon name="plus"/>New task</button>{open&&<NewTask {...props} onClose={saved=>{setOpen(false);if(saved)setNotice(`${saved.display_id} created`);}}/>}</>;
}

function NewTask({workspaceId,profile,onProfile,onClose}:PanelProps&{onClose:(saved?:Task)=>void}) {
  const client=useQueryClient();
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const members=usePages<Member>(['members',profile.user.id,workspaceId],`workspaces/${workspaceId}/members`);
  const labels=usePages<Label>(['labels',profile.user.id,workspaceId],`workspaces/${workspaceId}/labels`);
  const save=useMutation({mutationFn:(input:TaskFormInput)=>withCurrentSession(profile,onProfile,csrf=>api<Task>(`workspaces/${workspaceId}/tasks`,{method:'POST',body:input,csrf})),onSuccess:task=>{
    void client.invalidateQueries({queryKey:['tasks',profile.user.id,workspaceId]});
    void client.invalidateQueries({queryKey:['activity',profile.user.id,workspaceId]});
    onClose(task);
  }});
  return <TaskDialog currentUserId={profile.user.id} repositories={repositories} members={members} labels={labels} busy={save.isPending} error={save.error} onDismiss={()=>onClose()} onSave={input=>save.mutate(input)}/>;
}
