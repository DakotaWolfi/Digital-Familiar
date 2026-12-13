'use strict';
const locationArgs=new URLSearchParams(location.search);
const houseID=locationArgs.get('house');
const cleanupOpen=locationArgs.get('cleanup');
let currentHouse, currentWorld, currentCleanup, houseRecipes={}, lastInspection="";
const houseLabels={built:'Built',stored:'Stored',retrieved:'Retrieved',arranged:'Arranged',entered:'Entered',left:'Left',ate:'Ate',rested:'Rested','received gift':'Received gift','used material':'Used material',crafted:'Crafted','planned maintenance':'Planned improvement','completed maintenance':'Completed improvement',contributed:'Contributed',organised:'Organised',recycled:'Recycled','planned mosaic':'Planned mosaic','contributed a fragment':'Contributed a fragment','assembled artwork':'Assembled artwork','cancelled mosaic':'Cancelled mosaic','recycled pigment':'Recycled pigment','finished a painting':'Finished a painting'};
const hostWorld=(Value,extra={})=>call('world',{Value,...extra});
const houseLink=id=>'/?house='+encodeURIComponent(id)+'#key='+encodeURIComponent(key);
function houseProject(p){return p.Finished&&['den','shelter','nest','workbench','corner','community warehouse','community workshop','playground','community cafe','community gallery'].includes(p.Kind)}
const itemsInside=()=>currentHouse?.Items||[];
const roomNames={bedroom:'Bedroom',workshop:'Workshop',pantry:'Food storage',playroom:'Play area',gallery:'Decoration gallery',storage:'General storage',treasures:'Treasure display'};
const roomWear={bedroom:'roof',workshop:'equipment',pantry:'walls',playroom:'floor',gallery:'walls',storage:'entrance',treasures:'supports'};
const itemNodes=new Map(),roomNodes=new Map(),occupantNodes=new Map();
let dragging=null, houseLoading=null;
function fallbackRoom(t){
 if(t.Interior?.Room)return t.Interior.Room;
 if(['bed','pillow','cushion','nap cushion','blanket','nest','cloth'].includes(t.Kind))return 'bedroom';
 if(['component','board','led','robot','radio','circuit','workbench','metal'].includes(t.Kind))return 'workshop';
 if(['cookie','fruit','moonberry','biscuit','treat','food bowl'].includes(t.Kind))return 'pantry';
 if(['ball','puzzle'].includes(t.Kind))return 'playroom';
 if(['pixel','painting','decoration','sign','mosaic'].includes(t.Kind))return 'gallery';
 if(['crystal','rare collectible'].includes(t.Kind))return 'treasures';
 return 'storage';
}
function layoutRoom(name,h){
 if(!roomNodes.has(name)){
  const room=node('section',undefined,'room'),title=node('h3',roomNames[name]);
  const floor=node('div',undefined,'room-floor'),feature=node('span',undefined,'room-feature');
  const stored=node('div',undefined,'room-storage');stored.hidden=true;stored.tabIndex=-1;
  floor.dataset.room=name;floor.append(feature);room.append(title,floor,stored);$('interior').append(room);
  roomNodes.set(name,{room,floor,feature,stored});
 }
 const r=roomNodes.get(name),part=roomWear[name],wear=h.Condition.Parts[part]??h.Condition.Parts.floor;
 r.room.dataset.wear=wear<=60?'damaged':wear<=80?'worn':'sound';
 r.feature.textContent=tr('Furniture space')+' '+(h.Space.RoomUsed[name]||0)+' / '+h.Space.RoomLimits[name];
 return r.floor;
}
const placementX=x=>Math.min(85,Math.max(15,x/10))+'%';
function putInterior(el,at){el.style.left=placementX(at.X);el.style.top=Math.max(17,Math.min(80,at.Y/10))+'%'}
function selectedItem(){return itemsInside().find(t=>t.ID===lastInspection)}
const onFloor=t=>!t.Hidden&&!t.Interior?.Container&&(t.State==='installed'||t.State==='stored'&&(t.Interior?.Manual||t.Pinned||t.Favourite));
const autoStored=t=>t.State==='stored'&&!t.Hidden&&!t.Interior?.Container&&!onFloor(t);
function paintRoomStorage(){
 const items=itemsInside(),auto=items.filter(autoStored);
 const inBoxes=items.filter(t=>t.Interior?.Container).length;
 const hidden=items.length-items.filter(onFloor).length-auto.length-inBoxes;
 $('interior-storage-summary').textContent=tr('Automatically stored')+' '+auto.length+' · '+tr('Inside containers')+' '+inBoxes+' · '+tr('Hidden or in use')+' '+hidden;
 const show=$('interior-show-stored').checked;
 const groups=new Map();
 for(const t of auto){
  const room=fallbackRoom(t);
  if(!groups.has(room))groups.set(room,[]);
  groups.get(room).push(t);
 }
 for(const [name,r] of roomNodes){
  r.stored.hidden=!show||!groups.has(name);
  if(r.stored.hidden)continue;
  r.stored.replaceChildren(...inventoryRows(groups.get(name)).map(({item,ids})=>{
   const card=node('button',undefined,'room-storage-item');
   card.type='button';
   card.append(inventoryIcon(item,32),node('span',tr(item.Name)+(ids.length>1?' ×'+ids.length:'')));
   card.onclick=()=>{
    openStorage('room');
    showHouseItem(item.ID);
    $('inventory-members').open=ids.length>1;
    $('inspection-title').focus();
   };
   return card;
  }));
 }
}
function paintInterior(h){
 if(!h)return;
 const rooms={};
 const front=h.Workshop?['workshop','storage']:h.Structure.Kind==='shelter'?['playroom','bedroom']:['bedroom','playroom'];
 for(const name of [...front,...Object.keys(roomNames).filter(n=>!front.includes(n))])rooms[name]=layoutRoom(name,h);
 const floorItems=itemsInside().filter(onFloor),floorIDs=new Set(floorItems.map(t=>t.ID));
 for(const [id,el] of itemNodes){if(!floorIDs.has(id)){el.remove();itemNodes.delete(id)}}
 paintInteriorArtwork(h);
 paintRoomStorage();
 const counts={},roomTotals={};
 for(const t of floorItems){
  const room=fallbackRoom(t);roomTotals[room]=(roomTotals[room]||0)+1;
 }
 for(const t of floorItems){
  const room=fallbackRoom(t),n=counts[room]||0;
  const floor=rooms[room]||rooms.storage;
  counts[room]=n+1;
  let b=itemNodes.get(t.ID);
  if(!b){
   b=node('button',undefined,'room-item');b.type='button';b.dataset.id=t.ID;
   const canvas=node('canvas'),caption=node('span');canvas.width=40;canvas.height=40;canvas.setAttribute('aria-hidden','true');
   b.append(canvas,caption);itemNodes.set(t.ID,b);
  }
  const title=tr(t.Name);
  const units=h.Containers?.[t.ID]?.Items;
  b.lastChild.textContent=title+(units?' · '+units:'');b.title=title+' · '+tr(roomNames[room])+(units===undefined?'':' · '+tr('Open contents'));
  b.setAttribute('aria-label',title+(units===undefined?'':' · '+tr('Open contents')));
  b.setAttribute('aria-pressed',String(t.ID===lastInspection));
  const columns=3, rows=Math.max(2,Math.ceil((roomTotals[room]||0)/columns));
  const auto={X:170+(n%columns)*330,Y:220+Math.floor(n/columns)*(600/Math.max(rows-1,1))};
  putInterior(b,t.Interior||auto);
  if(b.parentNode!==floor)floor.append(b);
  const cv=b.firstChild,c=cv.getContext('2d');
  c.clearRect(0,0,40,40);if((t.Kind==='pixel'||t.Kind==='painting')&&pixelArt(c,t,20,20,40,true))continue;c.save();c.translate(20,20);c.scale(1.3,1.3);window.drawWorldObject(c,{...t,Hidden:false,State:'available'},0,0,performance.now());c.restore();
 }
 for(const [name,r] of roomNodes){
  r.floor.style.height=(Math.max($('interior').dataset.zoom==='large'?208:128,Math.ceil((counts[name]||0)/3)*43))+'px';
 }
 const occupants=h.Occupants||[];
 for(const [id,el] of occupantNodes){if(!occupants.some(f=>f.ID===id)){el.remove();occupantNodes.delete(id)}}
 const groups={};
 for(const f of occupants){
  const at=h.OccupantPositions?.find(p=>p.ID===f.ID)?.At||{Room:'playroom',X:500,Y:810};
  let el=occupantNodes.get(f.ID);
  if(!el){
   el=node('div',undefined,'house-activity');el.dataset.resident=f.ID;
   const cv=node('canvas');cv.width=cv.height=48;el.append(cv,node('span'));occupantNodes.set(f.ID,el);
  }
  const line=groups[at.Room]||0;
  groups[at.Room]=line+1;
  const displayAt={...at,X:180+(line%4)*210,Y:730-(Math.floor(line/4)%3)*230};
  const floor=rooms[at.Room]||rooms.playroom,roomChanged=el.parentNode&&el.parentNode!==floor;
  const from=roomChanged?el.getBoundingClientRect():null;
  el.lastChild.textContent=f.Name;el.title=f.Name+' · '+tr(f.Activity);putInterior(el,displayAt);
  if(el.parentNode!==floor)floor.append(el);
  if(from&&!matchMedia('(prefers-reduced-motion: reduce)').matches){
   const to=el.getBoundingClientRect();
   el.walkUntil=performance.now()+750;
   el.animate([{translate:(from.x-to.x)+'px '+(from.y-to.y)+'px'},{translate:'0px 0px'}],{duration:750,easing:'ease-in-out'});
  }
 }
 animateInterior();
}
function animateInterior(){
 if(!currentHouse||document.hidden)return;
 const sprites=spriteMetaReady();
 for(const f of currentHouse.Occupants||[]){
  const el=occupantNodes.get(f.ID),image=spriteFor(f);
  if(!el||!image||!sprites)continue;
  const state=({organising:'walking',collecting:'walking',carrying:'carrying object',building:'playing','inspecting object':'thinking'})[f.Activity]||sprites.aliases[f.Activity]||f.Activity;
  const def=sprites.states[el.walkUntil>performance.now()?'walking':state]||sprites.states.sitting,n=reducedMotion()?0:Math.floor(performance.now()/def.ms)%def.frames;
  const c=el.firstChild.getContext('2d');c.clearRect(0,0,48,48);c.imageSmoothingEnabled=false;
  if(!drawIllustrated(c,f,el.walkUntil>performance.now()?'walking':f.Activity,performance.now(),0,0,48))c.drawImage(image,n*32,def.row*32,32,32,0,0,48,48);
  if(f.Scene?.Carry)window.drawWorldObject(c,{...f.Scene.Carry,State:'available'},39,31,performance.now());
 }
}
function conditionBar(label,value,kind='meter'){
 const row=node('span',undefined,'measured-value'),bar=node(kind);
 bar.max=100;bar.value=value;bar.setAttribute('aria-label',tr(label));
 row.append(bar,node('span',value+'%'));return row;
}
function materialName(kind){return tr(kind==='led chip'?'LED':kind)}
function materialsSummary(materials){
 return Object.entries(materials||{}).filter(([,n])=>n>0).map(([name,n])=>n+' × '+materialName(name)).join(', ')||tr('None');
}
function maintenanceSummary(v){
 const box=node('div',undefined,'maintenance-summary');
 const goal=node('strong',v.Goal?tr(v.Goal)+' · '+tr(v.Urgency):v.Urgency);
 box.append(goal,conditionBar('Lowest condition',v.Current),node('small',tr('Desired condition')+' '+v.Target+'%'));
 if(v.Phase)box.append(node('p',v.Phase));
 if(v.Blocked)box.append(node('small',v.Blocked));
 if(v.Need){
  box.append(node('span','Materials collected'),conditionBar('Materials collected',v.Materials,'progress'),node('span','Project progress'),conditionBar('Project progress',v.Progress,'progress'));
  box.append(node('small',tr('Required materials')+' · '+materialsSummary(v.Need)),node('small',tr('Missing materials')+' · '+materialsSummary(v.Missing)));
  box.append(node('small',tr('Available materials')+' · '+materialsSummary(v.Available)),node('small',tr('Reserved materials')+' · '+materialsSummary(v.Reserved)));
  box.append(node('small',tr('Project lead')+' · '+knownResidentName(v.Lead)));
  if(v.Helpers?.length)box.append(node('small',tr('Construction helpers')+' · '+v.Helpers.map(knownResidentName).join(', ')));
  if(v.Contributions)box.append(node('small',tr('Contributions')+' · '+Object.entries(v.Contributions).map(([who,n])=>knownResidentName(who)+' '+n).join(', ')));
 }
 return box;
}
function knownResidentName(id){return currentHouse?.Residents?.find(f=>f.ID===id)?.Name||petName(id)}
function showHouseItem(id){
 const item=itemsInside().find(t=>t.ID===id);
 $('item-pixel').hidden=!(item?.Pixels||item?.PaintPNG);
 $('item-pixel').textContent=tr(item?.Kind==='painting'?'Show painting':'Show pixel fragment');
 paintStackControls(item);
 const locationLinks=$('inspection-location');
 locationLinks.replaceChildren();
 $('item-properties').hidden=!item;
 if(!item){lastInspection='';$('item-inspection').replaceChildren();$('item-menu-open').disabled=true;return}
 lastInspection=id;$('house-items').value=id;$('item-menu-open').disabled=!!(item.Actor||item.ReservedFor||item.SupplyFor);
 for(const [key,b] of itemNodes)b.setAttribute('aria-pressed',String(key===id));
 const group=inventoryRows(storageScope()).find(row=>row.ids.includes(id));
 for(const card of $('inventory-results').querySelectorAll('button[data-inventory-id]'))card.setAttribute('aria-pressed',String(card.dataset.inventoryId===group?.item.ID));
 const purposes=Object.values(houseRecipes).filter(r=>r.Stages.some(s=>item.Kind in s.Materials)).map(r=>tr(r.Name));
 const description=item.Structure?'Virtual structure':item.PixelSize?'Decorative image fragment':item.Material?'Virtual crafting material':['cookie','biscuit','fruit','treat','moonberry'].includes(item.Kind)?'Virtual food':'Virtual possession';
 const container=itemsInside().find(t=>t.ID===item.Interior?.Container);
 const box=isStorageFurniture(item)?item:container;
 if(box){
  const button=node('button',tr('Open contents')+' · '+tr(box.Name));
  button.type='button';button.onclick=()=>openStorage(box.ID);locationLinks.append(button);
 }
 if(onFloor(item)||autoStored(item)){
  const button=node('button','Show on floor plan');
  button.type='button';button.onclick=()=>{
   if(autoStored(item)){$('interior-show-stored').checked=true;paintRoomStorage();}
   (itemNodes.get(id)||roomNodes.get(fallbackRoom(item)).stored).scrollIntoView({block:'center'});
  };
  locationLinks.append(button);
 }
 const rows=[['Display name',tr(item.Name)],['Owner',ownerOf(item)],['Location',itemPlace(item)+(container?' · '+tr(container.Name):'')],
  ['State',tr(item.State)+(item.Hidden?' · '+tr('Hidden'):'')],['Reservation',reservationOf(item)],
  ['Condition',conditionOf(item)+'%'],
  ['Floor plan',tr(onFloor(item)?'Visible on floor plan':autoStored(item)?'Shown when automatically stored items are enabled':container?'Inside a container':'Hidden or in use')]];
 if(isStorageFurniture(item)){
  const space=currentHouse.Containers[item.ID];
  rows.push(['Contents',space.Items],['Container slots',space.Stored+' / '+space.Capacity]);
 }
 if(currentHouse.StackRestrictions?.[id])rows.push(['Stacking',tr(currentHouse.StackRestrictions[id])]);
 const properties=[['Description',tr(description)],['Object type',tr(item.Kind)],['Rarity',tr(item.ResourceRarity||'common')],
  ['Sharing',tr(item.Shared?'Shared':'Private')],['Discovery source',sourceOf(item)],
  ['Gift',tr(item.Gift?'Yes':'No')],['Pinned in place',tr(item.Pinned?'Yes':'No')],['Locked',tr(item.Locked?'Yes':'No')],['Favourite',tr(item.Favourite?'Yes':'No')],['Item ID',id]];
 if(item.Owner)properties.push(['Owner ID',item.Owner]);
 const furniture=currentHouse.Furniture?.[item.Kind];
 if(furniture){properties.push(['Purpose',tr(furniture.Purpose)],['Benefit',tr(furniture.Benefit)+(furniture.Storage?' +'+furniture.Storage:'')],['Furniture space',furniture.Footprint],['Build materials',materialsSummary(furniture.Materials)]);const upgrade=(currentHouse.Plans||[]).find(p=>p.Name==='upgrade/'+item.ID);if(upgrade)properties.push(['Upgrade materials',materialsSummary(upgrade.Materials)]);}
 if(item.PixelSize)properties.push(['Dimensions',item.PixelSize+' × '+(item.PixelHeight||item.PixelSize)]);
 if(item.ArtDescription)properties.push(['Artist’s description',item.ArtDescription]);
 if(item.Kind==='pixel')rows.push(['Transfer permission',fragmentTransferControl(item,loadHouse)]);
 if(item.Kind==='pixel'||item.Kind==='painting')rows.push(['Pigment recycling',recyclingControls(item,currentHouse.Recycling?.[item.ID])]);
 if(item.FoundBy)properties.push(['Discovered by',item.FoundBy]);
 if(item.CraftedBy)properties.push(['Crafted by',item.CraftedBy]);
 if(item.Discovered)properties.push(['Discovered',new Date(item.Discovered*1000).toLocaleString()]);
 if(item.Created>0)properties.push(['Created',new Date(item.Created*1000).toLocaleString()]);
 if(item.Improvement){const m=item.Improvement;properties.push(['Improvement level',m.Level],['Build quality',m.Quality+'%'],['Durability',m.Durability+'%']);if(m.LastMaintenance)properties.push(['Last maintenance',new Date(m.LastMaintenance*1000).toLocaleString()]);}
 if(purposes.length)properties.push(['Crafting uses',purposes.join(', ')]);
 const definition=([k,v])=>{const value=node('dd');if(v instanceof Node)value.append(v);else value.textContent=v;return [node('dt',k),value]};
 $('item-inspection').replaceChildren(...rows.flatMap(definition));
 $('item-properties-list').replaceChildren(...properties.flatMap(definition));
}
function inspectHover(item){
 const hint=$('item-hover');
 hint.textContent=tr(item.Name)+' · '+tr(item.Kind)+' · '+tr(item.ReservedFor||item.Actor?'reserved':item.State)+(item.Improvement?' · '+tr('Condition')+' '+item.Improvement.Condition+'%':'');
 hint.hidden=false;
 if(!lastInspection)showHouseItem(item.ID);
}
const itemAt=e=>itemsInside().find(t=>t.ID===e.target.closest('.room-item')?.dataset.id);
$('interior').addEventListener('pointerover',e=>{const t=itemAt(e);if(t&&!dragging)inspectHover(t)});
$('interior').addEventListener('focusin',e=>{const t=itemAt(e);if(t){inspectHover(t);showHouseItem(t.ID)}});
$('interior').addEventListener('click',e=>{
 const t=itemAt(e);
 if(!t||e.defaultPrevented)return;
 showHouseItem(t.ID);
 if(isStorageFurniture(t)&&!$('interior-edit').checked){openStorage(t.ID);return}
 if(t&&e.pointerType==='touch'&&matchMedia('(max-width:680px)').matches)$('inspection-title').scrollIntoView({block:'nearest'});
});
$('interior').addEventListener('contextmenu',e=>{
 const item=itemAt(e);if(!item)return;e.preventDefault();showHouseItem(item.ID);openItemMenu();
});
$('interior').addEventListener('keydown',e=>{
 const item=itemAt(e);if(item&&(e.key==='ContextMenu'||e.shiftKey&&e.key==='F10')){e.preventDefault();showHouseItem(item.ID);openItemMenu()}
});
$('house-items').onchange=()=>showHouseItem($('house-items').value);
$('interior').onpointerdown=e=>{
 const item=itemAt(e);
 if(!$('interior-edit').checked||e.button!==0||!item||item.Locked||item.Actor||item.ReservedFor)return;
 const button=e.target.closest('button');
 dragging={id:e.pointerId,item,button,x:e.clientX,y:e.clientY};
 button.setPointerCapture(e.pointerId);
};
$('interior').onpointermove=e=>{
 if(!dragging||dragging.id!==e.pointerId)return;
 if(!dragging.preview&&Math.hypot(e.clientX-dragging.x,e.clientY-dragging.y)>=6){
  const ghost=node('div',tr(dragging.item.Name),'drag-preview room-item');
  document.body.append(ghost);dragging.preview=ghost;
 }
 if(dragging.preview){dragging.preview.style.left=e.clientX+'px';dragging.preview.style.top=e.clientY+'px'}
};
function endInteriorDrag(e){
 if(!dragging||dragging.id!==e.pointerId)return;
 const drag=dragging;dragging=null;drag.preview?.remove();
 if(!drag.preview||e.type!=='pointerup')return;
 const over=document.elementFromPoint(e.clientX,e.clientY),floor=over?.closest('.room-floor');
 if(!floor)return;
 const box=floor.getBoundingClientRect(),snap=$('snap-interior').checked?125:1,unit=(v,size)=>Math.max(0,Math.min(1000,Math.round(v*1000/size/snap)*snap));
 const shelf=itemsInside().find(t=>t.State==='installed'&&drag.item.State!=='installed'&&t.ID===over.closest('.room-item')?.dataset.id&&['chest','shelf'].includes(t.Kind)&&t.ID!==drag.item.ID);
 showHouseItem(drag.item.ID);
 houseAction('house-position',{Target:drag.item.ID,Name:floor.dataset.room,X:unit(e.clientX-box.left,box.width),Y:unit(e.clientY-box.top,box.height),Text:shelf?.ID||''}).then(()=>$('house-feedback').textContent=tr('Position saved.')).catch(e=>$('house-feedback').textContent=tr(e.message));
}
$('interior').onpointerup=endInteriorDrag;
$('interior').onpointercancel=endInteriorDrag;
$('interior').onlostpointercapture=endInteriorDrag;
$('interior-edit').onchange=()=>{$('interior').dataset.edit=String($('interior-edit').checked)};
$('interior-zoom').onchange=()=>{$('interior').dataset.zoom=$('interior-zoom').value;paintInterior(currentHouse)};
$('interior-show-stored').onchange=()=>{if(currentHouse)paintRoomStorage()};
function openItemMenu(){
 const t=selectedItem();if(!t)return;
 $('item-menu-title').textContent=tr(t.Name);
 $('item-pin').textContent=tr(t.Pinned?'Unpin':'Pin in place');
 $('item-recycle').disabled=t.Gift||t.Pinned||t.Kind==='pixel'||t.Kind==='painting';
 chooseOptions($('item-room'),Object.entries(roomNames));
 $('item-room').value=fallbackRoom(t);
 chooseOptions($('item-container'),[['','None'],...itemsInside().filter(v=>v.ID!==t.ID&&v.State==='installed'&&['chest','shelf'].includes(v.Kind)).map(v=>[v.ID,v.Name])]);
 $('item-container').value=t.Interior?.Container||'';
 $('house-arrange').disabled=!$('interior-edit').checked;
 $('house-install-item').disabled=t.State==='installed'||!t.Improvement;
 $('interior-menu').showModal();
}
wire('item-menu-open',openItemMenu);
wire('item-menu-close',()=>$('interior-menu').close());
wire('item-inspect',()=>{$('interior-menu').close();$('house-items').focus()});
const menuAction=(Value,extra={})=>houseAction(Value,{Target:workspaceChoice('house-items'),...extra});
wire('item-rename',async()=>{const name=prompt(tr('Rename possession'),selectedItem()?.Name||'');if(name)await menuAction('house-label-item',{Name:name})});
wire('item-favourite',()=>menuAction('house-item-state',{Name:'favourite',Reserve:!selectedItem()?.Favourite}));
wire('item-pin',async()=>{await menuAction('house-item-state',{Name:selectedItem()?.Pinned?'unpin':'pin'});$('interior-menu').close()});
wire('item-lock',()=>menuAction('house-item-state',{Name:selectedItem()?.Locked?'unlock':'lock'}));
wire('item-store',()=>menuAction('house-item-state',{Name:'store'}));
wire('item-give',()=>menuAction('house-give-item',{ID:workspaceChoice('house-visitor')}));
wire('item-use',()=>menuAction('house-material',{ID:workspaceChoice('house-visitor')}));
wire('item-recycle',async()=>{if(confirm(tr('Recycle this virtual object?')))await menuAction('house-recycle-item',{Reserve:true})});
wire('house-install-item',()=>menuAction('house-install',{X:500,Y:500}));
wire('house-arrange',()=>menuAction('house-position',{Name:$('item-room').value,Text:$('item-container').value,X:500,Y:500}));
function historyItems(){
 const filter=$('house-filter').value.toLowerCase();
 $('house-history').replaceChildren(...(currentHouse.Interior.History||[]).slice().reverse().map(h=>{
  const line=new Date(h.At*1000).toLocaleString()+' · '+(h.Name||tr('Owner'))+' · '+tr(houseLabels[h.Action]||h.Action)+(h.Object?' · '+tr(h.Object):'');
  return line.toLowerCase().includes(filter)?node('li',line):null;
 }).filter(Boolean));
}
function updateHouse(fill=false){
 if(houseLoading)return houseLoading;
 houseLoading=loadHouse(fill).finally(()=>houseLoading=null);
 return houseLoading;
}
async function loadHouse(fill=false){
 await localeReady;
 currentHouse=await hostWorld('house',{Other:houseID});
 const h=currentHouse,p=h.Structure;
 $('house-title').textContent=buildingName(p);
 $('house-name').placeholder=buildingName(p);
 const perks=h.Benefits;
 $('house-benefits').textContent=tr('Current benefits')+' · '+tr('Rest recovery')+' +'+perks.Recovery+' · '+tr('Decor slots')+' +'+perks.DecorSlots+(perks.Workshop?' · '+tr('Workshop access'):'');
 $('house-next').textContent=h.NextMaterials?tr('Next tier materials')+' · '+materialsSummary(h.NextMaterials)+' · '+tr('Rest recovery')+' +'+h.NextBenefits.Recovery+' · '+tr('Decor slots')+' +'+h.NextBenefits.DecorSlots+(h.NextBenefits.Workshop?' · '+tr('Workshop access'):''):tr('Highest tier reached');
 const sketch=buildingSprite(p);if(sketch)$('house-exterior').src=sketch.src;else $('house-exterior').src='/building.png?'+new URLSearchParams({kind:p.Kind,tier:p.Appearance?.Tier||1,variant:p.Appearance?.Variant||1,wear:worldWear(p)});
 $('house-owner').textContent=tr('Owner')+' · '+(tr(p.OwnerLabel||'Unoccupied'));
 $('house-technical').textContent=p.ID+' · ('+p.X+', '+p.Y+')';
 $('house-condition').textContent=h.Overall+'%';$('house-level').textContent=h.Condition.Level;$('house-comfort').textContent=h.Comfort+'%';
 $('house-components').replaceChildren(...Object.entries(h.Condition.Parts).flatMap(([k,v])=>{const value=node('dd');value.append(conditionBar(k,v));return [node('dt',k),value]}));
 const plan=p.Improvement;
 $('house-plan-status').replaceChildren(maintenanceSummary(h.Maintenance));
 $('house-improvement-list').replaceChildren(...itemsInside().filter(t=>t.Improvement).map(t=>{
  const row=node('li',tr(t.Name)+' · '+tr('Improvement level')+' '+t.Improvement.Level+' · '+tr('Build quality')+' '+t.Improvement.Quality+'%');
  row.append(conditionBar(t.Name,t.Improvement.Condition));return row;
 }));
 renderHelpers($('house-helper-choices'),h.Helpers,plan?.Helpers,p.ID);
 $('house-wear-step').hidden=h.Wear.Speed!==1200;
 $('house-improve').disabled=!!plan;$('house-help').disabled=!plan;$('house-cancel-improvement').disabled=!plan;
 chooseOptions($('house-plan'),(h.Plans||[]).map(p=>[p.Name,(p.Name.startsWith('upgrade/')?tr('Upgrade furniture')+' · '+tr(itemsInside().find(t=>t.ID===p.Name.slice(8))?.Name||p.Name):tr(p.Name.startsWith('object/')?itemsInside().find(t=>t.ID===p.Name.slice(7))?.Name||p.Name:p.Name))+' · '+Object.entries(p.Materials).map(([k,n])=>n+' × '+tr(k)).join(', ')]));
 $('house-usage').textContent=h.Space.Stored+'/'+h.Space.Storage;
 $('inventory-capacity').textContent=tr('Building storage')+' '+storageSlotUsage(h.Space.Stored,h.Space.Storage,h.Space.Reserved)+' · '+tr('Furniture space')+' '+h.Space.Footprint+' / '+h.Space.RoomSpace;
 $('storage-pools').replaceChildren(...storagePoolRows(h.Space.Categories).flatMap(([label,value])=>[node('dt',label),node('dd',value)]));
 const view={Recipes:h.Recipes,Objects:h.Depot,Projects:h.DestinationHouses};
 currentWorld=view;
 houseRecipes=h.Recipes||{};
 const localResidents=h.Residents||[];
 chooseOptions($('house-visitor'),localResidents.map(f=>[f.ID,f.Name]));
 visitChoices();
 chooseOptions($('house-loose'),(view.Objects||[]).filter(t=>!t.Actor&&!t.House&&t.State!=='buried').map(t=>[t.ID,t.Name]));
 chooseOptions($('house-items'),itemsInside().map(t=>[t.ID,tr(t.Name)+' · '+tr(t.State)+(t.Improvement?' · '+tr('Condition')+' '+t.Improvement.Condition+'% · '+tr('Build quality')+' '+t.Improvement.Quality+'%':'')]));
 chooseOptions($('house-transfer'),(view.Projects||[]).filter(q=>q.ID!==p.ID&&houseProject(q)).map(q=>[q.ID,q.Name]));
 $('house-occupants').replaceChildren(...(h.Occupants||[]).map(f=>{
  const li=node('li',f.Name+' · '+tr(f.Activity)+' ');
  const a=node('a','Interact');a.href='/?id='+encodeURIComponent(f.ID)+'#key='+encodeURIComponent(key);
  const b=node('button','Call outside');b.onclick=async()=>{await houseAction('house-outside',{ID:f.ID})};
  li.append(a,document.createTextNode(' '),b);return li;
 }));
 $('workshop-access').hidden=!h.Workshop;
 chooseOptions($('bench-recipe'),Object.entries(houseRecipes).filter(([,r])=>r.Workshop).map(([id,r])=>[id,r.Name]));
 if(!lastInspection||!itemsInside().some(t=>t.ID===lastInspection))lastInspection=$('house-items').value;
 setupStorageScope();
 paintInventory();
 if($('house-gallery').open)paintGallery();
 showHouseItem(lastInspection);
 $('house-projects').replaceChildren(...(h.Projects||[]).map(q=>node('li',tr(q.Name))));
 if(fill){$('house-variant').value=p.Appearance?.Variant||1;$('house-maintenance-permission').value=h.Interior.Maintenance||'';for(const name of ['target','preventive','urgent','critical'])$('house-'+name).value=h.Wear[name[0].toUpperCase()+name.slice(1)];$('house-speed').value=h.Wear.Speed;$('house-minimum').value=h.Wear.Minimum;$('house-name').value=p.Appearance?.CustomName||'';$('house-limit').value=h.Interior.Storage;$('house-capacity').value=h.Interior.Capacity;$('house-permission').value=h.Interior.Visitors;}
 historyItems();
 paintInterior(h);
}
function visitChoices(){
 const who=$('house-visitor').value;
 const choices=[...(currentWorld?.Objects||[]),...itemsInside()].filter(t=>!t.Hidden&&!t.Locked&&!t.Actor&&(!t.Owner||t.Owner===who)&&['available','stored'].includes(t.State));
 chooseOptions($('house-bring'),[['','None'],...choices.map(t=>[t.ID,t.Name])]);
}
$('house-visitor').onchange=visitChoices;
async function houseAction(Value,extra={}){
 await hostWorld(Value,{Other:houseID,...extra});
 if(houseLoading)await houseLoading.catch(()=>{});
 await updateHouse();
}
$('house-filter').oninput=()=>{if(currentHouse)historyItems()};
wire('house-refresh',()=>updateHouse(true));
wire('house-save',()=>houseAction('house-config',{Name:$('house-name').value,Reserve:true,Text:JSON.stringify({Storage:Number($('house-limit').value),Capacity:Number($('house-capacity').value),Visitors:$('house-permission').value,Maintenance:$('house-maintenance-permission').value})}));
wire('house-variant-save',()=>houseAction('house-appearance',{X:Number($('house-variant').value)}));
wire('house-enter',()=>houseAction('house-visit',{ID:workspaceChoice('house-visitor')}));
wire('visit-neighbour',()=>houseAction('visit-neighbour',{ID:workspaceChoice('house-visitor'),Target:$('house-bring').value}));
wire('house-store-visit',()=>houseAction('house-visit-store',{ID:workspaceChoice('house-visitor')}));
wire('bench-allow',()=>houseAction('house-workshop-access',{Target:workspaceChoice('house-visitor'),Reserve:true}));
wire('bench-revoke',()=>houseAction('house-workshop-access',{Target:workspaceChoice('house-visitor')}));
wire('bench-build',()=>hostWorld('build',{ID:workspaceChoice('house-visitor'),Name:workspaceChoice('bench-recipe'),Target:houseID}).then(()=>updateHouse()));
wire('house-store',()=>houseAction('house-store',{Target:workspaceChoice('house-loose'),ID:$('house-visitor').value}));
wire('house-take',()=>houseAction('house-take',{Target:workspaceChoice('house-items')}));
wire('house-improve',()=>houseAction('house-improve',{ID:$('house-visitor').value,Name:workspaceChoice('house-plan')}));
wire('house-help',()=>houseAction('house-help',{Hosts:selectedHelpers($('house-helper-choices'))}));
wire('house-cancel-improvement',()=>houseAction('house-cancel-improvement'));
wire('house-wear-step',()=>houseAction('house-wear-step'));
wire('house-wear-save',()=>houseAction('house-wear',{Text:JSON.stringify({Speed:Number($('house-speed').value),Minimum:Number($('house-minimum').value),Target:Number($('house-target').value),Preventive:Number($('house-preventive').value),Urgent:Number($('house-urgent').value),Critical:Number($('house-critical').value)})}));
wire('house-eat',()=>hostWorld('eat',{ID:workspaceChoice('house-visitor'),Other:workspaceChoice('house-items')}).then(()=>updateHouse()));
wire('house-remove-item',async()=>{
 if(confirm(tr('Permanently remove the selected virtual object?')))await hostWorld('remove',{Other:workspaceChoice('house-items'),Text:'remove virtual object',Reserve:true});
 await updateHouse();
});
wire('house-clear',async()=>{if(confirm(tr('Clear this activity history?')))await houseAction('house-clear-history')});
wire('house-backup',()=>{
 const link=node('a');
 link.href=URL.createObjectURL(new Blob([JSON.stringify(currentHouse,null,2)],{type:'application/json'}));
 link.download='familiar-private-house-'+houseID+'.json';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),1000);
});
wire('house-delete',async()=>{
 if(!confirm(tr('Remove this house using the selected contents policy?')))return;
 await hostWorld('house-remove',{Other:houseID,Name:$('house-removal').value,Target:$('house-transfer').value,Reserve:true,Text:'remove house'});
 location.assign('/?world=1#key='+encodeURIComponent(key));
});
wire('house-move',()=>hostWorld('move',{Other:houseID,X:Number($('house-x').value),Y:Number($('house-y').value)}).then(()=>updateHouse()));
if(houseID){
 $('refresh').onclick=()=>updateHouse(true).catch(e=>$('notice').textContent=tr(e.message));
 $('house-page').hidden=false;
 $('overview').classList.add('house-hidden');
 for(const section of document.querySelectorAll('main > details,main > section:not(#house-page)'))section.classList.add('house-hidden');
 updateHouse(true).catch(e=>$('notice').textContent=tr(e.message));
 setInterval(()=>{
  if(!document.hidden&&!dragging&&!$('interior-menu').open&&!$('artwork-dialog').open&&!document.activeElement.matches('input,select,textarea'))updateHouse().catch(()=>{});
 },2200);
 setInterval(animateInterior,165);
}

