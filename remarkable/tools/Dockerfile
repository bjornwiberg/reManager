# Qt for the QML frontend's tests and resource build, run headless (QT_QPA_PLATFORM=offscreen), and zbar to check the QR codes it draws.
# Not shipped.
FROM alpine:3
RUN apk add --no-cache qt6-qtdeclarative qt6-qtdeclarative-dev qt6-qtbase-dev qt6-qtsvg font-dejavu zbar imagemagick python3
ENV QT_QPA_PLATFORM=offscreen PATH=/usr/lib/qt6/bin:/usr/lib/qt6/libexec:$PATH
