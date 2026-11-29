#!/usr/bin/env python3
"""API 35 application lifecycle and repeated empty-phone migration on emulator NAT."""
import contextlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from demo import Device, port

APP = "ch.collarpet.familiar.living"

def adb(*args):
    return subprocess.check_output(["adb", *args], stderr=subprocess.STDOUT, text=True).strip()

def until(label, test, seconds=45):
    end = time.monotonic() + seconds
    error = None
    while time.monotonic() < end:
        try:
            value = test()
            if value:
                return value
        except (OSError, RuntimeError, ValueError, subprocess.CalledProcessError) as e:
            error = e
        time.sleep(.4)
    raise RuntimeError(label + " timed out: " + str(error))

class Phone:
    api = Device.api
    name = "Android"
    def __init__(self, apk, app=APP):
        self.app=app
        self.control = port()
        adb("install", "-r", apk)
        adb("shell","pm","grant",self.app,"android.permission.POST_NOTIFICATIONS")
        self.start()
        cfg = self.api("config")
        cfg.update(ReserveRAMMiB=128, AutoCapacity=False, MaxResidents=4, Discover=False)
        self.api("configure", Settings=cfg)
        self.id = self.api("status")["Host"]["ID"]

    def start(self):
        adb("shell","input","keyevent","KEYCODE_WAKEUP")
        adb("shell","wm","dismiss-keyguard")
        # Explicitly launch as the current owner through the normal launcher intent.
        result=adb("shell","am","start","-W","--user","current","-a","android.intent.action.MAIN","-c","android.intent.category.LAUNCHER","-f","0x10200000","-n",self.app+"/ch.collarpet.familiar.MainActivity")
        print("Android launcher:",result,flush=True)
        if "Error" in result: raise RuntimeError("Launcher failed: "+result)
        def ready():
            ep = json.loads(adb("shell", "run-as", self.app, "cat", "files/host/control.json"))
            guest = ep["URL"].rsplit(":",1)[1]
            adb("forward", "tcp:"+str(self.control), "tcp:"+guest)
            self.ep = dict(ep, URL="http://127.0.0.1:"+str(self.control))
            return self.api("status")["Hardware"]["OS"] == "android"
        try:
            until("Android foreground host", ready, 60)
        except RuntimeError:
            # Report only lifecycle symptoms. The endpoint file contains a credential.
            logs=adb("logcat","-d","-b","main","-b","system","-b","crash","-s","AndroidRuntime:E","DigitalFamiliar:W","ActivityManager:I","ActivityTaskManager:I")
            logs="\n".join(l for l in logs.splitlines() if self.app in l or "Exception" in l or "DigitalFamiliar" in l)
            print("Activity/service log:", logs[-4000:], flush=True)
            print("Service running:", "HostService" in adb("shell","dumpsys","activity","services",self.app))
            try:
                msg=adb("shell","run-as",self.app,"tail","-n","2","files/host/startup.log")
                print("Runtime startup:", "listening" if "listening" in msg else msg[:240])
            except subprocess.CalledProcessError: pass
            raise
        assert "HostService" in adb("shell", "dumpsys", "activity", "services", self.app)

    def close(self):
        adb("forward", "--remove", "tcp:"+str(self.control))
        adb("shell", "am", "force-stop", self.app)