const cleanupFields={Loose:'limit-loose',Materials:'limit-materials',Electronics:'limit-electronics',Food:'limit-food',Toys:'limit-toys',Decorations:'limit-decorations',Pixels:'limit-pixels',Buried:'limit-buried',Stored:'limit-stored',RetentionHours:'retention',SocialMinutes:'social-frequency',Automatic:'auto-cleanup',HideObjects:'hide-world',DisableLifecycleRecycling:'lifecycle-recycling'};
const num=id=>Number($(id).value);
function loadClutter(v){
 for(const [k,id] of Object.entries(cleanupFields)){
  if(typeof v[k]==='boolean')$(id).checked=v[k];else $(id).value=v[k]??0;
 }
}
$('cleanup-panel').ontoggle=async()=>{
 if(!$('cleanup-panel').open)return;
 const v=await hostWorld('list');
 loadClutter(v.Clutter);
 $('cleanup-report').textContent=tr('Loose objects')+' · '+v.Cleanup.Loose+'/'+v.Clutter.Loose+' · '+tr('Protected')+' '+v.Cleanup.Protected;
};
wire('clutter-save',()=>hostWorld('clutter-settings',{Text:JSON.stringify(Object.fromEntries(Object.entries(cleanupFields).map(([k,id])=>[k,$(id).type==='checkbox'?$(id).checked:num(id)])))}).then(loadClutter));
const cleanupRequest=()=>({Name:$('cleanup-kind').value,...pos()});
wire('cleanup-preview',async()=>{
 currentCleanup={...cleanupRequest()};
 const v=await hostWorld('cleanup-preview',currentCleanup);
 currentCleanup.Text=v.Token;
 $('cleanup-report').textContent=tr('Eligible objects')+' · '+v.Count+' · '+tr('Protected')+' · '+v.Protected;
});
wire('cleanup-apply',async()=>{
 if(!currentCleanup)throw Error(tr('Review the cleanup preview.'));
 if(!confirm(tr('Apply the reviewed cleanup?')))return;
 await hostWorld('cleanup',{...currentCleanup,Reserve:true});
 currentCleanup=null;
 $('cleanup-report').textContent=tr('Cleanup applied.');
 await workspace();
});
if(cleanupOpen){$('worldview').open=true;$('cleanup-panel').open=true;}
wire('world-recycle-fragment',async()=>{
 const item=worldData?.Objects?.find(t=>t.ID===workspaceChoice('worlditems'));
 const state=worldData?.Recycling?.[item?.ID];
 if(!state||state.Reason)throw Error(tr(state?.Reason||'Insufficient permissions'));
 if(!confirm(tr('Permanently recycle this fragment into pigments?')))return;
 await worldAction('pigment-recycle',{ID:item.Owner||'',Target:item.ID,Reserve:true,Text:'recycle fragment into pigments'},false);
});
wire('recycle-object',async()=>{
 if(confirm(tr('Recycle this virtual object?')))await worldAction('recycle',{Other:workspaceChoice('worlditems'),Text:'recycle virtual object'},false);
});
wire('favourite-object',()=>worldAction('favourite',{Other:workspaceChoice('worlditems'),Reserve:$('favourite-on').checked},false));
wire('look-house',()=>{location.assign(houseLink(workspaceChoice('projects')))});
wire('gift-offer',()=>worldAction('gift-offer',{Other:workspaceChoice('worlditems'),Target:workspaceChoice('helper')}));
function listGiftOffers(v){
 const list=$('gift-offers');list.replaceChildren();
 for(const g of (v.Gifts||[]).filter(g=>g.To===focus||g.From===focus)){
  const li=node('p',petName(g.From)+' → '+petName(g.To)+' · '+g.Name+' · '+tr(g.Phase));
  if(g.Phase==='offered'&&g.To===focus){
   for(const [label,Reserve] of [['Accept gift',true],['Decline gift',false]]){
    const b=node('button',label);b.onclick=async()=>{try{await worldAction('gift-respond',{Target:g.From,Other:g.Object,Reserve});}catch(e){$('notice').textContent=tr(e.message)}};
    li.append(b);
   }
  }
  list.append(li);
 }
}
const patchConfig={Enabled:'pixel-auto',ScreenConsent:'pixel-screen-consent',Source:'pixel-source',Colour:'pixel-colour',Size:'pixel-size',Stored:'pixel-house',Interval:'pixel-interval'};
$('pixel-panel').ontoggle=async()=>{
 if(!$('pixel-panel').open)return;
 const v=await hostWorld('list'),cfg=v.PixelCollection;
 for(const [k,id] of Object.entries(patchConfig)){
  if(typeof $(id).checked==='boolean'&&$(id).type==='checkbox')$(id).checked=!!cfg[k];else $(id).value=cfg[k];
 }
 $('patch-status').textContent=tr('Eligible saved patches')+' · '+(v.Sources.image||0)+' / '+(v.Sources.wallpaper||0);
 await refreshPixelStatus();
};
wire('pixel-save',async()=>{await hostWorld('pixel-config',{Text:JSON.stringify(Object.fromEntries(Object.entries(patchConfig).map(([k,id])=>[k,$(id).type==='checkbox'?$(id).checked:k==='Source'||k==='Colour'?$(id).value:num(id)])))});await refreshPixelStatus();});
wire('patch-source',async()=>{
 const f=$('fragmentimage').files[0],n=num('pixel-size'),Name=$('pixel-source').value;
 if(!f||!f.type.startsWith('image/')||f.size>20*1024*1024||!['image','wallpaper'].includes(Name))throw Error(tr('Select an image and choose image or wallpaper.'));
 if(!confirm(tr('Allow the familiar to sample this selected image?')))return;
 const bmp=await createImageBitmap(f);
 try{
  if(bmp.width>12000||bmp.height>12000)throw Error(tr('Choose a smaller image.'));
  const canvas=node('canvas');canvas.width=canvas.height=n;
  const patches=[];
  for(const [i,[x,y]] of [[.16,.27],[.38,.72],[.78,.53],[.62,.18],[.87,.86],[.5,.5]].entries()){
   const w=Math.min(n,bmp.width),h=Math.min(n,bmp.height);
   const RGB=sampleOpaqueFragment(canvas,bmp,Math.floor((bmp.width-w)*x),Math.floor((bmp.height-h)*y),w,h);
   patches.push({Size:n,RGB,X:180+110*i,Y:420+180*(i%3)});
  }
  await hostWorld('pixel-source',{Name,Reserve:true,Text:JSON.stringify(patches)});
  $('patch-status').textContent=tr('Eligible saved patches')+' · '+patches.length;
 }finally{bmp.close()}
});


