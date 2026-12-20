'use client';

import { useState } from 'react';
import { Avatar } from '@/components/avatar';
import { Icon } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import { Tabs } from '@/components/tabs';
import type { PanelProps,Theme } from '../auth/api';
import { RepositoriesPanel } from '../repository/repositories-panel';
import type { Account } from './account-header';
import { useWorkspaceSettings } from './use-workspace-settings';

const tabs=[{id:'general',label:'General',icon:'sliders'},{id:'integrations',label:'Integrations',icon:'link'},{id:'profile',label:'Profile',icon:'user'}] as const;
type Props=PanelProps&{account:Account};

export function SettingsPanel(props:Props&{initialTab?:'integrations'}) {
  const [tab,setTab]=useState<(typeof tabs)[number]['id']>(props.initialTab??'general');
  return <section aria-labelledby="settings-title">
    <div className="workspace-heading"><h1 id="settings-title">Settings</h1></div>
    <Tabs name="settings" label="Settings" tabs={tabs} value={tab} onChange={setTab}>
      {tab==='general'&&<><GeneralSettings {...props}/><Appearance {...props}/></>}
      {tab==='integrations'&&<RepositoriesPanel {...props}/>}
      {tab==='profile'&&<ProfileSettings {...props}/>}
    </Tabs>
  </section>;
}

function GeneralSettings({workspaceId,profile,onProfile}:Props) {
  const [notice,setNotice]=useState('');
  const {detail,form,update,submit,editable}=useWorkspaceSettings({id:workspaceId,profile,onProfile,onSaved:()=>setNotice('Settings saved')});
  const {errors,isDirty}=form.formState;
  if(!detail.data)return <RequestError error={detail.error} onRetry={()=>detail.refetch()}/>;
  return <form className="panel-card settings-card" onSubmit={event=>{setNotice('');void submit(event);}}>
    <div className="settings-intro"><h2>Workspace</h2><p>Basic workspace information and defaults.</p></div>
    <div className="settings-fields">
      <div className="settings-row"><div><label htmlFor="settings-name">Workspace name</label><p>The name of your workspace.</p></div><div><input id="settings-name" readOnly={!editable} {...form.register('name')} aria-invalid={!!errors.name}/>{errors.name&&<p role="alert" className="form-error">{errors.name.message}</p>}</div></div>
      <RequestError error={update.error}/>
      <div className="settings-actions"><p role="status" className="item-meta">{notice||(!editable?'Only owners and admins can change these settings.':'')}</p>{editable&&<button type="submit" className="primary-button" disabled={update.isPending||!isDirty}>{update.isPending?'Saving…':'Save changes'}</button>}</div>
    </div>
  </form>;
}

const themes:{id:Theme;label:string}[]=[{id:'light',label:'Light'},{id:'dark',label:'Dark'},{id:'system',label:'System'}];

function Appearance({profile,account}:Props) {
  return <fieldset className="panel-card settings-card" disabled={account.changeTheme.isPending}>
    <div className="settings-intro"><h2 id="appearance-title">Appearance</h2><p>Choose how Refline looks for you. This is saved right away.</p></div>
    <div className="theme-options" role="radiogroup" aria-labelledby="appearance-title">{themes.map(theme=><label key={theme.id}><span className="theme-preview" data-preview={theme.id} aria-hidden="true"><i/><i/><i/></span><span><input type="radio" name="theme" value={theme.id} checked={profile.theme===theme.id} onChange={()=>account.changeTheme.mutate(theme.id)}/>{theme.label}</span></label>)}</div>
  </fieldset>;
}

function ProfileSettings({profile,account}:Props) {
  return <>
    <div className="panel-card settings-card"><div className="settings-intro"><h2>Personal profile</h2><p>Your profile comes from your GitHub account.</p></div>
      <div className="profile-summary"><Avatar id={profile.user.id} name={profile.user.username} imageUrl={profile.user.avatar_url}/><div><strong>{profile.user.username}</strong><a href={`https://github.com/${encodeURIComponent(profile.user.username)}`} target="_blank" rel="noreferrer">View GitHub profile<Icon name="external"/></a></div></div></div>
    <div className="panel-card settings-card"><div className="settings-intro"><h2>Account</h2><p>You sign in to Refline with GitHub.</p></div>
      <div className="settings-actions"><p>Sign out of Refline on this device.</p><button type="button" className="secondary-button" disabled={account.logout.isPending} onClick={()=>account.logout.mutate()}>Sign out</button></div></div>
  </>;
}
