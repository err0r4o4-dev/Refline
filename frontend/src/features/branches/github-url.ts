export function githubURL(value?:string|null) {
  if(!value)return null;
  try {const url=new URL(value);return url.origin==='https://github.com'&&!url.username&&!url.password?url:null;}
  catch {return null;}
}
