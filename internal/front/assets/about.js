'use strict';
let releaseStatus;
const updateFields={Check:'autocheck',Download:'autodownload',Prereleases:'prereleases',Notify:'updatenotify'};
let updateSeen='', checkingStatus=false,updateEdited=false;
for(const id of Object.values(updateFields))$(id).onchange=()=>{updateEdited=true;};
async function about(){
 const b=await call('about');
 $('buildinfo').textContent=b.Name+' '+b.Version+' · '+b.Status+' · '+b.OS+'/'+b.Architecture+' · '+b.Go+(b.Revision?' · '+b.Revision.slice(0,12):'');
 $('copyright').textContent=b.Copyright;
 $('installupdate').textContent=b.OS==='android'?'Open Android installer':'Install verified update…';
}
async function updates(fill=false){
 if(checkingStatus)return;checkingStatus=true;
 try{
  const s=await call('update-status');releaseStatus=s;
  if(fill&&!updateEdited)for(const [key,id] of Object.entries(updateFields))$(id).checked=!!s.Preferences[key];
  const latest=s.Latest, stage=s.Stage||'idle';
  const busy=['checking','downloading','installing'].includes(stage);
  $('checkupdates').disabled=busy;$('downloadupdate').hidden=!latest||busy||stage==='staged';
  $('installupdate').hidden=stage!=='staged';$('skipupdate').hidden=!latest||busy;
  $('recoverupdate').hidden=!s.Locked||busy;
  $('updateprogress').textContent=[({idle:'',current:'You are on the latest compatible version.',checking:'Checking for a compatible update…',downloading:'Downloading and checking the package…',available:'Update available.',staged:'Package verified and ready to install.',installing:'The host is preparing to restart.'})[stage],s.Message,s.Result].filter(Boolean).join('\n');
  $('updatenotes').textContent=latest?.Notes||'';
  $('updatepackage').textContent=latest?latest.Version+' · '+latest.Package+' · '+(latest.Size/1048576).toFixed(1)+' MiB':'';
  if(latest&&s.Preferences.Notify&&updateSeen!==latest.Version){
   updateSeen=latest.Version;$('updateavailable').textContent='Update '+latest.Version+' available';
   $('updateavailable').hidden=false;
  }else if(!latest||!s.Preferences.Notify)$('updateavailable').hidden=true;
 }finally{checkingStatus=false}
}
async function preferences(skipped=releaseStatus?.Preferences?.Skipped||''){
 const p={Skipped:skipped};
 for(const [k,id] of Object.entries(updateFields))p[k]=$(id).checked;
 await call('update-preferences',{Text:JSON.stringify(p)});updateEdited=false;
 await updates(true);
}
wire('checkupdates',async()=>{await call('update-check');await updates()});
wire('downloadupdate',async()=>{await call('update-download');await updates()});
wire('prefsupdate',()=>preferences());
wire('skipupdate',async()=>{await preferences(releaseStatus?.Latest?.Version);await call('update-check')});
wire('recoverupdate',async()=>{
 if(!confirm(tr('Release the update lock after verifying that only this host owns its residents?')))return;
 try{await call('update-finish',{Value:'verified'})}catch{await call('update-finish',{Value:'cancel'})}
 await updates(true);
});
wire('installupdate',async()=>{
 if(!confirm(tr('Install the verified update? The host will pause transfers, save its residents and restart.')))return;
 if(/Android/i.test(navigator.userAgent)){location.assign('/local-install');return}
 await call('update-install',{Value:'install'});
 $('updateprogress').textContent=tr('Waiting for the host to restart…');
 setTimeout(()=>location.reload(),7500);
});
$('about').ontoggle=()=>{if($('about').open){about().catch(e=>$('notice').textContent=e.message);updates(true).catch(()=>{})}};
$('updateavailable').onclick=()=>{$('about').open=true;$('about').scrollIntoView()};
if(new URLSearchParams(location.search).has('about')){$('about').open=true}
setInterval(()=>{if(!document.hidden)updates().catch(()=>{})},3000);
