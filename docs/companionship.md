# Life & Companionship

## Show familiars on PT35 or Sway

Keep your existing host and state directory. With the new Linux binary installed as `familiar`, run these commands inside the Sway session.

```sh
familiar companion --show --backend wayland --profile economy --size 64
familiar companion --hide
familiar companion --toggle
```

The show command can stay running in the foreground as the desktop frontend. The hide command leaves the background host and its residents running. A hidden state is saved. A plain `familiar companion` opens the saved configuration. Set `--fps 8` to override the profile. On a multi-output session use the dashboard's **Desktop monitor habitat** menu. `--output HDMI-A-1` adds a local launcher restriction. Pass `--output ''` to clear it. If the host disallows the named output, the overlay stays empty. A Sway launcher shortcut can start and stop the companion frontend without restarting the runtime.

```ini
bindsym $mod+Shift+f exec familiar companion --toggle
```

Use the full executable path and the host's usual `--dir` argument if PT35 uses a custom installation. A freedesktop launcher can use `Exec=familiar companion --toggle`. `familiar serve` runs without desktop libraries. The X11 backend remains available with `--backend x11` and requires the existing Tk and X Shape dependencies.

## Interact with a companion

Click a visible sprite to pet it. Drag the companion to another position and release it to save the location. Right-click to call it over, offer a cookie or toy, play fetch, ask about its activity, let it rest, request a visit or ask a neighbour to help with a project. Fetch needs an available ball and another local familiar. Click a house to open the owner dashboard. The layer does not take keyboard focus. Use `--click-through` to ignore all clicks, and `--click-through=false` to restore direct interaction.

## Keep the simulation offline

Your familiar walks, explores, plays, eats, visits friends, maintains its house and chooses projects using the built-in simulation. An optional inference provider remains available in the dashboard. It is unnecessary for these activities or for conversations about familiar possessions and projects.

Give familiars room and a few toys or supplies. A playful familiar gravitates toward a ball, an engineer toward puzzles and workshop projects, and a quieter companion chooses resting spots more often. Repeated experiences influence later decisions. A qualifying home project uses the same inventory, reservations and construction workflow as a manually started project.

Review the familiar's current goal, personal project and social opportunities in its detail page. In **Virtual workspace → Simulation settings** select **Relaxed**, **Balanced** or **Lively**. The social interval, pixel collection interval and object limits provide independent controls. Approved image sampling and procedural materials stay within the existing source and storage policies.

## Reproduce the unattended scenario

Run `go test -v -run TestUnattendedCompanionship ./internal/familiar`. The test supplies a small starter household, then runs two simulated hours with three synthetic residents, no inference provider and no owner actions during the simulation. It prints the activities and checks that construction, material-based maintenance, food, organisation, fetch and fragment gathering complete without exceeding object limits.

For a native graphics check, run `python3 scripts/wayland-smoke.py --binary ./familiar-demo` with Sway and Grim installed. The fixture starts a private 640 × 480 compositor and exercises actual pointer input and persistent drag placement.
