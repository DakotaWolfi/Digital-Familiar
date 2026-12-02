'use strict';
const regions=['Primary fur','Secondary fur','Muzzle','Inner ears','Paws','Tail tip','Eyes'];
const paletteKey='digital-familiar/palette/1';
const palettes={
 Silver:['#8796a3','#5e6f7f','#e7e7d9','#d09589','#5e6f7f','#8796a3','#2c323c'],
 Copper:['#af825f','#755045','#efc8a4','#aa5e69','#684c4a','#dfb18e','#876033'],
 Snow:['#dbe0e3','#a7b4c1','#fff7eb','#d29fa8','#9badbe','#f9faf6','#3c77a6'],
 Night:['#545b6c','#3e4253','#a8a9bd','#a46180','#333749','#71667c','#dfa64c']
};
const validHex=/^#[0-9a-f]{6}$/i;
const collarKey='digital-familiar/accessories/collar/1';
const collarColors={Primary:'#ae5252',Secondary:'#644979',Buckle:'#eac577',Glow:'#66e4db'};
const collarLabels={Primary:'Primary collar colour',Secondary:'Secondary collar colour',Buckle:'Buckle colour',Glow:'Cyber illumination colour'};
let collarDraft={},baselineCollar={};
let paletteDraft=[], editingDefault=false,editID,baselinePalette=[];
const recoloured=new Map();
function spriteURL(palette,appearance,species,collar,portrait){
 if(portrait&&graphicsMode!=='classic')return illustratedURL({Palette:palette,Appearance:appearance,Species:species,Collar:collar},portrait,true);
 const params=new URLSearchParams();if(portrait)params.set('portrait',portrait);if(collar?.Style&&collar.Style!=='none')params.set('collar',JSON.stringify(collar));if(species&&species!=='wolf')params.set('species',species);
 if((palette||[]).length===7&&palette.every(v=>validHex.test(v)))for(const v of palette)params.append('rgb',v.slice(1));
 else if(appearance)params.set('appearance',appearance);
 return params.size?'/palette.png?'+params:'/wolves.png';
}
function spriteFor(r){
 const path=spriteURL(r.Palette,r.Appearance,r.Species,r.Collar);
 if(!recoloured.has(path)){
   if(recoloured.size>=40)recoloured.delete(recoloured.keys().next().value);
   const image=new Image();image.src=path;recoloured.set(path,image);
 }
 const i=recoloured.get(path);return i.complete&&i.naturalWidth?i:null;
}
const defaultCoats=new Map(), requestedCoats=new Set();
function basePalette(a){
 const editor=$('paletteeditor'), species=editor.dataset.species||'wolf';
 const query=new URLSearchParams({species,appearance:a||''});
 const key=query.toString();
 if(defaultCoats.has(key))return defaultCoats.get(key);
 if((graphicsMode!=='classic'||!['wolf','cat','fox','dragon'].includes(species))&&!requestedCoats.has(key)){
  requestedCoats.add(key);
  fetch('/palette-defaults.json?'+query).then(r=>r.json()).then(colors=>{
   if(colors.length!==7)return;
   defaultCoats.set(key,colors);
   if(editingDefault&&editor.dataset.species===species&&editor.dataset.appearance===a)setDraft(colors);
  }).catch(()=>requestedCoats.delete(key));
 }

 if(/red|copper|rust|amber/i.test(a))return palettes.Copper;
 if(/night|dark|black/i.test(a))return palettes.Night;
 if(/snow|white/i.test(a))return palettes.Snow;
 return palettes.Silver;
}
function setDraft(p){
 paletteDraft=[...p];
 for(let i=0;i<regions.length;i++){
   $('rgb'+i).value=p[i];$('hex'+i).value=p[i];$('hex'+i).setCustomValidity('');
 }
}
function loadCustom(f){
 const changed=editID!==f.ID;editID=f.ID;$('editname').value=f.Name;
 try{baselineCollar=JSON.parse(f.Preferences?.[collarKey]?.[0]||'{}')}catch{baselineCollar={}}
 baselinePalette=f.Preferences?.[paletteKey]||[];
 $('paletteeditor').dataset.appearance=f.Appearance;
 try{$('paletteeditor').dataset.species=JSON.parse(f.Preferences?.['digital-familiar/mind/1']?.[0]||'{}').Species||'wolf'}catch{}
 if(changed||!$('paletteeditor').open||!paletteDraft.length)cancelPalette();
 $('deletefamiliar').dataset.name=f.Name;
}
function cancelPalette(){
 editingDefault=baselinePalette.length!==7;
 const label=$('palettefields').children[1]?.firstChild;
 if(label)label.textContent=tr(['snow-leopard','cheetah','panther','cat','dog'].includes($('paletteeditor').dataset.species)?'Marking colour':'Secondary fur');
 setDraft(editingDefault?basePalette($('paletteeditor').dataset.appearance):baselinePalette);
 setCollar(baselineCollar);
}
for(const [n,i] of regions.map((s,i)=>[s,i])){
 const label=node('label',n),pair=node('div',undefined,'colourpair');
 const picker=node('input');picker.type='color';picker.id='rgb'+i;picker.setAttribute('aria-label',tr(n)+' · '+tr('Colour picker'));
 const hex=node('input');hex.type='text';hex.id='hex'+i;hex.maxLength=7;hex.spellcheck=false;hex.setAttribute('aria-label',tr(n)+' · RGB');
 picker.oninput=()=>{editingDefault=false;paletteDraft[i]=picker.value;hex.value=picker.value;hex.setCustomValidity('')};
 hex.oninput=()=>{const ok=validHex.test(hex.value);hex.setCustomValidity(ok?'':tr('Enter #RRGGBB'));if(ok){editingDefault=false;picker.value=hex.value;paletteDraft[i]=hex.value}};
 pair.append(picker,hex);label.append(pair);$('palettefields').append(label);
}
for(const [key,value] of Object.entries(collarColors)){
 const label=node('label',collarLabels[key]),pair=node('div',undefined,'colourpair');
 const picker=node('input');picker.type='color';picker.id='collar-rgb-'+key;picker.value=value;
 const hex=node('input');hex.type='text';hex.id='collar-hex-'+key;hex.value=value;hex.maxLength=7;
 picker.setAttribute('aria-label',tr(collarLabels[key]));
 hex.setAttribute('aria-label',tr(collarLabels[key])+' · RGB');
 picker.oninput=()=>{hex.value=picker.value;collarDraft[key]=picker.value;hex.setCustomValidity('')};
 hex.oninput=()=>{const ok=validHex.test(hex.value);hex.setCustomValidity(ok?'':tr('Enter #RRGGBB'));if(ok){picker.value=hex.value;collarDraft[key]=hex.value}};
 pair.append(picker,hex);label.append(pair);$('collar-fields').append(label);
}
function setCollar(c){
 collarDraft={Style:'none',Tag:'none',...collarColors,...c};
 $('collar-style').value=collarDraft.Style;$('collar-tag').value=collarDraft.Tag;
 for(const key of Object.keys(collarColors)){$('collar-rgb-'+key).value=collarDraft[key];$('collar-hex-'+key).value=collarDraft[key];$('collar-hex-'+key).setCustomValidity('')}
}
$('collar-style').onchange=()=>collarDraft.Style=$('collar-style').value;
$('collar-tag').onchange=()=>collarDraft.Tag=$('collar-tag').value;
for(const [name,p] of Object.entries(palettes)){const b=node('button',name);b.onclick=()=>{editingDefault=false;setDraft(p)};$('presets').append(b)}
wire('resetpalette',()=>{editingDefault=true;setDraft(basePalette($('paletteeditor').dataset.appearance));setCollar({})});
wire('cancelpalette',()=>{cancelPalette();$('paletteeditor').open=false});
wire('savepalette',async()=>{
 if(!editID)return;
 if([...$('paletteeditor').querySelectorAll('input')].some(x=>!x.reportValidity()))return;
 await call('palette',{ID:editID,Hosts:editingDefault?[]:paletteDraft,Text:JSON.stringify(collarDraft)});
 $('paletteeditor').open=false;await refresh();$('notice').textContent=tr('Appearance saved.');
});
$('paletteeditor').querySelector('summary').onclick=()=>{if(!$('paletteeditor').open)cancelPalette()};
for(const id of ['newspecies','species']){
 const select=$(id);
 select.replaceChildren(...Object.entries(speciesNames).map(([id,label])=>new Option(tr(label),id)));
 addEventListener('familiar-language',()=>{for(const option of select.options)option.textContent=tr(speciesNames[option.value]);});
}
function creationPreview(){
 const f={Species:$('newspecies').value,Appearance:'silver wolf'};
 $('create-preview').src=spriteURL(f.Palette,f.Appearance,f.Species,undefined,'standing');
}
$('newspecies').addEventListener('change',creationPreview);
addEventListener('familiar-graphics',creationPreview);
creationPreview();
$('species').addEventListener('change',()=>{$('paletteeditor').dataset.species=$('species').value;});
let previewAt=0,previewTimer=0;
$('paletteeditor').ontoggle=()=>{clearInterval(previewTimer);if(!$('paletteeditor').open)return;previewTimer=setInterval(()=>{
 if(!window.spriteMetaReady?.())return;
 const cv=$('colourpreview'),f={Palette:editingDefault?[]:paletteDraft,Appearance:$('paletteeditor').dataset.appearance,Species:$('paletteeditor').dataset.species,Collar:collarDraft};
 const c=cv.getContext('2d'), pose=['walking','being petted','sleeping'][Math.floor(previewAt/18)%3];
 c.clearRect(0,0,cv.width,cv.height);
 if(drawIllustrated(c,f,pose,previewAt*125,16,0,96)){previewAt++;return;}
 const img=spriteFor(f);if(!img)return;
 const r=window.spriteMetaReady().states[pose];
 c.imageSmoothingEnabled=false;
 c.drawImage(img,(previewAt++%r.frames)*32,r.row*32,32,32,16,0,96,96);
 },125)};
