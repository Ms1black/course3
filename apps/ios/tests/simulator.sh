#!/usr/bin/env bash
# Run only against a test simulator, never an attached physical device.
set -euo pipefail
sim=${1:?simulator UUID}
src=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d /tmp/yiosfixture.XXXXXXXX)
bundle=ru.course3.yplanner.fixture
trap 'xcrun simctl uninstall "$sim" "$bundle" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT
mkdir -p "$tmp/YPlanner" "$tmp/YPlanner.xcodeproj" "$tmp/Config"
cp "$src/Config/Info.plist" "$tmp/Config/"
ln -s "$src/SessionKit" "$tmp/SessionKit"
sed "s/ru.course3.yplanner;/$bundle;/g" "$src/YPlanner.xcodeproj/project.pbxproj" > "$tmp/YPlanner.xcodeproj/project.pbxproj"
cp "$src"/YPlanner/{API,CalendarExport,OfflinePlan}.swift "$src/tests/FixtureApp.swift" "$tmp/YPlanner/"
xcodebuild -quiet -project "$tmp/YPlanner.xcodeproj" -scheme YPlanner -destination "id=$sim" -derivedDataPath "$tmp/build" YPLANNER_API_ORIGIN=https://fixture.invalid build
xcrun simctl bootstatus "$sim" -b >/dev/null
xcrun simctl install "$sim" "$tmp/build/Build/Products/Debug-iphonesimulator/YPlanner.app"
xcrun simctl privacy "$sim" grant calendar "$bundle"
xcrun simctl launch "$sim" "$bundle"
result="$(xcrun simctl get_app_container "$sim" "$bundle" data)/Documents/result"
for i in {1..45}; do if [[ -s "$result" ]]; then cat "$result"; grep -qx PASS "$result"; exit; fi; sleep 1; done
exit 1
