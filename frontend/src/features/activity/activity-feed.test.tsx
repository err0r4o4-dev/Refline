// @vitest-environment jsdom
import { readdirSync,readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { cleanup,render,screen } from '@testing-library/react';
import { afterEach,expect,it } from 'vitest';
import type { Activity } from '../auth/api';
import { ActivityItem,activityNode } from './activity-feed';

afterEach(cleanup);
const item=(action:string,metadata:Activity['metadata']={}):Activity=>({id:'1',workspace_id:'space',actor_id:null,action,resource_type:action.split('.')[0],resource_id:null,outcome:'success',metadata,created_at:'2026-12-24T00:00:00Z'});

it.each([
  ['branch.merged','success','merge'],['branch.created','success','branch'],
  ['branch.failed','failure','failed'],['branch.conflict','pending','failed'],
  ['branch.merge_failed','failure','failed'],['branch.delete_failed','failure','failed'],
  ['branch.restore_failed','failure','failed'],['branch.unknown','failure','failed'],
  ['branch.pr_opened','success',null],['branch.restored','success',null],
  ['branch.deleted','success',null],['branch.pending','pending',null],
  ['branch.unknown','pending',null],['task.merged','success',null],
] as const)('marks %s with outcome %s as %s',(action,outcome,node)=>{
  expect(activityNode({...item(action),outcome})).toBe(node);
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
