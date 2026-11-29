#!/usr/bin/env python3
"""Exercise the Go companion on a private Sway compositor with headless outputs."""
import argparse
import json
import os
from pathlib import Path
import shutil
import socket
import struct
import subprocess
import tempfile
import time

from demo import Device

def eventually(test, description, seconds=14):
    until=time.monotonic()+seconds
    error=None
    while time.monotonic()<until:
        try:
            result=test()
            if result:
                return result
        except (RuntimeError, OSError, ValueError, subprocess.CalledProcessError) as exc:
            error=exc
        time.sleep(.15)
    raise AssertionError(f"{description}: {error}")

class Pointer:
    """Test input, scoped to this process's isolated compositor."""
    def __init__(self,path):
        self.conn=socket.socket(socket.AF_UNIX)
        self.conn.settimeout(4)
        self.conn.connect(str(path))
        self.file=self.conn.makefile("rb")
        self.send(1,1,2)
        self.send(1,0,3)
        manager=0
        while True:
            head=self.file.read(8)
            assert len(head)==8
            obj,op,count=struct.unpack("=IHH",head)
            data=self.file.read(count-8)
            if obj==3:
                break
            if obj==2 and op==0:
                name,n=struct.unpack_from("=II",data)
                if data[8:7+n]==b"zwlr_virtual_pointer_manager_v1":
                    manager=name
        assert manager,"Sway did not offer test pointer protocol"
        iface=b"zwlr_virtual_pointer_manager_v1\0"
        args=struct.pack("=II",manager,len(iface))+iface.ljust((len(iface)+3)&~3,b"\0")+struct.pack("=II",1,4)
        self.conn.sendall(struct.pack("=IHH",2,0,8+len(args))+args)
        self.send(4,0,0,5)
    def send(self,obj,op,*args):
        self.conn.sendall(struct.pack("=IHH"+"I"*len(args),obj,op,8+4*len(args),*args))
    def move(self,x,y,w=640,h=480):
        self.send(5,1,1,x,y,w,h)
        self.send(5,4)
        time.sleep(.08)
    def button(self,pressed,code=272):
        self.send(5,2,1,code,int(pressed))
        self.send(5,4)
        time.sleep(.11)
    def close(self):
        self.file.close()
        self.conn.close()

def screenshot(grim,env,name):
    data=subprocess.check_output([grim,"-o",name,"-t","ppm","-"],env=env,stderr=subprocess.DEVNULL)
    magic,dims,range_,rgb=data.split(b"\n",3)
    w,h=map(int,dims.split())
    assert magic==b"P6" and range_==b"255" and len(rgb)==w*h*3
    return w,h,rgb

def spot(picture,x,y):
    w,_,rgb=picture
    return rgb[(y*w+x)*3:(y*w+x)*3+3]

def visible(before,after,rect):
    for y in range(rect[1],rect[3]):
        for x in range(rect[0],rect[2]):
            if spot(before,x,y)!=spot(after,x,y):
                return x,y
    return None

