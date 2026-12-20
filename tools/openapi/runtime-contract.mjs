import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import Ajv2020 from '@redocly/ajv/dist/2020.js';

const document = JSON.parse(readFileSync(new URL('../../docs/openapi.yaml',import.meta.url),'utf8'));
const schemaID = 'https://refline.invalid/contract';
const ajv = new Ajv2020({strict:false,strictSchema:true,allErrors:true});
function validDate(value) {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && !Number.isNaN(Date.parse(value)) && new Date(value).toISOString().slice(0,10) === value;
}
ajv.addFormat('uuid', /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i);
ajv.addFormat('date', validDate);
ajv.addFormat('date-time', value => validDate(value.slice(0,10)) && /^\d{4}-\d{2}-\d{2}T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/i.test(value) && !Number.isNaN(Date.parse(value)));
ajv.addFormat('uri', value => {try {return !!new URL(value).protocol;} catch {return false;}});

function schemaRefs(value) {
  if (Array.isArray(value)) return value.map(schemaRefs);
  if (!value || typeof value !== 'object') return value;
  return Object.fromEntries(Object.entries(value).map(([key,item]) => [key,key === '$ref' ? item.replace('#/components/schemas/',`${schemaID}#/$defs/`) : schemaRefs(item)]));
}

ajv.addSchema({$id:schemaID,$defs:schemaRefs(document.components.schemas)});
const compiled = new Map();
function validate(schema,value,description) {
  assert.ok(schema,`${description}: missing schema`);
  let check = compiled.get(schema);
  if (!check) {check=ajv.compile(schemaRefs(schema));compiled.set(schema,check);}
  assert.ok(check(value),`${description}: ${ajv.errorsText(check.errors)}`);
}

function dereference(value) {
  if (!value?.$ref) return value;
  assert.ok(value.$ref.startsWith('#/'), 'Only local OpenAPI references are supported');
  return dereference(value.$ref.slice(2).split('/').reduce((node,key)=>node[key.replace(/~1/g,'/').replace(/~0/g,'~')],document));
}

function match(method,path) {
  const url = new URL(path,'http://fixture.invalid');
  const pieces = url.pathname.split('/');
  // A literal path such as /workspaces/github/repositories wins over /workspaces/{workspace_id}/repositories.
  const candidates=Object.entries(document.paths).filter(([template])=>{
    const segments=template.split('/');
    return segments.length === pieces.length && segments.every((part,index)=>part.startsWith('{') || part===pieces[index]);
  }).sort(([a],[b])=>a.split('/').filter(part=>part.startsWith('{')).length-b.split('/').filter(part=>part.startsWith('{')).length);
  for (const [template,item] of candidates) {
    const segments=template.split('/');
    const operation=item[method.toLowerCase()];
    if (!operation) continue;
    const params=Object.fromEntries(segments.flatMap((part,index)=>part.startsWith('{')?[[part.slice(1,-1),decodeURIComponent(pieces[index])]]:[]));
    return {operation,params,url,item};
  }
  assert.fail(`Undocumented operation: ${method} ${url.pathname}`);
}

function parameterValue(value,schema) {
  if (schema.type === 'integer' || schema.type === 'number') return value.trim() && Number.isFinite(Number(value)) ? Number(value) : value;
  if (schema.type === 'boolean') return value === 'true' ? true : value === 'false' ? false : value;
  return value;
}

function isJSON(headers) {
  return headers.get('content-type')?.split(';',1)[0].trim().toLowerCase() === 'application/json';
}

export const contract = {
  operations: Object.values(document.paths).flatMap(item=>Object.values(item).filter(value=>value.operationId).map(value=>value.operationId)),
  request(method,path,headers,body) {
    const {operation,params,url,item}=match(method,path);
    for (const ref of [...(item.parameters??[]),...(operation.parameters??[])]) {
      const parameter=dereference(ref);
      const value=parameter.in==='path'?params[parameter.name]:parameter.in==='header'?headers.get(parameter.name):url.searchParams.get(parameter.name);
      if (value == null) {assert.ok(!parameter.required,`${operation.operationId}: missing ${parameter.name}`);continue;}
      validate(parameter.schema,parameterValue(value,parameter.schema),`${operation.operationId} ${parameter.name}`);
    }
    const request=dereference(operation.requestBody);
    if (body === undefined) assert.ok(!request?.required,`${operation.operationId}: missing request body`);
    else {
      assert.ok(isJSON(headers),`${operation.operationId}: request media type`);
      validate(request?.content?.['application/json']?.schema,body,`${operation.operationId} request body`);
    }
    return operation;
  },
  response(operation,status,headers,body) {
    const response=dereference(operation.responses[String(status)] ?? operation.responses.default);
    assert.ok(response,`${operation.operationId}: undocumented status ${status}`);
    for (const [name,ref] of Object.entries(response.headers??{})) {
      const header=dereference(ref),value=headers.get(name);
      if (value == null) {assert.ok(!header.required,`${operation.operationId}: missing response header ${name}`);continue;}
      validate(header.schema,parameterValue(value,header.schema),`${operation.operationId} response header ${name}`);
    }
    if (!response.content) {assert.equal(body,undefined,`${operation.operationId}: unexpected response body`);return;}
    assert.ok(isJSON(headers),`${operation.operationId}: response media type`);
    validate(response.content['application/json']?.schema,body,`${operation.operationId} response ${status}`);
  }
};
