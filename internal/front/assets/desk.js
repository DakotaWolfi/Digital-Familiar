'use strict';
const $=id=>document.getElementById(id);
const fragment=new URLSearchParams(location.hash.slice(1));
if(fragment.has('key')){sessionStorage.setItem('owner-key',fragment.get('key'));history.replaceState(null,'',location.pathname+location.search)}
const key=sessionStorage.getItem('owner-key')||'';
let fleet,local,focus=new URLSearchParams(location.search).get('id'),chosen=new Map(),selections=new Set();
function node(tag,text,cl){const el=document.createElement(tag);if(text!==undefined)el.textContent=tr(text);if(cl)el.className=cl;return el}
function option(sel,val,label){const o=node('option',label);o.value=val;sel.append(o)}
async function call(Action,more={}){const r=await fetch('/local',{method:'POST',headers:{Authorization:'Bearer '+key,'Content-Type':'application/json'},body:JSON.stringify({Action,...more})});if(!r.headers.get('content-type')?.includes('json'))throw Error('Open the dashboard from the local application.');const v=await r.json();if(v.Error)throw Error(v.Error);return v.Data}
function name(id){return fleet?.Online.find(s=>s.Host.ID===id)?.Host.Name||id?.slice(0,12)||'unassigned'}
function showReport(rep,op){$('activity').hidden=false;const box=$('progress');box.replaceChildren();for(const p of rep.Items||[]){const row=node('p',petName(p.ID)+' · '+tr(p.Phase)+' · '+name(p.Source)+' → '+name(p.Destination));if(p.Detail)row.append(node('small',p.Detail));if(p.Ready&&p.Source!==p.Destination)row.append(node('small','Destination activated. Previous host released ownership.'));if(!p.Ready&&p.Alternatives?.length)row.append(node('small','Available destinations: '+p.Alternatives.map(h=>h.Name).join(', ')));box.append(row)}box.append(node('strong',rep.SafeShutdown?'Safe to shut down':rep.Ready?(op==='prepare-to-leave'?'Ready to leave':'Completed'):'Awaiting completion'))}
let memoryLimit=12, ownerMemories=[];
function renderMemories(){
 $('memories').replaceChildren(...ownerMemories.slice(-memoryLimit).map(m=>node('p',m.Text+' · '+m.Visibility)));
 $('moremem').hidden=memoryLimit>=ownerMemories.length;
}
$('moremem').onclick=()=>{memoryLimit+=24;renderMemories()};
function petName(id){for(const s of fleet?.Online||[])for(const f of s.Residents||[])if(f.ID===id)return f.Name;return id?.slice(0,8)||''}
function wire(id,fn){$(id).onclick=async()=>{const b=$(id);b.disabled=true;$('notice').textContent='';try{await fn()}catch(e){$('notice').textContent=tr(e.message)}finally{b.disabled=false}}}
async function refresh(){[local,fleet]=await Promise.all([call('status'),call('fleet')]);if(local.Language&&local.Language!==uiLanguage){localStorage.setItem('familiar-language',local.Language);location.reload();return}$('host').textContent=local.Host.Name+' · '+local.Current+' local resident'+(local.Current===1?'':'s')+' · '+(local.Draining?'arrivals paused':local.Available+' slots available');const cards=$('cards');cards.replaceChildren();const devices=$('devices');devices.replaceChildren();
 for(const s of fleet.Online){const hw=s.Hardware;devices.append(node('div',s.Host.Name+' · '+s.Host.Role+' · '+s.Current+'/'+s.Capacity+' residents · '+s.Available+' free · '+hw.Arch+' · '+hw.FreeRAMMiB+' MiB available · tier '+s.Performance.Tier+(hw.BatteryPercent>=0?' · '+hw.BatteryPercent+'% battery':''),'device'));
 for(const f of s.Residents||[]){const tile=node('div',undefined,'card');const face=node('span');face.className='face portrait';face.style.backgroundImage='url('+spriteURL(f.Palette,f.Appearance,f.Species,f.Collar)+')';tile.append(face);const label=node('label');const sel=node('input');sel.type='checkbox';sel.checked=selections.has(f.ID);sel.onchange=()=>sel.checked?selections.add(f.ID):selections.delete(f.ID);label.append(sel,document.createTextNode(' '+f.Name));tile.append(label,node('span',(s.Host.ID===local.Host.ID?'Lives here':'Remote on '+s.Host.Name)+' · '+tr(f.Activity)+(f.Scene?.Inside?' · '+tr('Inside house'):''),'where'));
 const detail=node('button','Interact');detail.onclick=()=>{const href=location.origin+'/?id='+encodeURIComponent(f.ID)+'#key='+encodeURIComponent(key);if(/Android/i.test(navigator.userAgent))location.assign(href);else window.open(href,'familiar_'+f.ID)};tile.append(detail);
 const wrap=node('label','Travel destination');const dest=node('select');option(dest,'','Physical collar');for(const v of fleet.Online)option(dest,v.Host.ID,v.Host.Name+(v.Draining?' · paused':v.Available<1?' · check capacity':''));for(const v of fleet.Offline||[]){option(dest,v.ID,v.Name+' · unreachable');dest.lastChild.disabled=true;}dest.value=chosen.get(f.ID)||'';dest.onchange=()=>chosen.set(f.ID,dest.value);wrap.append(dest);tile.append(wrap);cards.append(tile)
 }}for(const v of fleet.Offline||[])devices.append(node('div',v.Name+' · offline','device'));
 if(!cards.childElementCount)cards.append(node('p','No residents on the connected hosts.'));
 $('individual').hidden=!focus;$('overview').hidden=!!focus;if($('worldview')?.open)window.workspace?.().catch(()=>{});
 if(focus){const f=await call('get',{ID:focus});$('petname').textContent=f.Name;window.loadCustom?.(f);(typeof loadMind==='function'?loadMind(f):null);$('personality').value=f.Personality;$('petinfo').textContent=f.Appearance+' · '+f.Personality+' · '+f.Emotion+' · home on '+name(f.Home);const home=fleet.Online.find(s=>s.Residents?.some(x=>x.ID===focus));for(const id of ['destination','inference','other'])$(id).replaceChildren();option($('inference'),'','Local only');for(const s of fleet.Online){option($('destination'),s.Host.ID,s.Host.Name);if(s.Host.ID!==home?.Host.ID)option($('inference'),s.Host.ID,s.Host.Name)}$('destination').value=f.Home;$('inference').value=f.RemoteInference;$('sharing').value=f.Sharing;for(const x of home?.Residents||[])if(x.ID!==focus)option($('other'),x.ID,x.Name);ownerMemories=f.Memories||[];renderMemories();if(window.updateLiving)await window.updateLiving(f,home)}
}
function selected(){const ids=[...selections];if(!ids.length)throw Error('Select a familiar first.');return ids}
wire('refresh',refresh);wire('new',async()=>{const n=prompt(tr('Familiar name'));if(n){await call('create',{Name:n,Value:$('newspecies').value});await refresh()}});