wire('renamefamiliar',async()=>{
 await call('rename',{ID:focus,Name:$('editname').value});
 await refresh();$('notice').textContent=tr('Name saved.');
});
$('deletefamiliar').onclick=()=>{
 const name=$('deletefamiliar').dataset.name;
 $('deletetitle').textContent=tr('Delete {name}?').replace('{name}',()=>name);
 $('deleteconfirm').value='';$('deletebackup').checked=true;
 $('deleteerror').textContent='';$('deletedialog').showModal();
};
$('deletioncancel').onclick=()=>$('deletedialog').close();
$('deletionapply').onclick=async()=>{
 const button=$('deletionapply');button.disabled=true;
 try{
   const result=await call('delete',{ID:focus,Value:'delete',Name:$('deleteconfirm').value,Reserve:$('deletebackup').checked});
   $('deletedialog').close();focus=null;
   history.replaceState(null,'',location.pathname);
   await refresh();$('notice').textContent=tr(result.Backup?'Familiar deleted. A private copy was saved on its former host.':'Familiar deleted.');
 }catch(e){$('deleteerror').textContent=tr(e.message)}
 finally{button.disabled=false}
};
if(new URLSearchParams(location.search).has('rename')){
 $('familiarsettings').open=true;
 addEventListener('load',()=>{setTimeout(()=>$('editname').focus(),400)});
}
