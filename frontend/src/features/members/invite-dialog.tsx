'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { zodResolver } from '@hookform/resolvers/zod';
import { useRef,useState } from 'react';
import { useForm,useWatch } from 'react-hook-form';
import { z } from 'zod';
import { Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Invitation,type InvitationCreate,type InvitedRole,type PanelProps,type Repository } from '../auth/api';
import { accessLabels,roleLabels } from './labels';

// Larger invitations may not finish on GitHub within one request.
const maxRepositories=10;
const schema=z.object({
  github_username:z.string().trim().min(1,'Enter a GitHub username').max(100).regex(/^[A-Za-z0-9](?:[A-Za-z0-9_-]*[A-Za-z0-9])?$/,'Enter a valid GitHub username'),
  role:z.enum(['admin','member','viewer']),
  access:z.record(z.string(),z.enum(['none','pull','push'])),
});
type Values=z.infer<typeof schema>;

function selected(access:Values['access']):InvitationCreate['repositories'] {
  return Object.entries(access).flatMap(([repository_id,permission])=>permission==='none'?[]:[{repository_id,permission}]);
}

export function InviteDialog({workspaceId,profile,onProfile,roles,onClose}:PanelProps&{roles:InvitedRole[];onClose:()=>void}) {
  const client=useQueryClient();
  const attempt=useRef({payload:'',key:''});
  const [discarding,setDiscarding]=useState(false);
  const [accessError,setAccessError]=useState('');
  const [result,setResult]=useState<Invitation|null>(null);
  const form=useForm<Values>({resolver:zodResolver(schema),defaultValues:{github_username:'',role:'member',access:{}}});
  const values=useWatch({control:form.control});
  const dirty=!!values.github_username || values.role!=='member' || Object.values(values.access??{}).some(value=>value!=='none');
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const active=repositories.items.filter(item=>item.state==='active');
  const invite=useMutation({mutationFn:(body:InvitationCreate)=>{
    // A retry of the same details must reuse the key, so GitHub is never asked twice for one invitation.
    const payload=JSON.stringify(body);
    if (attempt.current.payload!==payload) attempt.current={payload,key:crypto.randomUUID()};
    const idempotencyKey=attempt.current.key;
    return withCurrentSession(profile,onProfile,csrf=>api<Invitation>(`workspaces/${workspaceId}/invitations`,{method:'POST',body,csrf,idempotencyKey}));
  },onSuccess:invitation=>{
    setResult(invitation);
    return client.invalidateQueries({queryKey:['workspace-invitations',profile.user.id,workspaceId]});
  }});
  function submit(input:Values) {
    const chosen=selected(input.access);
    const problem=chosen.length===0?'Select access to at least one repository':chosen.length>maxRepositories?`Select up to ${maxRepositories} repositories for one invitation`:'';
    setAccessError(problem);
    if (!problem) invite.mutate({github_username:input.github_username,role:input.role,repositories:chosen});
  }
  const dismiss=()=>{if (dirty) setDiscarding(true); else onClose();};
  if (result) return <Dialog key="result" title="Invitation created" busy={invite.isPending} onDismiss={onClose}>
    <p>{result.github_username} can join after GitHub confirms all requested repository access.</p>
    <ul className="access-list">{result.repositories.map(item=>{const found=active.find(repository=>repository.id===item.repository_id);return <li key={item.repository_id}>{found?`${found.owner_name}/${found.repo_name}`:'Repository'} · {accessLabels[item.state]}</li>;})}</ul>
    {result.repositories.some(item=>item.state==='failed') && <p className="form-error" role="alert">GitHub could not grant some of the requested access. Personal repositories only support write invitations. Review the failed repositories before sending a new invitation.</p>}
    <RequestError error={invite.error}/>
    <div className="dialog-actions">
      {result.status==='pending' && result.repositories.some(item=>item.state==='pending'||item.state==='unknown') && <button className="secondary-button" disabled={invite.isPending} onClick={()=>{if(invite.variables) invite.mutate(invite.variables);}}>{invite.isPending?'Refreshing…':'Refresh invitation'}</button>}
      <button className="primary-button" autoFocus disabled={invite.isPending} onClick={onClose}>Done</button>
    </div>
  </Dialog>;
  return <Dialog key="form" title="Invite member" busy={invite.isPending} onDismiss={dismiss}>
    <form onSubmit={form.handleSubmit(submit)} noValidate>
      <label htmlFor="invite-username">GitHub username</label><input id="invite-username" autoFocus autoComplete="off" spellCheck={false} {...form.register('github_username')} aria-invalid={!!form.formState.errors.github_username}/>
      {form.formState.errors.github_username && <p role="alert" className="form-error">{form.formState.errors.github_username.message}</p>}
      <label htmlFor="invite-role">Workspace role</label><select id="invite-role" {...form.register('role')}>{roles.map(role=><option key={role} value={role}>{roleLabels[role]}</option>)}</select>
      <fieldset><legend>Repository access on GitHub</legend>
        {repositories.isPending && <LoadingState inline label="Loading repositories…"/>}
        <RequestError error={repositories.error} onRetry={()=>repositories.refetch()}/>
        {repositories.isSuccess && active.length===0 && !repositories.hasNextPage && <p className="item-meta">Connect a repository before inviting members.</p>}
        {active.map(item=><div className="access-row" key={item.id}><label htmlFor={`access-${item.id}`}>{item.owner_name}/{item.repo_name}</label><select id={`access-${item.id}`} {...form.register(`access.${item.id}`)}><option value="none">No access</option><option value="pull">Read</option><option value="push">Write</option></select></div>)}
        <LoadMore query={repositories}/>
      </fieldset>
      {accessError && <p role="alert" className="form-error">{accessError}</p>}
      <p className="item-meta">GitHub sends an invitation for each repository the user cannot access yet. You need admin access to those repositories.</p>
      <RequestError error={invite.error}/>
      {discarding?<div className="dialog-actions" role="group" aria-label="Discard this invitation?"><p role="alert">Discard this invitation?</p><button type="button" className="secondary-button" autoFocus onClick={()=>setDiscarding(false)}>Keep editing</button><button type="button" className="danger-button" onClick={onClose}>Discard</button></div>
      :<div className="dialog-actions"><button type="button" className="secondary-button" disabled={invite.isPending} onClick={dismiss}>Cancel</button><button type="submit" className="primary-button" disabled={invite.isPending}>{invite.isPending?'Inviting…':'Send invitation'}</button></div>}
    </form>
  </Dialog>;
}
