# Development shell for NixOS.
#
# Fyne needs cgo plus the GL and X11 headers. None of that is on the system
# PATH here, so every build and test runs inside this shell:
#
#   nix-shell --run 'GOTMPDIR=$PWD/.gotmp go run ./cmd/todocalendar -data ./dev.json'
#   nix-shell --run 'GOTMPDIR=$PWD/.gotmp go test ./...'
{ pkgs ? import <nixpkgs> { } }:

pkgs.mkShell {
  packages = with pkgs; [
    go
    gcc
    pkg-config

    # GLFW, which Fyne's desktop driver is built on. GLFW 3.4 compiles its X11
    # and Wayland backends together, so the Wayland headers are needed even
    # for an X11 window.
    libGL
    libx11
    libxcursor
    libxrandr
    libxinerama
    libxi
    libxxf86vm
    libxext
    libxkbcommon
    wayland
  ];

  CGO_ENABLED = "1";
}