$('pixel-source').addEventListener('change',()=>{
 if($('pixel-source').value==='screen')$('pixel-size').value='8';
});
function showPixelStatus(v){
 const screen=$('pixel-source').querySelector('[value=screen]');
 screen.disabled=!v.ScreenSupported;
 $('pixel-consent-row').hidden=!v.ScreenSupported;
 $('android-screen-permission').hidden=!(v.ScreenPermission&&v.ScreenConsent&&v.Source==='screen');
 const time=at=>at?new Date(at*1000).toLocaleString():tr('None');
 const rows=[['Autonomous pixel collection',tr(v.Enabled?'Enabled':'Disabled')],['Eligible source',tr(v.Source)],['Source available',tr(v.Available?'Yes':'No')],['Eligible saved patches',v.Eligible],['Fragment count',v.Count],['Last collection attempt',time(v.LastAttempt)],['Last successful collection',time(v.LastSuccess)],['Collection status',tr(v.Reason||'Waiting for a collection attempt.')]];
 $('pixel-status').replaceChildren(...rows.flatMap(([k,v])=>[node('dt',k),node('dd',String(v))]));
}
const refreshPixelStatus=()=>hostWorld('pixel-status').then(showPixelStatus);
wire('pixel-request',async()=>{if(!focus)throw Error(tr('Select a familiar first.'));showPixelStatus(await hostWorld('pixel-request',{ID:focus}));await refresh()});
wire('pixel-diagnostics',refreshPixelStatus);
setInterval(()=>{if($('pixel-panel').open&&!document.hidden)refreshPixelStatus().catch(()=>{})},4500);