def run(binary,sway,swaymsg,grim):
    with tempfile.TemporaryDirectory() as temp:
        root=Path(temp)
        runtime=root/"wayland";runtime.mkdir(mode=0o700)
        config=root/"sway.conf"
        config.write_text("output HEADLESS-1 mode 640x480 position 0 0 bg #283d32 solid_color\nxwayland disable\n")
        env={**os.environ,"XDG_RUNTIME_DIR":str(runtime),"WLR_BACKENDS":"headless","WLR_HEADLESS_OUTPUTS":"1","WLR_RENDERER":"pixman","WLR_LIBINPUT_NO_DEVICES":"1","XDG_SESSION_TYPE":"wayland"}
        env.pop("WAYLAND_DISPLAY",None)
        env.pop("SWAYSOCK",None)
        env["PATH"]=str(Path(sway).resolve().parent)+os.pathsep+env.get("PATH","")
        log=(root/"sway.log").open("w+")
        server=subprocess.Popen([sway,"-c",str(config)],env=env,stdout=log,stderr=log)
        pet=None
        host=None
        pointer=None
        overlay=(root/"overlay.log").open("w+")
        try:
            wl=eventually(lambda:next((p for p in runtime.glob("wayland-*") if not p.name.endswith(".lock")),None),"Sway socket")
            env["WAYLAND_DISPLAY"]=wl.name
            env["SWAYSOCK"]=str(eventually(lambda:next(iter(runtime.glob("sway-ipc.*.sock")),None),"Sway IPC"))
            before=eventually(lambda:screenshot(grim,env,"HEADLESS-1"),"initial 640 × 480 frame")
            assert before[:2]==(640,480),before[:2]
            pointer=Pointer(wl)
            host=Device(root,"Wayland fixture","desktop",[binary])
            host.api("world",Value="pause-world")
            fid=host.api("create",Name="Fixture companion")["ID"]
            den=host.api("world",ID=fid,Value="build",Name="den",X=660,Y=610)["ID"]
            host.stop()
            path=host.path/"host.json"
            state=json.loads(path.read_text())
            state["Projects"][den].update(Finished=int(time.time()),Stage=2)
            path.write_text(json.dumps(state))
            host.start()
            host.api("world",ID=fid,Value="desktop-place",X=210,Y=740,Name="HEADLESS-1")
            pet=subprocess.Popen([binary,"--dir",str(host.path),"companion","--backend","wayland","--show","--size","64","--fps","8"],env=env,stdout=overlay,stderr=overlay)
            eventually(lambda:host.api("desktop-habitat")["Displays"],"native monitor registration")
            assert pet.poll() is None
            picture=eventually(lambda:(f if visible(before,f,(119,311,185,376)) else None) if (f:=screenshot(grim,env,"HEADLESS-1")) else None,"transparent sprite")
            assert visible(before,picture,(378,253,437,325)),"house missing from native overlay"
            assert spot(before,20,20)==spot(picture,20,20),"blank desktop stopped being transparent"
            pointer.move(119,309)
            pointer.button(True);pointer.button(False)
            assert not any(m["Kind"]=="pet" for m in host.api("get",ID=fid)["Memories"] or [])
            pix=visible(before,picture,(130,327,158,364))
            assert pix
            pointer.move(*pix)
            pointer.button(True);pointer.button(False)
            eventually(lambda:any(m["Kind"]=="pet" for m in host.api("get",ID=fid)["Memories"] or []),"native pointer petting")
            # The pet response changes the sprite. Pick a fresh visible pixel.
            time.sleep(1)
            pic=screenshot(grim,env,"HEADLESS-1")
            p=visible(before,pic,(130,337,165,363))
            assert p
            pointer.move(*p)
            pointer.button(True)
            pointer.move(p[0]+106,p[1]-65)
            pointer.button(False)
            result=eventually(lambda:host.api("status")["Residents"][0]["Scene"]["Exit"] if host.api("status")["Residents"][0]["Scene"]["Exit"]["X"]>280 else None,"drag persisted through the owner API")
            assert result["Y"]<680 and result["Display"]=="HEADLESS-1"
            dwell=time.monotonic()
            cpu_file=Path(f"/proc/{pet.pid}/stat")
            ticks=lambda:sum(map(int,cpu_file.read_text().split(") ",1)[1].split()[11:13]))
            old=ticks()
            time.sleep(3)
            used=(ticks()-old)/os.sysconf("SC_CLK_TCK")
            rss=next(x.strip() for x in Path(f"/proc/{pet.pid}/status").read_text().splitlines() if x.startswith("VmRSS:"))
            print(f"Sway 640 × 480, 8 fps, one familiar and a house: {100*used/(time.monotonic()-dwell):.1f}% of one logical CPU, {rss}.")
            subprocess.run([binary,"--dir",str(host.path),"companion","--hide"],check=True,env=env,timeout=5)
            pet.wait(timeout=8)
            assert host.api("status")["Current"]==1
            for key in ("X","Y","Display"):
                assert host.api("status")["Residents"][0]["Scene"]["Exit"][key]==result[key]
            print("Native Wayland painting, empty hit area, direct petting, drag persistence and hide with runtime still running passed.")
        except Exception:
            log.seek(0);overlay.seek(0)
            print(log.read()[-6000:]);print(overlay.read()[-3000:])
            raise
        finally:
            if pointer:pointer.close()
            if pet is not None and pet.poll() is None:
                pet.terminate();pet.wait(timeout=5)
            if host:host.close()
            server.terminate();server.wait(timeout=8)
            log.close();overlay.close()

if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary",required=True)
    for tool in ("sway","swaymsg","grim"):
        parser.add_argument("--"+tool,default=shutil.which(tool))
    p=parser.parse_args()
    if not all((p.sway,p.swaymsg,p.grim)):parser.error("install sway, swaymsg and grim")
    run(str(Path(p.binary).resolve()),p.sway,p.swaymsg,p.grim)
