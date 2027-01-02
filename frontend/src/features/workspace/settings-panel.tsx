'use client';

import { useState } from 'react';
import { useWatch } from 'react-hook-form';
import { Avatar } from '@/components/avatar';
import { Icon } from '@/components/icon';
import { RequestError } from '@/components/request-error';
import { Tabs } from '@/components/tabs';
import { toast } from '@/components/toast';
import { msg } from '@/lib/i18n/locale';
import { useT } from '@/lib/i18n/provider';
import type { PanelProps,Theme } from '../auth/api';
import { RepositoriesPanel } from '../repository/repositories-panel';
import type { Account } from './account-header';
import { BranchRulesSettings } from './branch-rules-settings';
import { templateExample } from './branch-template';
import { NotificationSettings } from './notification-settings';
import { useWorkspaceSettings } from './use-workspace-settings';

type SettingsTab='general'|'integrations'|'rules'|'notifications'|'profile';
type Props=PanelProps&{account:Account};

export function SettingsPanel(props:Props&{initialTab?:'integrations'}) {
  const t=useT();
  const [tab,setTab]=useState<SettingsTab>(props.initialTab??'general');
  const tabs=[{id:'general',label:t('settings.general'),icon:'sliders'},{id:'integrations',label:t('settings.integrations'),icon:'link'},{id:'rules',label:t('settings.branchRules'),icon:'branch'},{id:'notifications',label:t('settings.notifications'),icon:'bell'},{id:'profile',label:t('settings.profile'),icon:'user'}] as const;
  return <section aria-labelledby="settings-title" className="settings-panel">
    <div className="workspace-heading"><h1 id="settings-title">{t('nav.settings')}</h1></div>
    <Tabs name="settings" label={t('nav.settings')} tabs={tabs} value={tab} onChange={setTab}>
      {tab==='general'&&<><GeneralSettings {...props}/><Appearance {...props}/></>}
      {tab==='integrations'&&<RepositoriesPanel {...props}/>}
      {tab==='rules'&&<BranchRulesSettings {...props}/>}
      {tab==='notifications'&&<NotificationSettings {...props}/>}
      {tab==='profile'&&<ProfileSettings {...props}/>}
    </Tabs>
  </section>;
}

function GeneralSettings({workspaceId,profile,onProfile}:Props) {
  const t=useT();
  const {detail,form,update,submit,editable}=useWorkspaceSettings({id:workspaceId,profile,onProfile,onSaved:()=>toast.success(t('settings.saved'))});
  const {errors,isDirty}=form.formState;
  const template=useWatch({control:form.control,name:'branch_template'});
  if(!detail.data)return <RequestError error={detail.error} onRetry={()=>detail.refetch()}/>;
  return <form className="settings-card settings-general" onSubmit={submit}>
    <div className="settings-fields">
      <div className="settings-row"><div><label htmlFor="settings-name">{t('settings.workspaceName')}</label><p>{t('settings.workspaceNameHelp')}</p></div><div><input id="settings-name" readOnly={!editable} {...form.register('name')} aria-invalid={!!errors.name}/>{errors.name&&<p role="alert" className="form-error">{msg(t,errors.name.message)}</p>}</div></div>
      <div className="settings-row"><div><label htmlFor="settings-template">{t('settings.branchTemplate')}</label><p id="settings-template-help">{t('settings.branchTemplateHelp',{placeholders:'{type}, {task_id}, {task_number}, {slug}'})}</p></div><div><input id="settings-template" readOnly={!editable} spellCheck={false} autoCapitalize="none" autoComplete="off" maxLength={128} {...form.register('branch_template')} aria-invalid={!!errors.branch_template} aria-describedby="settings-template-help"/>{errors.branch_template&&<p role="alert" className="form-error">{msg(t,errors.branch_template.message)}</p>}<p className="live-example"><span className="sr-only">{t('settings.branchTemplateExample')}</span><code>{templateExample(template)}</code></p></div></div>
      <RequestError error={update.error}/>
      <div className="settings-actions"><p role="status" className="item-meta">{!editable&&t('settings.onlyAdmins')}</p>{editable&&<button type="submit" className="primary-button" disabled={update.isPending||!isDirty}>{update.isPending?t('common.saving'):t('common.save')}</button>}</div>
    </div>
  </form>;
}

const themes:{id:Theme;key:'theme.light'|'theme.dark'|'theme.system'}[]=[{id:'light',key:'theme.light'},{id:'dark',key:'theme.dark'},{id:'system',key:'theme.system'}];

function Appearance({profile,account}:Props) {
  const t=useT();
  return <fieldset className="settings-card" disabled={account.changeTheme.isPending}>
    <div className="settings-intro"><h2 id="appearance-title">{t('settings.appearance')}</h2><p>{t('settings.appearance.intro')}</p></div>
    <div className="theme-options" role="radiogroup" aria-labelledby="appearance-title">{themes.map(theme=><label key={theme.id}><span className="theme-preview" data-preview={theme.id} aria-hidden="true"/><span><input type="radio" name="theme" value={theme.id} checked={profile.theme===theme.id} onChange={()=>account.changeTheme.mutate(theme.id)}/>{t(theme.key)}</span></label>)}</div>
  </fieldset>;
}

function ProfileSettings({profile,account}:Props) {
  const t=useT();
  return <>
    <div className="settings-card"><div className="settings-intro"><h2>{t('settings.profile.personal')}</h2><p>{t('settings.profile.intro')}</p></div>
      <div className="profile-summary"><Avatar id={profile.user.id} name={profile.user.username} imageUrl={profile.user.avatar_url}/><div><strong>{profile.user.username}</strong><a href={`https://github.com/${encodeURIComponent(profile.user.username)}`} target="_blank" rel="noreferrer">{t('settings.profile.viewGithub')}<Icon name="external"/></a></div></div></div>
    <div className="settings-card"><div className="settings-intro"><h2>{t('settings.account')}</h2><p>{t('settings.account.intro')}</p></div>
      <div className="settings-actions"><p>{t('settings.account.signOutHelp')}</p><button type="button" className="secondary-button" disabled={account.logout.isPending} onClick={()=>account.logout.mutate()}>{t('account.signOut')}</button></div></div>
  </>;
}
