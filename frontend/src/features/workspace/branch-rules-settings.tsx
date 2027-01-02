'use client';

import { useMutation,useQuery,useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Icon } from '@/components/icon';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { toast } from '@/components/toast';
import type { components } from '@/lib/api-types';
import { useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { usePages } from '@/lib/use-pages';
import { api,APIError,withCurrentSession,type PanelProps,type Repository } from '../auth/api';
import { ruleActions,usable,whoHas,type BranchRight,type BranchRules,type RuleAction } from '../branches/branch-rules';
import { BranchRightDialog } from './branch-right-dialog';

type Update=components['schemas']['BranchRulesUpdate'];
type Rights=Record<RuleAction,BranchRight>;
type Branch=BranchRules['branches'][number];
// The rules that the changes started from, and the rules with the changes.
type Draft={from:BranchRules;rules:BranchRules};

const maxBranches=20,maxNamed=150;
const labels:Record<RuleAction,MessageKey>={base:'rules.action.base',merge:'rules.action.merge',delete:'rules.action.delete'};
const githubNotes={none:'rules.github.none',present:'rules.github.present',unknown:'rules.github.unknown'} as const satisfies Record<string,MessageKey>;

const save=(right:BranchRight)=>({role:right.role,people:right.people.map(person=>person.id).sort()});
const saveRights=(rights:Rights)=>({base:save(rights.base),merge:save(rights.merge),delete:save(rights.delete)});
function update(rules:BranchRules):Update {
  return {version:rules.version,default:saveRights(rules.default),branches:rules.branches.map(branch=>({name:branch.name,...saveRights(branch)}))};
}
const sorted=(branches:Branch[])=>[...branches].sort((a,b)=>a.name<b.name?-1:a.name>b.name?1:0);

export function BranchRulesSettings(props:PanelProps) {
  const t=useT();
  const {workspaceId,profile}=props;
  const [chosen,setChosen]=useState('');
  const repositories=usePages<Repository>(['repositories',profile.user.id,workspaceId],`workspaces/${workspaceId}/repositories`);
  const active=repositories.items.filter(repository=>repository.state==='active');
  // A workspace has one repository, so there is a choice only in an older one with several.
  const single=active.length===1&&!repositories.hasNextPage;
  const selected=single?active[0]:active.find(repository=>repository.id===chosen);
  return <>
    <div className="settings-card"><div className="settings-intro"><h2>{t('settings.branchRules')}</h2><p>{t('rules.intro')}</p></div>
      <p className="permissions-note rules-limits"><Icon name="info"/><span>{t('rules.limits')}</span></p>
      {repositories.isPending&&<LoadingState inline label={t('workspace.loadingRepositories')}/>}
      <RequestError error={repositories.error} onRetry={()=>void repositories.refetch()}/>
      {repositories.isSuccess&&!active.length&&!repositories.hasNextPage&&<p>{t('branches.noRepositories')}</p>}
      {active.length>0&&!single&&<div className="item-actions rules-add"><label htmlFor="rules-repository">{t('branchDlg.repository')}</label>
        <select id="rules-repository" value={selected?.id??''} onChange={event=>setChosen(event.target.value)}><option value="">{t('branchDlg.selectRepository')}</option>{active.map(repository=><option key={repository.id} value={repository.id}>{repository.owner_name}/{repository.repo_name}</option>)}</select></div>}
      <LoadMore query={repositories}/>
    </div>
    {selected&&<RepositoryRules key={selected.id} {...props} repository={selected}/>}
  </>;
}

function RepositoryRules({workspaceId,profile,onProfile,repository}:PanelProps&{repository:Repository}) {
  const t=useT();
  const client=useQueryClient();
  const user=profile.user.id,path=`repositories/${repository.id}/branch-rules`;
  // Starts like the key of the dialogs, so one call refreshes both.
  const queryKey=['branch-rules',user,repository.id,'github'];
  // Each reading asks GitHub about every branch, so a return to the page does not repeat it at once.
  const query=useQuery({queryKey,queryFn:()=>api<BranchRules>(`${path}?github=true`),retry:false,staleTime:60_000});
  const [draft,setDraft]=useState<Draft|null>(null);
  const [editing,setEditing]=useState<{branch:string|null;action:RuleAction;start:Draft}|null>(null);
  const [adding,setAdding]=useState('');
  const saving=useMutation({mutationFn:(body:Update)=>withCurrentSession(profile,onProfile,csrf=>api<BranchRules>(path,{method:'PUT',body,csrf})),onSuccess:next=>{
    // The answer has no state on GitHub, which a save does not change.
    const states=new Map(shown?.branches.map(branch=>[branch.name,branch.github]));
    const saved={...next,branches:next.branches.map(branch=>({...branch,github:states.get(branch.name)??null}))};
    client.setQueryData<BranchRules>(queryKey,saved);
    setDraft(null);
    toast.success(t('rules.saved'),'branch-rules');
    const unread=saved.branches.some(branch=>!branch.github);
    void client.invalidateQueries({queryKey:['branch-rules',user],predicate:item=>unread||item.queryKey[3]!=='github'});
    void client.invalidateQueries({queryKey:['activity',user,workspaceId]});
  }});
  const shown=draft?.rules??query.data;
  const editable=!!shown?.editable;
  const branches=usePages<components['schemas']['RemoteBranch']>(['remote-branches',user,repository.id,''],`repositories/${repository.id}/remote-branches`,editable);
  if(!shown)return <>{query.isPending&&<LoadingState inline label={t('common.loading')}/>}{!query.isFetching&&<RequestError error={query.error} onRetry={()=>void query.refetch()}/>}</>;

  const body=update(shown);
  const dirty=!!draft;
  const conflict=saving.error instanceof APIError&&saving.error.code==='version_conflict';
  const tooMany=[body.default,...body.branches].reduce((sum,rights)=>sum+ruleActions.reduce((count,action)=>count+rights[action].people.length,0),0)>maxNamed;
  const full=shown.branches.length>=maxBranches;
  const offered=branches.items.filter(branch=>!shown.branches.some(rule=>rule.name===branch.name));
  const rightsOf=(name:string|null,rules=shown):Rights=>(name===null?undefined:rules.branches.find(branch=>branch.name===name))??rules.default;
  const nameOf=(name:string|null)=>name??t('rules.others');

  // The rules can be read again while a dialog is open, so a change belongs to the rules that it started from.
  const start:Draft=draft??{from:shown,rules:shown};
  function change(edit:(rules:BranchRules)=>BranchRules,{from,rules}=start) {
    if(!conflict)saving.reset();
    const next=edit(rules);
    setDraft(JSON.stringify(update(next))===JSON.stringify(update(from))?null:{from,rules:next});
  }
  function apply(right:BranchRight) {
    if(editing)change(rules=>editing.branch===null?{...rules,default:{...rules.default,[editing.action]:right}}:{...rules,branches:rules.branches.map(branch=>branch.name===editing.branch?{...branch,[editing.action]:right}:branch)},editing.start);
    setEditing(null);
  }
  function add() {
    if(!offered.some(branch=>branch.name===adding)||full)return;
    change(rules=>({...rules,branches:sorted([...rules.branches,{name:adding,github:null,...rules.default}])}));
    setAdding('');
  }
  async function discard(reload=false) {
    saving.reset();
    if(reload)await query.refetch();
    setDraft(null);
  }

  const cells=(name:string|null)=>ruleActions.map(action=>{
    const right=rightsOf(name)[action],who=whoHas(t,right),extra=usable(right.people).length;
    return <td key={action}><span className="rule-label" aria-hidden="true">{t(labels[action])}</span>
      {editable?<button type="button" className="secondary-button rule-right" aria-label={t('rules.edit',{action:t(labels[action]),branch:nameOf(name),who})} disabled={saving.isPending} onClick={()=>setEditing({branch:name,action,start})}><span>{right.role!=='none'?t(`rules.who.${right.role}`):t(extra?'rules.namedOnly':'rules.who.none')}</span>{extra>0&&<span className="count">+{extra}</span>}</button>
        :<span className="rule-right">{who}</span>}</td>;
  });
  return <div className="settings-card branch-rules">
    <table>
      <caption className="sr-only">{t('settings.branchRules')} {repository.owner_name}/{repository.repo_name}</caption>
      <thead><tr><th scope="col">{t('rules.branch')}</th>{ruleActions.map(action=><th key={action} scope="col">{t(labels[action])}</th>)}{editable&&<th scope="col"><span className="sr-only">{t('common.remove')}</span></th>}</tr></thead>
      <tbody>
        {shown.branches.map(branch=><tr key={branch.name}>
          <th scope="row"><code>{branch.name}</code>{branch.github==='missing'?<span className="chip">{t('rules.github.missing')}</span>:branch.github&&<small>{t(githubNotes[branch.github])}</small>}</th>
          {cells(branch.name)}
          {editable&&<td className="rule-remove"><button type="button" className="icon-button" title={t('rules.remove',{branch:branch.name})} disabled={saving.isPending} onClick={()=>change(rules=>({...rules,branches:rules.branches.filter(item=>item.name!==branch.name)}))}><Icon name="trash"/><span className="sr-only">{t('rules.remove',{branch:branch.name})}</span></button></td>}
        </tr>)}
        <tr><th scope="row"><span>{t('rules.others')}</span><small>{t('rules.others.hint')}</small></th>{cells(null)}{editable&&<td className="rule-remove"/>}</tr>
      </tbody>
    </table>
    {!editable&&<p className="item-meta">{t('rules.onlyOwner')}</p>}
    {editable&&<>
      <div className="item-actions rules-add"><label htmlFor="rules-branch">{t('rules.add')}</label>
        <select id="rules-branch" value={offered.some(branch=>branch.name===adding)?adding:''} disabled={full||saving.isPending||branches.isPending} aria-describedby={full?'rules-full':undefined} onChange={event=>setAdding(event.target.value)}><option value="">{t('rules.add.select')}</option>{offered.map(branch=><option key={branch.name} value={branch.name}>{branch.name}</option>)}</select>
        <button type="button" className="secondary-button" disabled={full||saving.isPending||!offered.some(branch=>branch.name===adding)} onClick={add}><Icon name="plus"/>{t('rules.add.action')}</button>
        <LoadMore query={branches}/></div>
      {full&&<p id="rules-full" className="item-meta">{t('rules.full')}</p>}
      <RequestError error={branches.error} onRetry={()=>void branches.refetch()}/>
      {conflict?<div role="alert" className="request-error"><p className="form-error">{t('rules.conflict')}</p><button type="button" className="secondary-button" aria-busy={query.isFetching} disabled={query.isFetching} onClick={()=>void discard(true)}>{t('rules.loadCurrent')}</button></div>
        :<RequestError error={tooMany?new Error('rules.tooMany'):saving.error}/>}
      <div className="settings-actions"><p role="status" className="item-meta">{dirty&&t('rules.unsaved')}</p><div className="item-actions">
        {dirty&&!conflict&&<button type="button" className="secondary-button" disabled={saving.isPending} onClick={()=>void discard()}>{t('discard.confirm')}</button>}
        <button type="button" className="primary-button" aria-busy={saving.isPending} disabled={!dirty||tooMany||conflict||saving.isPending} onClick={()=>saving.mutate(body)}>{saving.isPending&&<span className="button-spinner" aria-hidden="true"/>}{t(saving.isPending?'common.saving':'common.save')}</button>
      </div></div>
    </>}
    {editing&&<BranchRightDialog title={`${t(labels[editing.action])}: ${nameOf(editing.branch)}`} right={rightsOf(editing.branch,editing.start.rules)[editing.action]} userId={user} workspaceId={workspaceId} onApply={apply} onDismiss={()=>setEditing(null)}/>}
  </div>;
}
