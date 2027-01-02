// Only coalesce in-flight client requests. The persistent, revision-scoped
// backend cache is authoritative. Never reuse a result across workspaces.
const requests=new Map<string,Promise<unknown>>()
export function coalesceDirectoryRequest<T>(workspace:string,fetcher:()=>Promise<T>):Promise<T>{
 const prior=requests.get(workspace)
 if(prior)return prior as Promise<T>
 const task=Promise.resolve().then(fetcher)
 requests.set(workspace,task)
 void task.finally(()=>{if(requests.get(workspace)===task)requests.delete(workspace)}).catch(()=>{})
 return task
}
