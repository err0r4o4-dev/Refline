import type { MessageKey } from '@/lib/i18n/messages/en';
import { intlLocale,type Locale } from '@/lib/i18n/locale';

export const roleKeys={owner:'role.owner',admin:'role.admin',member:'role.member',viewer:'role.viewer'} as const satisfies Record<string,MessageKey>;
export const roleHintKeys={admin:'role.admin.hint',member:'role.member.hint',viewer:'role.viewer.hint'} as const satisfies Record<string,MessageKey>;
export const statusKeys={pending:'inviteStatus.pending',accepted:'inviteStatus.accepted',expired:'inviteStatus.expired',revoked:'inviteStatus.revoked'} as const satisfies Record<string,MessageKey>;
export const accessKeys={pending:'access.pending',granted:'access.granted',failed:'access.failed',unknown:'access.unknown',revoked:'access.revoked'} as const satisfies Record<string,MessageKey>;
export const roleLabels={owner:'Owner',admin:'Admin',member:'Member',viewer:'Viewer'} as const;
export const statusLabels={pending:'Pending',accepted:'Accepted',expired:'Expired',revoked:'Revoked'} as const;
export const accessLabels={pending:'Waiting for GitHub',granted:'Access confirmed',failed:'Not granted',unknown:'Outcome unknown',revoked:'Withdrawn'} as const;
export function formatDate(value:string,locale:Locale='en'):string { return new Intl.DateTimeFormat(intlLocale[locale],{dateStyle:'medium'}).format(new Date(value)); }
