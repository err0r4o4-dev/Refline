import { notFound } from 'next/navigation';
import { Unavailable } from '@/components/unavailable';
import { isSection } from '@/features/workspace/sections';
import { WorkspaceHub } from '@/features/workspace/workspace-hub';
import { loadProfile } from '@/lib/load-profile';

export default async function WorkspaceSection({params,searchParams}:{params:Promise<{workspaceId:string;section:string}>;searchParams:Promise<{task?:string|string[]}>}) {
  const {workspaceId,section}=await params;
  if (!isSection(section)) notFound();
  const {task}=await searchParams;
  const profile=await loadProfile();
  return profile?<WorkspaceHub initialProfile={profile} id={workspaceId} section={section} taskId={typeof task==='string'?task:undefined}/>:<Unavailable/>;
}
