import { Unavailable } from '@/components/unavailable';
import { WorkspaceScreen } from '@/features/workspace/workspace-screen';
import { loadProfile } from '@/lib/load-profile';

export default async function Workspaces() {
  const profile=await loadProfile();
  return profile?<WorkspaceScreen initialProfile={profile}/>:<Unavailable/>;
}