wire('persona',async()=>{await call('persona',{ID:focus,Text:$('personality').value});await refresh()});
wire('remember',async()=>{await call('remember',{ID:focus,Text:$('discovery').value,Value:$('visibility').value});$('discovery').value='';await refresh()});
wire('summarise',async()=>{await call('summarise',{ID:focus});await refresh()});
async function workflow(op,payload){
 const ids=new Set(payload.Jobs?.map(j=>j.ID)||[payload.ID]), before=new Set(), trail=new Map();
 const key=e=>[e.At,e.Familiar,e.Source,e.Destination,e.Stage].join('/');
 const selected=e=>ids.has(e.Familiar)||op==='evacuate';
 for(const host of (await call('fleet')).Online)for(const e of host.Stages||[])before.add(key(e));
 $('trail').replaceChildren();$('activity').hidden=false;$('progress').textContent='Checking hosts and ownership…';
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
wire('sethome',async()=>{await call('set-home',{ID:focus,Target:$('destination').value,Reserve:true});await refresh()});wire('meet',async()=>{await call('interact',{ID:focus,Other:$('other').value,Value:$('interaction').value});await refresh()});
wire('talk',async()=>{const a=await call('chat',{ID:focus,Text:$('message').value});$('speech').textContent=a.Text+' ('+a.Mode+' on '+name(a.Provider)+')'});
wire('sharepolicy',async()=>{await call('sharing',{ID:focus,Value:$('sharing').value,Hosts:[$('other').value].filter(Boolean)});await refresh()});
wire('privacy',async()=>{await call('inference-privacy',{ID:focus,Target:$('inference').value});await refresh()});
wire('evac',()=>workflow('evacuate',{Value:$('policy').value,Jobs:[...selections].map(ID=>({ID,Destination:chosen.get(ID)||''}))}));wire('resume',async()=>{await call('resume');$('notice').textContent='Admissions resumed.';await refresh()});
wire('invite',async()=>{$('paircode').value=JSON.stringify(await call('invite'));$('paircode').select()});wire('join',async()=>{await call('join',{Invitation:JSON.parse($('paircode').value),Target:$('pairaddress').value.trim()});$('paircode').value='';await refresh()});
wire('loadcfg',async()=>{$('settings').value=JSON.stringify(await call('config'),null,2)});wire('savecfg',async()=>{await call('configure',{Settings:JSON.parse($('settings').value)});await refresh();$('notice').textContent='Settings saved.'});
if(location.hash==="#network")$("network").open=true;
refresh().catch(e=>$('notice').textContent=tr(e.message));

setInterval(()=>{
 if(!focus&&!document.hidden&&!document.activeElement?.matches('input, select, textarea, button')&&!$('deletedialog')?.open)refresh().catch(()=>{});
},5000);
