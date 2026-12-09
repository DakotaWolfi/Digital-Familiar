'use strict';

let pendingObject=new URLSearchParams(location.search).get("object");
let worldData,worldRevision=0,pendingWorldActions=0,inspectedConstruction="";
const buildNames={'community workshop':'Community workshop','community warehouse':'Community warehouse',playground:'Playground','community cafe':'Community café','community gallery':'Community gallery',pillow:'Pillow','nap cushion':'Nap cushion',nest:'Nest',blanket:'Blanket',corner:'Sleeping corner',mosaic:'Pixel mosaic',den:'Personal den',bed:'Sleeping bed',chest:'Storage chest',workbench:'Electronics workbench',ornament:'Garden ornament',shelter:'Shared shelter',led:'LED decoration',radio:'Toy radio',circuit:'Circuit board',robot:'Robot toy',sign:'Illuminated sign'};
function pos() {return {X:Number($('worldx').value),Y:Number($('worldy').value)}}
function chooseOptions(sel,rows){
 if(sel.options.length===rows.length&&rows.every(([id,label,disabled],i)=>sel.options[i].value===id&&sel.options[i].textContent===tr(label)&&sel.options[i].disabled===!!disabled))return;
 const selected=new Set([...sel.selectedOptions].map(o=>o.value));
 const options=rows.map(([id,label,disabled])=>{
  const o=node('option',label);
  o.value=id;o.disabled=!!disabled;return o;
 });
 sel.replaceChildren(...options);
 if(sel.multiple){for(const o of options)o.selected=selected.has(o.value);}
 else{const saved=options.find(o=>selected.has(o.value));if(saved)saved.selected=true;}
}
function renderHelpers(field,choices,invited,project){
 const same=field.dataset.project===project;
 const picks=new Set(same?selectedHelpers(field):[]);
 field.dataset.project=project;
 const key=JSON.stringify([project,choices,invited]);
 if(field.dataset.rendered===key)return;
 field.dataset.rendered=key;
 const rows=(choices||[]).map(f=>{
  const line=node('label',undefined,'helper-choice'),box=node('input'),pic=node('img'),text=node('span');
  const reason=invited?.includes(f.ID)?'Already invited':f.Unavailable;
  pic.width=32;pic.height=32;pic.alt='';updatePortrait(pic,f);
  box.type='checkbox';box.value=f.ID;box.disabled=!!reason;box.checked=picks.has(f.ID)&&!box.disabled;
  text.textContent=f.Name;if(reason)text.append(node('small',reason));
  line.append(box,pic,text);return line;
 });
 field.replaceChildren(field.querySelector('legend'),...(rows.length?rows:[node('p','No eligible local helpers for this project.')]));
}
function selectedHelpers(field){
 return [...field.querySelectorAll('input:checked:not(:disabled)')].map(input=>input.value);
}
const storagePoolLabels={materials:'Building materials',electronics:'Electronics',food:'Food',artwork:'Artwork and fragments',treasures:'Treasures',toys:'Toys',general:'Flexible storage'};
function storageSlotUsage(used,capacity,reserved=0,over=Math.max(0,used+reserved-capacity)){
 return used+' / '+capacity+(reserved?' · '+tr('Reserved slots')+' '+reserved:'')+(over?' · '+tr('Slots over capacity')+' '+over:'');
}
function storagePoolRows(pools){
 return Object.entries(storagePoolLabels).flatMap(([kind,label])=>{
  const pool=pools?.[kind];
  if(!pool)return [];
  const space=storageSlotUsage(pool.Used,pool.Capacity,0,pool.OverCapacity)+' · '+tr('Available slots')+' '+pool.Available;
  const details=pool.Overflow?' · '+tr('Assigned to flexible storage')+' '+pool.Overflow:'';
  return [[label,space+details]];
 });
}
function renderWorldAccounting(a){
 if(!a)return;
 const rows=[['Loose slots',a.Loose+' / '+a.LooseLimit],['Visible loose objects',a.Visible],['World objects',a.Total],['Stored or installed',a.Stored],
  ['Building storage',storageSlotUsage(a.StoredSlots-a.DepotStored,a.StoredLimit-a.DepotLimit,a.BuildingStorageReserved)],
  ['Legacy depot storage',storageSlotUsage(a.DepotStored,a.DepotLimit)],
  ['Combined storage total',a.StoredSlots+' / '+a.StoredLimit],['Installed furniture',a.Furniture],['Buried',a.Buried+' / '+a.BuriedLimit],['Structures',a.Structures+' / '+a.StructureLimit],['Carried',a.Carried],['Reserved',a.Reserved],['Staged for projects',a.Staged],['Project supply slots',a.ProjectSupplySlots],['Hidden',a.Hidden],['Owned',a.Owned],['Unowned',a.Unowned],['Portable inventory',a.PersonalInventory],['Visitor cargo',a.VisitorCargo],['Pending custody transfers',a.Escrow],['Orphaned references',a.Orphaned]];
 for(const [kind,max] of Object.entries(a.CategoryLimits||{}))rows.push([tr('Loose slots')+' · '+tr(kind),(a.LooseByCategory?.[kind]||0)+' / '+max]);
 for(const [section,counts] of [['By location',a.ByLocation],['By type',a.ByKind],['By owner',a.ByOwner]]){
  const value=Object.entries(counts||{}).sort(([a],[b])=>a.localeCompare(b)).map(([key,n])=>(section==='By owner'?petName(key):tr(key))+' '+n).join(' · ');
  if(value)rows.push([section,value]);
 }
 for(const [kind,reserve] of Object.entries(a.Reserves||{}))rows.push([tr('Stock reserve')+' · '+tr(kind),reserve.Stock+' / '+reserve.Target]);
 if(a.OrphanIDs?.length)rows.push(['Orphaned objects',a.OrphanIDs.join(', ')]);
 $('world-counts').replaceChildren(...rows.flatMap(([label,value])=>[node('dt',label),node('dd',String(value))]));
 $('world-building-pools').replaceChildren(...storagePoolRows(a.BuildingStorageCategories).flatMap(([label,value])=>[node('dt',label),node('dd',value)]));
 $('world-depot-pools').replaceChildren(...storagePoolRows(a.DepotStorageCategories).flatMap(([label,value])=>[node('dt',label),node('dd',value)]));
}
async function workspace(fill=false){
 const key=++worldRevision,ID=focus||'';
 const data=await call('world',{ID,Value:'list'});
 if(key!==worldRevision||ID!==(focus||''))return worldData;
 worldData=data;
 const {Projects,Objects,Inventory,Recipes,Settings}=worldData;
 const all=[...(Objects||[]).filter(o=>!o.House||focus&&o.Owner===focus),...(Projects||[]).map(p=>({...p,State:p.Finished?'incorporated':'under construction'}))];
 chooseOptions($('worlditems'),all.map(t=>[t.ID,buildingName(t)+' · '+tr(t.State)+(t.Hidden?' · hidden':'')+(t.Locked?' · locked':'')]));
 if(pendingObject&&all.some(t=>t.ID===pendingObject)){
  $('worlditems').value=pendingObject;
  const p=(Projects||[]).find(p=>p.ID===pendingObject);
  if(p&&!p.Finished)inspectedConstruction=p.ID;
  pendingObject=null;$('worlditems').onchange();
 }
 if(inspectedConstruction){
  const p=(Projects||[]).find(p=>p.ID===inspectedConstruction);
  if(!p)inspectedConstruction='';
  else if(houseProject(p)){location.replace(houseLink(p.ID));return data;}
 }
 updateWorldObjectActions();
 const portableStack=new Map((data.InventoryStacks||[]).flatMap(s=>s.IDs.map((id,i)=>[id,[i+1,s.IDs.length]])));
 chooseOptions($('inventory'),(Inventory||[]).map(t=>{const [member,size]=portableStack.get(t.ID)||[1,1];return [t.ID,tr(t.Name)+(size>1?' · '+member+'/'+size:'')]}));
 chooseOptions($('projects'),(Projects||[]).map(p=>[p.ID,buildingName(p)+' · '+(p.Finished?tr('complete'):p.Paused?tr('paused'):p.Stage+1+' / '+Recipes[p.Kind].Stages.length)]));
 chooseOptions($('recipe'),Object.entries(buildNames).filter(([k])=>k!=='mosaic'));
 chooseOptions($('active-game'),(data.Games||[]).map(g=>[g.ID,tr(g.Mode)+' · '+g.Residents.map(petName).join(', ')]));
 if($('fetchplayers')){
  const past=new Set([...$('fetchplayers').selectedOptions].map(o=>o.value));
  const host=fleet?.Online?.find(s=>s.Residents?.some(r=>r.ID===focus));
  chooseOptions($('fetchplayers'),(host?.Residents||[]).filter(r=>r.ID!==focus).map(r=>[r.ID,r.Name]));
  for(const o of $('fetchplayers').options)o.selected=past.has(o.value);
 }
 const residents=fleet?.Online?.find(s=>s.Residents?.some(r=>r.ID===focus))?.Residents||[];
 chooseOptions($('helper'),residents.filter(r=>r.ID!==focus).map(r=>[r.ID,r.Name]));
 $('personalworld').hidden=!focus;
 const accounting=worldData.Accounting;
 const paused=Settings.Paused?tr('Simulation paused')+' · ':'';
 $('worldsummary').textContent=paused+(accounting?accounting.Loose+'/'+accounting.LooseLimit+' '+tr('Loose slots')+' · '+(accounting.StoredSlots-accounting.DepotStored)+'/'+(accounting.StoredLimit-accounting.DepotLimit)+' '+tr('Building storage')+' · '+accounting.Structures+' '+tr('Structures'):(Objects?.length||0)+' '+tr('World objects'));
 renderWorldAccounting(accounting);
 if(data.Pressure){const p=data.Pressure;$('collection-pressure').textContent=tr('Collection pressure')+' '+p.Overall+'% · '+tr('Storage')+' '+p.Stored+'% · '+tr('Portable inventory')+' '+p.Personal+'% · '+tr('Loose slots')+' '+p.Loose+'%';}
 $('workspacepause').textContent=Settings.Paused?'Resume simulation':'Pause simulation';
 if(inspectedConstruction)$('projects').value=inspectedConstruction;
 setBuildInfo();renderWorldMap();
 if(typeof listGiftOffers==="function")listGiftOffers(worldData);
 if(fill){
  $('maxobjects').value=Settings.Limit;
  $('maxinventory').value=Settings.Storage;
  $('maxcarry').value=Settings.Carry;
  $('discoveryrate').value=Settings.Discovery;
  $('autonomous').checked=Settings.Autonomous;
  $('world-rhythm').value=Settings.Rhythm||'balanced';
 }
 return worldData;
}
function setBuildInfo(){
 const p=(worldData?.Projects||[]).find(p=>p.ID===$('projects').value);
 renderHelpers($('build-helper-choices'),worldData?.Helpers?.[p?.ID],p?.Helpers,p?.ID||'');
 const r=worldData?.Recipes?.[$('recipe').value];
 const recipe=p?worldData.Recipes[p.Kind]:r;
 const lines=[];
 if(p)lines.push(buildingName(p)+' · '+(p.Finished?tr('complete'):p.Paused?tr('paused'):recipe.Stages[p.Stage]?.Name||'finishing')+' · '+p.X+', '+p.Y);
 if(recipe){
  if(recipe.Workshop)lines.push('Requires a completed electronics workbench.');
  recipe.Stages.forEach((stage,i)=>{
   const content=Object.entries(stage.Materials).map(([k,n])=>k+' '+(p?.Stage===i?(p.Used?.[k]||0)+'/':'')+n).join(', ');
   lines.push(tr(stage.Name)+' · '+content);
  });
 }
 const panel=$('projectdetail');
 panel.replaceChildren(node('p',lines.join('\n')));
 if(!p||!recipe)return;
 if(p.Finished){
  const assessment=worldData.Maintenance?.[p.ID];
  if(assessment)panel.append(maintenanceSummary(assessment));
  return;
 }
 const status=worldData.Construction?.[p.ID];if(!status)return;
 panel.append(conditionBar('Project progress',status.Progress,'progress'));
 const materials=node('dl');
 for(const [kind,required] of Object.entries(status.Required).sort()){
  const delivered=status.Delivered[kind]||0,remaining=status.Remaining[kind]||0;
  materials.append(node('dt',kind),node('dd',delivered+' / '+required+' · '+tr('Remaining')+' '+remaining));
 }
 panel.append(materials);
 if(status.Blocked)panel.append(node('p',status.Blocked));
 if(status.Participants?.length){
  const people=node('ul');
  for(const f of status.Participants)people.append(node('li',f.Name+' · '+tr(f.Activity)+(f.Phase?' · '+tr(f.Phase):'')));
  panel.append(people);
 }
}
$('projects').onchange=setBuildInfo;$('recipe').onchange=()=>{
 $('projects').selectedIndex=-1;setBuildInfo();
};
function updateWorldObjectActions(){
 const id=$('worlditems').value;
 const project=worldData?.Projects?.find(t=>t.ID===id);
 const object=worldData?.Objects?.find(t=>t.ID===id);
 $('world-fragment-inspect').hidden=object?.Kind!=='pixel';
 if(object&&object.Durability!==undefined)$('object-condition').textContent=tr('Condition')+' '+object.Durability+'%'+(object.LastMaintained?' · '+tr('Last maintenance')+' '+new Date(object.LastMaintained*1000).toLocaleDateString():'');
 else $('object-condition').textContent='';
 const item=project||object;
 $('world-open-house').disabled=!(project&&houseProject(project));
 $('object-actions').hidden=!item;
 $('worldinspect').disabled=!item;
 $('worldmove').disabled=!item||!!item.Locked||!!object?.House||!!object?.ReservedFor||!!object?.SupplyFor||object?.State==='buried';
 if(item){
  const stored=project?item.Hidden:object.State==='stored';
  $('worldpin').hidden=!object||!!object.Pinned;
  $('worldunpin').hidden=!object||!object.Pinned;
  $('worldlock').hidden=!!item.Locked;
  $('worldunlock').hidden=!item.Locked;
  $('worldhide').hidden=!!item.Hidden||!!object?.House;
  $('worldshow').hidden=!item.Hidden||!!object?.House;
  $('worldstore').hidden=!!stored||!!object?.House;
  $('worldrestore').hidden=!stored||!!object?.House;
  $('favourite-on').closest('label').hidden=$('favourite-object').hidden=!object;
  $('recycle-object').hidden=!object;
  $('world-recycle-fragment').hidden=object?.Kind!=='pixel';
  const recycling=worldData?.Recycling?.[object?.ID];
  $('world-recycle-fragment').disabled=!recycling||!!recycling.Reason;
  $('world-recycle-fragment').title=tr(recycling?.Reason||'');
  $('world-art-eligibility').textContent=object?.Kind==='pixel'?tr(recycling?.Reason||''):'';
  const transfer=$('world-fragment-transfer');
  transfer.replaceChildren();
  if(object?.Kind==='pixel'&&typeof fragmentTransferControl==='function')transfer.append(fragmentTransferControl(object,workspace));
 }
 return item;
}
$('worlditems').onchange=()=>{
 const t=updateWorldObjectActions();
 if(t){$('worldx').value=t.X;$('worldy').value=t.Y;}renderWorldMap();
};
wire('world-open-house',()=>location.assign(houseLink(workspaceChoice('worlditems'))));
async function worldAction(Value,extra={},resident=true){
 pendingWorldActions++;
 worldRevision++;
 try{
  const data=await call('world',{ID:resident?focus||'':'',Value,...extra});
  if(focus)await refresh();
  await workspace();
  return data;
 }finally{pendingWorldActions--}
}
function workspaceChoice(id){
 if(!$(id).value)throw Error('Choose an item first.');
 return $(id).value;
}
for(const [id,verb] of [
 ['worldmove','move'],['worldpin','pin'],['worldunpin','unpin'],['worldlock','lock'],['worldunlock','unlock'],['worldhide','hide'],['worldshow','show'],
 ['worldstore','store'],['worldrestore','restore'],['worldremove','remove']
]){
 wire(id,async()=>{
  const Other=workspaceChoice('worlditems');
  if(verb==='remove'&&!confirm(tr('Permanently remove this virtual object from the workspace?')))return;
  await worldAction(verb,{Other,...pos(),Reserve:verb==='remove',Text:verb==='remove'?'remove virtual object':''});
 });
}
wire('worldinspect',async()=>{
 const item=workspaceChoice('worlditems');
 const project=worldData?.Projects?.find(p=>p.ID===item);
 if(project){
  if(houseProject(project)){location.assign(houseLink(project.ID));return;}
  inspectedConstruction=project.Finished?'':project.ID;
  $('projects').value=project.ID;setBuildInfo();$('projectdetail').scrollIntoView({block:'nearest'});return;
 }
 if(focus&&(worldData?.Objects||[]).some(t=>t.ID===item)){
  await worldAction('inspect',{Other:item});
  $('worldoutput').textContent=tr('The familiar will approach and examine the object.');
 }else{
  const t=[...(worldData?.Projects||[]),...(worldData?.Objects||[])].find(t=>t.ID===item);
  $('worldoutput').textContent=buildingName(t)+' · '+(t.State||'structure')+' · '+(t.Material||'virtual item')+' · '+t.X+', '+t.Y;
 }
});
wire('worldsupply',()=>worldAction('place',{Name:$('supplykind').value,...pos()}));
for(const [id,verb] of [['collectworld','collect'],['carryworld','carry'],['giveworld','give']]){
 wire(id,()=>worldAction(verb,{Other:workspaceChoice('worlditems')}));
}
for(const [id,verb] of [['dropworld','drop'],['stowworld','stow'],['transport','carry-to'],['suggest','suggest']]){
 wire(id,()=>worldAction(verb,pos()));
}
wire('takeworld',()=>worldAction('take',{Other:workspaceChoice('inventory'),...pos()}));
wire('giftworld',()=>worldAction('gift',{Other:workspaceChoice('inventory'),Target:workspaceChoice('helper')}));
wire('worldbuild',async()=>{const p=await worldAction('build',{Name:workspaceChoice('recipe'),...pos()});$('projects').value=p.ID;setBuildInfo()});
for(const [id,verb] of [['buildpause','pause'],['buildresume','resume'],['buildcancel','cancel'],['cooperate','invite'],['restden','rest-den']]){
 wire(id,async()=>{
  if(verb==='cancel'&&!confirm(tr('Cancel this project? Incorporated materials stay used.')))return;
  await worldAction(verb,{Other:workspaceChoice('projects'),Hosts:verb==='invite'?selectedHelpers($('build-helper-choices')):[],Text:'cancel project'});
 });
}
wire('workspacepause',()=>worldAction(worldData?.Settings.Paused?'resume-world':'pause-world'));
wire('clearworld',async()=>{
 if(confirm(tr('Store all loose, unlocked virtual objects?')))await worldAction('clear',{Text:'clear virtual workspace'});
});
wire('worldsave',()=>worldAction('settings',{Text:JSON.stringify({
 Discovery:Number($('discoveryrate').value), Limit:Number($('maxobjects').value), Storage:Number($('maxinventory').value), Carry:Number($('maxcarry').value), Autonomous:$('autonomous').checked,Rhythm:$('world-rhythm').value, Paused:!!worldData?.Settings.Paused
})}));
wire('loadrecipe',()=>{
 const k=workspaceChoice('recipe');
 $('recipejson').value=JSON.stringify(worldData.Recipes[k],null,2);
});
wire('saverecipe',()=>worldAction('recipe',{Name:workspaceChoice('recipe'),Text:$('recipejson').value}));
$('worldview').ontoggle=()=>{if($('worldview').open)workspace(true).catch(e=>$('worldoutput').textContent=e.message);};
if(new URLSearchParams(location.search).has('world')){
 $('worldview').open=true;setTimeout(()=>$('worldview').scrollIntoView(),150);
}
setInterval(()=>{
 if(!pendingWorldActions&&$('worldview').open&&!document.hidden&&!document.activeElement?.matches('input,select,textarea'))workspace().catch(()=>{});
},3300);
window.drawWorldObject=function(c,t,x,y,ticks){
 if(t.Hidden||t.State==='stored'||t.State==='carried'||t.State==='buried')return;
 if(t.Kind==='pixel'||t.Kind==='painting'){pixelArt(c,t,x,y,24);return;}
 if(drawIllustratedWorld(c,t,x,y,()=>{if($('worldview').open)renderWorldMap()}))return;
 const building=buildingSprite(t);
 if(building){
  c.save();c.imageSmoothingEnabled=false;c.drawImage(building,x-22,y-33,44,44);
  if(typeof pixelArt==='function'&&t.Texture)pixelArt(c,t,x-8,y-6,12);
  if(t.Progress<100){c.fillStyle='#465649';c.fillRect(x-14,y+10,28,3);c.fillStyle='#a9cd92';c.fillRect(x-14,y+10,28*t.Progress/100,3);}
  c.restore();return;
 }
 if(typeof pixelArt==='function'&&pixelArt(c,t,x,y,t.Structure?32:16))return;
 c.save();c.translate(x,y);
 if(t.Structure){
  const box=(x,y,w,h,col)=>{c.fillStyle=col;c.fillRect(x,y,w,h)};
  if(['den','shelter','community warehouse','community workshop','playground','community cafe','community gallery'].includes(t.Kind)){
   box(-15,8,30,5,'#b98461');
   if(t.Progress>=50){
    c.fillStyle='#6a6052';c.beginPath();c.moveTo(-19,-4);c.lineTo(0,-23);c.lineTo(19,-4);c.fill();
    box(-15,-5,30,18,'#b98461');box(-4,1,8,12,'#51483e');
   }else{box(-13,-4,3,14,'#9e7c60');box(10,-4,3,14,'#9e7c60');box(-13,-4,26,3,'#9e7c60');}
  }else if(t.Kind==='workbench'){
   box(-20,-1,40,4,'#815e4c');box(-17,3,5,13,'#6b7f74');box(12,3,5,13,'#6b7f74');box(-9,-9,17,7,'#588768');
  }else if(t.Kind==='bed'){
   box(-17,0,33,10,'#aa816e');box(-18,-4,10,7,'#eddbb7');box(-14,9,27,4,'#665f5c');
  }else if(t.Kind==='chest'){
   box(-15,-6,30,17,'#b88c66');box(-15,0,30,2,'#746153');box(-2,-2,4,7,'#e0bb7b');
  }else{box(-12,9,24,3,'#466157');box(-5,0,10,10,'#896e77');box(-3,-5,6,5,'#cbb484')}
  if(t.Progress<100){box(-14,13,28,3,'#35483e');box(-14,13,28*t.Progress/100,3,'#c4e2a9');}
  const wear=t.Condition?.Parts||t.Condition||{};
  if(wear.roof<=80&&['den','shelter'].includes(t.Kind)){box(0,-14,6,2,'#9b816a');if(wear.roof<=60){box(4,-14,2,5,'#302b26');box(6,-11,3,2,'#302b26')}}
  if(wear.walls<=80){box(-12,1,4,2,'#9b816a');if(wear.walls<=60)box(-8,2,2,4,'#493d32')}
  if(wear.floor<=70)box(6,10,6,2,'#493d32');
  if(wear.equipment<=80&&t.Kind==='workbench')box(-3,-6,6,2,'#493d32');
  c.restore();return;
 }
 if(['cookie','biscuit','fruit','moonberry','food bowl','treat'].includes(t.Kind)){
  const shades={cookie:'#cc9455',biscuit:'#e9bd83',fruit:'#e58368',moonberry:'#ba8edc','food bowl':'#89bbb2',treat:'#d99c7c'};
  c.fillStyle=shades[t.Kind];
  if(t.Kind==='food bowl'){
   c.fillRect(-10,-4,20,3);c.fillRect(-8,-1,16,7);c.fillStyle='#4e715e';c.fillRect(-7,-3,14,3);
  }else{
   c.fillRect(-6,-6,12,13);c.fillRect(-8,-3,16,7);
   c.fillStyle=t.Kind==='fruit'?'#a5cf9d':'#8a552d';
   if(t.Kind==='fruit'){c.fillRect(-1,-9,5,3)}else{c.fillRect(-4,-3,2,2);c.fillRect(2,-1,2,2);c.fillRect(-1,3,2,2)}
  }
  c.restore();return;
 }
 if(t.Kind==='carpet'){c.fillStyle='#414e4b';c.fillRect(-12,-5,24,10);c.fillStyle='#63a39b';c.fillRect(-11,-4,22,8);c.fillStyle='#e3b777';c.fillRect(-6,-2,12,4);c.restore();return;}
 if(['chest','shelf','bench'].includes(t.Kind)){
  c.fillStyle='#b88c66';c.fillRect(-10,-6,20,13);c.fillStyle='#746153';c.fillRect(-10,-1,20,2);
  c.fillStyle='#e0bb7b';c.fillRect(-2,-2,4,4);c.restore();return;
 }
 const shades={wood:'#ab815c',stone:'#8b938f',metal:'#9d9da5',board:'#679c75',crystal:'#976ab4','led chip':'#95f2b0',unknown:'#8a756f',decoration:'#dd9674',led:'#70d595',radio:'#817782',robot:'#a8a693',sign:'#91caa0',circuit:'#6f9f75'};
 if(!shades[t.Kind]){
  if(['ball','component','puzzle','cushion'].includes(t.Kind)){c.restore();return drawToy(c,t,x,y)}
  c.fillStyle='#859e90';c.fillRect(-7,-6,14,12);c.fillStyle='#c3d3aa';c.fillRect(-4,-5,8,3);c.restore();return;
 }
 c.fillStyle=shades[t.Kind];
 if(['crystal','led','led chip','sign'].includes(t.Kind)){
  c.beginPath();c.moveTo(-6,0);c.lineTo(0,-9);c.lineTo(7,0);c.lineTo(0,8);c.fill();
  if(Math.floor(ticks/450)%2===0){c.fillStyle='#d2f2ab';c.fillRect(-1,-4,3,6)}
 }else{c.fillRect(-8,-3,15,8);c.fillStyle='#e8d9bb';c.fillRect(-5,-3,6,2);}
 c.restore();
}

