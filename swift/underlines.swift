import AppKit
import Foundation

// MARK: - Underlines Overlay & Global Click Monitor

public typealias FettleClickCallback = @convention(c) (Double, Double, Double, Double, Int64) -> Void

private let underlineThickness: CGFloat = 2.0
private let underlineGap: CGFloat = 1.0
private let underlineSlop: CGFloat = 2.0

public struct FettleLine {
    public var x: Double
    public var y: Double
    public var w: Double
    public var h: Double
    public var at: Int64
}

@MainActor
private final class UnderlinesController {
    static let shared = UnderlinesController()
    private var window: NSWindow?
    private var bars: [NSBox] = []
    private var lines: [FettleLine] = []
    private var hitRects: [CGRect] = []
    private var clickMonitor: Any?
    private var pressedUnderline: FettleLine?

    func show(_ newLines: [FettleLine]) {
        if newLines.isEmpty {
            hide()
            return
        }
        pressedUnderline = nil
        guard let primary = NSScreen.screens.first else { return }
        let height = primary.frame.size.height

        let rects = newLines.map { line in
            CGRect(x: line.x, y: height - line.y - line.h - underlineGap - underlineThickness,
                   width: line.w, height: underlineThickness)
        }
        var frame = rects[0]
        for r in rects.dropFirst() {
            frame = NSUnionRect(frame, r)
        }
        let win = window ?? makeOverlay()
        window = win
        guard let content = win.contentView else { return }
        win.setFrame(frame, display: false)
        while bars.count < rects.count {
            let bar = NSBox(frame: .zero)
            bar.boxType = .custom
            bar.titlePosition = .noTitle
            bar.borderWidth = 0
            bar.cornerRadius = underlineThickness / 2.0
            bar.fillColor = NSColor.systemRed
            content.addSubview(bar)
            bars.append(bar)
        }
        for (i, bar) in bars.enumerated() {
            if i < rects.count {
                let r = rects[i]
                bar.frame = CGRect(x: r.origin.x - frame.origin.x, y: r.origin.y - frame.origin.y, width: r.size.width, height: r.size.height)
                bar.isHidden = false
            } else {
                bar.isHidden = true
            }
        }
        win.orderFrontRegardless()
        hitRects = zip(newLines, rects).map { line, bar in
            CGRect(x: bar.minX - underlineSlop, y: bar.minY - underlineSlop,
                   width: bar.width + 2 * underlineSlop,
                   height: line.h + underlineGap + bar.height + underlineSlop)
        }
        lines = newLines
    }

    func hide() {
        pressedUnderline = nil
        window?.orderOut(nil)
        lines.removeAll()
        hitRects.removeAll()
    }

    func startClicks(_ cb: FettleClickCallback) {
        stopClicks()
        clickMonitor = NSEvent.addGlobalMonitorForEvents(
            matching: [.leftMouseDown, .leftMouseDragged, .leftMouseUp]
        ) { [self] event in
            switch event.type {
            case .leftMouseDown:
                let point = NSEvent.mouseLocation
                guard event.clickCount == 1, !event.modifierFlags.contains(.shift),
                      let index = hitRects.firstIndex(where: { $0.contains(point) }) else {
                    // A second press dismisses the preview without opening another.
                    pressedUnderline = nil
                    cb(0, 0, 0, 0, -1)
                    return
                }
                pressedUnderline = lines[index]
            case .leftMouseUp:
                guard let line = pressedUnderline else { return }
                pressedUnderline = nil
                cb(line.x, line.y, line.w, line.h, line.at)
            default:
                pressedUnderline = nil
            }
        }
    }

    func stopClicks() {
        pressedUnderline = nil
        if let m = clickMonitor {
            NSEvent.removeMonitor(m)
            clickMonitor = nil
        }
    }

    private func makeOverlay() -> NSWindow {
        let win = NSWindow(
            contentRect: .zero,
            styleMask: .borderless,
            backing: .buffered,
            defer: false
        )
        win.isReleasedWhenClosed = false
        win.isOpaque = false
        win.backgroundColor = .clear
        win.hasShadow = false
        win.ignoresMouseEvents = true
        win.level = .floating
        win.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .transient, .ignoresCycle]
        return win
    }
}

@_cdecl("fettle_underlines_show")
public func fettle_underlines_show(
    _ rectsPtr: UnsafePointer<Double>?,
    _ atsPtr: UnsafePointer<Int64>?,
    _ count: Int
) {
    var copied: [FettleLine] = []
    if let rectsPtr, let atsPtr, count > 0 {
        copied.reserveCapacity(count)
        for i in 0..<count {
            let base = i * 4
            copied.append(FettleLine(
                x: rectsPtr[base],
                y: rectsPtr[base + 1],
                w: rectsPtr[base + 2],
                h: rectsPtr[base + 3],
                at: atsPtr[i]
            ))
        }
    }
    DispatchQueue.main.async {
        UnderlinesController.shared.show(copied)
    }
}

@_cdecl("fettle_underlines_hide")
public func fettle_underlines_hide() {
    DispatchQueue.main.async {
        UnderlinesController.shared.hide()
    }
}

@_cdecl("fettle_clicks_start")
public func fettle_clicks_start(_ cb: FettleClickCallback) {
    DispatchQueue.main.async {
        UnderlinesController.shared.startClicks(cb)
    }
}

@_cdecl("fettle_clicks_stop")
public func fettle_clicks_stop() {
    DispatchQueue.main.async {
        UnderlinesController.shared.stopClicks()
    }
}
