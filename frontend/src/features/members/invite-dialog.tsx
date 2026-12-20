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
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Invitation,type InvitationCreate,type InvitedRole,type PanelProps,type Repository } from '../auth/api';
import { accessKeys,roleKeys } from './labels';

// Larger invitations may not finish on GitHub within one request.
const maxRepositories=10;
const schema=z.object({
  github_username:z.string().trim().min(1,'validation.githubUsername').max(100).regex(/^[A-Za-z0-9](?:[A-Za-z0-9_-]*[A-Za-z0-9])?$/,'validation.githubUsernameInvalid'),
  role:z.enum(['admin','member','viewer']),
  access:z.record(z.string(),z.enum(['none','pull','push'])),
});
type Values=z.infer<typeof schema>;

function selected(access:Values['access']):InvitationCreate['repositories'] {
  return Object.entries(access).flatMap(([repository_id,permission])=>permission==='none'?[]:[{repository_id,permission}]);
}

export function InviteDialog({workspaceId,profile,onProfile,roles,onClose}:PanelProps&{roles:InvitedRole[];onClose:()=>void}) {
  const t=useT();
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
    const problem=chosen.length===0?t('invite.error.selectAccess'):chosen.length>maxRepositories?t('invite.error.tooMany',{max:maxRepositories}):'';
    setAccessError(problem);
    if (!problem) invite.mutate({github_username:input.github_username,role:input.role,repositories:chosen});
  }
  const dismiss=()=>{if (dirty) setDiscarding(true); else onClose();};
  if (result) return <Dialog key="result" title={t('invite.created')} busy={invite.isPending} onDismiss={onClose}>
    <p>{t('invite.createdBody',{name:result.github_username})}</p>
    <ul className="access-list">{result.repositories.map(item=>{const found=active.find(repository=>repository.id===item.repository_id);return <li key={item.repository_id}>{found?`${found.owner_name}/${found.repo_name}`:t('invite.repositoryFallback')} · {t(accessKeys[item.state])}</li>;})}</ul>
    {result.repositories.some(item=>item.state==='failed') && <p className="form-error" role="alert">{t('invite.someFailed')}</p>}
    <RequestError error={invite.error}/>
    <div className="dialog-actions">
      {result.status==='pending' && result.repositories.some(item=>item.state==='pending'||item.state==='unknown') && <button className="secondary-button" disabled={invite.isPending} onClick={()=>{if(invite.variables) invite.mutate(invite.variables);}}>{invite.isPending?t('invite.refreshing'):t('invite.refresh')}</button>}
      <button className="primary-button" autoFocus disabled={invite.isPending} onClick={onClose}>{t('common.done')}</button>
    </div>
  </Dialog>;
  return <Dialog key="form" title={t('invite.title')} busy={invite.isPending} onDismiss={dismiss}>
    <form onSubmit={form.handleSubmit(submit)} noValidate>
      <label htmlFor="invite-username">{t('invite.username')}</label><input id="invite-username" autoFocus autoComplete="off" spellCheck={false} {...form.register('github_username')} aria-invalid={!!form.formState.errors.github_username}/>
      {form.formState.errors.github_username && <p role="alert" className="form-error">{msg(t,form.formState.errors.github_username.message)}</p>}
      <label htmlFor="invite-role">{t('invite.role')}</label><select id="invite-role" {...form.register('role')}>{roles.map(role=><option key={role} value={role}>{t(roleKeys[role])}</option>)}</select>
      <fieldset><legend>{t('invite.access')}</legend>
        {repositories.isPending && <LoadingState inline label={t('workspace.loadingRepositories')}/>}
        <RequestError error={repositories.error} onRetry={()=>repositories.refetch()}/>
        {repositories.isSuccess && active.length===0 && !repositories.hasNextPage && <p className="item-meta">{t('invite.connectFirst')}</p>}
        {active.map(item=><div className="access-row" key={item.id}><label htmlFor={`access-${item.id}`}>{item.owner_name}/{item.repo_name}</label><select id={`access-${item.id}`} {...form.register(`access.${item.id}`)}><option value="none">{t('invite.none')}</option><option value="pull">{t('invite.pull')}</option><option value="push">{t('invite.push')}</option></select></div>)}
        <LoadMore query={repositories}/>
      </fieldset>
      {accessError && <p role="alert" className="form-error">{accessError}</p>}
      <p className="item-meta">{t('invite.hint')}</p>
      <RequestError error={invite.error}/>
      {discarding?<div className="dialog-actions" role="group" aria-label={t('invite.discard.question')}><p role="alert">{t('invite.discard.question')}</p><button type="button" className="secondary-button" autoFocus onClick={()=>setDiscarding(false)}>{t('invite.keepEditing')}</button><button type="button" className="danger-button" onClick={onClose}>{t('invite.discard')}</button></div>
      :<div className="dialog-actions"><button type="button" className="secondary-button" disabled={invite.isPending} onClick={dismiss}>{t('common.cancel')}</button><button type="submit" className="primary-button" disabled={invite.isPending}>{invite.isPending?t('invite.inviting'):t('invite.send')}</button></div>}
    </form>
  </Dialog>;
}
