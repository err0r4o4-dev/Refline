export const sidebarCookie='refline-sidebar';

// The server reads the cookie, so the page has its final width before any script runs.
export function parseCollapsed(value:string|undefined):boolean {
  return value==='collapsed';
}
