"""Optional X11 desktop companions. The owner dashboard also works on Wayland."""
import base64
import ctypes as C
import ctypes.util
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
import math
import random
import tkinter as tk
from tkinter import font, ttk
import urllib.request
import urllib.parse
import webbrowser
import threading
import queue

state=Path(sys.argv[1]);endpoint=json.loads((state/"control.json").read_text())
def api(op,**kw):
    request=urllib.request.Request(endpoint["URL"]+"/local",data=json.dumps(dict(Action=op,**kw)).encode(),
        headers={"Authorization":"Bearer "+endpoint["Token"],"Content-Type":"application/json"})
    with urllib.request.urlopen(request,timeout=15) as response:return json.load(response)["Data"]
def dashboard(fid=''):
    page="/habitat.html?guest="+fid[6:] if fid.startswith('guest-') else "/?id="+fid
    webbrowser.open(endpoint["URL"]+page+"#key="+endpoint["Token"])

root=tk.Tk();root.title("Digital Familiar");root.geometry("380x235")
frame=ttk.Frame(root,padding=12);frame.pack(fill="both",expand=True)
opts={"quiet":False,"through":True,"top":True,"fps":12}
try:opts.update(json.loads((state/"companions.json").read_text()))
except (OSError,ValueError):pass
settings={k:tk.IntVar(value=v) for k,v in opts.items()}
def persist():
    (state/"companions.json").write_text(json.dumps({k:v.get() for k,v in settings.items()}))
    for w,*_ in pets.values():w.destroy()
    pets.clear()
    for win,*_ in buildings.values():win.destroy()
    buildings.clear();sync();sync_buildings()
class Rectangle(C.Structure):
    _fields_=[("x",C.c_short),("y",C.c_short),("w",C.c_ushort),("h",C.c_ushort)]
display=None
try:
    x=C.CDLL(ctypes.util.find_library("X11"));shape=C.CDLL(ctypes.util.find_library("Xext"))
    x.XOpenDisplay.argtypes=[C.c_char_p];x.XOpenDisplay.restype=C.c_void_p;display=x.XOpenDisplay(None)
    shape.XShapeQueryExtension.argtypes=[C.c_void_p,C.POINTER(C.c_int),C.POINTER(C.c_int)]
    shape.XShapeCombineRectangles.argtypes=[C.c_void_p,C.c_ulong,C.c_int,C.c_int,C.c_int,C.POINTER(Rectangle),C.c_int,C.c_int,C.c_int]
    x.XFlush.argtypes=[C.c_void_p]
    if not display or not shape.XShapeQueryExtension(display,C.byref(C.c_int()),C.byref(C.c_int())):display=None
except (OSError,AttributeError):display=None
asset_dir=Path(sys.argv[2]).parent
sheet=tk.PhotoImage(file=str(asset_dir/"wolves.png"))
metadata=json.loads((asset_dir/"animations.json").read_text())
frames={}
custom_sheets={}
loading=set()
art_mode="classic"
motion_reduced=False
translations={}
labels=[]
def tr(text):return translations.get(text,translations.get(text.lower(),text))
def palette_id(f):
    colors=tuple(f.get("Palette") or ())
    if len(colors)!=7 or not all(re.fullmatch(r"#[a-fA-F0-9]{6}",c) for c in colors):colors=()
    species=f.get("Species") or "wolf"
    appearance=f.get("Appearance","").lower()
    accessory=f.get("Collar") or {}
    collar=json.dumps(accessory) if accessory.get("Style") else ""
    if colors or species!="wolf" or appearance and appearance!="silver wolf" or collar:
        return species,colors,appearance,collar
    return ()
def load_palette(key):
    if not key or key in custom_sheets or key in loading:return
    loading.add(key)
    def fetch():
        try:
            species,colors,appearance,collar,*art=key
            args=[("species",species),("appearance",appearance)]
            args += [("rgb",value[1:]) for value in colors]
            if collar:args.append(("collar",collar))
            path="/palette.png"
            if art:
                path="/illustrated.png"
                args.extend((("mode",art[1]),("pose",art[0])))
            with urllib.request.urlopen(endpoint["URL"]+path+"?"+urllib.parse.urlencode(args),timeout=3) as r:
                responses.put(("palette",(key,base64.b64encode(r.read()).decode())))
        except OSError:responses.put(("palette",(key,None)))
    threading.Thread(target=fetch,daemon=True).start()
