# Qt for the QML frontend's tests and resource build, run headless (QT_QPA_PLATFORM=offscreen); zbar to check the QR codes it draws,
# ImageMagick for the icon, and a compiler for tools/rccload. Not shipped.
# 3.23 has Qt 6.10.3, the Qt of the Paper Pro on OS 3.28, so the tests and the resource build use the tablet's Qt version.
FROM alpine:3.23
RUN apk add --no-cache qt6-qtdeclarative qt6-qtdeclarative-dev qt6-qtbase-dev qt6-qtsvg font-dejavu zbar imagemagick python3 build-base
ENV QT_QPA_PLATFORM=offscreen PATH=/usr/lib/qt6/bin:/usr/lib/qt6/libexec:$PATH
COPY rccload /opt/rccload
RUN cd /opt/rccload && qmake6 && make -s && install -m 755 rccload /usr/local/bin/rccload
