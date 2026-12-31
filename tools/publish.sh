#!/bin/bash
# Publishes a version of MapDrop from a clone of its repository: checks nothing private is in it, then pushes the code and
# the APK (download/MapDrop.apk). Phones find a new version through version.json, which this writes.
#
#   1. Add "## <version>" at the top of CHANGELOG.md. The bold start of each line is shown in the app as a note, so each has to
#      read as a sentence by itself. The version code has to go up every time.
#   2. Put the signing folder in place (it's private, and Git ignores it).   ANDROID_HOME=... ./build.sh <code> <version>
#   3. tools/publish.sh <version> [commit message]        DRY=1 checks everything and pushes nothing.
#   4. Wait until version.json and the APK on GitHub both have the new checksum. It can take a few minutes.
set -euo pipefail
cd "$(dirname "$0")/.."; V=$1; BT=$ANDROID_HOME/build-tools/35.0.0
bad() { echo "STOPPED: $1"; git reset -q; exit 1; }
git fetch -q origin main; git merge-base --is-ancestor origin/main HEAD || bad "GitHub has something this clone doesn't. Pull first"
git log --format="%ae%n%ce" | grep -qvE "@users\.noreply\.github\.com$" && bad "a commit holds an email address"
case "$(git config user.email)" in *@users.noreply.github.com) ;; *) bad "set this clone's user.email to the GitHub no-reply address";; esac
grep -q "^## $V$" CHANGELOG.md || bad "CHANGELOG.md has no $V"
sed -i -E "s/Version [0-9]+\.[0-9]+\.[0-9]+, for Android/Version $V, for Android/" README.md; grep -q "Version $V, for Android" README.md || bad "README.md doesn't say the version"
"$BT/aapt2" dump badging MapDrop.apk | grep -q "versionName='$V'" || bad "MapDrop.apk isn't version $V"
"$BT/apksigner" verify --print-certs MapDrop.apk 2>/dev/null | grep -q "SHA-256 digest: 233e5de6" || bad "MapDrop.apk isn't signed with the release key, so phones couldn't update to it"
MC=$(grep -h "CurrentVersion *=" "$(cd engine && go list -m -f '{{.Dir}}' github.com/sandertv/gophertunnel)/minecraft/protocol/info.go" | grep -oE '[0-9]+(\.[0-9]+)+')
python3 -I - "$V" "$MC" <<'P'
import hashlib,json,re,sys
v,mc=sys.argv[1:]; c=open('CHANGELOG.md').read().split(f'## {v}\n',1)[1].split('\n## ',1)[0]; b=open('MapDrop.apk','rb').read()
n=[m.strip().rstrip('.,')+'.' for m in re.findall(r'^- \*\*(.+?)\*\*',c,re.M) if not m.startswith('Fixed')][:7]
json.dump({'version':v,'minecraft':mc,'notes':n,'apk':{'size':len(b),'sha256':hashlib.sha256(b).hexdigest()}},open('version.json','w'),indent=1,ensure_ascii=False); print(open('version.json').read())
P
mkdir -p download; cp MapDrop.apk download/MapDrop.apk; git add -A
git ls-files | grep -v "^download/MapDrop.apk$" | grep -iE "(^|/)signing/|keystore$|\.jks$|\.p12$|\.pem$|\.env$|\.apk$|\.zip$" && bad "a private or built file is in the code"
git grep --cached -nIE "BEGIN [A-Z ]*PRIVATE KEY|sk-ant-[A-Za-z0-9]{8}|AIza[0-9A-Za-z_-]{20}|gh[pousr]_[A-Za-z0-9]{20}|github[_]pat_" && bad "a key is in the code"
[ -n "${DRY:-}" ] && { echo "Ready to publish $V:"; git diff --cached --stat | tail -15; git reset -q; exit; }
git diff --cached --quiet || git commit -q -m "${2:-MapDrop $V}"
git push -q origin HEAD:main; echo "pushed $(git rev-parse --short HEAD)"
