"""Optional X11 desktop companions. The owner dashboard also works on Wayland."""
import ctypes as C
import ctypes.util
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
import tkinter as tk
from tkinter import ttk
import urllib.request
import webbrowser
import threading
import queue

state=Path(sys.argv[1]);endpoint=json.loads((state/"control.json").read_text())
def api(op,**kw):
    request=urllib.request.Request(endpoint["URL"]+"/local",data=json.dumps(dict(Action=op,**kw)).encode(),
        headers={"Authorization":"Bearer "+endpoint["Token"],"Content-Type":"application/json"})
    with urllib.request.urlopen(request,timeout=15) as response:return json.load(response)["Data"]
def dashboard(fid=''):
    webbrowser.open(endpoint["URL"]+"/?id="+fid+"#key="+endpoint["Token"])

root=tk.Tk();root.title("Digital Familiar");root.geometry("380x235")
frame=ttk.Frame(root,padding=12);frame.pack(fill="both",expand=True)
opts={"quiet":False,"through":True,"top":True,"fps":12}
try:opts.update(json.loads((state/"companions.json").read_text()))
except (OSError,ValueError):pass
settings={k:tk.IntVar(value=v) for k,v in opts.items()}
def persist():
    (state/"companions.json").write_text(json.dumps({k:v.get() for k,v in settings.items()}))
    for w,*_ in pets.values():w.destroy()
    pets.clear();sync()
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
sprite=tk.PhotoImage(file=sys.argv[2]).zoom(3)
runs=[]
for y in range(sprite.height()):
    start=None
    for x0 in range(sprite.width()+1):
        solid=x0<sprite.width() and not sprite.transparency_get(x0,y)
        if solid and start is None:start=x0
        if not solid and start is not None:runs.append(Rectangle(start,y,x0-start,1));start=None
regions=(Rectangle*len(runs))(*runs)
def shape_window(win):
    win.update_idletasks()
    xid=int(win.wm_frame(),0)
    shape.XShapeCombineRectangles(display,xid,0,0,0,regions,len(runs),0,0)
    if settings["through"].get():shape.XShapeCombineRectangles(display,xid,2,0,0,None,0,0,0)
    x.XFlush(display)

combo=ttk.Combobox(frame,state="readonly");combo.pack(fill="x")
rows=[];residents=[];pets={};responses=queue.Queue();busy=False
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
    ttk.Button(bar,text=title,command=fn).pack(side="left")
for key,title in [("through","Click through"),("top","Always on top"),("quiet","Distraction-free")]:
    ttk.Checkbutton(frame,variable=settings[key],text=title,command=persist).pack(anchor="w")
ttk.Label(frame,text="Frames per second").pack(side="left")
ttk.OptionMenu(frame,settings["fps"],settings["fps"].get(),6,12,24,command=lambda _:persist()).pack(side="left")
status=tk.StringVar();ttk.Label(root,textvariable=status).pack()
def sync():
    for fid in list(pets):
        if not any(f["ID"]==fid for f in residents) or settings["quiet"].get():pets.pop(fid)[0].destroy()
    if not display or settings["quiet"].get():return
    for i,f in enumerate(residents):
        if f["ID"] in pets:continue
        win=tk.Toplevel(root);win.overrideredirect(True);win.attributes("-topmost",bool(settings["top"].get()))
        label=tk.Label(win,image=sprite,borderwidth=0,highlightthickness=0);label.pack()
        pos=40+i*90;win.geometry(f"+{pos}+{root.winfo_screenheight()-105}")
        win.bind("<Button-1>",lambda _,fid=f["ID"]:dashboard(fid))
        shape_window(win);pets[f["ID"]]=[win,pos]
def animate():
    for fid,p in pets.items():
        f=next((v for v in residents if v["ID"]==fid),None)
        if f and f["Activity"] not in ("sleep","resting"):
            p[1]=(p[1]+1)%max(1,root.winfo_screenwidth()-72)
            p[0].geometry(f"+{p[1]}+{root.winfo_screenheight()-105}")
    root.after(max(16,1000//max(1,settings["fps"].get())),animate)
def poll():
    def read():
        try:responses.put(("fleet",(api("status"),api("fleet"))))
        except Exception as e:responses.put(("message",str(e)))
    threading.Thread(target=read,daemon=True).start();root.after(6000,poll)
def consume():
    global rows,residents
    while not responses.empty():
        kind,data=responses.get_nowait()
        if kind=="message":status.set(data);continue
        local,fleet=data;prev=selected();residents=local["Residents"]
        rows=[(f["ID"],f["Name"]+" — "+s["Host"]["Name"]) for s in fleet["Online"] for f in s["Residents"]]
        combo["values"]=[v for _,v in rows]
        if rows:combo.current(next((i for i,r in enumerate(rows) if r[0]==prev),0))
        status.set(local["Host"]["Name"] if display else "Desktop overlays require X11 Shape support.");sync()
    root.after(120,consume)
poll();consume();animate();root.mainloop()