let displaySettings;
function checkFamiliarDisplays(){
 const selected=displaySettings?.Habitat.Residents?.[$('desktop-resident').value]||[];
 for(const option of $('desktop-limits').options)option.selected=selected.includes(option.value);
}
async function refreshDesktopHabitat(){
 displaySettings=await call('desktop-habitat');
 const s=displaySettings,d=s.Displays||[];
 $('desktop-mode').value=s.Habitat.Mode;
 const options=d.map((m,i)=>[m.ID,(i+1)+' · '+m.Name+' · '+(m.ResolutionX||m.Width)+' × '+(m.ResolutionY||m.Height)+' · ('+m.X+', '+m.Y+')'+(m.DPI?' · '+Math.round(m.DPI/96*100)+'%':'')+(m.Primary?' · '+tr('Primary monitor'):'')]);
 for(const id of ['desktop-monitors','desktop-limits'])chooseOptions($(id),options);
 for(const option of $('desktop-monitors').options)option.selected=(s.Habitat.Displays||[]).includes(option.value);
 const summary=local||await call('status');
 chooseOptions($('desktop-resident'),[['','None'],...(summary.Residents||[]).map(f=>[f.ID,f.Name])]);
 checkFamiliarDisplays();
 $('desktop-topology').textContent=d.length?tr('Disconnected choices fall back to an available monitor.'):tr('Start the desktop companion interface to detect monitors.');
}
$('desktop-resident').onchange=checkFamiliarDisplays;
$('desktop-habitat').ontoggle=()=>{if($('desktop-habitat').open)refreshDesktopHabitat().catch(e=>$('notice').textContent=tr(e.message))};
wire('desktop-refresh',refreshDesktopHabitat);
wire('desktop-identify',()=>call('desktop-identify'));
wire('desktop-save',async()=>{
 const choices=id=>[...$(id).selectedOptions].map(o=>o.value);
 const Residents={...displaySettings?.Habitat.Residents},id=$('desktop-resident').value;
 if(id){const options=choices('desktop-limits');if(options.length)Residents[id]=options;else delete Residents[id]}
 const Mode=$('desktop-mode').value,Displays=choices('desktop-monitors');
 await call('desktop-habitat-save',{Text:JSON.stringify({Mode,Displays,Residents})});
 await refreshDesktopHabitat();
 $('notice').textContent=tr('Monitor habitat saved.');
});
if(locationArgs.has('habitat'))$('desktop-habitat').open=true;

