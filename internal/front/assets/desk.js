'use strict';
const $=id=>document.getElementById(id);
const fragment=new URLSearchParams(location.hash.slice(1));
if(fragment.has('key')){sessionStorage.setItem('owner-key',fragment.get('key'));history.replaceState(null,'',location.pathname+location.search)}
const key=sessionStorage.getItem('owner-key')||'';
const guestRoute=new URLSearchParams(location.search).get('guest');
if(guestRoute)location.replace('/habitat.html?guest='+encodeURIComponent(guestRoute)+'#key='+encodeURIComponent(key));
let fleet,local,focus=new URLSearchParams(location.search).get('id'),chosen=new Map(),selections=new Set();
function node(tag,text,cl){const el=document.createElement(tag);if(text!==undefined)el.textContent=tr(text);if(cl)el.className=cl;return el}
function option(sel,val,label){const o=node('option');o.textContent=label;o.value=val;sel.append(o)}
async function call(Action,more={},signal){
 let r;
 try{
  r=await fetch('/local',{method:'POST',mode:'same-origin',redirect:'error',signal,headers:{Authorization:'Bearer '+key,'Content-Type':'application/json'},body:JSON.stringify({Action,...more})});
 }catch{
  throw Error(signal?.aborted?'The local dashboard request timed out.':'The local Familiar runtime could not be reached. Start the application or reopen its dashboard.');
 }
 if(r.status===403&&!r.headers.get('content-type')?.includes('json'))throw Error('Local dashboard authorization was denied. Reopen the dashboard from the Familiar application.');
 if(!r.headers.get('content-type')?.includes('json'))throw Error(tr('Unexpected response from the local Familiar runtime.')+' HTTP '+r.status);
 let v;
 try{v=await r.json();}catch{throw Error(signal?.aborted?'The local dashboard request timed out.':'The local Familiar runtime returned an incomplete response.');}
 if(v?.Error){
  const error=new Error(v.Error);error.code=v.Code;error.status=r.status;
  if(r.status===429)error.retryAt=Date.parse(r.headers.get('Retry-After'))||0;
  throw error;
 }
 if(!r.ok||!v||typeof v!=='object'||!('Data' in v))throw Error(tr('Unexpected response from the local Familiar runtime.')+' HTTP '+r.status);
 return v.Data;
}
$('theme-choice').addEventListener('change',e=>call('interface-theme',{Value:e.target.value}).catch(e=>$('notice').textContent=tr(e.message)));

const roamingLabels={active:'Roaming active',hidden:'Roaming hidden',stopped:'Roaming stopped'};
function renderRoaming(){
 const state=document.documentElement.dataset.roaming;
 const link=$('pocket-roaming');
 link.hidden=!Object.hasOwn(roamingLabels,state);
 if(link.hidden)return;
 const label=tr('Pocket companions'),status=tr(roamingLabels[state]);
 link.href='/local-roaming?lang='+(uiLanguage==='de'?'de':'en');
 link.dataset.state=state;
 link.setAttribute('aria-label',label+' · '+status);
 $('pocket-roaming-label').textContent=label;
 $('pocket-roaming-state').textContent=status;
}
addEventListener('familiar-roaming',renderRoaming);
addEventListener('familiar-language',renderRoaming);
renderRoaming();

