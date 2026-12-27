import { forwardBrowserAPI } from '@/lib/auth-proxy';
import { readServerConfig } from '@/lib/server-config';

export const runtime='nodejs';

async function handle(request: Request, context:{params:Promise<{path:string[]}>}):Promise<Response> {
  try {
    const {path}=await context.params;
    const {apiOrigin,loginProxyKey,loginAddressHeader}=readServerConfig(process.env);
    return await forwardBrowserAPI(request,path,apiOrigin,fetch,loginProxyKey,loginAddressHeader);
  } catch {
    return Response.json({code:'service_unavailable',message:'API unavailable',request_id:crypto.randomUUID()},{status:503,headers:{'Cache-Control':'private, no-store'}});
  }
}

export {handle as GET,handle as POST,handle as PATCH,handle as DELETE,handle as PUT};
