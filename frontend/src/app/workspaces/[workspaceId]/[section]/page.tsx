import { notFound,redirect } from 'next/navigation';
import { Unavailable } from '@/components/unavailable';
import { isSection } from '@/features/workspace/sections';
import { WorkspaceHub } from '@/features/workspace/workspace-hub';
import { loadProfile } from '@/lib/load-profile';

export default async function WorkspaceSection({params,searchParams}:{params:Promise<{workspaceId:string;section:string}>;searchParams:Promise<{task?:string|string[];tab?:string|string[];repository?:string|string[]}>}) {
  const {workspaceId,section}=await params;
  if (section==='repositories') redirect(`/workspaces/${encodeURIComponent(workspaceId)}/settings?tab=integrations`);
  if (!isSection(section)) notFound();
  const {task,tab,repository}=await searchParams;
  const profile=await loadProfile();
  if (!profile||profile==='limited') return <Unavailable limited={profile==='limited'}/>;
  return <WorkspaceHub key={`${workspaceId}/${section}/${typeof repository==='string'?repository:''}/${typeof task==='string'?task:''}`} initialProfile={profile} id={workspaceId} section={section} taskId={typeof task==='string'?task:undefined} settingsTab={section==='settings'&&tab==='integrations'?'integrations':undefined} initialRepository={typeof repository==='string'?repository:undefined}/>;
}
