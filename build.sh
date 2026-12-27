#!/bin/bash
# Builds MapDrop.apk. Needs Go, a JDK 17+, and the Android SDK (platform 35, build-tools 35.0.0, any NDK) at $ANDROID_HOME.
# The engine must be built with the NDK: without it, it can't tell which Android it is on and can't find the phone's address.
# ABI=x86_64 builds one for an emulator.
set -e
cd "$(dirname "$0")"
BT="$ANDROID_HOME/build-tools/35.0.0"; JAR="$ANDROID_HOME/platforms/android-35/android.jar"
ABI=${ABI:-arm64-v8a}; [ $ABI = x86_64 ] && ARCH=amd64 CLANG=x86_64 || { ARCH=arm64; CLANG=aarch64; }
CC=$(ls "$ANDROID_HOME"/ndk/*/toolchains/llvm/prebuilt/*/bin/$CLANG-linux-android26-clang | tail -1)
CODE=${1:-1}; NAME=${2:-0.1}
rm -rf out && mkdir -p out/classes out/lib/$ABI
(cd engine && CGO_ENABLED=1 CC="$CC" GOOS=android GOARCH=$ARCH go build -trimpath -ldflags "-s -w -X main.version=$NAME -checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384" -o ../out/lib/$ABI/libengine.so .)
"$BT/aapt2" compile --dir android/res -o out/res.zip
"$BT/aapt2" link out/res.zip -I "$JAR" --manifest android/AndroidManifest.xml --rename-manifest-package app.mapdrop \
  --min-sdk-version 26 --target-sdk-version 35 --version-code "$CODE" --version-name "$NAME" -o out/base.apk
javac -nowarn --release 17 -classpath "$JAR" -d out/classes android/java/app/mapdrop/*.java
"$BT/d8" --release --min-api 26 --lib "$JAR" --output out $(find out/classes -name '*.class')
(cd out && zip -q base.apk classes.dex && zip -q -r base.apk lib)
"$BT/zipalign" -f -p 4 out/base.apk out/aligned.apk
# Signing. Keep your own key in signing/mapdrop.keystore, with KEYSTORE_PASS=... in signing/signing.env. Git ignores that folder.
# Without one, a throwaway key is made. Android only installs an update that's signed with the same key as the app it replaces.
KEY=signing/mapdrop.keystore; [ -f signing/signing.env ] && . signing/signing.env
if [ ! -f "$KEY" ]; then
  KEY=out/debug.keystore; KEYSTORE_PASS=android
  keytool -genkeypair -keystore "$KEY" -storepass android -keypass android -alias debug -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=MapDrop debug" >/dev/null 2>&1
fi
KEYSTORE_PASS="$KEYSTORE_PASS" "$BT/apksigner" sign --ks "$KEY" --ks-pass env:KEYSTORE_PASS --out MapDrop.apk out/aligned.apk
rm -rf out MapDrop.apk.idsig
