import type { IconName } from '@/components/icon';
import type { MessageKey } from '@/lib/i18n/messages/en';

export const sectionGroups=[
  {label:'Workspace',labelKey:'nav.group.workspace',items:[{id:'overview',label:'Overview',labelKey:'nav.overview',icon:'home'},{id:'my-tasks',label:'My tasks',labelKey:'nav.myTasks',icon:'checkSquare'},{id:'board',label:'Project board',labelKey:'nav.board',icon:'board'},{id:'activity',label:'Activity',labelKey:'nav.activity',icon:'activity'}]},
  {label:'Development',labelKey:'nav.group.development',items:[{id:'branches',label:'Branches',labelKey:'nav.branches',icon:'branch'},{id:'members',label:'Members',labelKey:'nav.members',icon:'users'},{id:'settings',label:'Settings',labelKey:'nav.settings',icon:'settings'}]},
] as const satisfies readonly {label:string;labelKey:MessageKey;items:readonly {id:string;label:string;labelKey:MessageKey;icon:IconName}[]}[];
export type Section=(typeof sectionGroups)[number]['items'][number]['id'];
// The tabs of Settings that a link can name.
export const settingsTabs=['general','integrations','rules','notifications','profile'] as const;
export type SettingsTab=(typeof settingsTabs)[number];
export function isSettingsTab(value:unknown):value is SettingsTab { return settingsTabs.some(tab=>tab===value); }
export function isSection(value:string):value is Section { return sectionGroups.some(group=>group.items.some(section=>section.id===value)); }
