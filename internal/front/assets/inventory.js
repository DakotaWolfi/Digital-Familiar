'use strict';

const fragmentSelection=new Set();
let inspectedArtwork='';
const inventoryKinds={
 materials:['wood','stone','metal','cloth','unknown'],
 treasures:['crystal','rare collectible'],
 electronics:['component','board','led chip','sensor','switch','connector','display component','processor','memory chip','cooling component','radio component','camera component','motor','magnet','legacy component','led','radio','circuit','robot','sign'],
 food:['cookie','biscuit','fruit','food bowl','moonberry','treat'],
 toys:['ball','puzzle','cushion'],
};
function inventoryCategory(t){
 if(t.Kind==='pixel'||t.Kind==='painting')return 'artwork';
 if(t.State==='installed')return 'furniture';
 return Object.keys(inventoryKinds).find(k=>inventoryKinds[k].includes(t.Kind))||'possessions';
}
function inventoryIcon(t,extent=48){
 if(t.PaintPNG){
  const img=node('img',undefined,'fragment-image');
  img.alt='';img.width=extent;img.height=Math.round(extent*(t.PixelHeight||t.PixelSize)/t.PixelSize);
  img.src='data:image/png;base64,'+t.PaintPNG;
  return img;
 }
 const cv=node('canvas');cv.width=cv.height=extent;cv.setAttribute('aria-hidden','true');
 const c=cv.getContext('2d');
 if(t.Kind==='pixel'||t.Kind==='painting'){
  cv.className='fragment-image';
  const source=pixelSource(t);
  if(source){
   const scale=Math.max(1,Math.floor(extent/Math.max(source.width,source.height)));
   cv.width=source.width*scale;cv.height=source.height*scale;
   pixelArt(c,t,cv.width/2,cv.height/2,Math.max(cv.width,cv.height));
  }
 }else{
  c.save();c.translate(extent/2,extent/2);c.scale(1.3,1.3);
  window.drawWorldObject(c,{...t,Hidden:false,State:'available'},0,0,performance.now());
  c.restore();
 }
 return cv;
}
function inventoryRows(items=itemsInside()){
 const lookup=new Map(items.map(t=>[t.ID,t]));
 const grouped=new Set();
 const rows=[];
 for(const stack of currentHouse?.InventoryGroups||[]){
  const ids=stack.IDs.filter(id=>lookup.has(id));
  if(!ids.length)continue;
  ids.forEach(id=>grouped.add(id));
  rows.push({item:lookup.get(ids[0]),ids});
 }
 const decorations=new Map();
 for(const item of lookup.values()){
  if(grouped.has(item.ID))continue;
  if(item.Kind==='decoration'&&!item.Gift&&!item.Locked&&!item.Hidden&&!item.Actor&&!item.ReservedFor&&!item.SupplyFor&&!item.Favourite){
   const key=JSON.stringify([item.Name,item.State,item.Durability,item.Improvement||null]);
   if(decorations.has(key)){decorations.get(key).ids.push(item.ID);continue;}
   const group={item,ids:[item.ID]};
   decorations.set(key,group);
   rows.push(group);
   continue;
  }
  rows.push({item,ids:[item.ID]});
 }
 return rows;
}
const isStorageFurniture=t=>!!currentHouse?.Containers?.[t?.ID];
const ownerOf=t=>t.OwnerLabel||tr(t.Owner?'Owner away':'Unowned');
const itemPlace=t=>tr(roomNames[fallbackRoom(t)]);
const sourceOf=t=>tr(t.PixelSource||t.ResourceOrigin||(t.Discovered?'World discovery':t.CraftedBy?'Workshop':'Placed in the world'));
const conditionOf=t=>t.Improvement?.Condition??t.Durability??100;
const reservationOf=t=>t.Actor?tr('In use')+' · '+knownResidentName(t.Actor):tr(t.ReservedFor||t.SupplyFor?'Reserved for a project':'None');
function storageScope(){
 const id=$('inventory-container').value;
 return itemsInside().filter(t=>!id||id==='room'&&!t.Interior?.Container||t.Interior?.Container===id);
}
function setupStorageScope(){
 const boxes=itemsInside().filter(isStorageFurniture);
 chooseOptions($('inventory-container'),[['','Entire building'],['room','Outside containers'],...boxes.map(t=>[t.ID,tr(t.Name)+' · '+itemPlace(t)])]);
}
function openStorage(id){
 $('inventory-container').value=id;
 $('inventory-category').value='';
 $('inventory-filter').value='';
 paintInventory();
 $('inventory-container').focus();
 $('inventory-title').scrollIntoView({block:'start'});
}
let inventoryRender='';
function paintInventory(){
 if(!currentHouse)return;
 const category=$('inventory-category').value, filter=$('inventory-filter').value.trim().toLocaleLowerCase(), sort=$('inventory-sort').value;
 const scope=storageScope(),lookup=new Map(scope.map(t=>[t.ID,t])),groups=inventoryRows(scope);
 const box=currentHouse.Containers?.[$('inventory-container').value];
 $('inventory-breakdown').textContent=tr('Items')+' '+scope.length+' · '+tr('Inventory groups')+' '+groups.length+(box?' · '+tr('Container slots')+' '+box.Stored+' / '+box.Capacity:'');
 const rows=groups.filter(({item,ids})=>(!category||inventoryCategory(item)===category)&&
  (!filter||ids.some(id=>{const t=lookup.get(id);return [t.Name,t.Kind,t.OwnerLabel,t.State,itemPlace(t),sourceOf(t)].some(s=>tr(s||'').toLocaleLowerCase().includes(filter))})));
 rows.sort((a,b)=>{
  const byName=tr(a.item.Name).localeCompare(tr(b.item.Name),uiLanguage);
  if(sort==='quantity')return b.ids.length-a.ids.length||byName;
  if(sort==='recent')return (b.item.Touched||b.item.Created)-(a.item.Touched||a.item.Created)||byName;
  if(sort==='condition')return conditionOf(a.item)-conditionOf(b.item)||byName;
  return byName;
 });
 const list=$('inventory-results');
 list.dataset.view=$('inventory-view').value;
 const signature=JSON.stringify([uiLanguage,graphicsMode,rows.map(({item,ids})=>[
  item.ID,item.Kind,item.State,item.Name,item.Pixels,item.PaintPNG,item.PixelSize,item.PixelHeight,item.Texture,item.Building,item.OwnerLabel,item.Gift,item.Pinned,item.ResourceRarity,conditionOf(item),
  ids.map(id=>[id,lookup.get(id).Owner,lookup.get(id).Gift,lookup.get(id).Pinned])
 ])]);
 if(signature===inventoryRender)return;
 inventoryRender=signature;
 const active=document.activeElement?.dataset.inventoryId;
 list.replaceChildren(...rows.map(({item,ids})=>{
  const card=node('button',undefined,'inventory-card');card.type='button';card.dataset.inventoryId=item.ID;
  card.setAttribute('aria-pressed',String(ids.includes(lastInspection)));
  const owners=new Set(ids.map(id=>lookup.get(id).Owner));
  const subtitle=[ids.length>1&&owners.size>1?tr('Multiple owners'):ownerOf(item),
   item.Gift?tr('Gift'):undefined,item.ResourceRarity&&item.ResourceRarity!=='common'?tr(item.ResourceRarity):undefined,
   conditionOf(item)<100?tr('Condition')+' '+conditionOf(item)+'%':undefined].filter(Boolean).join(' · ');
  card.append(inventoryIcon(item),node('span',tr(item.Name),'inventory-name'),
   node('small',tr(inventoryCategory(item))+' · '+subtitle,'inventory-kind'));
  if(ids.length>1)card.append(node('b','×'+ids.length,'inventory-quantity'));
  card.onclick=()=>{
   showHouseItem(item.ID);
   $('inventory-members').open=ids.length>1;
   $('inspection-title').focus();
  };
  return card;
 }));
 if(!rows.length)list.append(node('p','No matching possessions.'));
 const next=[...list.children].find(el=>el.dataset.inventoryId===active);
 next?.focus({preventScroll:true});
}
for(const id of ['inventory-category','inventory-container','inventory-sort','inventory-view'])$(id).onchange=()=>{
 paintInventory();
 if(currentHouse)showHouseItem(lastInspection);
};
$('inventory-filter').oninput=paintInventory;