const mapCanvas=$('worldmap');
let mapDrag,mapHover;
function worldPoints(){
 return [
  ...(worldData?.Objects||[]),
  ...(worldData?.Projects||[]).map(p=>({...p,Structure:true,Progress:p.Finished?100:worldData.Construction?.[p.ID]?.Progress||0}))
 ].filter(t=>!t.Hidden&&!t.House&&t.State!=='stored'&&t.State!=='carried'&&t.State!=='buried');
}
mapCanvas.ondblclick=e=>{const p=mapPoint(e);const t=worldPoints().find(o=>o.Structure&&houseProject({...o,Finished:o.Progress===100})&&Math.hypot(o.X-p.X,o.Y-p.Y)<65);if(t)location.assign(houseLink(t.ID));};
function mapPoint(ev){
 const r=mapCanvas.getBoundingClientRect(),x=(ev.clientX-r.left)/r.width*mapCanvas.width,y=(ev.clientY-r.top)/r.height*mapCanvas.height;
 return {X:Math.max(0,Math.min(1000,Math.round((x-30)*1000/(mapCanvas.width-60)))),Y:Math.max(0,Math.min(1000,Math.round((y-26)*1000/(mapCanvas.height-52))))};
}
function renderWorldMap(){
 const c=mapCanvas.getContext('2d'),w=mapCanvas.width,h=mapCanvas.height;
 const dark=document.documentElement.dataset.theme==='dark',labels=[],captions=[];
 c.fillStyle=dark?'#20332a':'#dce9d8';c.fillRect(0,0,w,h);c.strokeStyle=dark?'#607a67':'#adc3ab';c.strokeRect(13,13,w-26,h-26);
 for(const t of worldPoints()){
  const p=mapDrag?.id===t.ID?mapDrag:t;
  const [px,py]=worldPosition(p);
  const x=30+px/1000*(w-60),y=26+py/1000*(h-52);
  if(t.ID===$('worlditems').value){
   c.strokeStyle='#4b6a5a';c.beginPath();c.ellipse(x,y+3,t.Structure?27:14,t.Structure?24:13,0,0,Math.PI*2);c.stroke();
  }
  window.drawWorldObject?.(c,t,x,y,performance.now());
  const labelMode=$('ownerlabels')?.value;
  if((t.Structure&&t.Appearance||t.OwnerLabel)&&(labelMode==='always'||labelMode==='selected'&&t.ID===$('worlditems').value||labelMode==='hover'&&t.ID===mapHover)){
   captions.push({x,y,text:t.Structure&&t.Appearance?buildingName(t):t.OwnerLabel,priority:t.ID===$('worlditems').value||t.ID===mapHover});
  }
 }
 captions.sort((a,b)=>Number(b.priority)-Number(a.priority));
 for(const caption of captions)paintCaption(c,caption.text,caption.x,caption.y+15,w,h,labels,{limit:205});
}
mapCanvas.onpointerdown=e=>{
 if(e.button!==0)return;
 const p=mapPoint(e),w=mapCanvas.width-60,h=mapCanvas.height-52;
 const nearest=worldPoints().map(t=>({t,d:Math.hypot((t.X-p.X)*w/1000,(t.Y-p.Y)*h/1000)})).sort((a,b)=>a.d-b.d)[0];
 if(nearest&&nearest.d<(nearest.t.Structure?26:16)){
  const t=nearest.t;$('worlditems').value=t.ID;$('worlditems').onchange();
  if($('mapedit').checked&&!t.Locked&&!t.Actor){mapDrag={id:t.ID,X:t.X,Y:t.Y};mapCanvas.setPointerCapture(e.pointerId)}
 }else{$('worldx').value=p.X;$('worldy').value=p.Y;}
};
mapCanvas.onpointermove=e=>{
 if(mapDrag){Object.assign(mapDrag,mapPoint(e));renderWorldMap();return;}
 if($('ownerlabels')?.value==='hover'){
  const p=mapPoint(e);
  mapHover=worldPoints().find(o=>Math.hypot(o.X-p.X,o.Y-p.Y)<70)?.ID;renderWorldMap();
 }
};
mapCanvas.onpointerup=async()=>{
 if(!mapDrag)return;
 const {id,X,Y}=mapDrag;mapDrag=null;
 try{await worldAction('move',{Other:id,X,Y});$('worldx').value=X;$('worldy').value=Y;}
 catch(e){$('worldoutput').textContent=e.message;renderWorldMap();}
};
mapCanvas.onpointercancel=()=>{mapDrag=null;renderWorldMap()};

