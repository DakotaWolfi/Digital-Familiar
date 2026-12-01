#!/usr/bin/env python3
"""Visit in both directions between an Android APK and a Windows runtime over a disposable PHP/MySQL hub."""
import argparse
import contextlib
import json
import os
from pathlib import Path
import runpy
import subprocess
import tempfile
import threading

from demo import Device, port

android = runpy.run_path(str(Path(__file__).with_name('android-https-smoke.py')))
adb, Phone, until, native_command = (android[name] for name in ('adb', 'Phone', 'until', 'native_command'))
travel = runpy.run_path(str(Path(__file__).with_name('global-travel-smoke.py')))
LocalTLS, sync, hub_api, local_ids, quiet_world, current_guest, expect_guest_state = (
    travel[name] for name in ('LocalTLS', 'sync', 'hub_api', 'local_ids', 'quiet_world', 'current_guest', 'expect_guest_state')
)


def android_host(apk, certificate, cleanup):
    phone = Phone(apk)
    cleanup.callback(phone.close)
    sandbox = adb('shell', 'run-as', phone.app, 'pwd')
    folder = sandbox + '/files/visitor-fixture'
    apk_path = adb('shell', 'pm', 'path', phone.app).splitlines()[0].removeprefix('package:')
    binary = str(Path(apk_path).parent / 'lib/x86_64/libfamiliar.so')
    subprocess.run(native_command(phone.app, f'mkdir -p {folder} && cat > {folder}/roots.pem'),
                   input=certificate.read_bytes(), check=True)
    process = subprocess.Popen(native_command(phone.app,
        f'echo $$ > {folder}/pid; export HOME={sandbox}/files SSL_CERT_FILE={folder}/roots.pem SSL_CERT_DIR={folder}; '
        f'exec {binary} --dir {folder} serve --listen 127.0.0.1:0'),
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    cleanup.callback(process.terminate)
    def endpoint():
        return json.loads(adb('shell', 'run-as', phone.app, 'cat', folder + '/control.json'))
    ep = until('Android visitor fixture runtime', endpoint)
    guest_port = ep['URL'].rsplit(':', 1)[1]
    local = port()
    adb('forward', f'tcp:{local}', 'tcp:' + guest_port)
    cleanup.callback(adb, 'forward', '--remove', f'tcp:{local}')
    pid = adb('shell', 'run-as', phone.app, 'cat', folder + '/pid')
    assert pid.isdecimal()
    cleanup.callback(adb, 'shell', 'run-as', phone.app, 'kill', '-TERM', pid)
    phone.ep = dict(ep, URL=f'http://127.0.0.1:{local}')
    status = phone.api('status')
    assert status['Hardware']['OS'] == 'android'
    phone.id = status['Host']['ID']
    settings = phone.api('config')
    settings.update(ReserveRAMMiB=128, AutoCapacity=False, MaxResidents=4, Discover=False)
    phone.api('configure', Settings=settings)
    return phone


def run(args):
    keys = json.loads(args.keys.read_text())
    with tempfile.TemporaryDirectory() as work, contextlib.ExitStack() as cleanup:
        folder = Path(work)
        cert, key = folder/'tls.pem', folder/'tls.key'
        subprocess.run(['openssl', 'req', '-newkey', 'rsa:2048', '-nodes', '-x509', '-days', '1',
                        '-subj', '/CN=Familiar visitor fixture', '-addext', 'subjectAltName=IP:10.0.2.2,IP:127.0.0.1',
                        '-keyout', str(key), '-out', str(cert)], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        proxy = LocalTLS(cert, key, args.php_port)
        threading.Thread(target=proxy.serve_forever, daemon=True).start()
        cleanup.callback(proxy.server_close)
        cleanup.callback(proxy.shutdown)
        # Only the explicitly tagged Windows fixture understands this variable.
        os.environ['FAMILIAR_DEMO_HUB_CA'] = 'Z:' + str(cert).replace('/', '\\')
        pc = Device(folder, 'Windows visitor habitat', 'desktop', [args.wine, str(args.windows.resolve())])
        cleanup.callback(pc.close)
        phone = android_host(args.apk, cert, cleanup)
        assert pc.api('status')['Hardware']['OS'] == 'windows'
        for host, ip, owner in ((pc, '127.0.0.1', 'owner_a'), (phone, '10.0.2.2', 'owner_b')):
            address = f'https://{ip}:{proxy.server_port}'
            hub_api(host, 'global-enroll', Target=address, Text=keys[owner])
            host.api('global-settings', Value='hosting', Reserve=True)
            sync(host)
            quiet_world(host)
        for source, target in ((pc, phone), (phone, pc)):
            familiar = source.api('create', Name='Fixture traveller')['ID']
            assert target.id in [d['host'] for d in hub_api(source, 'global-directory')]
            trip = hub_api(source, 'global-depart', ID=familiar, Target=target.id, Value='12')['id']
            sync(target)
            projected = next(g for g in target.api('status')['Guests'] if g['Guest']['Trip'] == trip)
            assert projected['Guest']['Familiar'] == familiar
            assert familiar not in local_ids(source) | local_ids(target)
            assert target.api('engage', ID=trip, Value='pet')
            target.api('world', ID=trip, Value='desktop-hold')
            target.api('world', ID=trip, Value='desktop-place', X=440, Y=800)
            assert next(g for g in target.api('status')['Guests'] if g['Guest']['Trip'] == trip)['Position'] == [440, 800]
            guide = target.api('create', Name='Fixture guide')['ID']
            target.api('engage', ID=guide, Value='attention')
            target.api('world', ID=guide, Value='desktop-place', X=710, Y=800)
            result = target.api('interact', ID=guide, Other='guest-' + trip, Value='play')
            assert 'Approaching' in result
            arriving = current_guest(target, trip)
            assert arriving['Scene']['Session']
            expect_guest_state(target, trip, 'playing')
            print(f'Shared play reached contact on {target.api("status")["Hardware"]["OS"]}.', flush=True)
            hub_api(source, 'global-recall', ID=trip)
            sync(target)
            until('durable visitor return', lambda: (sync(source), familiar in local_ids(source))[1])
            assert familiar not in local_ids(target)
            assert trip not in [g['Guest']['Trip'] for g in target.api('status').get('Guests', [])]
        print('Two-way Windows and Android APK visits, petting, pickup, shared play, recall and exclusive return passed.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--apk', required=True, type=Path)
    parser.add_argument('--windows', required=True, type=Path)
    parser.add_argument('--wine', default='wine')
    parser.add_argument('--keys', required=True, type=Path)
    parser.add_argument('--php-port', required=True, type=int)
    parser.add_argument('--mysql')
    parser.add_argument('--mysql-port')
    run(parser.parse_args())
