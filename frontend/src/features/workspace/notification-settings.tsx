'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { useState,type FormEvent } from 'react';
import { ConfirmDialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { RequestError } from '@/components/request-error';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { api,APIError,withCurrentSession,type PanelProps } from '../auth/api';

type Schemas=components['schemas'];
type Channel=Schemas['NotificationChannel'];
type Provider=Schemas['NotificationProvider'];
type EventName=Schemas['NotificationEvent'];
type Save=Schemas['NotificationChannelSave'];

const providers:{id:Provider;name:string;pattern:RegExp;example:string}[]=[
  {id:'discord',name:'Discord',pattern:/^https:\/\/discord\.com\/api\/webhooks\/[0-9]{15,22}\/[A-Za-z0-9_-]{20,200}$/,example:'https://discord.com/api/webhooks/…'},
  {id:'slack',name:'Slack',pattern:/^https:\/\/hooks\.slack\.com\/services\/T[A-Z0-9]{1,30}\/B[A-Z0-9]{1,30}\/[A-Za-z0-9]{10,100}$/,example:'https://hooks.slack.com/services/…'},
];
const events:{id:EventName;label:MessageKey}[]=[{id:'merged',label:'notify.event.merged'},{id:'conflict',label:'notify.event.conflict'},{id:'ci_failed',label:'notify.event.ci_failed'}];
const reasons:Record<NonNullable<Channel['disabled_reason']>,MessageKey>={denied:'notify.reason.denied',gone:'notify.reason.gone',unreadable:'notify.reason.unreadable'};
const results:Record<Schemas['NotificationTest']['result'],MessageKey>={sent:'notify.test.sent',failed:'notify.test.failed',disabled:'notify.test.disabled'};

export function NotificationSettings(props:PanelProps) {
  const t=useT();
  const {workspaceId,profile,role}=props;
  const manager=role==='owner'||role==='admin';
  const queryKey=['notifications',profile.user.id,workspaceId];
  const list=useQuery({queryKey,queryFn:()=>api<Schemas['NotificationChannelList']>(`workspaces/${workspaceId}/notifications`),enabled:manager});
  return <>
    <div className="panel-card settings-card"><div className="settings-intro"><h2>{t('settings.notifications')}</h2><p>{t('notify.intro')}</p></div>
      {manager?<div><p>{t('notify.privacy')}</p><p className="item-meta">{t('notify.conflictNote')}</p></div>:<p>{t('settings.onlyAdmins')}</p>}</div>
    {manager&&list.isPending&&<LoadingState inline label={t('common.loading')}/>}
    {manager&&!list.data&&<RequestError error={list.error} onRetry={()=>void list.refetch()}/>}
    {list.data&&providers.map(provider=><ChannelForm key={provider.id} {...props} provider={provider} queryKey={queryKey} channel={list.data.items.find(item=>item.provider===provider.id)}/>)}
  </>;
}

function ChannelForm({workspaceId,profile,onProfile,provider:{id,name,pattern,example},channel,queryKey}:PanelProps&{provider:(typeof providers)[number];channel?:Channel;queryKey:readonly unknown[]}) {
  const t=useT();
  const client=useQueryClient();
  // Null means that the user has not changed it, so the form follows the saved channel.
  const [chosen,setChosen]=useState<EventName[]|null>(null);
  const [active,setActive]=useState<boolean|null>(null);
  const [url,setUrl]=useState('');
  const [invalid,setInvalid]=useState<MessageKey|null>(null);
  const [notice,setNotice]=useState<MessageKey|null>(null);
  const [confirming,setConfirming]=useState(false);
  const path=`workspaces/${workspaceId}/notifications/${id}`;
  const selected=chosen??channel?.events??[];
  // A new URL answers the reason why Refline turned the channel off, so it also turns the channel on again.
  const enabled=active??((!!url.trim()&&!!channel?.disabled_reason)||(channel?.enabled??true));
  const dirty=!!url||(chosen!==null&&events.some(event=>chosen.includes(event.id)!==!!channel?.events.includes(event.id)))||(active!==null&&active!==(channel?.enabled??true));

  function store(next?:Channel) {
    client.setQueryData<Schemas['NotificationChannelList']>(queryKey,old=>old&&{items:[...old.items.filter(item=>item.provider!==id),...(next?[next]:[])]});
    void client.invalidateQueries({queryKey:['activity',profile.user.id,workspaceId]});
  }
  function reset() {setChosen(null);setActive(null);setUrl('');setInvalid(null);}
  // The variables contain the URL, so they are dropped after a save, and after a failed one as soon as the user edits the URL.
  const save=useMutation({gcTime:0,mutationFn:(body:Save)=>withCurrentSession(profile,onProfile,csrf=>api<Channel>(path,{method:'PUT',body,csrf})),onSuccess:next=>{store(next);reset();setNotice('notify.saved');},onSettled:(_,error)=>{if(!error)save.reset();}});
  const test=useMutation({mutationFn:()=>withCurrentSession(profile,onProfile,csrf=>api<Schemas['NotificationTest']>(`${path}/test`,{method:'POST',csrf})),onSuccess:({result,channel:next})=>{store(next);setNotice(results[result]);}});
  const remove=useMutation({mutationFn:()=>withCurrentSession(profile,onProfile,csrf=>api<void>(path,{method:'DELETE',csrf})),onSuccess:()=>{setConfirming(false);store();reset();setNotice('notify.removed');},onError:error=>{
    // Someone else removed it first.
    if(error instanceof APIError&&error.status===404){setConfirming(false);void client.invalidateQueries({queryKey});}
  }});
  const busy=save.isPending||test.isPending||remove.isPending;

  function start() {setNotice(null);save.reset();test.reset();remove.reset();}
  function submit(event:FormEvent) {
    event.preventDefault();
    if(busy)return;
    start();
    const value=url.trim();
    const problem=value||!channel?pattern.test(value)?null:'notify.url.invalid':null;
    setInvalid(problem);
    if(problem){document.getElementById(`${id}-url`)?.focus();return;}
    save.mutate({...(value?{url:value}:{}),events:selected,enabled});
  }
  const status:MessageKey=!channel?'notify.status.none':channel.enabled?'notify.status.on':'notify.status.off';
  const spinner=<span className="button-spinner" aria-hidden="true"/>;
  return <form className="panel-card settings-card" aria-labelledby={`${id}-title`} noValidate onSubmit={submit}>
    <div className="settings-intro notify-heading"><h2 id={`${id}-title`}>{name}</h2><span className="chip" data-tone={channel?.enabled?'success':undefined}>{t(status)}</span></div>
    <div className="settings-fields">
      {channel?.disabled_reason&&<p role="alert" className="form-error">{t(reasons[channel.disabled_reason])}</p>}
      <div className="settings-row"><div><label htmlFor={`${id}-url`}>{t('notify.url')}</label><p id={`${id}-url-help`}>{t(channel?'notify.url.keep':'notify.url.help',{example})}</p></div>
        <div><input id={`${id}-url`} type="password" autoComplete="off" spellCheck={false} maxLength={400} value={url} disabled={busy} aria-invalid={!!invalid} aria-describedby={`${id}-url-help${invalid?` ${id}-url-error`:''}`} onChange={event=>{if(save.isError)save.reset();setUrl(event.target.value);setInvalid(null);setNotice(null);}}/>{invalid&&<p id={`${id}-url-error`} role="alert" className="form-error field-error">{t(invalid,{example})}</p>}</div></div>
      <fieldset className="settings-row notify-options" disabled={busy}><legend>{t('notify.events')}</legend>
        {events.map(event=><label key={event.id}><input type="checkbox" checked={selected.includes(event.id)} onChange={change=>{setNotice(null);setChosen(change.target.checked?[...selected,event.id]:selected.filter(item=>item!==event.id));}}/>{t(event.label)}</label>)}</fieldset>
      <div className="settings-row notify-options"><label><input type="checkbox" checked={enabled} disabled={busy} onChange={event=>{setNotice(null);setActive(event.target.checked);}}/>{t('notify.enabled')}</label></div>
      <RequestError error={save.error??test.error}/>
      <div className="settings-actions"><p role="status" className="item-meta">{notice&&t(notice,{name})}</p><div className="item-actions">
        {channel&&<button type="button" className="secondary-button" disabled={busy} onClick={()=>{start();setConfirming(true);}}>{t('common.remove')}</button>}
        {channel&&<button type="button" className="secondary-button" aria-busy={test.isPending} disabled={busy||dirty||!channel.enabled} title={dirty?t('notify.test.saveFirst'):undefined} onClick={()=>{start();test.mutate();}}>{test.isPending&&spinner}{t(test.isPending?'notify.test.sending':'notify.test')}</button>}
        <button type="submit" className="primary-button" aria-busy={save.isPending} disabled={busy||!dirty}>{save.isPending&&spinner}{t(save.isPending?'common.saving':'common.save')}</button>
      </div></div>
    </div>
    {confirming&&<ConfirmDialog title={t('notify.remove.title',{name})} message={t('notify.remove.message',{name})} action={t('common.remove')} busy={remove.isPending} error={remove.error} onConfirm={()=>remove.mutate()} onDismiss={()=>setConfirming(false)}/>}
  </form>;
}