async function updateCommunity(fill=false){
 await localeReady;
 const view=await hostWorld('community');
 if(fill){
  $('community-autonomous').checked=view.Settings.Autonomous;
  $('community-limit').value=view.Settings.Limit;
 }
 const groups={homes:[],communal:[],projects:[]};
 for(const b of view.Buildings||[]){
  const entry=node('article',undefined,'building-card'),name=node('h3',buildingName(b));
  const link=node('a',b.Finished?'Open house':'Inspect construction','open-building');
  link.href=b.Finished?houseLink(b.ID):'/?world=1&object='+encodeURIComponent(b.ID)+'#key='+encodeURIComponent(key);
  link.setAttribute('aria-label',link.textContent+' · '+name.textContent);
  const owner=b.Public?tr('Community'):b.Kind==='workbench'?'':b.Assigned?tr('Assigned home'):tr('Unassigned home');
  const assignment=[owner,b.Public?'':b.Owner,b.OwnerAway&&!b.Public?tr('Owner away'):''].filter(Boolean);
  entry.append(name);
  if(assignment.length)entry.append(node('small',assignment.join(' · ')));
  if(b.Finished){
   const presence=b.Occupants?tr('Current occupants')+' '+b.Occupants:tr('Currently empty');
   entry.append(node('small',presence+' · '+tr('Building storage')+' '+storageSlotUsage(b.Stored,b.Capacity)),conditionBar('Condition',b.Overall),maintenanceSummary(b.Maintenance));
   for(const e of (b.History||[]).slice(-3).reverse())entry.append(node('small',[e.Name,tr(houseLabels[e.Action]||e.Action),tr(e.Object)].filter(Boolean).join(' · ')));
  }else entry.append(node('small','Under construction'));
  entry.append(link);
  groups[!b.Finished?'projects':b.Public||b.Kind==='workbench'?'communal':'homes'].push(entry);
 }
 const container=$('community-buildings');
 for(const [id,title] of [['homes','Private homes'],['communal','Communal buildings'],['projects','Active projects']]){
  const storage='building-group-'+id;
  let group=document.getElementById(storage);
  if(!group){
   group=node('details',undefined,'building-group');group.id=storage;
   group.open=localStorage.getItem(storage)!=='closed';
   group.ontoggle=()=>localStorage.setItem(storage,group.open?'open':'closed');
   group.append(node('summary',title),node('div',undefined,'building-group-cards'));
   group.firstElementChild.onclick=()=>localStorage.setItem(storage,group.open?'closed':'open');
   container.append(group);
  }
  group.firstElementChild.textContent=tr(title)+' · '+groups[id].length;
  group.lastElementChild.replaceChildren(...(groups[id].length?groups[id]:[node('p','Nothing here yet.')]));
 }
}
$('community-panel').ontoggle=()=>{
 if($('community-panel').open)updateCommunity(true).catch(e=>$('community-error').textContent=tr(e.message));
};
wire('community-save',async()=>{
 await hostWorld('community-settings',{Text:JSON.stringify({Autonomous:$('community-autonomous').checked,Limit:Number($('community-limit').value)})});
 await updateCommunity(true);
});
setInterval(()=>{
 const section=$('buildings');
 if(!houseID&&!document.hidden&&section.getClientRects().length&&!section.contains(document.activeElement)&&section.getBoundingClientRect().top<innerHeight)updateCommunity().catch(()=>{});
},6500);
if(!houseID){
 const refreshBuildings=()=>updateCommunity().catch(e=>$('community-error').textContent=tr(e.message));
 refreshBuildings();
 addEventListener('familiar-language',refreshBuildings);
 if(locationArgs.has('buildings'))document.getElementById('buildings').scrollIntoView();
}

