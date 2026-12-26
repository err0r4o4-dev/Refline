import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { zodResolver } from '@hookform/resolvers/zod';
import { useMemo } from 'react';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { api,withCurrentSession,type Profile,type Workspace } from '../auth/api';
import { validTemplate } from './branch-template';

// The saved template is always accepted, so an older one never blocks a change of the name.
const schema=(savedTemplate:string)=>z.object({name:z.string().trim().min(1,'validation.workspaceName').max(80),branch_template:z.string().trim().refine(value=>value===savedTemplate||validTemplate(value),'validation.branchTemplate')});
type Values=z.infer<ReturnType<typeof schema>>;

// Loads a workspace and saves only the settings that changed.
export function useWorkspaceSettings({id,profile,onProfile,onSaved}:{id:string;profile:Profile;onProfile:(profile:Profile)=>void;onSaved:()=>void}) {
  const client=useQueryClient();
  const detail=useQuery({queryKey:['workspace',profile.user.id,id],queryFn:()=>api<Workspace>(`workspaces/${id}`)});
  const savedTemplate=detail.data?.branch_template??'';
  const resolver=useMemo(()=>zodResolver(schema(savedTemplate)),[savedTemplate]);
  const form=useForm<Values>({resolver,values:{name:detail.data?.name??'',branch_template:savedTemplate},resetOptions:{keepDirtyValues:true}});
  const {dirtyFields}=form.formState;
  const update=useMutation({mutationFn:(values:Partial<Values>)=>withCurrentSession(profile,onProfile,csrf=>api<Workspace>(`workspaces/${id}`,{method:'PATCH',body:values,csrf})),onSuccess:async result=>{form.reset({name:result.name,branch_template:result.branch_template});client.setQueryData(['workspace',profile.user.id,id],result);await client.invalidateQueries({queryKey:['workspaces',profile.user.id]});onSaved();}});
  const submit=form.handleSubmit(values=>update.mutate({...(dirtyFields.name && {name:values.name}),...(dirtyFields.branch_template && {branch_template:values.branch_template})}));
  const editable=detail.data?.role==='owner'||detail.data?.role==='admin';
  return {detail,form,update,submit,editable};
}
