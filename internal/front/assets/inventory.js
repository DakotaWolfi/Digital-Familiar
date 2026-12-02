'use strict';

const fragmentSelection=new Set();
let inspectedArtwork='';
const inventoryKinds={
 materials:['wood','stone','metal','cloth','crystal','unknown'],
 electronics:['component','board','led chip','sensor','switch','connector','display component','processor','memory chip','cooling component','radio component','camera component','motor','magnet','legacy component','led','radio','circuit','robot','sign'],
 food:['cookie','biscuit','fruit','food bowl','moonberry','treat'],
 toys:['ball','puzzle','cushion'],
};
function inventoryCategory(t){
 if(t.Kind==='pixel')return 'artwork';
 if(t.State==='installed')return 'furniture';
 return Object.keys(inventoryKinds).find(k=>inventoryKinds[k].includes(t.Kind))||'possessions';
}
function inventoryIcon(t,extent=48){
 const cv=node('canvas');cv.width=cv.height=extent;cv.setAttribute('aria-hidden','true');
 const c=cv.getContext('2d');
 if(t.Kind==='pixel'){
  cv.className='fragment-image';
  pixelArt(c,t,extent/2,extent/2,extent);
 }else{
  c.save();c.translate(extent/2,extent/2);c.scale(1.3,1.3);
  window.drawWorldObject(c,{...t,Hidden:false,State:'available'},0,0,performance.now());
  c.restore();
 }
 return cv;
}
function inventoryRows(){
 const lookup=new Map(itemsInside().map(t=>[t.ID,t]));
 const grouped=new Set();
 const rows=[];
 for(const stack of currentHouse?.Stacks||[]){
  const ids=stack.IDs.filter(id=>lookup.has(id));
  if(!ids.length)continue;
  ids.forEach(id=>grouped.add(id));
  rows.push({item:lookup.get(ids[0]),ids});
 }
 const decorations=new Map();
 for(const item of lookup.values()){
  if(grouped.has(item.ID))continue;
  if(item.Kind==='decoration'&&!item.Locked&&!item.Hidden&&!item.Actor&&!item.ReservedFor){
   const key=JSON.stringify([item.Name,item.Owner,item.State]);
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
function paintInventory(){
 if(!currentHouse)return;
 const category=$('inventory-category').value, filter=$('inventory-filter').value.trim().toLocaleLowerCase(), sort=$('inventory-sort').value;
 const rows=inventoryRows().filter(({item})=>(!category||inventoryCategory(item)===category)&&
  (!filter||[item.Name,item.Kind,item.OwnerLabel,item.State].some(s=>tr(s||'').toLocaleLowerCase().includes(filter))));
 rows.sort((a,b)=>{
  const byName=tr(a.item.Name).localeCompare(tr(b.item.Name),uiLanguage);
  if(sort==='quantity')return b.ids.length-a.ids.length||byName;
  if(sort==='recent')return (b.item.Touched||b.item.Created)-(a.item.Touched||a.item.Created)||byName;
  if(sort==='condition')return (a.item.Improvement?.Condition??100)-(b.item.Improvement?.Condition??100)||byName;
  return byName;
 });
 const list=$('inventory-results');
 list.dataset.view=$('inventory-view').value;
 const active=document.activeElement?.dataset.inventoryId;
 list.replaceChildren(...rows.map(({item,ids})=>{
  const card=node('button',undefined,'inventory-card');card.type='button';card.dataset.inventoryId=item.ID;
  card.setAttribute('aria-pressed',String(ids.includes(lastInspection)));
  card.append(inventoryIcon(item),node('span',tr(item.Name),'inventory-name'),
   node('small',tr(inventoryCategory(item))+' · '+tr(item.State),'inventory-kind'));
  if(ids.length>1)card.append(node('b','×'+ids.length,'inventory-quantity'));
  card.onclick=()=>{
   showHouseItem(item.ID);
   $('inspection-title').scrollIntoView({block:'nearest'});
  };
  return card;
 }));
 if(!rows.length)list.append(node('p','No matching possessions.'));
 const next=[...list.children].find(el=>el.dataset.inventoryId===active);
 next?.focus({preventScroll:true});
}
for(const id of ['inventory-category','inventory-sort','inventory-view'])$(id).onchange=paintInventory;
$('inventory-filter').oninput=paintInventory;

function paintStackControls(item){
 const rows=inventoryRows();
 const row=rows.find(v=>v.ids.includes(item?.ID));
 const active=(currentHouse?.Stacks||[]).some(s=>s.IDs.includes(item?.ID));
 $('stack-controls').hidden=!row||!active;
 if(!row||!active)return;
 const items=itemsInside();
 chooseOptions($('stack-member'),row.ids.map((id,i)=>[id,(i+1)+' · '+(items.find(t=>t.ID===id)?.FoundBy||id.slice(0,8))]));
 $('stack-member').value=item.ID;
 $('stack-quantity').max=Math.max(1,row.ids.length-1);
 $('stack-split').disabled=row.ids.length<2;
 const targets=(currentHouse.Stacks||[]).filter(s=>!s.IDs.includes(item.ID)&&s.Kind===item.Kind&&s.IDs.length+row.ids.length<=12);
 chooseOptions($('stack-target'),targets.map(s=>[s.IDs[0],tr(item.Name)+' · ×'+s.IDs.length+' · '+s.IDs[0].slice(0,8)]));
 $('stack-merge').disabled=!targets.length;
}
$('stack-member').onchange=()=>showHouseItem($('stack-member').value);
wire('stack-split',()=>houseAction('house-stack-split',{Target:lastInspection,X:Number($('stack-quantity').value)}));
wire('stack-merge',()=>houseAction('house-stack-merge',{Target:lastInspection,Text:$('stack-target').value}));

function openArtwork(title,fragments){
 $('artwork-title').textContent=title;
 $('artwork-preview').replaceChildren(...fragments.map(t=>inventoryIcon(t,160)));
 $('artwork-dialog').showModal();
}
wire('artwork-close',()=>$('artwork-dialog').close());
wire('item-pixel',()=>{const t=selectedItem();if(t?.Pixels)openArtwork(tr(t.Name),[t]);});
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
  const parts=a.Fragments.map(id=>items.get(id)).filter(Boolean);
  const card=node('button',undefined,'room-artwork');
  const tiles=node('span',undefined,'artwork-tiles');
  tiles.append(...parts.map(t=>inventoryIcon(t,32)));
  card.append(tiles,node('span',a.Name));
  card.onclick=()=>openArtwork(a.Name,parts);
  return card;
 }));
 display.hidden=works.length===0;
}

