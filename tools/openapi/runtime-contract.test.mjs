import assert from 'node:assert/strict';
import { test } from 'node:test';
import { contract } from './runtime-contract.mjs';

const task = '019abc00-0000-7000-8000-000000000001';
const headers = new Headers({'Content-Type':'application/json','X-CSRF-Token':'fixture','Idempotency-Key':'12345678-1234-4234-8234-123456789012'});

test('runtime request validation rejects missing required headers, invalid UUIDs and unexpected fields', () => {
  const body = {repository_id:task,base_branch:'main',branch_name:'fix/001-login'};
  const path = `/tasks/${task}/branches`;
  assert.doesNotThrow(() => contract.request('POST',path,headers,body));
  assert.throws(() => contract.request('POST',path,new Headers(),body), /Idempotency-Key|CSRF/);
  assert.throws(() => contract.request('POST','/tasks/invalid/branches',headers,body), /uuid/);
  assert.throws(() => contract.request('POST',path,headers,{...body,unexpected:true}), /additional/);
  assert.throws(() => contract.request('POST',path,headers), /body/);
  const lookalike=new Headers(headers);lookalike.set('Content-Type','application/jsonp');
  assert.throws(() => contract.request('POST',path,lookalike,body), /media type/);
});

test('runtime response validation rejects undocumented status, malformed JSON shape and wrong media type', () => {
  const operation = contract.request('GET','/health/live',new Headers());
  const json = new Headers({'Content-Type':'application/json'});
  assert.doesNotThrow(() => contract.response(operation,200,json,{status:'ok'}));
  assert.throws(() => contract.response(operation,201,json,{status:'ok'}), /status/);
  assert.throws(() => contract.response(operation,200,json,{status:'invalid'}), /allowed values/);
  assert.throws(() => contract.response(operation,200,new Headers(),{status:'ok'}), /media type/);
  assert.throws(() => contract.response(operation,200,new Headers({'Content-Type':'application/json-malformed'}),{status:'ok'}), /media type/);
  assert.doesNotThrow(() => contract.response(operation,200,new Headers({'Content-Type':'Application/JSON; charset=utf-8'}),{status:'ok'}));
});

test('runtime validation resolves nested schema references and validates dates and query parameters', () => {
  const path=`/workspaces/${task}/tasks`;
  assert.throws(() => contract.request('POST',path,headers,{repository_id:task,title:'Test',assignee_ids:['invalid']}), /uuid/);
  assert.throws(() => contract.request('POST',path,headers,{repository_id:task,title:'Test',due_date:'2026-02-30'}), /date/);
  assert.throws(() => contract.request('GET',`${path}?limit=0`,headers), /limit/);
  const op=contract.request('GET',path,headers);
  assert.throws(() => contract.response(op,200,headers,{items:[{id:task}],next_cursor:null}), /required property/);
});

test('a literal path wins over a templated path with the same shape', () => {
  assert.equal(contract.request('GET','/workspaces/github/repositories',new Headers()).operationId,'listOnboardingRepositories');
  assert.equal(contract.request('GET',`/workspaces/${task}/repositories`,new Headers()).operationId,'listRepositories');
});