addEventListener('familiar-theme',()=>{if($('worldview').open)renderWorldMap()});

const buildingImages=new Map();
function buildingName(p){
 const a=p?.Building||p?.Appearance;
 if(!a?.Type)return tr(p?.Name||'');
 const type=tr(a.Type);
 if(a.CustomName)return a.CustomName+' · '+type;
 return a.OwnerName?(uiLanguage==='de'?type+' von '+a.OwnerName:a.OwnerName+'’s '+type):type;
}
function buildingSprite(t){
 const a=t.Building||t.Appearance;
 if(!a?.Type)return null;
 const src=graphicsMode==='classic'?'/building.png?'+new URLSearchParams({kind:t.Kind,tier:a.Tier,variant:a.Variant,wear:worldWear(t)}):worldArtURL(t);
 if(!buildingImages.has(src)){
  const image=new Image();image.src=src;
  image.onload=()=>{if($('worldview').open)renderWorldMap()};
  if(buildingImages.size>=96)buildingImages.delete(buildingImages.keys().next().value);
  buildingImages.set(src,image);
 }
 const image=buildingImages.get(src);
 return image.complete&&image.naturalWidth?image:null;
}

wire('world-fragment-inspect',()=>{const t=worldData?.Objects?.find(t=>t.ID===$('worlditems').value);if(t?.Kind==='pixel')openArtwork(tr(t.Name),[t]);});
wire('inspect-portable-fragment',()=>{const t=worldData?.Inventory?.find(t=>t.ID===$('inventory').value);if(t?.Kind==='pixel')openArtwork(tr(t.Name),[t]);});
wire('join-game',()=>worldAction('fetch-join',{Other:workspaceChoice('active-game')}));
wire('leave-game',()=>worldAction('fetch-leave',{Other:workspaceChoice('active-game')}));
