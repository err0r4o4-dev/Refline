export const roleLabels={owner:'Owner',admin:'Admin',member:'Member',viewer:'Viewer'} as const;
export const statusLabels={pending:'Pending',accepted:'Accepted',expired:'Expired',revoked:'Revoked'} as const;
export const accessLabels={pending:'Waiting for GitHub',granted:'Access confirmed',failed:'Not granted',unknown:'Outcome unknown',revoked:'Withdrawn'} as const;
export function formatDate(value:string):string { return new Intl.DateTimeFormat('en',{dateStyle:'medium'}).format(new Date(value)); }
