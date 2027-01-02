import { useQuery,type UseQueryResult } from '@tanstack/react-query';
import type { components } from '@/lib/api-types';
import type { Translate } from '@/lib/i18n/locale';
import { api } from '../auth/api';

export type BranchRules=components['schemas']['BranchRules'];
export type BranchRight=components['schemas']['BranchRight'];
export type RuleAction='base'|'merge'|'delete';
export const ruleActions=['base','merge','delete'] as const satisfies RuleAction[];

// A hint only: the API checks the rules itself. So a failed reading blocks nothing, also after an earlier refusal, and
// every dialog reads the rules again.
export function useBranchRules(userId:string,repositoryId:string|undefined):{data:BranchRules|undefined;refetch:UseQueryResult<BranchRules>['refetch']} {
  const {data,isError,refetch}=useQuery({queryKey:['branch-rules',userId,repositoryId],queryFn:()=>api<BranchRules>(`repositories/${repositoryId}/branch-rules`),enabled:!!repositoryId,retry:false,staleTime:0});
  return {data:isError?undefined:data,refetch};
}

export function ruleFor(rules:BranchRules,branch:string):BranchRules['default'] {
  return rules.branches.find(rule=>rule.name===branch)??rules.default;
}

// A Viewer has no right, also when named.
export const usable=(people:BranchRight['people'])=>people.filter(person=>person.role!=='viewer');

// The roles and people that have the right, as text.
export function whoHas(t:Translate,right:BranchRight):string {
  const who=[...(right.role==='none'?[]:[t(`rules.who.${right.role}`)]),...usable(right.people).map(person=>person.username)];
  return who.join(', ')||t('rules.who.none');
}

// The reason as text, or undefined if allowed or while the rules are unknown.
export function denial(t:Translate,rules:BranchRules|undefined,branch:string,action:RuleAction):string|undefined {
  const right=rules&&ruleFor(rules,branch)[action];
  return right&&!right.allowed?t(`rules.denied.${action}`,{branch,who:whoHas(t,right)}):undefined;
}
