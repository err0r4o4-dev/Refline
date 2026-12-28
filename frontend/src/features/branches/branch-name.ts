const plainName=/^[a-z0-9]+(?:[-_]+[a-z0-9]+)*(?:\/[a-z0-9]+(?:[-_]+[a-z0-9]+)*)*$/;
const taskID=/(^|[/_-])[A-Z][A-Z0-9]{1,9}-[0-9]{3,16}(?:\.[1-9][0-9]{0,5})?(?=$|[/_-])/;

// Names that the API accepts, which are also safe to paste into a shell command.
// Capital letters and a dot are allowed only in one task ID, such as REF-024.2.
export function isSafeName(name:string):boolean {
  return name.length<=128&&plainName.test(name.replace(taskID,'$1x'))&&name!=='head'&&!name.startsWith('refs/');
}

// Lowercases a typed name, but keeps the ID of the task as people see it. The length stays the same.
export function typedName(value:string,displayID:string):string {
  const name=value.toLowerCase(),id=displayID.toLowerCase();
  for(let at=name.indexOf(id);at!==-1;at=name.indexOf(id,at+1)){
    const after=name[at+id.length]??'/';
    if((at===0||'/_-'.includes(name[at-1]))&&'/_-.'.includes(after))return name.slice(0,at)+displayID+name.slice(at+id.length);
  }
  return name;
}
