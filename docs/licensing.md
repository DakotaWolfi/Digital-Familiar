# Dependency and asset inventory

The MIT grant in the repository root covers the project's original Go, Java, JavaScript, Python, shell, HTML, CSS, documentation and artwork. Downstream distributors should include both `LICENSE` and `THIRD_PARTY_NOTICES.txt`. The runtime embeds both files. The Android package also includes them as readable assets.

| Component | Distribution and license review |
| --- | --- |
| Familiar runtime and interfaces | Original source under MIT. The Go module has no external application modules. |
| Wolf artwork | The original 24×24 sprite is defined pixel by pixel in `scripts/sprite.py`; `wolf.png` is its lossless rendering. The project MIT license covers both. Windows palette variants are calculated from those same pixels. |
| Go 1.27.4 | The executables link the Go runtime and standard library. Go's BSD-3-Clause terms permit binary redistribution with notices. The Go patent grant and notices from selected upstream implementations accompany the release. Versions of Go's own bundled x/crypto, x/net, x/sys and x/text modules are recorded in the notices. [Go license](https://go.dev/LICENSE) |
| Numerical and cryptographic code, Unicode data | Examined the files selected by Go for Linux amd64/arm64, Windows amd64 and Android ARM64 and the optional x86-64 test build. The retained upstream texts cover Inferno memory routines, fiat-crypto, Sun fdlibm, Cephes, SLEEF, Rijndael, ARM SHA-512 attribution and Unicode data. These components keep their upstream grants. [Unicode terms](https://www.unicode.org/license.txt) |
| Platform interfaces and icons | The applications call installed Win32, Android, Python/Tk and X11 interfaces. Windows and Android load their standard icons from the OS. Fonts come from the user's operating system. The project distributes its own sprite. |
| Android Java and packaging | The release DEX inventory contains the two project classes, one inner class and the D8-generated lambda adapters. The APK contains the project runtime, app manifest/resources, notices and signature. SDK tools, platform JARs and emulator images are build/test dependencies. |
| Optional inference | Ollama and llama.cpp are accessed using their loopback HTTP APIs. Users supply the engine and their chosen model. Engines, model weights and vendor accelerator drivers are absent from the distribution. |
| CI actions | Actions checkout, setup-go, setup-java, upload-artifact and download-artifact are MIT. ReactiveCircus Android Emulator Runner is Apache-2.0. Workflows reference upstream commits; action implementations are downloaded by CI. |
| Test infrastructure | Wine, QEMU, the AOSP Bionic linker, Chromium, Xvfb and Android emulator tools run the fixtures. The project supplies its acceptance fixtures as source. Release archives contain project binaries, documentation and selected host tools. |

The notice review used `go list -deps -json ./cmd/familiar` for each target, the toolchain's root and bundled-module license/patent files, selected source notices, `dexdump`, APK file listings and a byte-for-byte sprite regeneration check. The release archive builder includes only its explicit inputs. Runtime directories, private keys, owner tokens, invitations, debug keystores and personal configuration are excluded.
