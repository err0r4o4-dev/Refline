import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const api=JSON.parse(readFileSync(new URL('../../docs/openapi.yaml',import.meta.url),'utf8'));

test('branch creation requires reviewed inputs, CSRF and idempotency and exposes persisted status',()=>{
  const create=api.paths['/tasks/{task_id}/branches'].post;
  assert.ok(create.parameters.some(parameter=>parameter.$ref.endsWith('/IdempotencyKey')));
  assert.ok(create.parameters.some(parameter=>parameter.$ref.endsWith('/CsrfToken')));
  assert.deepEqual(api.components.schemas.BranchCreate.required,['repository_id','base_branch','branch_name']);
  assert.deepEqual(api.components.schemas.Branch.properties.status.enum,['pending','created','failed','conflict','unknown']);
  for(const status of ['200','201','202'])assert.equal(create.responses[status].content['application/json'].schema.$ref,'#/components/schemas/Branch');
  assert.ok(api.paths['/branches/{branch_id}'].get);
  assert.ok(api.paths['/workspaces/{workspace_id}/branches'].get);
});