function paintStackControls(item){
 const scope=storageScope();
 const row=inventoryRows(scope).find(v=>v.ids.includes(item?.ID))||inventoryRows().find(v=>v.ids.includes(item?.ID));
 const memberPanel=$('inventory-members');
 memberPanel.hidden=!row||row.ids.length<2;
 const stacks=currentHouse?.Stacks||[];
 const active=stacks.find(s=>s.IDs.includes(item?.ID));
 const counts=row?stacks.filter(s=>s.IDs.some(id=>row.ids.includes(id))).length:0;
 if(row&&!memberPanel.hidden&&memberPanel.open){
  const items=new Map(itemsInside().map(t=>[t.ID,t]));
  const focused=document.activeElement?.dataset.member;
  $('member-list').replaceChildren(...row.ids.map(id=>{
   const t=items.get(id),container=items.get(t.Interior?.Container);
   const detail=node('li'),button=node('button',tr(t.Name)+' · '+ownerOf(t)+' · '+id.slice(0,8));
   button.type='button';button.title=id;button.dataset.member=id;
   button.setAttribute('aria-pressed',String(id===item.ID));
   button.onclick=()=>{showHouseItem(id);[...$('member-list').querySelectorAll('button')].find(b=>b.dataset.member===id)?.focus({preventScroll:true});};
   detail.append(button,node('small',[tr('Quantity')+' 1',tr('Condition')+' '+conditionOf(t)+'%',sourceOf(t),tr(t.ResourceRarity||'common'),
    tr(t.Shared?'Shared':'Private'),t.Gift?tr('Received as gift'):tr('Ordinary possession'),t.Pinned?tr('Pinned in place'):'',reservationOf(t),container?tr(container.Name):itemPlace(t)].filter(Boolean).join(' · ')));
   return detail;
  }));
  if(focused)[...$('member-list').querySelectorAll('button')].find(b=>b.dataset.member===focused)?.focus({preventScroll:true});
 }
 if(row&&!memberPanel.hidden)$('member-summary').textContent=tr('Stack members')+' · '+row.ids.length;
 $('stack-controls').hidden=!active;
 if(!active)return;
 const items=new Map(itemsInside().map(t=>[t.ID,t]));
 $('stack-info').textContent=tr('Material batches in this group')+' '+counts+' · '+tr('Selected stack units')+' '+active.IDs.length+' / 12'+(active.Editable?'':' · '+tr('In use or reserved'));
 chooseOptions($('stack-member'),active.IDs.map((id,i)=>[id,(i+1)+' · '+ownerOf(items.get(id)||item)+' · '+id.slice(0,8)]));
 $('stack-member').value=item.ID;
 const quantity=$('stack-quantity');
 quantity.max=Math.max(1,active.IDs.length-1);
 if(Number(quantity.value)>Number(quantity.max))quantity.value=quantity.max;
 $('stack-split').disabled=!active.Editable||active.IDs.length<2;
 const targets=stacks.filter(s=>s!==active&&s.Editable&&s.MergeClass===active.MergeClass&&s.IDs.length+active.IDs.length<=12);
 chooseOptions($('stack-target'),targets.map(s=>[s.IDs[0],tr(item.Name)+' · ×'+s.IDs.length+' · '+s.IDs[0].slice(0,8)]));
 $('stack-merge').disabled=!active.Editable||!targets.length;
}
$('inventory-members').ontoggle=()=>{
 if($('inventory-members').open&&currentHouse)paintStackControls(selectedItem());
};
$('stack-member').onchange=()=>showHouseItem($('stack-member').value);
for(const [id,payload] of [['stack-split',()=>({X:Number($('stack-quantity').value)})],['stack-merge',()=>({Text:$('stack-target').value})]]){
 $(id).onclick=async()=>{
  $(id).disabled=true;
  $('notice').textContent='';
  try{await houseAction('house-'+id,{Target:lastInspection,...payload()})}
  catch(error){$('notice').textContent=tr(error.message)}
  finally{paintStackControls(selectedItem())}
 };
}

