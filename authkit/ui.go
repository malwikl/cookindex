package authkit

import (
	"html/template"
	"net/http"
)

// UIConfig customizes the small reference authentication UI. Apps can replace it
// entirely and call the same /auth/* HTTP API from their own frontend.
type UIConfig struct {
	ApplicationName string
	HelpURL         string
	AccentColor     string
	CSS             string
}

// UIHandler returns an adaptable, standalone sign-in and account management UI.
// It expects Provider.Handler() to be mounted at /auth/.
func UIHandler(config UIConfig) http.Handler {
	if config.ApplicationName == "" {
		config.ApplicationName = "Application"
	}
	if config.AccentColor == "" {
		config.AccentColor = "#355c45"
	}
	page := template.Must(template.New("auth").Parse(authPage))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth" && r.URL.Path != "/auth/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_ = page.Execute(w, config)
	})
}

const authPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Sign in · {{.ApplicationName}}</title><style>
:root{font:16px system-ui;color:#242822;background:#f6f5f0;--accent:{{.AccentColor}}}*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;padding:1rem}.card{width:min(100%,34rem);background:white;border-radius:1rem;padding:2rem;box-shadow:0 1rem 3rem #17220f18}h1{font-size:1.7rem;margin:0 0 .4rem}p{color:#596157;line-height:1.5}label{display:block;margin:1rem 0 .35rem}input,select,button{font:inherit;padding:.7rem;border:1px solid #c9cec6;border-radius:.5rem}input{width:100%}button{background:var(--accent);border-color:var(--accent);color:white;cursor:pointer;margin:.5rem .35rem .2rem 0}button.secondary{background:white;color:var(--accent)}.hidden{display:none!important}.row{display:flex;gap:.5rem;align-items:center;flex-wrap:wrap}.row input{flex:1;min-width:10rem}#message{min-height:1.5rem;color:#a33425}.user{padding:.7rem 0;border-top:1px solid #e5e8e2}.small{font-size:.9rem}{{.CSS}}</style></head>
<body><main class="card"><h1>{{.ApplicationName}}</h1><p id="intro">Sign in to continue.</p><p id="message" role="status" aria-live="polite"></p>
<section id="setup" class="hidden"><label for="name">Your name</label><input id="name" autocomplete="name"><label for="code">{{if .HelpURL}}Setup code or invitation{{else}}Setup code or invitation{{end}}</label><input id="code" autocomplete="one-time-code"><button id="register">Create account and passkey</button><button id="pocket" class="hidden">Continue with PocketID</button></section>
<section id="login" class="hidden"><button id="loginPasskey">Sign in with passkey</button><button id="loginPocket" class="hidden">Sign in with PocketID</button><p class="small">Have an invitation? Enter it to create your account.</p><label for="invite">Invitation code</label><input id="invite" autocomplete="one-time-code"><button id="acceptInvite" class="secondary">Register with passkey</button><button id="acceptPocket" class="secondary hidden">Register with PocketID</button></section>
<section id="account" class="hidden"><p id="welcome"></p><button id="addPasskey" class="secondary hidden">Add another passkey</button><div id="admin" class="hidden"><h2>Users and invitations</h2><label for="inviteName">Invitee name</label><div class="row"><input id="inviteName"><button id="makeInvite">Create invitation</button></div><p id="inviteResult" class="small"></p><div id="users"></div></div><button id="logout" class="secondary">Sign out</button></section>
{{if .HelpURL}}<p class="small"><a href="{{.HelpURL}}">Help</a></p>{{end}}
</main><script>
const $=s=>document.querySelector(s), msg=(s='')=>$('#message').textContent=s;
async function clearOfflineState(){if(navigator.serviceWorker?.controller){const channel=new MessageChannel();await new Promise(resolve=>{const timeout=setTimeout(resolve,1000);channel.port1.onmessage=()=>{clearTimeout(timeout);resolve()};navigator.serviceWorker.controller.postMessage({type:'clear'},[channel.port2])})}if('serviceWorker'in navigator){const regs=await navigator.serviceWorker.getRegistrations();await Promise.all(regs.map(r=>r.unregister()))}if('caches'in window)await Promise.all((await caches.keys()).map(k=>caches.delete(k)))}
async function api(path,body,method){const r=await fetch(path,{method:method||(body?'POST':'GET'),headers:body?{'Content-Type':'application/json'}:{},body:body?JSON.stringify(body):undefined,credentials:'same-origin'});const v=await r.json().catch(()=>({}));if(!r.ok)throw Error(v.error||'Request failed');return v}
const decode=s=>Uint8Array.from(atob(s.replace(/-/g,'+').replace(/_/g,'/')),c=>c.charCodeAt(0));const encode=b=>btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\+/g,'-').replace(/\//g,'_').replace(/=/g,'');
function credentialOptions(o){if(o.challenge)o.challenge=decode(o.challenge);if(o.user?.id)o.user.id=decode(o.user.id);for(const x of o.excludeCredentials||[])x.id=decode(x.id);for(const x of o.allowCredentials||[])x.id=decode(x.id);return o}
function credentialJSON(c){const response={clientDataJSON:encode(c.response.clientDataJSON)};if(c.response.attestationObject)response.attestationObject=encode(c.response.attestationObject);if(c.response.authenticatorData)response.authenticatorData=encode(c.response.authenticatorData);if(c.response.signature)response.signature=encode(c.response.signature);if(c.response.userHandle)response.userHandle=encode(c.response.userHandle);return {id:c.id,rawId:encode(c.rawId),type:c.type,response,clientExtensionResults:c.getClientExtensionResults()}}
async function ceremony(begin,finish,body){const start=await api(begin,body);const credential=await navigator.credentials.create({publicKey:credentialOptions(start.options)});return api(finish,{ceremonyId:start.ceremonyId,response:credentialJSON(credential)})}
async function login(){const start=await api('/auth/login/begin',{});const c=await navigator.credentials.get({publicKey:credentialOptions(start.options)});await api('/auth/login/finish',{ceremonyId:start.ceremonyId,response:credentialJSON(c)});location.href='/'}
function pocket(start,body){return api(start,body).then(v=>location.assign(v.url))}
async function refresh(){const s=await api('/auth/status');if(s.mode==='none'){location.replace('/');return}$('#setup').classList.toggle('hidden',!s.firstUser);$('#login').classList.toggle('hidden',s.firstUser||s.authenticated);$('#account').classList.toggle('hidden',!s.authenticated);$('#pocket').classList.toggle('hidden',s.mode!=='pocketid');$('#loginPocket').classList.toggle('hidden',s.mode!=='pocketid');$('#acceptPocket').classList.toggle('hidden',s.mode!=='pocketid');$('#register').classList.toggle('hidden',s.mode==='pocketid');$('#loginPasskey').classList.toggle('hidden',s.mode==='pocketid');$('#acceptInvite').classList.toggle('hidden',s.mode==='pocketid');$('#addPasskey').classList.toggle('hidden',s.mode!=='passkey'||!s.authenticated);if(s.authenticated){const u=await api('/auth/me');$('#welcome').textContent='Signed in as '+u.name+' ('+u.role+')';if(u.role==='admin'){ $('#admin').classList.remove('hidden');loadUsers() }}}
async function loadUsers(){try{const users=await api('/auth/users');$('#users').replaceChildren(...users.map(u=>{const d=document.createElement('div');d.className='user row';const label=document.createElement('span');label.textContent=u.name;const select=document.createElement('select');for(const role of ['member','admin']){const option=document.createElement('option');option.value=role;option.textContent=role;option.selected=u.role===role;select.append(option)}select.onchange=()=>api('/auth/users/'+encodeURIComponent(u.id)+'/role',{role:select.value},'PUT').catch(e=>{msg(e.message);loadUsers()});const del=document.createElement('button');del.className='secondary';del.textContent='Remove';del.onclick=()=>api('/auth/users/'+encodeURIComponent(u.id),null,'DELETE').then(loadUsers).catch(e=>msg(e.message));d.append(label,select,del);return d}))}catch(e){msg(e.message)}}
$('#register').onclick=async()=>{try{msg('');await ceremony('/auth/bootstrap/begin','/auth/bootstrap/finish',{name:$('#name').value.trim(),code:$('#code').value});location.href='/'}catch(e){msg(e.message)}};
$('#pocket').onclick=()=>pocket('/auth/pocketid/start',{name:$('#name').value.trim(),code:$('#code').value}).catch(e=>msg(e.message));
$('#loginPasskey').onclick=()=>login().catch(e=>msg(e.message));$('#loginPocket').onclick=()=>pocket('/auth/pocketid/start',{}).catch(e=>msg(e.message));
$('#acceptInvite').onclick=async()=>{try{msg('');const start=await api('/auth/invitations/register/begin',{code:$('#invite').value});const c=await navigator.credentials.create({publicKey:credentialOptions(start.options)});await api('/auth/invitations/register/finish',{ceremonyId:start.ceremonyId,response:credentialJSON(c)});location.href='/'}catch(e){msg(e.message)}};
$('#acceptPocket').onclick=()=>pocket('/auth/pocketid/start',{code:$('#invite').value}).catch(e=>msg(e.message));
$('#makeInvite').onclick=async()=>{try{const v=await api('/auth/invitations',{name:$('#inviteName').value.trim()});const url=new URL('/auth',location.origin);url.searchParams.set('invite',v.code);$('#inviteResult').textContent='Invitation link (copy and share): '+url.href}catch(e){msg(e.message)}};
$('#addPasskey').onclick=async()=>{try{await ceremony('/auth/passkeys/begin','/auth/passkeys/finish',{});msg('Passkey added')}catch(e){msg(e.message)}};
$('#logout').onclick=async()=>{try{await api('/auth/logout',{});location.href='/auth'}catch(e){msg(e.message)}};
const invite=new URLSearchParams(location.search).get('invite');if(invite){$('#invite').value=invite;$('#code').value=invite}clearOfflineState().then(refresh).catch(e=>msg(e.message));
</script></body></html>`
