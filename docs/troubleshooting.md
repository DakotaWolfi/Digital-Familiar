# Network and desktop troubleshooting

**A phone can observe Windows but is absent from its destination list.** Open **Network diagnostics** on both devices. Compare the local host UUID, advertised address, listener port, resident slots and paired peer. A displayed remote wolf confirms an outgoing connection. For an incoming migration, test the reverse direction independently. A phone with zero residents can accept arrivals.

| What the report shows | Action |
| --- | --- |
| Phone has no active runtime or host notification | Open Living. Allow notifications and use **Resume arrivals**. On devices that suspend background applications, allow the owner's familiar host to continue on Wi-Fi. |
| Advertised address is loopback, a VPN, an old address, or an unexpected adapter | Use the phone's actual Wi-Fi IP with the port in its report. Test it from Windows. For initial pairing, enter that reachable address below the invitation. Existing device and household credentials still authenticate the connection. |
| Direct test fails but the other device can connect | Pair the two v0.2 hosts and refresh on the device with outbound connectivity. Diagnostics records **authenticated return path** when a reverse request succeeds. The migration destination remains the selected host. |
| No multicast packets or an expired advertisement | Put both devices on a shared LAN that permits client-to-client traffic. Signed discovery uses DNS-SD `_digital-familiar._tcp.local` over UDP 5353 and the compatible IPv4 beacon on UDP 47441. Direct pairing and authenticated return routing work independently of either multicast channel. |
| Windows receives no incoming TCP | On a trusted private LAN, inspect Windows Defender Firewall for the actual background executable. Allow its listening TCP port on **Private** with **LocalSubnet** scope if the local policy permits. Scope rules to the program/port and network profile. A new extraction directory can require a new program path. [Microsoft firewall rules](https://learn.microsoft.com/windows/security/operating-system-security/network-security/windows-firewall/rules) |
| Authentication, certificate identity or protocol check fails | Compare the destination's permanent ID and make sure the IP belongs to that installation. Pair a genuinely new, empty installation using a private, fresh invitation. A different app installation on the same phone has a different identity. |
| Host is visible but the destination is disabled | Read the explanation by its name. Resume paused admissions, release unnecessary reserved slots, or review RAM, disk, battery and temperature. A home reservation can admit that particular returning resident even with zero general slots. |
| Migration is interrupted | Keep both authorities powered and use **Recover transfers**. Before release, the frozen source can roll back. After a durable release, the source retries the decided transfer. A completed report requires evidence at the destination and release at the source. Other residents can keep running. |
| Windows wolves ignore the mouse | Clear **Click through** and **Distraction-free** under tray **Companion options**. Click the visible fur. Transparent pixels pass clicks through. Double-click opens the individual window. Right-click opens the menu. |
| A long memory exceeds the native bubble | Open the individual window to read it in the scrollable memory list. The tray controls activity changes, continuous labels, hover, speech only and hidden text. |
| No temperature, GPU or model reading | The host continues on CPU. A real model benchmark and a supported backend enable optional inference enhancements. Use a measured power sample on a collar before **Prepare to Leave**. |

On the command line, use the following with the existing trusted local host. IPv6 literal endpoints use `[address]:port`. Windows commands use `familiar-cli.exe`.

```sh
familiar diagnostics
familiar test-connection --id PAIRED_HOST_ID --to 192.168.1.24:47440
familiar destinations --id FAMILIAR_ID
familiar return-home --id FAMILIAR_ID
familiar recover
familiar diagnostic-export
```

The interactive diagnostics view is private. **Copy redacted report** omits host UUIDs, user host names, addresses, familiar identities, memories and credentials, while retaining port numbers, generic advice, capacity, last direction/time and authentication status. Share that export if you want help comparing the two sides.
