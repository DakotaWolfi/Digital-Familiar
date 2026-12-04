'use strict';

// Move the existing controls into named pages. The controls retain their IDs,
// handlers and query links so desktop, mobile and interior routes share state.
const homePages={
 familiars:['Familiars','overview','individual'],
 buildings:['Buildings','buildings'],
 world:['World','worldview'],
 travel:['Travel','travel-panel','global-hub','shutdown-panel'],
 devices:['Devices','hosts','host-directory','lan-panel','pair-panel'],
 settings:['Settings','application-lifecycle','general-settings','display-settings','desktop-habitat','simulation-settings','habitsettings','pixel-panel','providerpanel','integrations','advanced-settings'],
 diagnostics:['Diagnostics','diagnostic-overview','network','desktop-diagnostics','inference-diagnostics-panel','travel-diagnostics-panel','update-diagnostics','diagnostic-logs']
};
const homeSections={},homeLinks={};
const navigation=$('home-navigation');
const dashboard=$('home-content');
const currentPage=()=>{
 const args=new URLSearchParams(location.search),page=args.get('page');
 if(Object.hasOwn(homePages,page))return page;
 if(args.has('buildings'))return 'buildings';
 if(args.has('world')||args.has('object')||args.has('cleanup'))return 'world';
 if(args.has('habitat')||args.has('about'))return 'settings';
 if(location.hash==='#network')return 'diagnostics';
 return 'familiars';
};
for(const [page,[label,...panels]] of Object.entries(homePages)){
 const section=node('section',undefined,'home-section');
 const heading=node('h1',label,'page-title');heading.tabIndex=-1;
 heading.id='page-title-'+page;
 if(page==='familiars'){
  $('overview').querySelector('h1').id='familiars-title';section.setAttribute('aria-label',tr(label));
 }else if(page==='buildings')section.setAttribute('aria-labelledby','buildings-title');
 else{section.append(heading);section.setAttribute('aria-labelledby',heading.id);}
 for(const id of panels)section.append($(id));
 homeSections[page]=section;dashboard.append(section);
 const link=node('a',label);link.href='/?page='+page;
 link.dataset.page=page;navigation.append(link);homeLinks[page]=link;
}
$('general-settings').append($('about'));
$('display-settings').append($('ownerlabels').closest('label'));
$('integrations').append($('familiar-printer'));

function showHomePage(page, moveFocus=false){
 if(!Object.hasOwn(homePages,page))return;
 const interior=new URLSearchParams(location.search).has('house');
 dashboard.hidden=interior;
 for(const [id,section] of Object.entries(homeSections)){
  const active=!interior&&id===page;
  section.hidden=!active;
  if(active)homeLinks[id].setAttribute('aria-current','page');
  else homeLinks[id].removeAttribute('aria-current');
 }
 if(interior)return;
 if(page==='buildings')updateCommunity().catch(e=>$('community-error').textContent=tr(e.message));
 if(page==='diagnostics')refreshHomeDiagnostics();
 if(page==='travel'){loadLifecycle();if($('global-hub').open)refreshOpenHub();}
 if(page==='settings'){loadIntegrations();loadApplicationControls();}
 if(moveFocus){
  const title=homeSections[page].querySelector('h1,h2');
  if(title){title.tabIndex=-1;title.focus({preventScroll:true});}
  window.scrollTo(0,0);
 }
}
function openHomePage(page){
 const url=new URL(location.href);
 if(url.searchParams.has('house')){location.assign('/?page='+page);return;}
 const params=new URLSearchParams({page});
 if(focus)params.set('id',focus);
 history.pushState(null,'','/?'+params);
 showHomePage(page,true);
}
navigation.addEventListener('click',e=>{
 const link=e.target.closest('a[data-page]');
 if(!link||e.button!==0||e.ctrlKey||e.shiftKey||e.altKey||e.metaKey)return;
 e.preventDefault();openHomePage(link.dataset.page);
});
addEventListener('popstate',()=>{
 focus=new URLSearchParams(location.search).get('id');
 showHomePage(currentPage());
 refresh().catch(e=>$('notice').textContent=tr(e.message));
});
addEventListener('familiar-language',()=>{
 for(const [page,[label]] of Object.entries(homePages)){
  homeLinks[page].textContent=tr(label);
  const heading=$('page-title-'+page);if(heading)heading.textContent=tr(label);
 }
});
$('updateavailable').onclick=()=>{openHomePage('settings');$('general-settings').open=true;$('about').open=true;$('about').scrollIntoView();};
$('desktop-diag-link').onclick=()=>{openHomePage('settings');$('desktop-habitat').open=true;$('desktop-habitat').scrollIntoView();};
$('travel-diag-link').onclick=()=>{openHomePage('travel');$('global-hub').open=true;};
$('updates-diag-link').onclick=()=>{openHomePage('settings');$('general-settings').open=true;$('about').open=true;};
$('inference-diag-link').onclick=()=>{openHomePage('settings');$('providerpanel').open=true;};
for(const id of ['forget-device-link','settings-device-link'])$(id).onclick=()=>{openHomePage('devices');$('host-directory').open=true;};

