import { cookies } from 'next/headers';
import { notFound,redirect } from 'next/navigation';
import { Unavailable } from '@/components/unavailable';
import { isSection,isSettingsTab } from '@/features/workspace/sections';
import { parseCollapsed,sidebarCookie } from '@/features/workspace/sidebar-choice';
import { WorkspaceHub } from '@/features/workspace/workspace-hub';
import { loadProfile } from '@/lib/load-profile';
import { pageDestination } from '@/lib/return-path';

// Outside a request (unit tests) there is no cookie store, so the sidebar starts open.
async function readCollapsed():Promise<boolean> {
  try {return parseCollapsed((await cookies()).get(sidebarCookie)?.value);}
  catch {return false;}
}

export default async function WorkspaceSection({params,searchParams}:{params:Promise<{workspaceId:string;section:string}>;searchParams:Promise<Record<string,string|string[]|undefined>>}) {
  const {workspaceId,section}=await params;
  if (section==='repositories') redirect(`/workspaces/${encodeURIComponent(workspaceId)}/settings?tab=integrations`);
  if (!isSection(section)) notFound();
  const query=await searchParams;
  const {task,tab}=query;
  const linked=new URLSearchParams(Object.entries(query).flatMap(([key,value])=>[value??[]].flat().map(item=>[key,item])));
  const profile=await loadProfile(pageDestination(`/workspaces/${workspaceId}/${section}`,linked));
  if (!profile||profile==='limited') return <Unavailable limited={profile==='limited'}/>;
  return <WorkspaceHub key={`${workspaceId}/${section}/${typeof task==='string'?task:''}`} initialProfile={profile} id={workspaceId} section={section} taskId={typeof task==='string'?task:undefined} settingsTab={section==='settings'&&isSettingsTab(tab)?tab:undefined} membersTab={section==='members'&&tab==='invites'?'invites':undefined} initialCollapsed={await readCollapsed()}/>;
}