function name(id){return fleet?.Online.find(s=>s.Host.ID===id)?.Host.Name||fleet?.Offline?.find(p=>p.ID===id)?.Name||id?.slice(0,12)||'unassigned'}
function showReport(rep,op){$('activity').hidden=false;const box=$('progress');box.replaceChildren();for(const p of rep.Items||[]){const row=node('p',petName(p.ID)+' · '+tr(p.Phase)+' · '+name(p.Source)+' → '+name(p.Destination));if(p.Detail)row.append(node('small',p.Detail));if(p.Ready&&p.Source!==p.Destination)row.append(node('small','Destination activated. Previous host released ownership.'));if(!p.Ready&&p.Alternatives?.length)row.append(node('small','Available destinations: '+p.Alternatives.map(h=>h.Name).join(', ')));box.append(row)}box.append(node('strong',rep.SafeShutdown?'Safe to shut down':rep.Ready?(op==='prepare-to-leave'?'Ready to leave':'Completed'):'Awaiting completion'))}
let memoryLimit=12, ownerMemories=[];
function renderMemories(){
 $('memories').replaceChildren(...ownerMemories.slice(-memoryLimit).map(m=>node('p',m.Text+' · '+m.Visibility+(m.Repeated>1?' · ×'+m.Repeated:''))));
 $('moremem').hidden=memoryLimit>=ownerMemories.length;
}
$('moremem').onclick=()=>{memoryLimit+=24;renderMemories()};
function petName(id){for(const s of fleet?.Online||[])for(const f of s.Residents||[])if(f.ID===id)return f.Name;return id?.slice(0,8)||''}
function wire(id,fn){$(id).onclick=async()=>{const b=$(id);b.disabled=true;$('notice').textContent='';try{await fn()}catch(e){$('notice').textContent=tr(e.message)}finally{b.disabled=false}}}
const cardsByID=new Map();
function updatePortrait(img,f,state='standing'){
 const src=spriteURL(f.Palette,f.Appearance,f.Species,f.Collar,state);
 if(img.getAttribute('src')!==src)img.src=src;
}
function cardFor(f){
 if(cardsByID.has(f.ID))return cardsByID.get(f.ID);
 const tile=node('article',undefined,f.Guest?'card visiting-card':'card');
 const face=node('img',undefined,'face portrait');face.width=64;face.height=64;face.alt='';
 const label=node('label',undefined,'card-name'),sel=node('input'),title=node('span');
 sel.type='checkbox';sel.hidden=!!f.Guest;sel.onchange=()=>sel.checked?selections.add(f.ID):selections.delete(f.ID);
 label.append(sel,title);
 const where=node('small',undefined,'where'),detail=node('button','Interact','card-interact');
 detail.onclick=()=>{const href=location.origin+(f.Guest?'/habitat.html?guest='+encodeURIComponent(f.Guest.Trip):'/?id='+encodeURIComponent(f.ID))+'#key='+encodeURIComponent(key);if(/Android/i.test(navigator.userAgent))location.assign(href);else window.open(href,'familiar_'+f.ID)};
 const wrap=node('label','Travel destination','card-destination'),dest=node('select');
 dest.onchange=()=>chosen.set(f.ID,dest.value);
 wrap.append(dest);tile.append(face,label,where,detail);if(!f.Guest)tile.append(wrap);
 const card={tile,face,title,sel,where,dest};
 cardsByID.set(f.ID,card);
 return card;
}
function renderCards(){
 const cards=$('cards'),seen=new Set(),ordered=[];
 const destinations=[['','Physical collar'],...fleet.Online.map(v=>[v.Host.ID,v.Host.Name+(v.Draining?' · '+tr('paused'):v.Available<1?' · '+tr('Check capacity'):'')]),...(fleet.Offline||[]).map(v=>[v.ID,v.Name+' · '+tr('Unreachable'),true])];
 for(const s of fleet.Online)for(const f of s.Residents||[]){
  seen.add(f.ID);
  const card=cardFor(f);
  const travelling=s.Transfers?.some(t=>t.Familiar===f.ID&&!['active','complete','completed'].includes(t.Phase));
  updatePortrait(card.face,f,travelling?'migrating':f.Activity);
  card.title.textContent=f.Name;
  card.sel.checked=selections.has(f.ID);
  card.where.textContent=[s.Host.ID===local.Host.ID?tr('Lives here'):tr('Remote on')+' '+s.Host.Name,travelling?tr('Travelling'):tr(f.Activity),f.Scene?.Inside?tr('Inside house'):''].filter(Boolean).join(' · ');
  chooseOptions(card.dest,destinations);
  card.dest.value=chosen.get(f.ID)||'';
  if(card.dest.selectedIndex<0)card.dest.selectedIndex=0;
  ordered.push(card.tile);
 }
 for(const f of local.Guests||[]){
  if(!f.Guest||f.Guest.LeaseAt<=Date.now())continue;
  const card=cardFor(f);seen.add(f.ID);updatePortrait(card.face,f,f.Activity);
  card.title.textContent=f.Name;
  card.where.textContent=[tr('Visiting'),f.Guest.Origin,tr(f.Activity)].filter(Boolean).join(' · ');
  ordered.push(card.tile);
 }
 for(const [id,card] of cardsByID)if(!seen.has(id)){card.tile.remove();cardsByID.delete(id);}
 $('no-residents').hidden=!!ordered.length;
 for(const [i,tile] of ordered.entries())if(cards.children[i]!==tile)cards.insertBefore(tile,cards.children[i]||null);
}
async function saveGraphics(){
 const quality=$('graphics-quality'),motion=$('graphics-motion'),output=$('appearance-feedback');
 quality.disabled=motion.disabled=true;
 try{await call('graphics',{Value:quality.value,Text:'motion',Reserve:motion.checked});await refresh();output.textContent=tr('Graphics preferences saved.');}
 catch(e){quality.value=graphicsMode;motion.checked=graphicsReduced;output.textContent=tr(e.message);}
 finally{quality.disabled=motion.disabled=false;}
}
let scaleTimer=0,scaleBusy=0;
function showScale(percent){$('desktop-scale').value=percent;$('desktop-scale-value').textContent=percent+'%';}
$('desktop-scale').oninput=()=>{
 const wanted=+$('desktop-scale').value;showScale(wanted);clearTimeout(scaleTimer);scaleBusy++;
 const ticket=scaleBusy;
 scaleTimer=setTimeout(async()=>{
  const output=$('appearance-feedback');
  try{await call('desktop-scale',{X:wanted});if(local)local.Scale=wanted;output.textContent=tr('Desktop size saved.');}
  catch(e){showScale(local?.Scale||100);output.textContent=tr(e.message);}
  finally{if(ticket===scaleBusy)scaleBusy=0;}
 },200);
};
$('graphics-quality').onchange=saveGraphics;
$('graphics-motion').onchange=saveGraphics;
async function refresh(){await localeReady;[local,fleet]=await Promise.all([call('status'),call('fleet')]);if(local.Theme&&loadTheme()!==local.Theme){localStorage.setItem(themeKey,local.Theme);applyTheme();}applyGraphics(local.Graphics,local.ReducedMotion);$('graphics-quality').value=graphicsMode;$('graphics-motion').checked=graphicsReduced;if(!scaleBusy)showScale(local.Scale||100);if(!$('interface-language').dataset.edited)$('interface-language').value=local.Language||'en';if((local.Language||'en')!==uiLanguage)await initLocale(local.Language);$('host').textContent=local.Host.Name+' · '+local.Current+' '+tr(local.Current===1?'local resident':'local residents')+' · '+(local.Draining?tr('Arrivals paused'):local.Available+' '+tr('slots available'));renderCards();const devices=$('devices');devices.replaceChildren();
 for(const s of fleet.Online){const hw=s.Hardware;devices.append(node('div',s.Host.Name+' · '+s.Host.Role+' · '+s.Current+'/'+s.Capacity+' residents · '+s.Available+' free · '+hw.Arch+' · '+hw.FreeRAMMiB+' MiB available · tier '+s.Performance.Tier+(hw.BatteryPercent>=0?' · '+hw.BatteryPercent+'% battery':''),'device'))}
 for(const v of fleet.Offline||[])devices.append(node('div',v.Name+' · '+tr('offline'),'device'));
 $('individual').hidden=!focus;$('overview').hidden=!!focus;if($('worldview')?.open)window.workspace?.().catch(()=>{});
 if(focus){const f=await call('get',{ID:focus});await renderFamiliarHome(f);$('petname').textContent=f.Name;window.loadCustom?.(f);(typeof loadMind==='function'?loadMind(f):null);if(!$('personality').dataset.edited){$('personality').value=f.Personality;updatePersonalityPreset();}$('petinfo').textContent=f.Appearance+' · '+tr(f.Personality)+' · '+tr(f.Emotion)+' · '+tr('home on')+' '+name(f.Home)+(local.HostRevocations?.some(r=>r.ID===f.Home)?' · '+tr('Retired home. Select and set a trusted replacement.'):'');const home=fleet.Online.find(s=>s.Residents?.some(x=>x.ID===focus));for(const id of ['destination','inference','other'])$(id).replaceChildren();option($('inference'),'',tr('Local only'));for(const s of fleet.Online){option($('destination'),s.Host.ID,s.Host.Name);if(s.Host.ID!==home?.Host.ID)option($('inference'),s.Host.ID,s.Host.Name)}if(fleet.Online.some(s=>s.Host.ID===f.Home))$('destination').value=f.Home;$('inference').value=f.RemoteInference;$('sharing').value=f.Sharing;for(const x of home?.Residents||[])if(x.ID!==focus)option($('other'),x.ID,x.Name);for(const x of home?.Guests||[])if(x.Guest?.LeaseAt>Date.now())option($('other'),x.ID,x.Name+' · '+tr('visiting'));ownerMemories=f.Memories||[];renderMemories();if(window.updateLiving)await window.updateLiving(f,home)}
}
function selected(){const ids=[...selections];if(!ids.length)throw Error('Select a familiar first.');return ids}
wire('refresh',refresh);wire('new',async()=>{const n=prompt(tr('Familiar name'));if(n){await call('create',{Name:n,Value:$('newspecies').value});await refresh()}});