$('house-gallery').ontoggle=()=>{if($('house-gallery').open)paintGallery()};

let tripSettingsHost='';
const travelFields={
 Enabled:'travel-enabled',Paused:'travel-paused',Resources:'travel-resources',Accept:'travel-accept',
 Social:'travel-social',Explore:'travel-explore',AcceptLeisure:'travel-leisure',AutoReturn:'travel-return',AllowUnknownBattery:'travel-unknown-battery',MaximumVisitors:'travel-limit',
 MinimumBattery:'travel-minimum',DurationMinutes:'travel-duration',CooldownSeconds:'travel-cooldown'
};
function pairedChoices(includeLocal=false){
 return [...(fleet?.Online||[]).filter(s=>includeLocal||s.Host.ID!==local?.Host.ID).map(s=>[s.Host.ID,s.Host.Name]),
  ...(fleet?.Offline||[]).map(s=>[s.ID,s.Name+' · '+tr('offline')])];
}
function selectedOptions(id){return [...$(id).selectedOptions].map(o=>o.value)}
function setAllowed(id,choices,saved){
 chooseOptions($(id),choices);
 for(const opt of $(id).options)opt.selected=saved?.includes(opt.value)||false;
}
async function travelOverview(fill=false){
 await localeReady;
 if(!fleet)return;
 const hostBox=$('travel-host');
 const online=(fleet.Online||[]).map(s=>[s.Host.ID,s.Host.Name]);
 chooseOptions(hostBox,online);
 const via=hostBox.value||local.Host.ID;
 hostBox.value=via;
 if(fill||tripSettingsHost!==via){
  const v=await call('travel-host',{Via:via});
  if(hostBox.value!==via)return;
  tripSettingsHost=via;
  for(const [key,id] of Object.entries(travelFields)){
   const el=$(id);if(el.type==='checkbox')el.checked=v.Settings[key];else el.value=v.Settings[key];
  }
  setAllowed('travel-allowed',pairedChoices(true).filter(([id])=>id!==via),v.Settings.Allowed);
  $('travel-profile').value=JSON.stringify(v.Profile,null,2);
 }
 const hosts=(fleet.Online||[]).map(s=>{
  const row=node('li');row.append(node('strong',s.Host.Name));
  if(s.Travel)row.append(node('small',tr(s.Travel.Accept?'Accepts autonomous visitors':'Closed to autonomous visitors')+' · '+s.Travel.Visitors+'/'+s.Travel.Maximum));
  if(s.HabitatResources?.length)row.append(node('small',s.HabitatResources.map(r=>materialName(r.Kind)+' '+r.Available).join(' · ')));
  return row;
 });
 for(const off of fleet.Offline||[])hosts.push(node('li',off.Name+' · '+tr('offline')));
 $('travel-hosts').replaceChildren(...hosts);
 const residents=(fleet.Online||[]).flatMap(s=>(s.Residents||[]).map(f=>{
  const row=node('li');row.append(node('strong',f.Name+' · '+s.Host.Name));
  const t=f.Expedition;
  if(!t)return row;
  row.append(node('small',[tr(t.Phase),tr(t.Motivation),t.Destination?name(t.Origin)+' → '+name(t.Destination):''].filter(Boolean).join(' · ')));
  if(t.Project)row.append(node('small',tr('Project')+' · '+t.Project.slice(0,8)));
  if(t.Collected)row.append(node('small',tr('Collected supplies')+' · '+materialsSummary(t.Collected)));
  if(t.ReturnAt&&t.Phase==='Visiting')row.append(node('small',tr('Return destination')+' · '+name(t.Origin)+' · '+new Date(t.ReturnAt*1000).toLocaleString()));
  if(t.Blocked)row.append(node('small',tr(t.Blocked)));
  if(['Planned','Visiting','Interrupted'].includes(t.Phase)){
   const button=node('button',t.Phase==='Planned'?'Cancel planned expedition':'Recall familiar');
   button.onclick=async()=>{
    button.disabled=true;
    try{await call('travel-recall',{ID:f.ID,Value:t.Phase==='Planned'?'cancel':''});await refresh();await travelOverview();}
    catch(e){$('travel-error').textContent=tr(e.message);button.disabled=false;}
   };
   row.append(button);
  }
  return row;
 }));
 $('travel-residents').replaceChildren(...residents);
}
$('travel-host').onchange=()=>travelOverview(true).catch(e=>$('travel-error').textContent=tr(e.message));
$('travel-panel').ontoggle=()=>{if($('travel-panel').open)travelOverview(true).catch(e=>$('travel-error').textContent=tr(e.message));};
wire('travel-save',async()=>{
 const Via=$('travel-host').value;
 const cfg=Object.fromEntries(Object.entries(travelFields).map(([key,id])=>[key,$(id).type==='checkbox'?$(id).checked:Number($(id).value)]));
 cfg.Allowed=selectedOptions('travel-allowed');
 await call('travel-host',{Via,Value:'travel-settings',Text:JSON.stringify(cfg)});
 await refresh();await travelOverview(true);
});
wire('travel-profile-preset',async()=>{
 await call('travel-host',{Via:$('travel-host').value,Value:'resource-profile',Name:$('travel-preset').value});
 await refresh();await travelOverview(true);
});
wire('travel-profile-save',async()=>{
 const Text=JSON.stringify(JSON.parse($('travel-profile').value));
 await call('travel-host',{Via:$('travel-host').value,Value:'resource-profile',Text});
 await refresh();await travelOverview(true);
});
for(const [id,pause] of [['travel-pause-all',true],['travel-resume-all',false]])wire(id,async()=>{
 const responses=await Promise.allSettled((fleet.Online||[]).map(s=>call('travel-host',{Via:s.Host.ID,Value:'pause',Reserve:pause})));
 const unreached=[...(fleet.Offline||[]).map(s=>s.Name),...responses.flatMap((r,i)=>r.status==='rejected'?[fleet.Online[i].Host.Name]:[])];
 $('travel-error').textContent=unreached.length?tr('Settings could not reach')+' '+unreached.join(', '):tr(pause?'Autonomous travel paused on connected hosts':'Autonomous travel resumed on connected hosts');
 await refresh();await travelOverview(true);
});
async function familiarTravel(){
 if(!focus||!fleet)return;
 const ID=focus,v=await call('world',{ID,Value:'travel'});
 if(ID!==focus)return;
 $('personal-travel-enabled').checked=v.Personal.Enabled;
 $('personal-travel-resources').checked=v.Personal.Resources;
 $('personal-travel-social').checked=v.Personal.Social;
 $('personal-travel-explore').checked=v.Personal.Explore;
 const host=fleet.Online.find(s=>s.Residents?.some(f=>f.ID===focus))?.Host.ID;
 setAllowed('personal-travel-allowed',pairedChoices(true).filter(([id])=>id!==host),v.Personal.Allowed);
 $('host-knowledge').replaceChildren(...(v.Knowledge||[]).map(p=>node('li',p.Name+' · '+(p.Resources||[]).map(materialName).join(', '))));
}
$('personal-travel').ontoggle=()=>{if($('personal-travel').open)familiarTravel().catch(e=>$('notice').textContent=tr(e.message));};
wire('personal-travel-save',async()=>{
 await call('world',{ID:focus,Value:'travel-personal',Text:JSON.stringify({Enabled:$('personal-travel-enabled').checked,Resources:$('personal-travel-resources').checked,Social:$('personal-travel-social').checked,Explore:$('personal-travel-explore').checked,Allowed:selectedOptions('personal-travel-allowed')})});
 await familiarTravel();
});
setInterval(()=>{
 if($('travel-panel').open&&!document.hidden&&!$('travel-panel').contains(document.activeElement))travelOverview().catch(()=>{});
},6500);

