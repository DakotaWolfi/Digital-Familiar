# Digital Familiar World

The first playable v0.5.0 milestone is **Thistlebrook**, a small 3D village built in Godot. Explore the footpaths, meet Fern, Moss, and Tansy, or look inside a furnished cottage. You can run the illustrated sample on its own or connect to a local Digital Familiar runtime to see your existing household.

[Village overview](docs/thistlebrook.webp) · [Furnished cottage](docs/cottage-interior.webp) · [Tansy the fox](docs/meet-tansy.webp)

## Start playing

Use the standard Godot 4 editor or executable. This milestone was tested with **Godot 4.7.2** using the Compatibility renderer. Import `world/project.godot` and press **F6** with the village scene open, or **F5** to run the project. From the repository root, the command-line equivalent is:

```sh
godot --headless --editor --path world --import
godot --path world
```

| Control | Action |
| --- | --- |
| Drag right mouse button | Orbit and tilt |
| Drag middle mouse button | Pan |
| Scroll | Zoom |
| Left click or choose a name in the sidebar | Select a familiar, building, or visible object |
| `F` | Focus the selection |
| `V` | Switch between spectator and avatar |
| `WASD` or arrow keys | Walk with the avatar, or pan in spectator mode |
| `Q` and `E` | Rotate the camera |
| `Esc` | Close the avatar editor or leave the interior |

Select **Visit interior** on a completed building to see its room and storage. Use **Back to village** to return. Select a familiar to **Pet**, **Greet**, or **Play**. **Avatar studio** lets you set a name, species, colours, markings and accessory. The optional avatar and its appearance belong to the current viewer session. Use **Balanced** or **Low power** to reduce rendering work.

## Connect to a local household

Run the Go runtime built from this feature branch. Select **Connect runtime** in the viewer and choose the running host’s `control.json`. The usual state directories are `$XDG_CONFIG_HOME/DigitalFamiliar` or `~/.config/DigitalFamiliar` on Linux and `%LOCALAPPDATA%\DigitalFamiliar` on Windows. If you use `--dir`, select the file in that directory. The file contains a local owner credential. Keep it private and use it only on the host that generated it.

You can try the connection on a fresh directory first. From the repository root, use three terminals, or start the runtime in the background yourself:

```sh
# Terminal 1
familiar_test_dir="$(mktemp -d)"
printf 'Runtime directory: %s\n' "$familiar_test_dir"
go run ./cmd/familiar --dir "$familiar_test_dir" serve

# Terminal 2, using the printed directory
# Create a disposable resident. Add or furnish buildings from the existing dashboard.
go run ./cmd/familiar --dir /path/to/printed-directory create --name Maple --value fox

# Terminal 3, using the same directory
godot --path world -- --endpoint=/path/to/printed-directory/control.json
```

On Windows, use `familiar-cli.exe --dir <path> serve` and `familiar-cli.exe --dir <path> create --name Maple --value fox`. Choose the connection file in the viewer, or pass `--endpoint=…` after Godot’s `--` separator. A stock v0.4.11 runtime gives an explicit version message. Use the branch build for live mode.

The viewer replaces the sample when a live snapshot arrives. It shows the last observed household read-only if the runtime stops and resumes when the same host becomes reachable. Spectator mode is active at launch. Host controls, migrations, home assignments, building changes and travel still use the existing runtime interfaces.

## Build the standalone viewer

The Godot project has Linux x86-64 and Windows x64 export presets. Install the matching Godot export templates, make `world/build/`, and run the corresponding command from the repo root:

```sh
godot --headless --path world --export-release "Linux x86_64" build/DigitalFamiliarWorld.x86_64
godot --headless --path world --export-release "Windows x64" build/DigitalFamiliarWorld.exe
```

The viewer runs the sample without the Go process. Live mode still needs a compatible runtime on the same host. See the [API contract](docs/API.md) and [verification and recovery notes](docs/RECOVERY.md) for what was exercised.

## Artwork and coverage

The landscape, buildings, furniture, models, icon, shaders and sample characters are original project artwork under the [MIT license](../LICENSE). The Godot engine and bundled engine resources are supplied separately by Godot. If distributing a native export, include the project license and the notices for the Godot build used for the export. The screenshots use the synthetic sample only.

Wolf, cat and fox have the most developed models and poses. Other runtime species use shared modular silhouettes with species features. This milestone uses one village layout and one furnished room with building-specific accents. The interface is currently English. Live projection shows guests as observers can see them and allows the listed interactions with owned local residents. Building editing, travel controls, native Windows export validation, ARM64 and Android remain outside this milestone’s verified coverage.
