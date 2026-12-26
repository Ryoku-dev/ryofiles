# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Ryofiles for Nix. The backend's trusted tools are pinned to store paths at
# link time (backend/tools.go), so nothing is looked up on PATH at run time,
# and the decoder sandbox binds only the decoders' own store closure.
{
  lib,
  buildGoModule,
  closureInfo,
  symlinkJoin,
  runCommand,
  makeWrapper,
  quickshell,
  bubblewrap,
  util-linux,
  udisks2,
  ffmpeg-headless,
  poppler-utils,
  libarchive,
  gitMinimal,
  glib,
  bash,
  coreutils,
  gnugrep,
  procps,
  nodejs,
  shared-mime-info,
  # Ryoku's QML modules (Lithic, Ryoku.Ui). Without them the UI cannot load.
  ryokuQmlRuntime,
}:

let
  bwrap = lib.getExe bubblewrap;
  prlimit = lib.getExe' util-linux "prlimit";
  lsblk = lib.getExe' util-linux "lsblk";
  udisksctl = lib.getExe' udisks2 "udisksctl";
  flock = lib.getExe' util-linux "flock";
  ffmpeg = lib.getExe' ffmpeg-headless "ffmpeg";
  ffprobe = lib.getExe' ffmpeg-headless "ffprobe";
  pdftoppm = lib.getExe' poppler-utils "pdftoppm";
  pdftotext = lib.getExe' poppler-utils "pdftotext";
  bsdtar = lib.getExe' libarchive "bsdtar";
  bsdcat = lib.getExe' libarchive "bsdcat";
  git = lib.getExe' gitMinimal "git";
  gio = lib.getExe' glib "gio";

  # qs with Ryoku's QML modules on the import path. The launcher uses it, and
  # the dev shell hands it to run.sh as RYOKU_QS.
  qsWrapper =
    runCommand "ryofiles-qs"
      {
        nativeBuildInputs = [ makeWrapper ];
        meta.mainProgram = "ryofiles-qs";
      }
      ''
        makeWrapper ${lib.getExe' quickshell "qs"} $out/bin/ryofiles-qs \
          --set QML_IMPORT_PATH "${ryokuQmlRuntime}/lib/qt-6/qml" \
          --set QML2_IMPORT_PATH "${ryokuQmlRuntime}/lib/qt-6/qml"
      '';
  qs = lib.getExe qsWrapper;

  # The updater is a separate Go module. NixOS refuses to update through it
  # because the flake owns updates, but shipping it lets Settings name that
  # reason instead of reporting a missing helper.
  updater = buildGoModule {
    pname = "ryofiles-updater";
    version = lib.strings.trim (builtins.readFile ../VERSION);
    src = ../updater;
    vendorHash = null;
    env.CGO_ENABLED = 0;
    ldflags = [
      "-s"
      "-w"
    ];
  };

  # Everything the decoders load at run time, and nothing else.
  decoderClosure = closureInfo {
    rootPaths = [
      ffmpeg-headless
      poppler-utils
      libarchive
      gitMinimal
    ];
  };

  # `go build` names the package `main`; `go test` links it under its module
  # path, so the same pins need a different symbol prefix there.
  pinLdflags =
    pkg: closure: path:
    [
      "-X ${pkg}.bwrapBin=${bwrap}"
      "-X ${pkg}.prlimitBin=${prlimit}"
      "-X ${pkg}.ffmpegBin=${ffmpeg}"
      "-X ${pkg}.ffprobeBin=${ffprobe}"
      "-X ${pkg}.pdftoppmBin=${pdftoppm}"
      "-X ${pkg}.pdftotextBin=${pdftotext}"
      "-X ${pkg}.bsdtarBin=${bsdtar}"
      "-X ${pkg}.bsdcatBin=${bsdcat}"
      "-X ${pkg}.gitBin=${git}"
      "-X ${pkg}.gioBin=${gio}"
      "-X ${pkg}.lsblkBin=${lsblk}"
      "-X ${pkg}.udisksctlBin=${udisksctl}"
      "-X ${pkg}.sandboxClosure=${closure}/store-paths"
    ]
    ++ lib.optional (path != null) "-X ${pkg}.sandboxPATH=${path}";

  # The sandbox tests run bash, df, sleep and grep as probes, so the test
  # build binds a wider closure. The shipped binary never sees it.
  testTools = symlinkJoin {
    name = "ryofiles-sandbox-test-tools";
    paths = [
      bash
      coreutils
      gnugrep
    ];
  };
  testClosure = closureInfo {
    rootPaths = [
      ffmpeg-headless
      poppler-utils
      libarchive
      gitMinimal
      testTools
    ];
  };
  testLdflags = pinLdflags "ryofiles-backend" testClosure "${testTools}/bin" ++ [
    "-X ryofiles-backend.testBash=${lib.getExe bash}"
    "-X ryofiles-backend.testEnv=${lib.getExe' coreutils "env"}"
    "-X ryofiles-backend.testDf=${lib.getExe' coreutils "df"}"
    "-X ryofiles-backend.testSleep=${lib.getExe' coreutils "sleep"}"
  ];
in
buildGoModule {
  pname = "ryofiles";
  version = lib.strings.trim (builtins.readFile ../VERSION);

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../LICENSE
      ../NOTICE
      ../VERSION
      ../assets/ryofiles.png
      ../assets/icons
      ../backend
      ../quickshell
      ../ryoku-ryofiles-lock
      ../ryofiles.desktop
      ../run.sh
      ../third_party/go/LICENSE
      ../updater
    ];
  };
  modRoot = "backend";
  vendorHash = "sha256-PICHf10q3skhK8i6R1InLKqBJpCPcHbE44m7xslYXXM=";

  env.CGO_ENABLED = 0;
  ldflags = [
    "-s"
    "-w"
  ]
  ++ pinLdflags "main" decoderClosure null;

  nativeBuildInputs = [ makeWrapper ];

  # The launcher tests execute these scripts, and the build sandbox has no
  # /usr/bin/env. The installed copies are patched by fixupPhase anyway.
  postPatch = ''
    patchShebangs ryoku-ryofiles-lock run.sh
  '';

  nativeCheckInputs = [
    bash
    coreutils
    procps
    nodejs
    shared-mime-info
  ];

  # The sandbox tests need unprivileged user namespaces, which the Nix build
  # sandbox does not always grant. They skip only when the tools are missing,
  # so a refused namespace fails the build rather than hiding the gap.
  checkPhase = ''
    runHook preCheck
    # TestGioClassifiesKdelnk asks the real gio, which needs a MIME database.
    export XDG_DATA_DIRS=${shared-mime-info}/share
    # The two live lsblk tests need the host's /sys/block, which the build
    # sandbox lacks; their hermetic twins run here, and they run on the host
    # under `nix develop`.
    go test -count=1 \
      -skip '^(TestListDevices|TestHandleLineDevicesRoundTrip)$' \
      -ldflags "${lib.concatStringsSep " " testLdflags}" ./...
    for test in ../quickshell/lib/*.test.mjs; do
      node "$test"
    done
    runHook postCheck
  '';

  postInstall = ''
    share=$out/share/ryofiles
    mkdir -p $share/backend $out/share/applications
    # Backend.qml runs the binary beside the quickshell directory.
    mv $out/bin/ryofiles-backend $share/backend/ryofiles-backend
    cp -r ../quickshell $share/quickshell
    # Updater.qml runs the helper beside the backend. The helper refuses to
    # update a NixOS install, but it has to be present to say so.
    install -Dm755 ${updater}/bin/ryofiles-updater \
      $share/updater/ryofiles-updater
    install -Dm644 ../VERSION $share/VERSION

    install -Dm755 ../ryoku-ryofiles-lock $out/libexec/ryoku-ryofiles-lock
    substituteInPlace $out/libexec/ryoku-ryofiles-lock \
      --replace-fail '"''${RYOKU_FLOCK:-/usr/bin/flock}"' '"${flock}"'

    install -Dm644 ../assets/ryofiles.png \
      $out/share/icons/hicolor/256x256/apps/ryofiles.png
    install -Dm644 -t $out/share/icons/hicolor/scalable/apps ../assets/icons/ryofiles-ink-*.svg
    licenses=$out/share/licenses/ryofiles
    install -Dm644 -t "$licenses" ../LICENSE ../NOTICE
    install -m644 ../third_party/go/LICENSE "$licenses/LICENSE-Go"
    ln -s ../licenses/ryofiles/LICENSE $share/LICENSE

    makeWrapper $out/libexec/ryoku-ryofiles-lock $out/bin/ryofiles \
      --run 'if [ "''${1:-}" = --ask ]; then shift; export RYOKU_QS="''${RYOKU_QS:-${qs}}"; exec '"$share"'/backend/ryofiles-backend ask "$@"; fi' \
      --add-flags "${qs} -p $share/quickshell --"

    substitute ../ryofiles.desktop $out/share/applications/ryofiles.desktop \
      --replace-fail 'Exec=/usr/bin/env RYOFILES_AUTOUPDATE=0 ryoku-ryofiles-lock /usr/bin/qs -p /usr/share/ryofiles/quickshell -- %F' \
      "Exec=$out/bin/ryofiles %F"
  '';

  passthru = {
    inherit
      decoderClosure
      qsWrapper
      testClosure
      testLdflags
      ;
  };

  meta = {
    description = "Private-first file manager for the Ryoku desktop";
    homepage = "https://github.com/clem612/ryofiles";
    license = lib.licenses.gpl3Only;
    platforms = [ "x86_64-linux" ];
    mainProgram = "ryofiles";
  };
}
