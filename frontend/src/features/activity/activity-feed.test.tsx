// @vitest-environment jsdom
import { readdirSync,readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,expect,it } from 'vitest';
import type { Activity } from '../auth/api';
import { ActivityItem,activityHref,activityNode } from './activity-feed';

afterEach(cleanup);
const item=(action:string,metadata:Activity['metadata']={}):Activity=>({id:'1',workspace_id:'space',actor_id:null,action,resource_type:action.split('.')[0],resource_id:null,task_id:null,outcome:'success',metadata,created_at:'2026-12-24T00:00:00Z'});

it.each([
  ['branch.merged','success','merge'],['branch.created','success','branch'],
  ['branch.failed','failure','failed'],['branch.conflict','pending','failed'],
  ['branch.merge_failed','failure','failed'],['branch.delete_failed','failure','failed'],
  ['branch.restore_failed','failure','failed'],['branch.unknown','failure','failed'],
  ['branch.pr_opened','success',null],['branch.restored','success',null],
  ['branch.deleted','success',null],['branch.pending','pending',null],
  ['branch.unknown','pending',null],['task.merged','success',null],['task.reopened','success',null],
] as const)('marks %s with outcome %s as %s',(action,outcome,node)=>{
  expect(activityNode({...item(action),outcome})).toBe(node);
});

const settings=(tab:string)=>`/workspaces/space/settings?tab=${tab}`;
const readable=(action:string,more:Partial<Activity>={})=>({...item(action),resource_id:'thing',...more});

it.each([
  ['task.updated',{task_id:'t-1'},'/workspaces/space/board?task=t-1'],['task.deleted',{},null],
  ['branch.merged',{task_id:'t-2'},'/workspaces/space/board?task=t-2'],['branch.created',{},null],
  ['branch_rules.updated',{resource_type:'repository'},settings('rules')],
  ['repository.connected',{},settings('integrations')],['repository.connected',{resource_id:null},null],
  ['notification.saved',{},settings('notifications')],['workspace.updated',{},settings('general')],
  ['member.joined',{},'/workspaces/space/members'],['member.role_changed',{},'/workspaces/space/members'],['member.removed',{},null],
  ['invitation.created',{},'/workspaces/space/members?tab=invites'],['label.created',{},null],['future.event',{},null],
] as [string,Partial<Activity>,string|null][])('links %s with %o to %s',(action,more,href)=>{
  expect(activityHref(readable(action,more))).toBe(href);
});

it('makes the whole event a link only when it has a destination',()=>{
  const {rerender}=render(<ActivityItem item={readable('branch.merged',{task_id:'t-2',metadata:{branch_name:'fix/001-login'}})} members={[]}/>);
  const link=screen.getByRole('link',{name:/merged.*fix\/001-login/});
  expect(link.getAttribute('href')).toBe('/workspaces/space/board?task=t-2');
  rerender(<ActivityItem item={readable('branch.merged',{metadata:{branch_name:'fix/001-login'}})} members={[]}/>);
  expect(screen.queryByRole('link')).toBeNull();
  expect(screen.getByText('fix/001-login')).toBeTruthy();
});

it('names a workspace change and shows the old and new value',()=>{
  render(<ActivityItem item={item('workspace.updated',{field:'name',from:'One',to:'Two'})} members={[]}/>);
  expect(screen.getByText('updated the workspace settings')).toBeTruthy();
  expect(screen.getByText('One to Two')).toBeTruthy();
});

it('describes a branch that someone deleted on GitHub',()=>{
  render(<ActivityItem item={item('branch.deleted_on_github',{branch_name:'fix/001-login'})} members={[]}/>);
  expect(screen.getByText('no longer has a branch')).toBeTruthy();
});

it('keeps unsuccessful outcomes visible in the compact Overview feed',()=>{
  render(<ActivityItem item={{...item('repository.connected'),outcome:'failure'}} members={[]} compactAt={Date.parse('2026-12-25')}/>);
  expect(screen.getByText('Failed')).toBeTruthy();
  expect(screen.getByText('connected a repository')).toBeTruthy();
});

it('describes every action the backend records under a fixed name',()=>{
  const root=resolve('../backend/internal');
  const actions=new Set<string>();
  for(const file of readdirSync(root,{recursive:true,encoding:'utf8'})){
    if(!file.endsWith('.go')||file.endsWith('_test.go'))continue;
    for(const line of readFileSync(resolve(root,file),'utf8').split('\n')){
      if(/\bAction: |\brecord\(|action :?= |\bsystemMoves = /.test(line))for(const [,action] of line.matchAll(/"([a-z_]+\.[a-z_]+)"/g))actions.add(action);
    }
  }
  expect([...actions]).toEqual(expect.arrayContaining(['workspace.created','workspace.updated','workspace.archived','workspace.github_management_enabled','repository.connected','task.created','task.merged','task.completed','branch_rules.updated']));
  for(const action of actions){
    render(<ActivityItem item={item(action)} members={[]}/>);
    expect(screen.queryByText(action),action).toBeNull();
    cleanup();
  }
});
