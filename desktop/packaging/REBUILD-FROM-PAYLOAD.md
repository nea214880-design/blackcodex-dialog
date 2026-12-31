# Rebuilding the Windows desktop portion

The readable files under resources/app are the source of the DIALOG Electron application. Its UI is served by the self-hosted web server, which is distributed separately with its own source. Neither the app nor the package manager verifies a vendor signature on a modified FFmpeg library. This Windows package is unsigned.

For a **fresh output directory**, use the matching complete DIALOG 0.8 source release including compliance/media-source, or reconstruct the Windows-only build tree from this package on Linux:
1. Create a fresh source directory. Copy resources/app into desktop. For a portable payload, in your fresh copy set "dialogDistribution" to "installed" in desktop/package.json (the builder derives its Portable variant). Do not use a directory containing a user profile.
2. Copy the contents of packaging-source/desktop/ into desktop/ and packaging-source/scripts/ into scripts/. Copy README-RU.md to desktop/DESKTOP-RU.md and the contents of licenses/build-tools/ to desktop/LEGAL/. Copy LICENSE-DIALOG.txt to LICENSE and licenses/COPYRIGHT-DIALOG.md to COPYRIGHT.md. Copy the entire media-source/ directory to compliance/media-source/.
3. Use Node 24.24.0, npm, Python 3, Linux and NSIS 3.13-1 for x64. Fetch official Electron 45.8.3 Windows x64, verify SHA256 ecd177071a451c969516cc945187ea1c9dcd5c95804c852081e8d36a994c7600. The included scripts/fetch-nsis-debian.sh checks the NSIS compiler's hash and never installs a system package.
4. From the reconstructed source root run:
```bash
bash scripts/fetch-nsis-debian.sh "$PWD/../nsis-tools"
export NSISDIR="$(cd ../nsis-tools/root/usr/share/nsis && pwd)"
python3 scripts/build-windows.py --runtime ../electron-v45.8.3-win32-x64.zip --out ../windows-output --stage ../windows-stage --makensis "$(cd ../nsis-tools/root/usr/bin && pwd)/makensis"
```
For the external runtime use Electron's official source tag v45.8.3, its DEPS, Chromium and upstream build instructions. The media-source folder carries FFmpeg/Opus components and release-specific build/provenance notes. The end-user system must permit installation and use; never disable Windows security. Full Chromium/Windows build toolchains are not bundled. Bit-identical Windows PE output is not claimed.

The packager verifies and deliberately omits the app-local Microsoft SDK D3DCompiler_47.dll from the exact upstream archive. The resulting package uses the D3D compiler supplied by supported Windows 10/11 x64, with no fallback download or system modification. Acceptance must observe the native system DLL path/signature and working hardware graphics; the build alone is not proof of runtime compatibility.