function previewTiles(target,fragments,columns,extent){
 target.style.setProperty('--tile-columns',columns);
 target.replaceChildren(...fragments.map(t=>inventoryIcon(t,extent)));
}
function artworkTiles(a,lookup){
 const ids=a.Painting?[a.Painting]:(a.Fragments||[]);
 return ids.map(id=>lookup.get(id)).filter(Boolean);
}
function artworkColumns(a,tiles){
 return a.Columns||Math.min(2,Math.max(1,tiles.length));
}
function openArtwork(title,fragments,columns=Math.min(2,Math.max(1,fragments.length))){
 $('artwork-title').textContent=title;
 const extent=Math.max(24,Math.min(160,Math.floor((window.innerWidth-80)/columns/8)*8));
 const expanded=fragments.length===1&&fragments[0].PaintPNG;
 $('artwork-preview').classList.remove('actual-size');
 $('artwork-zoom').hidden=!expanded;$('artwork-zoom').setAttribute('aria-pressed','false');
 $('artwork-zoom').textContent=tr('Actual pixels');
 previewTiles($('artwork-preview'),fragments,columns,expanded?Math.min(fragments[0].PixelSize,Math.max(128,window.innerWidth-84)):extent);
 const detail=$('fragment-condition');
 detail.replaceChildren();
 $('artwork-dialog').showModal();
 if(fragments.length===1&&fragments[0].Kind==='pixel')showFragmentCondition(detail,fragments[0]);

}
function fragmentTransferControl(item,refreshView){
 const label=node('label','Allow this fragment in portable inventory');
 const input=node('input');input.type='checkbox';input.checked=!!item.PixelPortable;
 input.disabled=!!(item.Actor||item.ReservedFor||item.SupplyFor||item.State==='buried');
 label.prepend(input);
 input.onchange=async()=>{
  try{
   await hostWorld('pixel-transfer',{Other:item.ID,Reserve:input.checked});
   await refreshView();
  }catch(e){input.checked=!input.checked;$('notice').textContent=tr(e.message);}
 };
 return label;
}
function recyclingControls(t,state){
 const box=node('div');
 const painting=t.Kind==='painting';
 const recycle=node('button',painting?'Recycle painting into pigments':'Recycle fragment into pigments');
 recycle.type='button';recycle.disabled=!state||!!state.Reason;
 recycle.onclick=async()=>{
  if(!confirm(tr(painting?'Permanently recycle this painting into pigments?':'Permanently recycle this fragment into pigments?')))return;
  await artworkAction('pigment-recycle',t,{ID:t.Owner||$('house-visitor').value,Reserve:true,
   Text:painting?'recycle painting into pigments':'recycle fragment into pigments'});
 };
 box.append(recycle);
 const venue=currentHouse?.Structure;
 const actor=t.Owner||$('house-visitor').value;
 if(venue&&actor&&(venue.Owner===actor||venue.Kind==='community gallery'||venue.Kind==='community warehouse')){
  const building=node('button','Recycle into building reserve');
  building.disabled=recycle.disabled;
  building.onclick=async()=>{
   if(!confirm(tr('Permanently recycle this artwork into the building reserve?')))return;
   try{
    await hostWorld('pigment-reserve-recycle',{ID:actor,Other:venue.ID,Target:t.ID,Reserve:true});
    await loadHouse();
   }catch(e){$('notice').textContent=tr(e.message);}
  };
  box.append(building);
 }

 if(state?.Reason)box.append(node('small',state.Reason));
 if(state?.Artwork){
  const open=node('button',tr('Inspect artwork')+' · '+state.ArtworkName);
  open.type='button';open.onclick=()=>{
   const art=currentHouse.Artwork.find(a=>a.ID===state.Artwork);
   if(art){const parts=artworkTiles(art,new Map(itemsInside().map(item=>[item.ID,item])));openArtwork(art.Name,parts,artworkColumns(art,parts));}
  };
  box.append(open);
 }
 return box;
}
wire('painting-cancel',async()=>{
 const progress=currentHouse?.Painting;
 if(progress&&confirm(tr('Cancel painting and return reserved cloth and pigments?'))){
  await artworkAction('house-painting-cancel',{ID:''},{ID:progress.Artist,Reserve:true});
 }
});
wire('gallery-cancel',async()=>{
 if(!confirm(tr('Cancel the mosaic and keep every fragment?')))return;
 await artworkAction('house-mosaic-cancel',{ID:''},{Reserve:true});
});
wire('artwork-zoom',()=>{
 const on=$('artwork-preview').classList.toggle('actual-size');
 $('artwork-zoom').setAttribute('aria-pressed',String(on));
 $('artwork-zoom').textContent=tr(on?'Fit artwork':'Actual pixels');
 const image=$('artwork-preview').querySelector('img');
 if(image){if(on)image.setAttribute('width',String(image.naturalWidth));else image.width=Math.min(image.naturalWidth,Math.max(128,window.innerWidth-84));}
});
wire('artwork-close',()=>$('artwork-dialog').close());
wire('item-pixel',()=>{const t=selectedItem();if(t?.Pixels||t?.PaintPNG)openArtwork(tr(t.Name),[t]);});
function isCommunityInterior(structure){
 return structure.Kind.startsWith('community ')||structure.Kind==='playground';
}

