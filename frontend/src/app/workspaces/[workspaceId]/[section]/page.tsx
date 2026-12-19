import { notFound } from 'next/navigation';
import { Unavailable } from '@/components/unavailable';
import { isSection } from '@/features/workspace/sections';
import { WorkspaceHub } from '@/features/workspace/workspace-hub';
import { loadProfile } from '@/lib/load-profile';

export default async function WorkspaceSection({params}:{params:Promise<{workspaceId:string;section:string}>}) {
  const {workspaceId,section}=await params;
  if (!isSection(section)) notFound();
  const profile=await loadProfile();
  return profile?<WorkspaceHub initialProfile={profile} id={workspaceId} section={section}/>:<Unavailable/>;
}
