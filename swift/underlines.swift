import AppKit
import Foundation

// MARK: - Underlines Overlay & Global Click Monitor

public typealias FettleClickCallback = @convention(c) (Double, Double) -> Void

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
    private var words: [CGRect] = []
    private var clickMonitor: Any?
    private var pressedWord: CGPoint?
    private var pendingClick: DispatchWorkItem?

    func show(_ newLines: [FettleLine]) {
        if newLines.isEmpty {
            hide()
            return
        }
        cancelClick()
        guard let primary = NSScreen.screens.first else { return }
        let height = primary.frame.size.height

        let words = newLines.map { l in
            CGRect(x: l.x, y: height - l.y - l.h, width: l.w, height: l.h)
        }
        let rects = words.map { w in
            CGRect(x: w.origin.x, y: w.origin.y - underlineGap - underlineThickness, width: w.size.width, height: underlineThickness)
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
        self.words = words
        lines = newLines
    }

    func hide() {
        cancelClick()
        window?.orderOut(nil)
        lines.removeAll()
        words.removeAll()
    }

    func hit(x: Double, y: Double) -> FettleLine? {
        for (i, w) in words.enumerated() {
            if x >= w.origin.x - underlineSlop && x <= w.origin.x + w.size.width + underlineSlop &&
                y >= w.origin.y - underlineGap - underlineThickness - underlineSlop &&
                y <= w.origin.y + w.size.height + underlineSlop
            {
                return lines[i]
            }
        }
        return nil
    }

    func startClicks(_ cb: FettleClickCallback) {
        stopClicks()
        clickMonitor = NSEvent.addGlobalMonitorForEvents(
            matching: [.leftMouseDown, .leftMouseDragged, .leftMouseUp, .rightMouseDown, .scrollWheel]
        ) { [self] event in
            switch event.type {
            case .leftMouseDown:
                cancelClick()
                let pt = NSEvent.mouseLocation
                if hit(x: pt.x, y: pt.y) == nil {
                    // Outside clicks still dismiss an open window immediately.
                    cb(pt.x, pt.y)
                } else if event.clickCount == 1 && !event.modifierFlags.contains(.shift) {
                    pressedWord = pt
                }
            case .leftMouseUp:
                guard let pt = pressedWord else { return }
                pressedWord = nil
                // A second press belongs to the editor's word selection.
                let click = DispatchWorkItem { cb(pt.x, pt.y) }
                pendingClick = click
                DispatchQueue.main.asyncAfter(deadline: .now() + NSEvent.doubleClickInterval, execute: click)
            default:
                cancelClick()
            }
        }
    }

    private func cancelClick() {
        pressedWord = nil
        pendingClick?.cancel()
        pendingClick = nil
    }

    func stopClicks() {
        cancelClick()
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

@_cdecl("fettle_underlines_hit")
public func fettle_underlines_hit(
    _ x: Double,
    _ y: Double,
    _ outX: UnsafeMutablePointer<Double>,
    _ outY: UnsafeMutablePointer<Double>,
    _ outW: UnsafeMutablePointer<Double>,
    _ outH: UnsafeMutablePointer<Double>,
    _ outAt: UnsafeMutablePointer<Int64>
) -> Int32 {
    let write: (FettleLine?) -> Int32 = { hit in
        guard let hit else { return 0 }
        outX.pointee = hit.x
        outY.pointee = hit.y
        outW.pointee = hit.w
        outH.pointee = hit.h
        outAt.pointee = hit.at
        return 1
    }
    if Thread.isMainThread {
        return MainActor.assumeIsolated {
            write(UnderlinesController.shared.hit(x: x, y: y))
        }
    }
    var found: FettleLine?
    DispatchQueue.main.sync {
        found = UnderlinesController.shared.hit(x: x, y: y)
    }
    return write(found)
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