function paintInteriorArtwork(h){
 const gallery=roomNodes.get('gallery').room;
 let display=gallery.querySelector('.interior-artwork');
 if(!display){display=node('div',undefined,'interior-artwork');gallery.append(display);}
 const items=new Map(itemsInside().map(t=>[t.ID,t]));
 const works=(h.Artwork||[]).filter(a=>!isCommunityInterior(h.Structure)||a.Exhibition);
 display.replaceChildren(...works.map(a=>{
  const parts=artworkTiles(a,items), columns=artworkColumns(a,parts);
  const card=node('button',undefined,'room-artwork');
  const tiles=node('span',undefined,'artwork-tiles');
  previewTiles(tiles,parts,columns,32);
  card.append(tiles,node('span',a.Name));
  card.onclick=()=>openArtwork(a.Name,parts,columns);
  return card;
 }));
 display.hidden=works.length===0;
}

function paintGallery(){
 if(!currentHouse)return;
 const items=itemsInside(), art=currentHouse.Artwork||[];
 const lookup=new Map(items.map(t=>[t.ID,t]));
 const used=new Set(art.flatMap(a=>a.Painting?[a.Painting]:(a.Fragments||[])));
 const draft=currentHouse.Mosaic;
 const progress=[tr('Exhibition slots')+' '+art.length+' / '+currentHouse.DisplaySlots];
 if(draft){
  const done=draft.Tiles.filter(id=>lookup.get(id)?.State==='stored').length;
  progress.push(tr('Assembling mosaic')+' · '+draft.Columns+' × '+draft.Rows+' · '+done+' / '+draft.Tiles.length);
 }
 const painting=currentHouse.Painting;
 if(painting)progress.push(tr(painting.Planning?'Planning a painting':'Painting in progress')+' · '+painting.Width+' × '+painting.Height+' · '+painting.Completed+' / '+painting.Required+' · '+knownResidentName(painting.Artist));
 else if(currentHouse.PaintingPending)progress.push(tr('Collecting canvas material'));
 $('painting-cancel').hidden=!painting;
 $('gallery-progress').textContent=progress.join(' · ');
 $('gallery-cancel').hidden=!draft;
 const format=new Intl.NumberFormat(document.documentElement.lang,{maximumFractionDigits:2});
 $('gallery-pigments').replaceChildren(...['Red','Green','Blue'].flatMap((key,i)=>{
  const amount=(currentHouse.Pigments?.[i]||0)+(currentHouse.PigmentRemainder?.[i]||0)/8;
  return [node('dt',key),node('dd',format.format(amount/255)+' · '+amount+' '+tr('exact units'))];
 }));
 const fragments=items.filter(t=>t.Kind==='pixel'&&t.Pixels);
 for(const id of fragmentSelection)if(!lookup.has(id)||used.has(id))fragmentSelection.delete(id);
 const grid=$('fragment-gallery');
 grid.replaceChildren(...fragments.map(t=>{
  const card=node('article',undefined,'inventory-card gallery-card');
  const label=node('label','Include in mosaic'), pick=node('input');pick.type='checkbox';pick.checked=fragmentSelection.has(t.ID);
  pick.disabled=used.has(t.ID)||!t.Owner||t.Locked||t.Hidden||!!t.Actor||!!t.ReservedFor||t.State!=='stored';
  label.prepend(pick);
  pick.onchange=()=>{
   if(!pick.checked)fragmentSelection.delete(t.ID);
   else if(fragmentSelection.size<4)fragmentSelection.add(t.ID);
   else pick.checked=false;
   updateGallerySelection();
  };
  const button=node('button','Show pixel fragment');
  button.onclick=()=>openArtwork(tr(t.Name),[t]);
  card.append(inventoryIcon(t,64),node('strong',tr(t.Name)),node('small',t.OwnerLabel||tr('Unoccupied')),button,label);
  card.append(recyclingControls(t,currentHouse.Recycling?.[t.ID]));
  return card;
 }));
 if(!fragments.length)grid.append(node('p','No pixel fragments in this building.'));
 const works=$('artwork-gallery');
 works.replaceChildren(...art.map(a=>{
  const card=node('article',undefined,'inventory-card gallery-card'), tiles=node('div',undefined,'artwork-tiles');
  const parts=artworkTiles(a,lookup),columns=artworkColumns(a,parts);
  previewTiles(tiles,parts,columns,64);
  const show=node('button','Inspect artwork');
  show.onclick=()=>openArtwork(a.Name,parts,columns);
  const rename=node('button','Rename artwork');
  rename.onclick=async()=>{const name=prompt(tr('Rename artwork'),a.Name);if(name)await artworkAction('house-art-name',a,{Name:name});};
  const undo=node('button',a.Painting?'Put painting away':'Disassemble mosaic and keep fragments');
  undo.onclick=()=>artworkAction(a.Painting?'house-art-put-away':'house-art-disassemble',a);
  const artists=(a.Artists?.length?a.Artists:[a.Owner]).map(knownResidentName).join(', ');
  card.append(tiles,node('strong',a.Name),node('small',artists),node('small',tr('Exhibition condition')+' '+a.DisplayCondition+'%'),show,rename,undo);
  if(isCommunityInterior(currentHouse.Structure)){
   const exhibit=node('button',a.Exhibition?'End exhibition':'Exhibit artwork');
   exhibit.onclick=()=>artworkAction('house-art-exhibit',a,{Reserve:!a.Exhibition});
   card.append(exhibit);
  }
  return card;
 }));
 for(const painting of items.filter(t=>t.Kind==='painting'&&!used.has(t.ID)&&(t.Pixels||t.PaintPNG))){
  const card=node('article',undefined,'inventory-card gallery-card');
  const show=node('button','Show painting');show.onclick=()=>openArtwork(painting.Name,[painting]);
  const exhibit=node('button','Display painting');
  exhibit.disabled=(!isCommunityInterior(currentHouse.Structure)?currentHouse.Structure.Owner!==painting.Owner:currentHouse.Structure.Kind!=='community gallery')||!painting.Owner||painting.Locked||!!painting.Actor;
  exhibit.onclick=()=>artworkAction('house-art-display',painting,{ID:painting.Owner});
  card.append(inventoryIcon(painting,64),node('strong',painting.Name),node('small',painting.CraftedBy||knownResidentName(painting.Owner)),show,exhibit,recyclingControls(painting,currentHouse.Recycling?.[painting.ID]));
  if(painting.ArtDescription)card.append(node('p',painting.ArtDescription));
  works.append(card);
 }
 updateGallerySelection();
}
async function artworkAction(Value,a,extra={}){
 try{await houseAction(Value,{Target:a.ID,...extra});$('artwork-feedback').textContent='';}
 catch(e){$('artwork-feedback').textContent=tr(e.message);}
}
function updateGallerySelection(){
 const ids=[...fragmentSelection], items=itemsInside();
 const owners=new Set(ids.map(id=>items.find(t=>t.ID===id)?.Owner));
 $('artwork-create').disabled=ids.length<2||owners.size!==1;
 $('artwork-selection').textContent=tr('Fragments selected')+' '+ids.length+' / 4';
}
wire('artwork-create',async()=>{
 const ids=[...fragmentSelection], item=itemsInside().find(t=>t.ID===ids[0]);
 await houseAction('house-art-create',{ID:item.Owner,Name:$('artwork-name').value.trim()||tr('Household mosaic'),Text:ids.join(' ')});
 fragmentSelection.clear();$('artwork-name').value='';paintGallery();
});

