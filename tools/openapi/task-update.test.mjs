import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const api = JSON.parse(readFileSync(new URL('../../docs/openapi.yaml', import.meta.url), 'utf8'));
const { TaskCreate, TaskUpdate } = api.components.schemas;

test('task update optionally accepts a primary repository UUID', () => {
  assert.equal(TaskUpdate.properties.repository_id?.type, TaskCreate.properties.repository_id.type);
  assert.equal(TaskUpdate.properties.repository_id.format, TaskCreate.properties.repository_id.format);
  assert.deepEqual(TaskUpdate.required, ['version']);
  assert.equal(TaskUpdate.minProperties, 2);
  assert.equal(TaskUpdate.additionalProperties, false);
});

test('task update still uses optimistic concurrency and the shared update schema', () => {
  const update = api.paths['/tasks/{task_id}'].patch;
  assert.equal(TaskUpdate.properties.version.type, 'integer');
  assert.equal(TaskUpdate.properties.version.minimum, 1);
  assert.equal(update.requestBody.content['application/json'].schema.$ref, '#/components/schemas/TaskUpdate');
  assert.ok(update.responses['409']);
});