async function loadIntegrations(force=false){
 try{
  const shown=await call('print-integration');
  if(force||!$('printer-experimental').dataset.edited)$('printer-experimental').checked=shown;
  $('familiar-printer').hidden=!shown;
  if(!shown)$('familiar-printer').open=false;
 }catch(e){$('integration-status').textContent=tr(e.message);}
}
$('printer-experimental').onchange=()=>{$('printer-experimental').dataset.edited='yes'};
wire('printer-opt-in',async()=>{
 await call('print-integration',{Value:'set',Reserve:$('printer-experimental').checked});
 delete $('printer-experimental').dataset.edited;
 await loadIntegrations(true);
 $('integration-status').textContent=tr('Integration visibility saved. Print permissions were kept.');
});

let lanState,lanRefresh;
async function loadLAN(){
 if(lanRefresh)return lanRefresh;
 lanRefresh=call('lan-pair');
 try{
  const state=lanState=await lanRefresh;
  const now=Date.now()/1000;
  $('lan-status').textContent=tr(state.VisibleUntil>now?'Pairing requests are open.':state.ScanUntil>now?'Scanning for available devices.':'Local pairing is closed.');
  chooseOptions($('lan-device'),(state.Devices||[]).map(d=>[d.Identity,d.Address+' · '+d.Identity]));
  $('lan-request').disabled=!(state.Devices||[]).length||!!state.Outgoing;
  $('lan-incoming').hidden=!state.Incoming;
  $('lan-outgoing').hidden=!state.Outgoing;
  if(state.Incoming){
   $('lan-target-code').textContent=tr('Verification code')+' · '+state.Incoming.Code+' · '+state.Incoming.Peer.slice(0,12);
   $('lan-approve').disabled=state.Incoming.Approved;
  }
  if(state.Outgoing)$('lan-source-code').textContent=tr('Verification code')+' · '+state.Outgoing.Code;
 }catch(e){$('lan-feedback').textContent=tr(e.message);}
 finally{lanRefresh=null;}
}
const lanPanel=$('lan-panel');
lanPanel.ontoggle=()=>{if(lanPanel.open)loadLAN();};
setInterval(()=>{if(lanPanel.open&&lanPanel.getClientRects().length&&!document.hidden)loadLAN();},3000);
for(const value of ['visible','scan','close','request','approve','reject','finish'])wire('lan-'+value,async()=>{
 const panel=value==='finish'?lanState?.Outgoing:lanState?.Incoming;
 const ID=value==='request'?$('lan-device').value:panel?.Peer||'';
 const Text=value==='finish'?$('lan-code').value.trim():value==='approve'?panel?.Code||'':'';
 try{
  await call('lan-pair',{Value:value,ID,Text});
  $('lan-feedback').textContent=tr(value==='finish'?'Devices paired.':value==='approve'?'Verification approved. Confirm on the joining device.':'');
  if(value==='finish'){$('lan-code').value='';await refresh();await loadHostDirectory();}
 }catch(e){$('lan-feedback').textContent=tr(e.message);}
 await loadLAN();
});

async function loadApplicationControls(){
 try{
  const state=await call('local-lifecycle');
  $('restart-frontend').disabled=!state.CanRestartFrontend;
  $('restart-application').disabled=$('stop-application').disabled=!state.CanStop||!!state.StorageFailure;
  $('recover-application').hidden=!state.StorageFailure||!state.CanStop;
  $('application-status').textContent=tr(state.StorageFailure||(!state.CanStop?'Use the service manager or supervising application to stop this runtime.':''));
 }catch(e){$('application-status').textContent=tr(e.message);}
}
$('application-lifecycle').ontoggle=()=>{if($('application-lifecycle').open)loadApplicationControls();};
for(const [id,Value] of [['restart-frontend','restart-frontend'],['restart-application','restart'],['stop-application','stop'],['recover-application','recover']]){
 wire(id,async()=>{
  if(!confirm(tr($(id).textContent)+'?'))return;
  try{
   await call('local-application',{Value,Text:'manage this local application'});
   $('application-status').textContent=tr(Value==='stop'?'Digital Familiar is stopping.':'Digital Familiar is restarting.');
   if(Value==='restart'||Value==='recover'){
    const reload=async()=>{
     try{await call('status');location.reload();}catch{setTimeout(reload,1200);}
    };
    setTimeout(reload,5500);
   }
  }catch(e){$('application-status').textContent=tr(e.message);}
 });
}

