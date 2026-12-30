export type AuthAction={kind:'verify'|'reset';token:string}|{kind:'invalid'};
/** An email link is an instruction to present a form, never to consume a token.
 * The fragment is stripped before rendering or performing any authenticated request.
 * Do not use cookies, query parameters, web storage, logging, or navigation state. */
export function takeAuthLink():AuthAction|null{
 const fragment=location.hash;
 if(!fragment.includes('dialog-auth')&&!fragment.startsWith('#token='))return null;
 const match=/^#dialog-auth=(verify|reset)&token=([0-9a-f]{64})$/.exec(fragment);
 try{history.replaceState(null,'',location.pathname+location.search)}catch{
  // Fail closed rather than transmitting a token whose URL could not be sanitized.
  location.replace(location.pathname+location.search);return {kind:'invalid'};
 }
 return match?{kind:match[1] as 'verify'|'reset',token:match[2]}:{kind:'invalid'};
}
