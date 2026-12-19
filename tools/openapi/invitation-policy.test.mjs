import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const api = JSON.parse(readFileSync(new URL('../../docs/openapi.yaml', import.meta.url), 'utf8'));
const schemas = api.components.schemas;

test('invitation request selects repository permissions independently of workspace role', () => {
  const request = schemas.InvitationCreate;
  const targets = request.properties.repositories;
  assert.ok(targets);
  assert.deepEqual(request.required, ['github_username', 'role', 'repositories']);
  assert.deepEqual(request.properties.role.enum, ['admin', 'member', 'viewer']);
  assert.equal(targets.type, 'array');
  assert.equal(targets.minItems, 1);
  assert.equal(targets.maxItems, 100);
  const item = schemas.InvitationRepositoryRequest;
  assert.equal(targets.items.$ref, '#/components/schemas/InvitationRepositoryRequest');
  assert.equal(item.additionalProperties, false);
  assert.deepEqual(item.required, ['repository_id', 'permission']);
  assert.equal(item.properties.repository_id.format, 'uuid');
  assert.deepEqual(item.properties.permission.enum, ['pull', 'push']);
});

test('invitation records requested repository permission and provider outcome', () => {
  const result = schemas.InvitationRepository;
  assert.deepEqual(result.properties.requested_permission?.enum, ['pull', 'push']);
  assert.ok(result.required.includes('requested_permission'));
  assert.deepEqual(result.properties.state.enum, ['pending', 'granted', 'failed', 'unknown', 'revoked']);
  const operation = api.paths['/workspaces/{workspace_id}/invitations'].post;
  assert.equal(operation.requestBody.content['application/json'].schema.$ref, '#/components/schemas/InvitationCreate');
  assert.ok(operation.parameters.some(parameter => parameter.$ref.endsWith('/IdempotencyKey')));
  assert.ok(operation.parameters.some(parameter => parameter.$ref.endsWith('/CsrfToken')));
});

test('label create and update retain the six-digit hex contract', () => {
  for (const name of ['LabelCreate', 'LabelUpdate']) {
    const pattern = new RegExp(schemas[name].properties.color.pattern);
    assert.ok(pattern.test('#ff6b35'));
    assert.ok(pattern.test('#FFFFFF'));
    assert.equal(pattern.test('#FFF'), false);
    assert.equal(pattern.test('red'), false);
    assert.equal(pattern.test('#12345Z'), false);
  }
});