let shutdownState;
async function loadLifecycle(){
 try{
  shutdownState=await call('local-lifecycle');
  $('runtime-stop').hidden=!shutdownState.CanStop;
  $('shutdown-summary').textContent=tr('Default shutdown policy')+' · '+tr(shutdownState.Policy)+' · '+shutdownState.Residents+' '+tr('residents')+' · '+shutdownState.Visitors+' '+tr('visitors')+' · '+shutdownState.Pending+' '+tr('pending transfers');
  $('shutdown-supervisor').hidden=shutdownState.CanStop;
 }catch(e){$('shutdown-summary').textContent=tr(e.message);}
}
wire('runtime-stop',async()=>{
 await loadLifecycle();
 if(!shutdownState?.CanStop)return;
 if(!confirm($('shutdown-summary').textContent+'\n\n'+tr('Stop using the selected shutdown policy?')))return;
 const report=await call('local-stop',{Value:$('policy').value,Text:'stop this runtime',Jobs:[...selections].map(ID=>({ID,Destination:chosen.get(ID)||''}))});
 showReport(report,'evacuate');
 if(report.SafeShutdown){
  $('runtime-stop').hidden=true;
  $('shutdown-summary').textContent=tr('The runtime has saved its state and is stopping.');
 }else $('shutdown-summary').textContent=tr('Shutdown blocked. Review the transfer report or reopen arrivals.');
});

let diagnosticData;
async function refreshHomeDiagnostics(){
 const results=await Promise.allSettled(['status','local-desktop-renderer','global-status','update-status'].map(action=>call(action)));
 const [status,desktop,travel,updates]=results.map(r=>r.status==='fulfilled'?r.value:null);
 const lines=(...rows)=>rows.join('\n');
 if(status)$('overview-diagnostics').textContent=lines(tr('Runtime running')+' · '+status.Version,
  tr('Operating system')+' · '+status.Hardware.OS+'/'+status.Hardware.Arch,
  tr('Occupied slots')+' · '+status.Current+'/'+status.Capacity,tr(status.Draining?'Arrivals paused':'Receive familiars'));
 else $('overview-diagnostics').textContent=tr('The local Familiar runtime could not be reached. Start the application or reopen its dashboard.');
 $('renderer-diagnostics').textContent=desktop&&!desktop.Stale?lines(
  tr('Mode')+' · '+tr(desktop.Mode),tr('Expected windows')+' · '+desktop.Expected,tr('Actual windows')+' · '+desktop.Actual,
  tr('Hidden by settings')+' · '+desktop.Hidden,tr('Inside house')+' · '+desktop.Indoors,tr('No eligible display')+' · '+desktop.NoDisplay,
  tr('Window faults')+' · '+desktop.WindowFaults,tr('Display work areas')+' · '+(desktop.Displays||[]).map(r=>r.join(' / ')).join(' | ')
 ):tr('No recent Windows desktop report. Open the Windows companion interface first.');
 $('travel-status-diagnostics').textContent=lines(tr(travel?.Household?'Enrolled':'Not enrolled'),tr('Active journeys')+' · '+(travel?.Trips?.length||travel?.Journals?.length||0));
 $('updater-diagnostics').textContent=lines(tr('Stage')+' · '+tr(updates?.Stage||'Unknown'),tr(updates?.Locked?'Upgrade recovery required':'No upgrade lock'));
 $('diagnostic-log').textContent=updates?.Result||tr('No recorded update result.');
 diagnosticData={
  runtime:status?{version:status.Version,os:status.Hardware.OS,architecture:status.Hardware.Arch,current:status.Current,capacity:status.Capacity,arrivalsPaused:status.Draining}:null,
  desktop:desktop&&!desktop.Stale?{expected:desktop.Expected,actual:desktop.Actual,hidden:desktop.Hidden,indoors:desktop.Indoors,noDisplay:desktop.NoDisplay,faults:desktop.WindowFaults,displayCount:desktop.Displays?.length||0}:null,
  travel:{enrolled:!!travel?.Household},update:{locked:!!updates?.Locked,stage:updates?.Stage||''}
 };
}
wire('refresh-home-diagnostics',refreshHomeDiagnostics);
wire('export-home-diagnostics',async()=>{
 if(!diagnosticData)await refreshHomeDiagnostics();
 const report=JSON.stringify(diagnosticData,null,2);$('diagnostic-export').value=report;$('diagnostic-export').hidden=false;
 try{await navigator.clipboard.writeText(report);}catch{$('diagnostic-export').select();}
});

const initialArgs=new URLSearchParams(location.search);
if(initialArgs.has('about')){$('general-settings').open=true;$('about').open=true;}
if(initialArgs.has('shutdown'))$('shutdown-panel').open=true;
if(initialArgs.has('cleanup')||initialArgs.has('world')||initialArgs.has('object'))$('worldview').open=true;
showHomePage(currentPage());
