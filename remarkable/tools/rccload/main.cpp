// Loads a packaged frontend the way AppLoad does (src/library.cpp): registers resources.rcc under a random prefix and loads
// qrc:/<prefix><entry>. Checks that it loads without errors and has the root contract (signal close, function unloading). Test tool only.
//   rccload <resources.rcc> <entry> <import path for net.asivery.AppLoad>
#include <QGuiApplication>
#include <QQmlEngine>
#include <QQuickItem>
#include <QQuickView>
#include <QResource>
#include <QTimer>

int main(int argc, char **argv) {
    QGuiApplication app(argc, argv);
    if (argc != 4) {
        qCritical("usage: rccload <resources.rcc> <entry> <import path>");
        return 2;
    }
    const QString prefix = QStringLiteral("/QXJWMPLTKA");
    if (!QResource::registerResource(QString::fromLocal8Bit(argv[1]), prefix)) {
        qCritical("could not register %s", argv[1]);
        return 2;
    }
    QQuickView view;
    view.engine()->addImportPath(QString::fromLocal8Bit(argv[3]));
    view.setSource(QUrl(QStringLiteral("qrc:") + prefix + QString::fromLocal8Bit(argv[2])));
    if (view.status() != QQuickView::Ready) {
        for (const auto &error : view.errors())
            qCritical("%s", qPrintable(error.toString()));
        return 1;
    }
    QObject *root = view.rootObject();
    const QMetaObject *meta = root->metaObject();
    if (meta->indexOfSignal("close()") < 0 || meta->indexOfMethod("unloading()") < 0) {
        qCritical("the root lacks signal close() or function unloading()");
        return 1;
    }
    view.show();
    QTimer::singleShot(500, &app, [&]() {
        QMetaObject::invokeMethod(root, "unloading");
        qInfo("loaded %s from %s with close() and unloading()", qPrintable(root->objectName()), argv[1]);
        app.exit(0);
    });
    return app.exec();
}
