#!/bin/sh
# usage : ./build.sh 1.0.0 compte/depot   (demande Go et binutils-mingw-w64-x86-64)
set -e
n=$(echo "$1" | tr . ,),0
cat > winres/app.rc <<RC
1 ICON "winres/icon.ico"
1 24 "winres/app.manifest"
1 VERSIONINFO
FILEVERSION $n
PRODUCTVERSION $n
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "040C04B0"
    BEGIN
      VALUE "FileDescription", "Fisch AutoClic"
      VALUE "ProductName", "Fisch AutoClic"
      VALUE "FileVersion", "$1"
      VALUE "ProductVersion", "$1"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x40C, 1200
  END
END
RC
x86_64-w64-mingw32-windres --preprocessor=cat --preprocessor-arg=-- -O coff winres/app.rc rsrc_windows_amd64.syso
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -H windowsgui -X main.Version=$1 -X main.Depot=$2 $3" -o "${4:-Fisch-AutoClic.exe}" .
