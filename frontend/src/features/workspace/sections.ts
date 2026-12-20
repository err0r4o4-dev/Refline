import type { IconName } from '@/components/icon';

export const sectionGroups=[
  {label:'Workspace',items:[{id:'overview',label:'Overview',icon:'home'},{id:'my-tasks',label:'My tasks',icon:'checkSquare'},{id:'board',label:'Project board',icon:'board'},{id:'activity',label:'Activity',icon:'activity'}]},
  {label:'Development',items:[{id:'repositories',label:'Repositories',icon:'database'},{id:'branches',label:'Branches',icon:'branch'},{id:'members',label:'Members',icon:'users'}]},
  {label:'Configuration',items:[{id:'settings',label:'Settings',icon:'settings'}]},
] as const satisfies readonly {label:string;items:readonly {id:string;label:string;icon:IconName}[]}[];
export type Section=(typeof sectionGroups)[number]['items'][number]['id'];
export function isSection(value:string):value is Section { return sectionGroups.some(group=>group.items.some(section=>section.id===value)); }
