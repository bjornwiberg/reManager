import QtQuick
import "../components"
import "../js/plan.mjs" as Plan

// Review the staged changes: what was asked for (each framed, ✕ to take it out), what Vellum adds, questions and conflicts, then Apply.
Rectangle {
    id: view
    property var app
    signal back()
    signal applied()
    color: Theme.paper

    readonly property var r: app.resolution
    readonly property var impliedUpgradeNames: Object.keys(r.impliedUpgrades || {}).filter(function(n) { return app.plan.upgrade.indexOf(n) < 0 })

    Column {
        id: head
        x: Theme.px(Theme.gutter); y: Theme.px(28)
        width: parent.width - Theme.px(Theme.gutter * 2)
        spacing: Theme.px(14)
        Button { objectName: "changes-back"; text: "Back"; icon: "back"; onClicked: view.back() }
        Label { text: "Changes"; size: 36; bold: true }
        Label { objectName: "review-detail"; text: view.app.solving ? "Checking the changes…" : view.app.planDetail; size: 17; muted: true; width: parent.width }
    }

    Column {
        id: content
        anchors.top: head.bottom; anchors.topMargin: Theme.px(20)
        x: head.x; width: head.width
        spacing: Theme.px(22)

        Repeater {
            model: [
                { key: "remove", title: "Remove", names: view.app.plan.remove },
                { key: "upgrade", title: "Upgrade", names: view.app.plan.upgrade },
                { key: "install", title: "Install", names: view.app.plan.install }
            ]
            delegate: Column {
                id: group
                readonly property string key: modelData.key
                visible: modelData.names.length > 0
                width: content.width
                spacing: Theme.px(6)
                Label { text: modelData.title.toUpperCase(); size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
                Repeater {
                    model: modelData.names
                    delegate: Rectangle {
                        objectName: "requested-" + modelData
                        width: content.width; height: Theme.px(80)
                        radius: Theme.px(12); color: Theme.paper
                        // Solid to be added or upgraded, dashed to be removed, as the cards.
                        border.color: Theme.ink; border.width: removal ? 0 : Theme.px(2.5)
                        readonly property bool removal: group.key === "remove"
                        DashedFrame { visible: parent.removal; anchors.fill: parent; radius: Theme.px(12) }
                        Label { text: modelData; size: 20; bold: true; anchors.left: parent.left; anchors.leftMargin: Theme.px(20); anchors.verticalCenter: parent.verticalCenter }
                        IconButton {
                            objectName: "take-out-" + modelData
                            anchors.right: parent.right; anchors.rightMargin: Theme.px(12); anchors.verticalCenter: parent.verticalCenter
                            icon: "close"; name: "Take " + modelData + " out of the changes"
                            enabled: !view.app.applying
                            onClicked: view.app.takeOut(modelData)
                        }
                    }
                }
            }
        }

        Column {
            objectName: "added-automatically"
            visible: (view.r.implied || []).length + (view.r.impliedRemovals || []).length + view.impliedUpgradeNames.length > 0
            width: content.width
            spacing: Theme.px(6)
            Label { text: "ADDED AUTOMATICALLY"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
            Label {
                width: parent.width; size: 17; color: Theme.body
                text: [].concat(
                    (view.r.implied || []).map(function(n) { return n + " (needed)" }),
                    (view.r.impliedRemovals || []).map(function(n) { return n + " (removed with it)" }),
                    view.impliedUpgradeNames.map(function(n) { return n + " (upgraded)" })).join(", ")
            }
        }

        Column {
            objectName: "questions"
            visible: (view.r.questions || []).length > 0
            width: content.width
            spacing: Theme.px(10)
            Label { text: "QUESTIONS"; size: 16; bold: true; font.letterSpacing: Theme.px(1.4) }
            Repeater {
                model: view.r.questions || []
                delegate: Rectangle {
                    id: card
                    width: content.width
                    height: q.implicitHeight + Theme.px(32)
                    radius: Theme.px(12); border.color: Theme.ink; border.width: Theme.px(2)
                    Column {
                        id: q
                        anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Theme.px(16)
                        spacing: Theme.px(10)
                        Label {
                            width: parent.width; size: 18; bold: true
                            text: modelData.kind === "provider"
                                  ? (modelData.choice.requiredBy || []).join(", ") + " needs a " + modelData.choice.virtual + ". Which one?"
                                  : "Also install " + Plan.GATE_COMPANION[modelData.gate] + " with " + modelData.gate + "?"
                        }
                        Flow {
                            width: parent.width
                            spacing: Theme.px(10)
                            Repeater {
                                model: modelData.kind === "provider" ? (modelData.choice.providers || []).filter(function(p) { return p.compatible !== false }) : []
                                delegate: Button {
                                    objectName: "provider-" + modelData.name
                                    text: modelData.name
                                    onClicked: view.app.answer({ kind: "provider", virtual: card.question.choice.virtual, provider: modelData.name })
                                }
                            }
                            Button { visible: modelData.kind === "gate"; objectName: "gate-yes-" + modelData.gate; text: "Yes"
                                onClicked: view.app.answer({ kind: "gate", gate: modelData.gate, companion: true }) }
                            Button { visible: modelData.kind === "gate"; objectName: "gate-no-" + modelData.gate; text: "No"
                                onClicked: view.app.answer({ kind: "gate", gate: modelData.gate, companion: false }) }
                        }
                    }
                    property var question: modelData
                }
            }
        }

        Rectangle {
            objectName: "conflict"
            visible: !!view.r.conflict
            width: content.width
            height: conflictText.implicitHeight + Theme.px(32)
            radius: Theme.px(12); border.color: Theme.ink; border.width: Theme.px(3)
            Label {
                id: conflictText
                anchors.left: parent.left; anchors.right: parent.right; anchors.top: parent.top; anchors.margins: Theme.px(16)
                size: 17
                text: view.r.conflict ? "These changes conflict. Take one of the conflicting mods out to apply.\n\n" + view.r.conflict.detail : ""
            }
        }
    }

    Row {
        anchors.bottom: parent.bottom; anchors.bottomMargin: Theme.px(24)
        anchors.right: parent.right; anchors.rightMargin: Theme.px(Theme.gutter)
        spacing: Theme.px(14)
        Button { objectName: "clear-all"; text: "Clear all"; minHeight: 56; textSize: 18; enabled: !view.app.applying && view.app.planCount > 0
            onClicked: { view.app.clearPlan(); view.back() } }
        Button { objectName: "review-apply"; text: "Apply"; primary: true; minHeight: 56; textSize: 18; enabled: view.app.canApply
            onClicked: { view.app.apply(); view.applied() } }
    }
}