let hostDirectory;
const hostAdmin=(Action,more={})=>call(Action,more);
async function loadHostDirectory(fill=false){
 await localeReady;
 const state=await hostAdmin('host-management');
 hostDirectory=state;
 const h=state.Local;
 $('identity-fingerprint').textContent=[h.ID,h.Platform,h.Hostname,h.Board,h.Address].filter(Boolean).join(' · ');
 $('identity-warning').textContent=tr(state.Conflicting?'Duplicate host identity quarantined':state.RestorePending?'Restart to apply the encrypted checkpoint':state.RestoreHeld?'Restored identity is awaiting activation':state.Retired?'This host is retired':'');
 $('identity-activate').hidden=!(state.Conflicting||state.RestoreHeld)||state.RestorePending;
 if(fill){
  $('identity-name').value=h.Name;
  $('identity-role').value=h.Role;
  $('identity-habitat').value=h.Habitat||'';
 }
 const rows=(state.Trusted||[]).map(p=>{
  const row=node('li'),details=node('small',[
   tr(p.Conflicting?'Identity conflict':p.Online?'Online':'Offline'),p.Identity.Platform,p.Identity.Board,p.Identity.Habitat,
   p.LastSeen?new Date(p.LastSeen*1000).toLocaleString():tr('Never verified'),p.ID
  ].filter(Boolean).join(' · '));
  const revoke=node('button',p.Online?'Retire this host':'Remove retired offline host');
  revoke.disabled=p.Conflicting;
  revoke.onclick=async()=>{
   if(!confirm(tr(p.Online?'Evacuate this host and clear its home reservations first. Retire this installation?':'Only remove a retired installation you have already evacuated and permanently stopped. Confirm removal?')))return;
   revoke.disabled=true;
   const action=p.Online?'host-revoke':'host-prune-offline';
   const confirmation=(p.Online?'retire ':'evacuated and stopped ')+p.ID;
   try{await hostAdmin(action,{ID:p.ID,Text:confirmation});await refresh();await loadHostDirectory();}
   catch(e){$('identity-message').textContent=tr(e.message);revoke.disabled=false}
  };
  row.append(node('strong',p.Name),details,revoke);return row;
 });
 $('trusted-host-directory').replaceChildren(...rows);
 $('retired-host-directory').replaceChildren(...(state.Revoked||[]).map(p=>{
  const row=node('li',p.ID+' · '+new Date(p.At*1000).toLocaleString()),button=node('button','Invite a fresh replacement');
  button.onclick=async()=>{
   if(!confirm(tr('The replacement will have a new host identity. Create its invitation?')))return;
   try{$('paircode').value=JSON.stringify(await hostAdmin('host-replacement-invite',{ID:p.ID,Text:'replace '+p.ID}));$('paircode').closest('details').open=true;$('paircode').select();}
   catch(e){$('identity-message').textContent=tr(e.message)}
  };
  row.append(button);return row;
 }));
}
function downloadIdentity(data,name){
 if(window.FamiliarPrivateDocuments){
  window.FamiliarPrivateDocuments.save(name.includes('retirement')?'retirement':'identity',JSON.stringify(data));
  return;
 }
 const url=URL.createObjectURL(new Blob([JSON.stringify(data)],{type:'application/json'})),link=node('a');
 link.href=url;link.download=name;link.click();setTimeout(()=>URL.revokeObjectURL(url),500);
}
$('host-directory').ontoggle=()=>{if($('host-directory').open)loadHostDirectory(true).catch(e=>$('identity-message').textContent=tr(e.message))};
wire('identity-save',async()=>{
 await hostAdmin('host-identity',{Name:$('identity-name').value,Value:$('identity-role').value,Target:$('identity-habitat').value});
 await refresh();await loadHostDirectory(true);
});
wire('retirement-import',async()=>{
 const f=$('retirement-file').files[0];if(!f||f.size>4096)throw Error('Choose a valid retirement proof');
 await hostAdmin('host-revoke-ticket',{Text:await f.text()});$('retirement-file').value='';
 await refresh();await loadHostDirectory();
});
wire('retirement-export',async()=>{
 if(!hostDirectory||!confirm(tr('Permanently retire this empty installation and save proof?')))return;
 const r=await hostAdmin('host-retire-local',{Text:'retire '+hostDirectory.Local.ID});
 downloadIdentity(r,'familiar-host-retirement.json');await loadHostDirectory();
});
wire('identity-backup',async()=>{
 const input=$('identity-password'),password=input.value;input.value='';
 const backup=await hostAdmin('identity-backup',{Reason:password});
 downloadIdentity(backup,'familiar-identity.encrypted.json');
});
wire('identity-restore',async()=>{
 const f=$('identity-file').files[0],input=$('identity-password'),password=input.value;
 if(!f||f.size>3*1024*1024)throw Error('Choose a valid identity backup');
 if(!confirm(tr('Stage identity restoration into this empty installation?')))return;
 input.value='';
 await hostAdmin('identity-restore',{Value:'restore empty host',Text:await f.text(),Reason:password});
 $('identity-file').value='';await loadHostDirectory();
});
wire('identity-activate',async()=>{
 if(!hostDirectory||!confirm(tr('Confirm that the other installation has stopped.')))return;
 await hostAdmin('identity-activate',{Text:'activate '+hostDirectory.Local.ID});
 await refresh();await loadHostDirectory();
});

