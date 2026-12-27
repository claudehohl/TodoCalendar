# Shell for building the Android package (tools/build-android.sh). Separate
# from shell.nix because the SDK and NDK are several gigabytes, and the
# desktop build needs neither.
{ pkgs ? import <nixpkgs> {
    config.android_sdk.accept_license = true;
    config.allowUnfree = true;
  }
}:

let
  android = pkgs.androidenv.composeAndroidPackages {
    includeNDK = true;
    # fyne package needs only the NDK (for cgo) and the build tools (aapt,
    # zipalign, apksigner); no emulator, no system images.
    includeEmulator = false;
    includeSystemImages = false;
  };
  sdk = "${android.androidsdk}/libexec/android-sdk";
in
pkgs.mkShell {
  packages = [ pkgs.go pkgs.fyne pkgs.jdk ];

  ANDROID_HOME = sdk;
  ANDROID_NDK_HOME = "${sdk}/ndk-bundle";
  CGO_ENABLED = "1";
}
