export const sections=[{id:'board',label:'Project board'},{id:'my-tasks',label:'My tasks'},{id:'repositories',label:'Repositories'},{id:'members',label:'Members'},{id:'activity',label:'Activity'}] as const;
export type Section=(typeof sections)[number]['id'];
export function isSection(value:string):value is Section { return sections.some(section=>section.id===value); }
