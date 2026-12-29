import { isSafeName } from '../branches/branch-name';

const sample:Record<string,string>={'{type}':'feature','{task_id}':'REF-024','{task_number}':'024','{slug}':'google-login'};
const placeholder=/\{(?:type|task_id|task_number|slug)\}/g;

export function templateExample(template:string):string {
  return template.replace(placeholder,match=>sample[match]);
}

// Mirrors validateTemplate in backend/internal/workspace/policy.go, so a mistake shows next to the field. The API decides.
export function validTemplate(template:string):boolean {
  const used:string[]=template.match(placeholder)??[];
  const literals=template.split(placeholder);
  const example=templateExample(template);
  return template.length<=128
    &&new Set(used).size===used.length&&used.includes('{slug}')&&used.length>1
    &&literals.slice(1,-1).every(literal=>/[-_/]/.test(literal))
    &&literals.join('').length<=64
    &&isSafeName(example);
}