function updatePersonalityPreset(){
 const value=$('personality').value,preset=$('personality-preset');
 preset.value=[...preset.options].some(o=>o.value===value)?value:'';
}
$('personality').oninput=()=>{$('personality').dataset.edited='yes';updatePersonalityPreset();};
$('personality-preset').onchange=()=>{
 if($('personality-preset').value)$('personality').value=$('personality-preset').value;
 else $('personality').focus();
 $('personality').dataset.edited='yes';
};
wire('persona',async()=>{
 await call('persona',{ID:focus,Text:$('personality').value});
 delete $('personality').dataset.edited;
 await refresh();$('notice').textContent=tr('Personality saved.');
});
wire('remember',async()=>{await call('remember',{ID:focus,Text:$('discovery').value,Value:$('visibility').value});$('discovery').value='';await refresh()});
wire('summarise',async()=>{await call('summarise',{ID:focus});await refresh()});
async function workflow(op,payload){
 const ids=new Set(payload.Jobs?.map(j=>j.ID)||[payload.ID]), before=new Set(), trail=new Map();
 const key=e=>[e.At,e.Familiar,e.Source,e.Destination,e.Stage].join('/');
 const selected=e=>ids.has(e.Familiar)||op==='evacuate';
 for(const host of (await call('fleet')).Online)for(const e of host.Stages||[])before.add(key(e));
 $('trail').replaceChildren();$('activity').hidden=false;$('progress').textContent=tr('Checking hosts and ownership…');
 let active=true,pending=false;
 const collect=async()=>{
   const f=await call('fleet');
   for(const host of f.Online)for(const e of host.Stages||[])if(selected(e)&&!before.has(key(e)))trail.set(key(e),e);
   const order=['Connecting','Authenticating','Checking destination','Preparing familiar','Transferring state','Validating state','Transferring ownership','Activating destination','Completed','Source retained','Recovery required'];
   const sorted=[...trail.values()].sort((a,b)=>a.Familiar.localeCompare(b.Familiar)||order.indexOf(a.Stage)-order.indexOf(b.Stage)||a.At-b.At);
   $('trail').replaceChildren(...sorted.map(e=>node('li',petName(e.Familiar)+' · '+tr(e.Stage))));
   if(active){const tx=f.Online.flatMap(h=>(h.Transfers||[]).filter(t=>selected(t)).map(t=>petName(t.Familiar)+' · '+t.Phase));if(tx.length)$('progress').textContent=tx.join(' / ')}
 };
 const timer=setInterval(async()=>{if(pending)return;pending=true;try{await collect()}catch{}finally{pending=false}},750);
 try{const r=await call(op,payload);active=false;await collect();showReport(r,op);await refresh()}
 finally{active=false;clearInterval(timer)}
}
wire('home',async()=>{await workflow('return-home',{Jobs:selected().map(ID=>({ID}))})});
wire('leave',()=>workflow('prepare-to-leave',{Jobs:selected().map(ID=>({ID,Destination:chosen.get(ID)||''}))}));
wire('ihome',()=>workflow('return-home',{ID:focus}));wire('move',()=>workflow('migrate',{ID:focus,Target:$('destination').value}));wire('back',()=>{focus=null;history.replaceState(null,'','/');return refresh()});
let homeFamiliar;
async function renderFamiliarHome(f){
 homeFamiliar=f;
 const residence=fleet.Online.find(s=>s.Residents?.some(r=>r.ID===f.ID));
 const online=fleet.Online.some(s=>s.Host.ID===f.Home);
 $('permanent-home').textContent=name(f.Home)+' · '+tr(online?'Online':'Offline or unavailable');
 $('current-home-host').textContent=residence?.Host.Name||tr('Unavailable');
 const hub=await call('global-status');
 if(residence&&hub.EnrolledHomes)$('current-home-host').textContent+=' · '+tr(hub.EnrolledHomes.includes(residence.Host.ID)?'Enrolled':'Not enrolled');
 $('home-eligibility').textContent=tr(!hub.Household?'Enroll this host in the Travel Hub.':!hub.EnrolledHomes?'Check Travel Hub enrollment to confirm the permanent home.':hub.EnrolledHomes.includes(f.Home)?'Permanent home is enrolled.':'Enroll the permanent home, reassign it here, or choose a temporary home for a visit.');
 const hosts=[...fleet.Online].sort((a,b)=>Number(b.Host.ID===residence?.Host.ID)-Number(a.Host.ID===residence?.Host.ID));
 chooseOptions($('home-target'),hosts.map(s=>[s.Host.ID,s.Host.Name+(s.Host.ID===residence?.Host.ID?' · '+tr('current host'):''),
   s.Draining||!!s.AdmissionIssue||(s.Host.ID!==residence?.Host.ID&&!s.Reserved?.includes(f.ID)&&s.Available<1)]));
 if(!$('home-target').selectedOptions[0]||$('home-target').selectedOptions[0].disabled)
   $('home-target').value=Array.from($('home-target').options).find(o=>!o.disabled)?.value||'';
}
wire('check-home-enrollment',async()=>{await call('global-directory');if(homeFamiliar)await renderFamiliarHome(homeFamiliar)});
wire('sethome',async()=>{
 const target=$('home-target').value;if(!target||$('home-target').selectedOptions[0]?.disabled)throw Error('Choose an available home host.');
 if(!confirm(tr('Change permanent home to')+' '+name(target)+'?'))return;
 const result=$('home-feedback');result.textContent='';
 try{await call('set-home',{ID:focus,Target:target,Reserve:true});result.textContent=tr('Permanent home saved.');}
 catch(e){result.textContent=tr(e.message);}
 finally{await refresh();}
});wire('meet',async()=>{const result=await call('interact',{ID:focus,Other:$('other').value,Value:$('interaction').value});if(result)$('notice').textContent=tr(result);await refresh()});
wire('talk',async()=>{const a=await call('chat',{ID:focus,Text:$('message').value});$('speech').textContent=a.Text+' ('+a.Mode+' on '+name(a.Provider)+')'});
wire('sharepolicy',async()=>{await call('sharing',{ID:focus,Value:$('sharing').value,Hosts:[$('other').value].filter(Boolean)});await refresh()});
wire('privacy',async()=>{await call('inference-privacy',{ID:focus,Target:$('inference').value});await refresh()});
wire('evac',()=>workflow('evacuate',{Value:$('policy').value,Jobs:[...selections].map(ID=>({ID,Destination:chosen.get(ID)||''}))}));wire('resume',async()=>{await call('resume');$('notice').textContent=tr('Admissions resumed.');await refresh()});
wire('invite',async()=>{$('paircode').value=JSON.stringify(await call('invite'));$('paircode').select()});wire('join',async()=>{await call('join',{Invitation:JSON.parse($('paircode').value),Target:$('pairaddress').value.trim()});$('paircode').value='';await refresh()});
let savedConfig;
wire('loadcfg',async()=>{
 if(savedConfig&&$('settings').value!==savedConfig&&!confirm(tr('Reload saved settings and discard the current draft?')))return;
 savedConfig=JSON.stringify(await call('config'),null,2);
 $('settings').value=savedConfig;$('savecfg').disabled=$('backupcfg').disabled=false;
});
wire('backupcfg',()=>{
 if(!savedConfig)return;
 const url=URL.createObjectURL(new Blob([savedConfig],{type:'application/json'}));
 const link=node('a');link.href=url;link.download='digital-familiar-private-settings.json';link.click();
 setTimeout(()=>URL.revokeObjectURL(url),500);
});
wire('savecfg',async()=>{
 if(!savedConfig)throw Error('Load the current settings first.');
 const Settings=JSON.parse($('settings').value);
 if(JSON.stringify(await call('config'),null,2)!==savedConfig)throw Error('Saved settings changed on this host. Copy your draft, then reload before saving.');
 await call('configure',{Settings});
 savedConfig=JSON.stringify(await call('config'),null,2);$('settings').value=savedConfig;
 await refresh();$('notice').textContent=tr('Settings saved.');
});
if(location.hash==="#network")$("network").open=true;
refresh().catch(e=>$('notice').textContent=tr(e.message));

setInterval(()=>{
 if(!focus&&!document.hidden&&!document.activeElement?.matches('input, select, textarea, button')&&!$('deletedialog')?.open)refresh().catch(()=>{});
},5000);

if(new URLSearchParams(location.search).has('home'))$('familiar-home').open=true;
