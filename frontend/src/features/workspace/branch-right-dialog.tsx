'use client';

import { useState } from 'react';
import { Dialog } from '@/components/dialog';
import { LoadingState } from '@/components/loading-state';
import { LoadMore } from '@/components/load-more';
import { RequestError } from '@/components/request-error';
import { useT } from '@/lib/i18n/provider';
import type { MessageKey } from '@/lib/i18n/messages/en';
import { usePages } from '@/lib/use-pages';
import type { Member } from '../auth/api';
import { usable,type BranchRight } from '../branches/branch-rules';

type Role=BranchRight['role'];
type Person=BranchRight['people'][number];

const roles:{id:Role;label:MessageKey;hint:MessageKey}[]=[
  {id:'member',label:'rules.who.member',hint:'rules.role.member.hint'},{id:'admin',label:'rules.who.admin',hint:'rules.role.admin.hint'},
  {id:'owner',label:'rules.who.owner',hint:'rules.role.owner.hint'},{id:'none',label:'rules.namedOnly',hint:'rules.role.none.hint'},
];
const maxPeople=20;

// Edits one right of the draft. Nothing is saved here.
export function BranchRightDialog({title,right,userId,workspaceId,onApply,onDismiss}:{title:string;right:BranchRight;userId:string;workspaceId:string;onApply:(right:BranchRight)=>void;onDismiss:()=>void}) {
  const t=useT();
  const [role,setRole]=useState<Role>(right.role);
  const [people,setPeople]=useState<Person[]>(right.people);
  const members=usePages<Member>(['members',userId,workspaceId],`workspaces/${workspaceId}/members`);
  // The member list is newer than the loaded rules.
  const current=new Map(members.items.map(({user,role})=>[user.id,{id:user.id,username:user.username,avatar_url:user.avatar_url,role} satisfies Person]));
  const complete=members.isSuccess&&!members.hasNextPage;
  const known=(person:Person)=>current.get(person.id)??person;
  // Someone who was named before stays listed, so that the right can be removed.
  const listed=[...new Map([...right.people.map(known),...[...current.values()].filter(person=>person.role!=='viewer')].map(person=>[person.id,person])).values()].sort((a,b)=>a.username.localeCompare(b.username));
  const named=(id:string)=>people.some(person=>person.id===id);
  const note=(person:Person):MessageKey|null=>complete&&!current.has(person.id)?'rules.person.gone':person.role==='viewer'?'rules.person.viewer':null;
  return <Dialog title={title} onDismiss={onDismiss}>
    <form onSubmit={event=>{event.preventDefault();onApply({...right,role,people:people.map(known)});}}>
      <fieldset role="radiogroup" aria-labelledby="right-role"><legend id="right-role">{t('rules.role')}</legend>
        <div className="option-list">{roles.map(({id,label,hint})=><label key={id}><input type="radio" name="right-role" value={id} checked={role===id} aria-labelledby={`right-role-${id}`} aria-describedby={`right-role-${id}-hint`} onChange={()=>setRole(id)}/><span id={`right-role-${id}`}>{t(label)}</span><small id={`right-role-${id}-hint`}>{t(hint)}</small></label>)}</div>
      </fieldset>
      <fieldset aria-describedby="right-people-help"><legend>{t('rules.people')}</legend>
        <p id="right-people-help" className="field-help">{t(people.length>=maxPeople?'rules.people.limit':'rules.people.help')}</p>
        {listed.length>0&&<div className="option-list rule-people">{listed.map(person=>{const reason=note(person);return <label key={person.id}><input type="checkbox" checked={named(person.id)} disabled={!named(person.id)&&people.length>=maxPeople} aria-labelledby={`right-person-${person.id}`} aria-describedby={reason?`right-person-${person.id}-note`:undefined} onChange={event=>setPeople(event.target.checked?[...people,person]:people.filter(item=>item.id!==person.id))}/><span id={`right-person-${person.id}`}>{person.username}</span>{reason&&<small id={`right-person-${person.id}-note`}>{t(reason)}</small>}</label>;})}</div>}
        {members.isPending&&<LoadingState inline label={t('common.loading')}/>}
        <RequestError error={members.error} onRetry={()=>void members.refetch()}/><LoadMore query={members}/>
      </fieldset>
      {role==='none'&&!usable(people.map(known)).length&&<p role="status" className="detail-note rule-nobody">{t('rules.nobody')}</p>}
      <div className="dialog-actions"><button type="button" className="secondary-button" onClick={onDismiss}>{t('common.cancel')}</button><button type="submit" className="primary-button">{t('rules.apply')}</button></div>
    </form>
  </Dialog>;
}