def pose_frame(state,n,palette,right=True):
    key=(state,n,palette,right)
    if len(frames)>420:frames.clear()
    if key in frames:return frames[key]
    source=metadata["states"][state]
    illustrated=len(palette)==6
    size=(128 if palette[5]=="full" else 64) if illustrated else 32
    sx=n*size;sy=0 if illustrated else source["row"]*size
    image=tk.PhotoImage(width=64,height=64)
    root.tk.call(str(image),"copy",str(custom_sheets.get(palette,sheet)),"-from",sx,sy,sx+size,sy+size,"-zoom",max(1,64//size),max(1,64//size),"-subsample",max(1,size//64),max(1,size//64))
    if not right:
        mirrored=tk.PhotoImage(width=64,height=64)
        for x0 in range(64):
            root.tk.call(str(mirrored),"copy",str(image),"-from",x0,0,x0+1,64,"-to",63-x0,0)
        image=mirrored
    runs=[]
    for y in range(64):
        start=None
        for x0 in range(65):
            solid=x0<64 and not image.transparency_get(x0,y)
            if solid and start is None:start=x0
            if not solid and start is not None:runs.append(Rectangle(start,y,x0-start,1));start=None
    frames[key]=(image,(Rectangle*len(runs))(*runs))
    return frames[key]
def shape_window(win,regions,inputs=None):
    win.update_idletasks();xid=int(win.wm_frame(),0)
    shape.XShapeCombineRectangles(display,xid,0,0,0,regions,len(regions),0,0)
    if settings["through"].get():shape.XShapeCombineRectangles(display,xid,2,0,0,None,0,0,0)
    elif inputs is not None:shape.XShapeCombineRectangles(display,xid,2,0,0,inputs,len(inputs),0,0)
    x.XFlush(display)

combo=ttk.Combobox(frame,state="readonly");combo.pack(fill="x")
rows=[];residents=[];pets={};responses=queue.Queue();busy=False;world_paused=False
world_buildings=[];buildings={};building_images={};building_loading=set()
def selected():return rows[combo.current()][0] if 0<=combo.current()<len(rows) else None
def command(action):
    fid=selected()
    if not fid:return
    def work():
        try:r=api(action,ID=fid);responses.put(("message","Ready" if r["Ready"] else r["Items"][0]["Detail"]))
        except Exception as e:responses.put(("message",str(e)))
    threading.Thread(target=work,daemon=True).start()
bar=ttk.Frame(frame);bar.pack(fill="x",pady=7)
for title,fn in [("Return Home",lambda:command("return-home")),("Prepare to Leave",lambda:command("prepare-to-leave")),("Dashboard",lambda:dashboard())]:
    widget=ttk.Button(bar,text=title,command=fn);widget.pack(side="left");labels.append((widget,title))
for key,title in [("through","Click through"),("top","Always on top"),("quiet","Distraction-free")]:
    widget=ttk.Checkbutton(frame,variable=settings[key],text=title,command=persist);widget.pack(anchor="w");labels.append((widget,title))
widget=ttk.Label(frame,text="Frames per second");widget.pack(side="left");labels.append((widget,"Frames per second"))
ttk.OptionMenu(frame,settings["fps"],settings["fps"].get(),6,12,24,command=lambda _:persist()).pack(side="left")
status=tk.StringVar();ttk.Label(root,textvariable=status).pack()
def sync():
    for fid in list(pets):
        if not any(f["ID"]==fid for f in residents) or settings["quiet"].get():pets.pop(fid)[0].destroy()
    if not display or settings["quiet"].get():return
    for i,f in enumerate(residents):
        if f["ID"] in pets:continue
        win=tk.Toplevel(root);win.overrideredirect(True);win.attributes("-topmost",bool(settings["top"].get()))
        label=tk.Label(win,borderwidth=0,highlightthickness=0);label.pack()
        win.bind("<Button-1>",lambda _,fid=f["ID"]:threading.Thread(target=lambda:api("engage",ID=fid,Value="pet"),daemon=True).start())
        win.bind("<Double-Button-1>",lambda _,fid=f["ID"]:dashboard(fid))
        win.bind("<Button-3>",lambda _,fid=f["ID"]:dashboard(fid))
        rng=random.Random(f["ID"]);pos=24+(i*88)%max(1,root.winfo_screenwidth()-88)
        height=max(0,root.winfo_screenheight()-88)
        exterior={"id":None,"y":float(height),"target_y":height,"exit_until":0}
        pets[f["ID"]]=[win,float(pos),label,rng,pos,0,None,True,exterior]
def animate():
    now=time.monotonic();fps=max(1,settings["fps"].get());fps=min(fps,8) if art_mode=="eco" else fps;width=max(1,root.winfo_screenwidth()-64)
    for fid,p in list(pets.items()):
        f=next((v for v in residents if v["ID"]==fid),None)
        if f and f.get("Guest") and f["Guest"]["LeaseAt"]<=time.time()*1000:
            pets.pop(fid)[0].destroy()
            continue
        if not f:continue
        height=max(0,root.winfo_screenheight()-88)
        exterior=p[8]
        act=f["Activity"];scene=f.get("Scene") or {};pose=metadata["aliases"].get(act,act)
        exit_point=scene.get("Exit")
        if exit_point and exit_point["ID"]!=exterior["id"]:
            p[1]=p[4]=width*exit_point["X"]/1000
            exterior.update(id=exit_point["ID"],y=height*exit_point["Y"]/1000,target_y=height*exit_point["Y"]/1000)
            if exit_point.get("House"):
                p[7]=exit_point["FaceRight"]
                exterior["exit_until"]=now+.8
            p[5]=now+3
        if pose not in metadata["states"]:pose="standing"
        partner=pets.get(scene.get("Partner"));moving=act in ("exploring","walking","playing","play","following","settling","running")
        if scene.get("HasTarget"):
            p[4]=width*scene["X"]/1000
            exterior["target_y"]=height*scene["Y"]/1000
            moving=act in ("exploring","approaching","collecting","carrying","settling")
            if moving:pose="carrying object" if scene.get("Carry") else "walking"
        elif partner and scene.get("Session") and act not in ("sleeping","resting","sitting","recalling a memory"):
            p[4]=partner[1]+(72 if fid>scene["Partner"] else -72)
            exterior["target_y"]=partner[8]["y"]
            moving=True
            if act=="approaching":pose="walking"
        elif act=="following":p[4]=root.winfo_pointerx()-32
        elif act=="settling":p[4]=width*.85 if scene.get("Location") in ("right","corner") else width*.15
        elif moving and now>p[5]:
            p[4]=p[3].uniform(0,width)
            exterior["target_y"]=height
            p[5]=now+p[3].uniform(5,16)
        if now<exterior["exit_until"]:
            pose,moving="arriving",False
        if moving and not world_paused:
            dy=max(0,min(height,exterior["target_y"]))-exterior["y"]
            exterior["y"]+=math.copysign(min(abs(dy),42/fps),dy)
            dist=max(0,min(width,p[4]))-p[1];p[1]+=math.copysign(min(abs(dist),42/fps),dist)
            if abs(dist)>9:p[7]=dist>0
            if abs(dist)<3 and pose in ("walking","exploring","running"):pose="looking around"
        desc=metadata["states"][pose];n=int(now*1000/desc["ms"])%desc["frames"]
        palette=palette_id(f)
        if art_mode!="classic":
            actual=act if act in ("giving gift","receiving gift","building","maintaining","collecting","greeting","socialising") and not moving else pose
            palette=(*(palette or ("wolf",(),"silver wolf","")),actual,art_mode)
        load_palette(palette)
        key=palette if palette in custom_sheets else ()
        if len(key)==6:
            phases=10 if key[5]=="full" else 4
            rate=phases/(2 if pose in ("standing","resting","sleeping") else .5)
            n=0 if motion_reduced else int(now*rate)%phases
        if (pose,n,key,p[7])!=p[6]:
            img,regions=pose_frame(pose,n,key,p[7]);p[2].configure(image=img);shape_window(p[0],regions);p[6]=(pose,n,key,p[7])
        p[0].geometry(f"+{int(p[1])}+{int(min(height,max(0,exterior['y'])))}")
    root.after(max(16,1000//fps),animate)

def sync_buildings():
    visible={b["ID"]:b for b in world_buildings if not b.get("Hidden") and b.get("Building") and b.get("Progress")==100}
    if not display or settings["quiet"].get():visible={}
    for ident,(win,_,_) in list(buildings.items()):
        if ident not in visible:win.destroy();del buildings[ident]
    for ident,building in visible.items():
        style=building["Building"]
        parts=building.get("Condition") or {}
        wear=sum((2 if parts.get(k,100)<50 else 1 if parts.get(k,100)<80 else 0) << (2*i) for i,k in enumerate(("roof","walls","floor","entrance","supports","equipment")))
        key=(building["Kind"],style["Tier"],style["Variant"],art_mode,wear)
        if key not in building_images:
            if key not in building_loading:
                building_loading.add(key)
                def fetch(k=key):
                    try:
                        query=urllib.parse.urlencode(dict(kind=k[0],tier=k[1],variant=k[2],wear=k[4]))
                        with urllib.request.urlopen(endpoint["URL"]+("/building.png?" if k[3]=="classic" else "/world-art.png?")+query,timeout=3) as image:
                            responses.put(("building",(k,base64.b64encode(image.read(65536)).decode())))
                    except OSError:responses.put(("building",(k,None)))
                threading.Thread(target=fetch,daemon=True).start()
            continue
        title=style["Title"]
        info=(key,title,building["X"],building["Y"])
        if ident in buildings and buildings[ident][2]==info:continue
        if ident in buildings:buildings.pop(ident)[0].destroy()
        img=building_images[key]
        win=tk.Toplevel(root);win.overrideredirect(True);win.attributes("-topmost",bool(settings["top"].get()))
        text_font=font.nametofont("TkDefaultFont")
        plate=max(88,min(310,root.winfo_screenwidth()-10,text_font.measure(title)+12))
        label=title
        if text_font.measure(label)>plate-12:
            while label and text_font.measure(label+"…")>plate-12:label=label[:-1]
            label+="…"
        left=(plate-64)//2
        cv=tk.Canvas(win,width=plate,height=80,borderwidth=0,highlightthickness=0,background="#dbe8e0")
        cv.create_image(left,0,anchor="nw",image=img)
        cv.create_text(plate//2,71,text=label,font=text_font)
        cv.pack()
        link=endpoint["URL"]+"/?house="+urllib.parse.quote(ident)+"#key="+endpoint["Token"]
        win.bind("<Double-Button-1>",lambda _, u=link:webbrowser.open(u))
        width=max(0,root.winfo_screenwidth()-64);height=max(0,root.winfo_screenheight()-80)
        x=max(0,min(root.winfo_screenwidth()-plate,width*building['X']//1000-left))
        win.geometry(f"+{x}+{height*building['Y']//1000}")
        mask=[]
        for y in range(64):
            start=None
            for x0 in range(65):
                opaque=x0<64 and not img.transparency_get(x0,y)
                if opaque and start is None:start=x0
                if not opaque and start is not None:mask.append(Rectangle(left+start,y,x0-start,1));start=None
        bounds=mask+[Rectangle(0,63,plate,17)]
        shape_window(win,(Rectangle*len(bounds))(*bounds),(Rectangle*len(mask))(*mask))
        buildings[ident]=(win,img,info)

def poll():
    def read():
        try:
            host=api("status")
            words={}
            if host.get("Language")=="de":
                with urllib.request.urlopen(endpoint["URL"]+"/de.json",timeout=3) as response:words=json.load(response)
            responses.put(("fleet",(host,api("fleet"),words)))
        except Exception as e:responses.put(("message",str(e)))
    threading.Thread(target=read,daemon=True).start();root.after(6000,poll)
def consume():
    global rows,residents,world_paused,world_buildings,art_mode,translations,motion_reduced
    while not responses.empty():
        kind,data=responses.get_nowait()
        if kind=="message":status.set(data);continue
        if kind=="palette":
            key,png=data;loading.discard(key)
            if png:
                if len(custom_sheets)>32:custom_sheets.pop(next(iter(custom_sheets)))
                custom_sheets[key]=tk.PhotoImage(data=png)
            continue
        if kind=="building":
            key,png=data;building_loading.discard(key)
            if png:
                if len(building_images)>=128:building_images.pop(next(iter(building_images)))
                picture=tk.PhotoImage(data=png)
                building_images[key]=picture.zoom(2,2) if key[3]=="classic" else picture
                sync_buildings()
            continue
        local,fleet,words=data
        translations=words
        for widget,title in labels:widget.configure(text=tr(title))
        art_mode=local.get("Graphics","classic")
        motion_reduced=local.get("ReducedMotion",False)
        world_buildings=local.get("Objects") or [];prev=selected();world_paused=local.get("WorldPaused",False);residents=[f for f in local["Residents"] + (local.get("Guests") or []) if not (f.get("Scene") or {}).get("Inside")]
        rows=[(f["ID"],f["Name"]+" — "+s["Host"]["Name"]) for s in fleet["Online"] for f in s["Residents"]]
        combo["values"]=[v for _,v in rows]
        if rows:combo.current(next((i for i,r in enumerate(rows) if r[0]==prev),0))
        status.set(local["Host"]["Name"] if display else tr("Desktop overlays require X11 Shape support."));sync();sync_buildings()
    root.after(120,consume)
poll();consume();animate();root.mainloop()