def main():
    apk, binary, pe, wine, old_apk = sys.argv[1:]
    with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as cleanup:
        pc = Device(Path(tmp),"Windows","desktop",[wine,str(Path(pe).resolve())])
        cleanup.callback(pc.close)
        linux = Device(Path(tmp),"Linux","general",[str(Path(binary).resolve())])
        cleanup.callback(linux.close)
        # A separate, differently signed v0.1 installation already owns a resident.
        # Keep its real app-private data through installation and use of Living.
        old = Phone(old_apk, "ch.collarpet.familiar")
        cleanup.callback(old.close)
        old_f=old.api("create",Name="Original resident")["ID"]
        old.api("remember",ID=old_f,Text="Original sandbox marker",Value="private")
        original=old.api("get",ID=old_f)
        adb("shell","am","force-stop","--user","current",old.app)
        phone = Phone(apk)
        cleanup.callback(phone.close)
        assert pc.api("status")["Hardware"]["OS"] == "windows"
        # Native emulator Wi-Fi/NAT exposes the host's loopback as 10.0.2.2.
        # ADB is used only for owner/test control, never for peer traffic.
        gateway="10.0.2.2:"+str(pc.port)
        invite = pc.api("invite")
        invite["Host"]["Address"] = "192.0.2.100:1"
        def join_when_ready():
            try:
                phone.api("join", Invitation=invite, Target=gateway)
                return True
            except RuntimeError as e:
                if "network is unreachable" not in str(e):
                    raise AssertionError("Authenticated Android pairing failed") from e
                return False
        until("Android NAT ready for authenticated pairing",join_when_ready,30)
        assert phone.api("test-connection",ID=pc.id,Target=gateway)["Host"]["ID"]==pc.id
        linux.api("join", Invitation=pc.api("invite"))
        # Direct enrollment is required only once. Hosting is independent of residents.
        b = pc.api("create", Name="Birch")["ID"]
        c = pc.api("create", Name="Copper")["ID"]
        f = phone.api("create", Name="Traveller")["ID"]
        phone.api("remember", ID=f, Text="Synthetic round-trip marker", Value="private")
        beginning = phone.api("get", ID=f)
        def phone_up():
            return next((p for p in pc.api("diagnostics")["Peers"] if p["ID"]==phone.id and p["ReturnPath"]>0 and p["Compatible"]), None)
        until("authenticated Android callback",phone_up)
        net = phone.api("diagnostics")
        assert net["Addresses"] and "47442" in net["Listener"] and net["Available"]>0,net["Listener"]
        for i in range(3):
            report=phone.api("migrate", ID=f, Target=pc.id)
            assert report["Ready"],report
            assert {x["ID"] for x in pc.api("status")["Residents"]} == {b,c,f}
            assert phone.api("status")["Current"] == 0
            dest=next(d for d in pc.api("destinations",ID=f) if d["Host"]["ID"]==phone.id)
            assert dest["Available"],dest
            if i==0:
                adb("shell","input","keyevent","KEYCODE_HOME")
                adb("shell","input","keyevent","KEYCODE_SLEEP")
                assert phone.api("status")["Host"]["ID"]==phone.id
                adb("shell","input","keyevent","KEYCODE_WAKEUP")
                adb("shell","wm","dismiss-keyguard")
                phone.start()
            if i==1:
                adb("shell","settings","put","system","accelerometer_rotation","0")
                adb("shell","settings","put","system","user_rotation","1")
                adb("shell","svc","wifi","disable");time.sleep(2);adb("shell","svc","wifi","enable")
                until("phone route after Wi-Fi reconnect",lambda:phone.api("test-connection",ID=pc.id,Target=gateway)["Host"]["ID"]==pc.id)
                until("host after Wi-Fi and rotation",phone_up)
            report=pc.api("return-home",ID=f)
            assert report["Ready"],report
            residents={x["ID"] for x in pc.api("status")["Residents"]}
            assert residents=={b,c}
            returned=phone.api("get",ID=f)
            assert returned["ID"]==f and returned["Home"]==phone.id and returned["Epoch"]==3+i*2
            assert returned["Memories"][:len(beginning["Memories"])]==beginning["Memories"]
        print("Three round trips, empty-phone admission, network toggle and lock/unlock passed.", flush=True)
        assert phone_up()["Transport"]=="authenticated return path"
        # Relaunch the installed app after a forced process termination; keep its private data.
        adb("shell","am","force-stop","--user","current",APP)
        def stopped():
            return APP not in adb("shell","ps","-A","-o","NAME").splitlines()
        until("old Android process exited",stopped)
        phone.start()
        recovered=phone.api("get",ID=f)
        assert recovered["Epoch"]==7 and recovered["Home"]==phone.id
        phone.api("engage",ID=f,Value="pet")
        old.start()
        preserved=old.api("get",ID=old_f)
        assert old.api("status")["Host"]["ID"]==old.id!=phone.id
        for key in ("ID","Home","Epoch","Owner","Personality","Relationships","History"):
            assert preserved[key]==original[key],key
        assert preserved["Memories"][:len(original["Memories"])]==original["Memories"]
        assert old.api("status")["Current"]==1 and phone.api("status")["Current"]==1
        print("Separately signed original and Living installations coexist on distinct ports and retain their own resident, home, epoch and memories.",flush=True)
        pc.stop()
        assert phone.api("chat",ID=f,Text="What are you doing?")["Residence"]==phone.id
        print("Three Android → Windows → empty Android round trips passed with a single authority, two permanent PC residents, NAT callback, Wi-Fi toggle, lock, background, rotation, process restart and offline interaction.")
if __name__=="__main__":
    main()