function paintGallery(){
 if(!currentHouse)return;
 const items=itemsInside(), art=currentHouse.Artwork||[];
 const lookup=new Map(items.map(t=>[t.ID,t]));
 const used=new Set(art.flatMap(a=>a.Fragments));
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
  return card;
 }));
 if(!fragments.length)grid.append(node('p','No pixel fragments in this building.'));
 const works=$('artwork-gallery');
 works.replaceChildren(...art.map(a=>{
  const card=node('article',undefined,'inventory-card gallery-card'), tiles=node('div',undefined,'artwork-tiles');
  const parts=a.Fragments.map(id=>lookup.get(id)).filter(Boolean);
  tiles.append(...parts.map(t=>inventoryIcon(t,64)));
  const show=node('button','Inspect artwork');
  show.onclick=()=>openArtwork(a.Name,parts);
  const rename=node('button','Rename artwork');
  rename.onclick=async()=>{const name=prompt(tr('Rename artwork'),a.Name);if(name)await artworkAction('house-art-name',a,{Name:name});};
  const undo=node('button','Disassemble artwork');
  undo.onclick=()=>artworkAction('house-art-disassemble',a);
  card.append(tiles,node('strong',a.Name),node('small',knownResidentName(a.Owner)),show,rename,undo);
  if(isCommunityInterior(currentHouse.Structure)){
   const exhibit=node('button',a.Exhibition?'End exhibition':'Exhibit artwork');
   exhibit.onclick=()=>artworkAction('house-art-exhibit',a,{Reserve:!a.Exhibition});
   card.append(exhibit);
  }
  return card;
 }));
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
