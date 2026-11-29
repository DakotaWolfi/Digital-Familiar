#!/usr/bin/env python3
"""Test-only debuggable APK. Run on an Android emulator with a Linux host and a Windows PE host."""
import contextlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from demo import Device, port

def adb(*args):
    return subprocess.check_output(["adb",*args],stderr=subprocess.STDOUT,text=True).strip()

class Phone:
    api = Device.api
    name = "Android"
    def __init__(self,apk):
        self.app="ch.collarpet.familiar"
        adb("install","-r",apk)
        adb("shell","am","start","-n",self.app+"/.MainActivity")
        for _ in range(60):
            try:
                endpoint=json.loads(adb("shell","run-as",self.app,"cat","files/host/control.json"))
                break
            except (subprocess.CalledProcessError,ValueError):time.sleep(1)
        else:raise RuntimeError("Android control endpoint did not start")
        service=adb("shell","dumpsys","activity","services",self.app)
        assert "HostService" in service
        remote=int(endpoint["URL"].rsplit(":",1)[1]);self.control=port();self.wire=port()
        adb("forward","tcp:"+str(self.control),"tcp:"+str(remote))
        adb("forward","tcp:"+str(self.wire),"tcp:47440")
        self.ep=dict(endpoint,URL="http://127.0.0.1:"+str(self.control))
        cfg=self.api("config");cfg["Advertise"]="127.0.0.1:"+str(self.wire);cfg["ReserveRAMMiB"]=128
        self.api("configure",Settings=cfg);s=self.api("status");self.id=s["Host"]["ID"]
        assert s["Hardware"]["OS"]=="android",s
    def close(self):
        adb("forward","--remove","tcp:"+str(self.control))
        adb("forward","--remove","tcp:"+str(self.wire))
        adb("shell","am","force-stop",self.app)

def main():
    apk,binary,pe,wine=sys.argv[1:]
    with tempfile.TemporaryDirectory() as d, contextlib.ExitStack() as cleanup:
        collar=Device(Path(d),"Collar","collar",[str(Path(binary).resolve())]);cleanup.callback(collar.close)
        pc=Device(Path(d),"Desktop","desktop",[wine,str(Path(pe).resolve())]);cleanup.callback(pc.close)
        phone=Phone(apk);cleanup.callback(phone.close)
        assert pc.api("status")["Hardware"]["OS"]=="windows"
        for h in (collar,pc):
            portarg="tcp:"+str(h.port)
            adb("reverse",portarg,portarg);cleanup.callback(adb,"reverse","--remove",portarg)
        pc.api("join",Invitation=collar.api("invite"));phone.api("join",Invitation=collar.api("invite"))
        a=collar.api("create",Name="Aster")["ID"];b=pc.api("create",Name="Bramble")["ID"]
        assert collar.api("migrate",ID=a,Target=pc.id)["Ready"]
        pc.api("interact",ID=a,Other=b,Value="play")
        assert phone.api("return-home",ID=a)["Ready"]
        assert pc.api("migrate",ID=b,Target=phone.id)["Ready"]
        assert pc.api("evacuate",Value="home")["SafeShutdown"]
        pc.stop()
        assert phone.api("chat",ID=b,Text="Hello")["Residence"]==phone.id
        assert collar.api("get",ID=a)["Relationships"][b]>0
        print("Linux → Windows → Linux and Windows → Android transfers passed, including offline desktop.")
if __name__=="__main__":main()
