#!/usr/bin/env bash
# Prints the .qrc for veManager's resources.rcc: the QML, its JavaScript and the generated modules, under the prefix the manifest's entry
# is relative to, and the package's README (its details show it while the catalog does not list it). rcc resolves paths from the .qrc's
# own directory, so each file is named by its absolute path, aliased to its resource path.
#   scripts/remarkable/write-qrc.sh <path of remarkable/ as rcc will see it> > resources.qrc
set -euo pipefail
cd "$(dirname "$0")/../../remarkable"
root=$1
echo '<!DOCTYPE RCC><RCC version="1.0"><qresource prefix="/">'
find qml -type f \( -name '*.qml' -o -name '*.mjs' -o -name 'qmldir' \) | LC_ALL=C sort | sed "s|.*|<file alias=\"&\">$root/&</file>|"
echo "<file alias=\"README.md\">$root/README.md</file>"
echo '</qresource></RCC>'