async function showFragmentCondition(detail,t){
 const ID=t.Owner||$('house-visitor')?.value||focus||'';
 const payload={ID,Target:t.ID};
 detail.dataset.target=t.ID;
 try{
  const c=await hostWorld('fragment-condition',payload);
  if(detail.dataset.target!==t.ID)return;
  detail.replaceChildren(node('p',tr('Fragment integrity')+' '+c.Integrity+'% · '+c.Intact+'/'+c.Total));
  const colours=Object.entries(c.Needed||{});
  if(!colours.length)return;
  const list=node('p',tr('Colours needed')+' ');
  for(const [hex,count] of colours.sort()){
   const chip=node('code','#'+hex+' × '+count+' ');
   chip.style.borderBottom='3px solid #'+hex;
   list.append(chip);
  }
  const button=node('button','Restore matching pixels');button.type='button';
  button.disabled=c.Repairable===0||!!(t.Actor||t.ReservedFor||t.SupplyFor||t.Locked);
  button.onclick=async()=>{
   try{
    const fixed=await hostWorld('fragment-restore',payload);
    previewTiles($('artwork-preview'),[fixed],1,Math.min(160,8*Math.floor((window.innerWidth-80)/8)));
    await showFragmentCondition(detail,fixed);
    if(currentHouse)await updateHouse();else await workspace();
   }catch(e){detail.append(node('p',e.message));}
  };
  detail.append(list,node('p',tr('Matching pixels available')+' '+c.Repairable),button);
 }catch(e){detail.append(node('p',e.message));}
}
