'use client';

import { useMutation,useQueryClient } from '@tanstack/react-query';
import { zodResolver } from '@hookform/resolvers/zod';
import { useRef,useState } from 'react';
import { useForm,useWatch } from 'react-hook-form';
import { z } from 'zod';
import { Dialog } from '@/components/dialog';
import { DiscardGuard,useDiscardGuard } from '@/components/discard-guard';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import { usePages } from '@/lib/use-pages';
import { api,withCurrentSession,type Invitation,type InvitationCreate,type InvitedRole,type PanelProps,type Repository } from '../auth/api';
import { accessKeys,roleHintKeys,roleKeys } from './labels';

const accessChoices=[['none','invite.none'],['pull','invite.pull'],['push','invite.push']] as const;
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

export function InviteDialog({workspaceId,profile,onProfile,githubManaged,roles,onClose}:PanelProps&{roles:InvitedRole[];onClose:()=>void}) {
  const t=useT();
  const client=useQueryClient();
  const attempt=useRef({payload:'',key:''});
  const [accessError,setAccessError]=useState('');
  const [result,setResult]=useState<Invitation|null>(null);
  const form=useForm<Values>({resolver:zodResolver(schema),defaultValues:{github_username:'',role:'member',access:{}}});
  const values=useWatch({control:form.control});
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const active=repositories.items.filter(item=>item.state==='active');
  const defaultAccess=githubManaged&&active.length===1?'push':'none';
  const dirty=!!values.github_username || values.role!=='member' || Object.values(values.access??{}).some(value=>value&&value!==defaultAccess);
  const invite=useMutation({mutationFn:(body:InvitationCreate)=>{
    // A retry of the same details must reuse the key, so GitHub is never asked twice for one invitation.
    const payload=JSON.stringify(body);
    if (attempt.current.payload!==payload) attempt.current={payload,key:crypto.randomUUID()};
    const idempotencyKey=attempt.current.key;
    return withCurrentSession(profile,onProfile,csrf=>api<Invitation>(`workspaces/${workspaceId}/invitations`,{method:'POST',body,csrf,idempotencyKey}));
  },onSuccess:async invitation=>{
    setResult(invitation);
    await client.invalidateQueries({queryKey:['workspace-invitations',profile.user.id,workspaceId]});
    if (invitation.status==='accepted') await client.invalidateQueries({queryKey:['members',profile.user.id,workspaceId]});
  }});
  function submit(input:Values) {
    const chosen=selected(input.access);
    const problem=chosen.length===0?t('invite.error.selectAccess'):chosen.length>maxRepositories?t('invite.error.tooMany',{max:maxRepositories}):'';
    setAccessError(problem);
    if (!problem) invite.mutate({github_username:input.github_username,role:input.role,repositories:chosen});
  }
  const guard=useDiscardGuard(dirty,onClose);
  if (result) return <Dialog key="result" title={t('invite.created')} busy={invite.isPending} onDismiss={onClose}>
    <p>{t(result.status==='accepted'?'invite.addedBody':githubManaged?'invite.createdManagedBody':'invite.createdBody',{name:result.github_username})}</p>
    <ul className="access-list">{result.repositories.map(item=>{const found=active.find(repository=>repository.id===item.repository_id);return <li key={item.repository_id}>{found?`${found.owner_name}/${found.repo_name}`:t('invite.repositoryFallback')} · {t(accessKeys[item.state])}</li>;})}</ul>
    {result.repositories.some(item=>item.state==='failed') && <p className="form-error" role="alert">{t('invite.someFailed')}</p>}
    <RequestError error={invite.error}/>
    <div className="dialog-actions">
      {result.status==='pending' && result.repositories.some(item=>item.state==='pending'||item.state==='unknown') && <button className="secondary-button" disabled={invite.isPending} onClick={()=>{if(invite.variables) invite.mutate(invite.variables);}}>{invite.isPending?t('invite.refreshing'):t('invite.refresh')}</button>}
      <button className="primary-button" autoFocus disabled={invite.isPending} onClick={onClose}>{t('common.done')}</button>
    </div>
  </Dialog>;
  return <Dialog key="form" title={t('invite.title')} busy={invite.isPending} onDismiss={guard.dismiss}>
    <form onSubmit={form.handleSubmit(submit)} noValidate>
      <label htmlFor="invite-username">{t('invite.username')}</label><input id="invite-username" autoFocus autoComplete="off" spellCheck={false} {...form.register('github_username')} aria-invalid={!!form.formState.errors.github_username}/>
      {form.formState.errors.github_username && <p role="alert" className="form-error">{msg(t,form.formState.errors.github_username.message)}</p>}
      <fieldset role="radiogroup" aria-labelledby="invite-role-label"><legend id="invite-role-label">{t('invite.role')}</legend>
        <div className="option-list">{roles.map(role=><label key={role}><input type="radio" value={role} {...form.register('role')} aria-labelledby={`invite-role-${role}`} aria-describedby={`invite-role-${role}-hint`}/><span id={`invite-role-${role}`}>{t(roleKeys[role])}</span><small id={`invite-role-${role}-hint`}>{t(roleHintKeys[role])}</small></label>)}</div></fieldset>
      <fieldset><legend>{t('invite.access')}</legend>
        {repositories.isPending && <LoadingState inline label={t('workspace.loadingRepositories')}/>}
        <RequestError error={repositories.error} onRetry={()=>repositories.refetch()}/>
        {repositories.isSuccess && active.length===0 && !repositories.hasNextPage && <p className="item-meta">{t('invite.connectFirst')}</p>}
        {active.map(item=><div className="access-row" key={item.id}><code id={`access-${item.id}`}>{item.owner_name}/{item.repo_name}</code><div className="segment-choices" role="radiogroup" aria-labelledby={`access-${item.id}`}>{accessChoices.map(([value,label])=><label key={value}><input type="radio" value={value} defaultChecked={value===defaultAccess} {...form.register(`access.${item.id}`)}/>{t(label)}</label>)}</div></div>)}
        <LoadMore query={repositories}/>
      </fieldset>
      {accessError && <p role="alert" className="form-error">{accessError}</p>}
      <p className="item-meta">{t('invite.hint')}</p>
      <RequestError error={invite.error}/>
      <DiscardGuard guard={guard}><button type="button" className="secondary-button" disabled={invite.isPending} onClick={guard.dismiss}>{t('common.cancel')}</button><button type="submit" className="primary-button" disabled={invite.isPending}>{invite.isPending?t('invite.inviting'):t('invite.send')}</button></DiscardGuard>
    </form>
  </Dialog>;
}
