'use strict';
for(const [id,verb] of [['eatsnack','eat'],['burystash','bury'],['getstash','retrieve']]){
 wire(id,()=>worldAction(verb,{Other:workspaceChoice('worlditems'),Reserve:$('share-stash').checked}));
}
wire('sharefood',()=>worldAction('share-food',{Other:workspaceChoice('worlditems'),Reserve:true}));
wire('offerfood',()=>worldAction('feed',{Name:$('foodkind').value}));
wire('digthere',()=>worldAction('dig',pos()));
wire('dighelp',()=>worldAction('dig-help',{Other:workspaceChoice('helper')}));
wire('fetchgame',()=>worldAction('fetch',{Name:$('gametype').value,Other:workspaceChoice('worlditems'),Hosts:[...$('fetchplayers').selectedOptions].map(o=>o.value)}));
wire('sharerest',()=>worldAction('share-rest',{Other:workspaceChoice('projects'),Reserve:$('sharerestopt').checked}));
wire('makepixel',()=>worldAction('pixel-generate',{Name:$('fragment').value,...pos()},false));
wire('portablepixel',()=>worldAction('pixel-transfer',{Other:workspaceChoice('worlditems'),Reserve:$('allowpixel').checked},false));
// Imported RGBA is flattened onto opaque black, the neutral pigment base.
function sampleOpaqueFragment(canvas,bitmap,x,y,w,h){
 const c=canvas.getContext('2d'),n=canvas.width;
 c.fillStyle='#000';c.fillRect(0,0,n,n);
 c.drawImage(bitmap,x,y,w,h,0,0,n,n);
 return [...c.getImageData(0,0,n,n).data].filter((_,i)=>i%4!==3).map(b=>b.toString(16).padStart(2,'0')).join('');
}
wire('importpixel',async()=>{
 const image=$('fragmentimage').files[0],size=Number($('fragment').value);
 if(!image||!image.type.startsWith('image/')||image.size>20*1024*1024)throw Error(tr('Choose an image file under 20 MiB.'));
 if(!confirm(tr('Import a small colour fragment from the selected image?')))return;
 const bitmap=await createImageBitmap(image);
 if(bitmap.width>12000||bitmap.height>12000){bitmap.close();throw Error('Choose a smaller image.');}
 const cv=node('canvas');cv.width=cv.height=size;
 const w=Math.min(bitmap.width,size),h=Math.min(bitmap.height,size);
 const rgb=sampleOpaqueFragment(cv,bitmap,Math.floor((bitmap.width-w)/2),Math.floor((bitmap.height-h)/2),w,h);
 bitmap.close();
 await worldAction('pixel-import',{Reserve:true,Name:String(size),Text:rgb,...pos()},false);
});
$('ownerlabels').value=localStorage.getItem('owner-labels')||'selected';
$('ownerlabels').onchange=()=>{localStorage.setItem('owner-labels',$('ownerlabels').value);renderWorldMap()};
const settingsHabitat={Feeding:'feeding',Digging:'digging',FoodDiscovery:'foodfind',Particles:'particles',DigInterval:'diginterval',BuriedLimit:'buriedlimit',Weights:'treasuretable'};
$('habitsettings').ontoggle=async()=>{
 if(!$('habitsettings').open)return;
 const {Habitat}=await call('world',{Value:'list'});
 for(const [k,id] of Object.entries(settingsHabitat)){
  if(k==='Weights')$(id).value=Habitat[k]?JSON.stringify(Habitat[k],null,2):'';
  else if(typeof Habitat[k]==='boolean')$(id).checked=Habitat[k];else $(id).value=Habitat[k];
 }
};
wire('savesettingshabitat',()=>worldAction('habitat-settings',{Text:JSON.stringify(Object.fromEntries(Object.entries(settingsHabitat).map(([k,id])=>[k,k==='Weights'?JSON.parse($(id).value||'null'):$(id).type==='checkbox'?$(id).checked:Number($(id).value)])))},false));