async function loadPrinter(fill=false){
 await localeReady;
 const current=await hostAdmin('print-status'),s=current.Settings;
 if(fill){
  $('printer-socket').value=s.Socket;
  $('printer-enabled').checked=s.Enabled;
  $('printer-auto').checked=s.Autonomous;
  $('printer-art').checked=s.AllowArt;
  $('printer-quota').value=s.DailyLimit;
  $('printer-cooldown').value=s.CooldownSeconds;
 }
 $('familiar-printer-status').textContent=tr(current.Service)+' · '+current.Today+'/'+s.DailyLimit+(current.Last?' · '+tr(current.Last.Result):'');
 chooseOptions($('print-resident'),[['','Habitat'],...(local?.Residents||[]).map(f=>[f.ID,f.Name])]);
}
$('familiar-printer').ontoggle=()=>{if($('familiar-printer').open)loadPrinter(true).catch(e=>$('familiar-printer-status').textContent=tr(e.message))};
wire('printer-config',async()=>{
 await hostAdmin('print-config',{Text:JSON.stringify({Socket:$('printer-socket').value,Enabled:$('printer-enabled').checked,Autonomous:$('printer-auto').checked,AllowArt:$('printer-art').checked,DailyLimit:Number($('printer-quota').value),CooldownSeconds:Number($('printer-cooldown').value)})});
 await loadPrinter(true);
});
wire('printer-probe',()=>loadPrinter());
wire('printer-manual',async()=>{
 if(!confirm(tr('Send a novelty print to the local Printstation?')))return;
 await hostAdmin('print-novelty',{Reserve:true,ID:$('print-resident').value,Value:$('print-kind').value,Text:$('print-text').value});
 await loadPrinter();
});
wire('printer-consent',async()=>{
 const ID=$('print-resident').value;
 if(!ID)throw Error('Select a familiar first.');
 await hostAdmin('print-consent',{ID,Reserve:$('print-consent').checked});
});
