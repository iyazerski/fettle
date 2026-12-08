import AppKit
import ApplicationServices
import Foundation

// MARK: - Accessibility (Apps, Field, Runs, Watch, Waker)

private let axTimeout: Float = 0.25
private let axMaxElements = 500
private let axMaxDepth = 64

private let skippedApps: Set<String> = [
    "com.microsoft.VSCode",
    "com.microsoft.VSCodeInsiders",
    "com.vscodium",
    "com.todesktop.230313mzl4w4u92",
    "com.exafunction.windsurf",
    "dev.kiro.desktop",
    "com.trae.app",
    "dev.zed.Zed",
    "com.apple.dt.Xcode",
    "com.sublimetext.4",
    "com.panic.Nova",
    "com.barebones.bbedit",
    "com.google.android.studio",
    "com.tinyapp.TablePlus",
    "com.postmanlabs.mac",
    "com.apple.Terminal",
    "com.googlecode.iterm2",
    "com.mitchellh.ghostty",
    "dev.warp.Warp-Stable",
    "net.kovidgoyal.kitty",
    "org.alacritty",
    "com.github.wez.wezterm",
    "co.zeit.hyper",
]

private let messengers: Set<String> = [
    "ru.keepcoder.Telegram",
    "com.tdesktop.Telegram",
    "net.whatsapp.WhatsApp",
]

private let messengerSites: Set<String> = [
    "web.telegram.org",
    "web.whatsapp.com",
]

private let chromiumBrowsers: [String] = [
    "com.google.Chrome",
    "org.chromium.Chromium",
    "com.microsoft.edgemac",
    "com.brave.Browser",
    "com.vivaldi.Vivaldi",
    "com.operasoftware.Opera",
    "company.thebrowser.",
]

private let watchNotifications: [String] = [
    "AXValueChanged",
    "AXSelectedTextChanged",
    "AXFocusedUIElementChanged",
    "AXWindowMoved",
    "AXWindowResized",
]

private func isSkippedApp(_ id: String) -> Bool {
    skippedApps.contains(id) || messengers.contains(id) || id.hasPrefix("com.jetbrains.")
}

private func axAttr(_ element: AXUIElement, _ name: String) -> CFTypeRef? {
    var out: CFTypeRef?
    let err = AXUIElementCopyAttributeValue(element, name as CFString, &out)
    guard err == .success else { return nil }
    return out
}

private func axHasRole(_ element: AXUIElement, _ role: String) -> Bool {
    guard let v = axAttr(element, kAXRoleAttribute) as? String else { return false }
    return v == role
}

private func axRangeValue(_ start: Int, _ len: Int) -> AXValue? {
    var r = CFRange(location: start, length: len)
    return AXValueCreate(.cfRange, &r)
}

private func axBounds(_ element: AXUIElement, _ start: Int, _ len: Int) -> CGRect? {
    guard let param = axRangeValue(start, len) else { return nil }
    var out: CFTypeRef?
    let err = AXUIElementCopyParameterizedAttributeValue(
        element,
        kAXBoundsForRangeParameterizedAttribute as CFString,
        param,
        &out
    )
    guard err == .success, let cfVal = out, CFGetTypeID(cfVal) == AXValueGetTypeID() else { return nil }
    let axVal = cfVal as! AXValue
    var rect = CGRect.zero
    guard AXValueGetValue(axVal, .cgRect, &rect) else { return nil }
    guard rect.size.width > 0 && rect.size.height > 0 else { return nil }
    return rect
}

private func axChildren(_ element: AXUIElement) -> [AXUIElement] {
    guard let arr = axAttr(element, kAXChildrenAttribute) as? [AXUIElement] else { return [] }
    return arr.reversed()
}

private final class AXAppsBox {
    private var seen: Set<pid_t> = []
    private var enabled: [pid_t: String] = [:]
    private static var timeoutSet = false

    func focused() -> (pid_t, AXUIElement)? {
        if !Self.timeoutSet {
            Self.timeoutSet = true
            AXUIElementSetMessagingTimeout(AXUIElementCreateSystemWide(), axTimeout)
        }
        guard let front = NSWorkspace.shared.frontmostApplication else { return nil }
        let pid = front.processIdentifier
        let id = front.bundleIdentifier ?? ""
        if isSkippedApp(id) || pid == getpid() { return nil }
        let app = AXUIElementCreateApplication(pid)
        if seen.insert(pid).inserted, let attr = exposeWebContent(app, id) {
            enabled[pid] = attr
        }
        guard let el = axAttr(app, kAXFocusedUIElementAttribute),
              CFGetTypeID(el) == AXUIElementGetTypeID()
        else { return nil }
        return (pid, el as! AXUIElement)
    }

    private func exposeWebContent(_ app: AXUIElement, _ id: String) -> String? {
        let name = chromiumBrowsers.contains(where: { id.hasPrefix($0) })
            ? "AXEnhancedUserInterface"
            : "AXManualAccessibility"
        if let on = axAttr(app, name) as? Bool, on {
            return nil
        }
        let err = AXUIElementSetAttributeValue(app, name as CFString, kCFBooleanTrue)
        return err == .success ? name : nil
    }

    deinit {
        if NSWorkspace.shared.isVoiceOverEnabled { return }
        for (pid, attr) in enabled {
            let app = AXUIElementCreateApplication(pid)
            AXUIElementSetAttributeValue(app, attr as CFString, kCFBooleanFalse)
        }
    }
}

private final class AXFieldBox {
    let element: AXUIElement
    init(_ element: AXUIElement) { self.element = element }
}

private struct AXRun {
    let start: Int
    let end: Int
    let element: AXUIElement
}

private final class AXRunsBox {
    let runs: [AXRun]
    init(_ runs: [AXRun]) { self.runs = runs }
}

private final class AXChangedFlag {
    var value = false
}

private final class AXWatchBox {
    let observer: AXObserver
    let runLoop: CFRunLoop
    let flag: AXChangedFlag

    init?(pid: pid_t) {
        var obs: AXObserver?
        let cb: AXObserverCallback = { _, _, _, refcon in
            guard let refcon else { return }
            let flag = Unmanaged<AXChangedFlag>.fromOpaque(refcon).takeUnretainedValue()
            flag.value = true
        }
        let err = AXObserverCreate(pid, cb, &obs)
        guard err == .success, let observer = obs else { return nil }
        guard let rl = CFRunLoopGetCurrent() else { return nil }
        self.observer = observer
        self.runLoop = rl
        self.flag = AXChangedFlag()
        let app = AXUIElementCreateApplication(pid)
        let refcon = Unmanaged.passUnretained(flag).toOpaque()
        for name in watchNotifications {
            AXObserverAddNotification(observer, app, name as CFString, refcon)
        }
        let source = AXObserverGetRunLoopSource(observer)
        CFRunLoopAddSource(rl, source, .commonModes)
    }

    func takeChanged() -> Bool {
        let v = flag.value
        flag.value = false
        return v
    }

    deinit {
        let source = AXObserverGetRunLoopSource(observer)
        CFRunLoopRemoveSource(runLoop, source, .commonModes)
    }
}

private final class AXWakerBox: @unchecked Sendable {
    let source: CFRunLoopSource
    let runLoop: CFRunLoop

    init?() {
        var ctx = CFRunLoopSourceContext(
            version: 0,
            info: nil,
            retain: nil,
            release: nil,
            copyDescription: nil,
            equal: nil,
            hash: nil,
            schedule: nil,
            cancel: nil,
            perform: { _ in }
        )
        guard let src = CFRunLoopSourceCreate(nil, 0, &ctx),
              let rl = CFRunLoopGetCurrent()
        else { return nil }
        CFRunLoopAddSource(rl, src, .defaultMode)
        self.source = src
        self.runLoop = rl
    }

    func wake() {
        CFRunLoopSourceSignal(source)
        CFRunLoopWakeUp(runLoop)
    }

    deinit {
        CFRunLoopSourceInvalidate(source)
    }
}

@_cdecl("fettle_ax_apps_new")
public func fettle_ax_apps_new() -> UnsafeMutableRawPointer {
    Unmanaged.passRetained(AXAppsBox()).toOpaque()
}

@_cdecl("fettle_ax_apps_free")
public func fettle_ax_apps_free(_ ptr: UnsafeMutableRawPointer?) {
    guard let ptr else { return }
    _ = Unmanaged<AXAppsBox>.fromOpaque(ptr).takeRetainedValue()
}

@_cdecl("fettle_ax_apps_focused")
public func fettle_ax_apps_focused(
    _ appsPtr: UnsafeMutableRawPointer,
    _ outPid: UnsafeMutablePointer<Int32>
) -> UnsafeMutableRawPointer? {
    autoreleasepool {
        let apps = Unmanaged<AXAppsBox>.fromOpaque(appsPtr).takeUnretainedValue()
        guard let (pid, el) = apps.focused() else { return nil }
        outPid.pointee = pid
        return Unmanaged.passRetained(AXFieldBox(el)).toOpaque()
    }
}

@_cdecl("fettle_ax_field_retain")
public func fettle_ax_field_retain(_ ptr: UnsafeMutableRawPointer?) -> UnsafeMutableRawPointer? {
    guard let ptr else { return nil }
    let box = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
    return Unmanaged.passRetained(box).toOpaque()
}

@_cdecl("fettle_ax_field_release")
public func fettle_ax_field_release(_ ptr: UnsafeMutableRawPointer?) {
    guard let ptr else { return }
    _ = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeRetainedValue()
}

@_cdecl("fettle_ax_field_equal")
public func fettle_ax_field_equal(_ a: UnsafeMutableRawPointer?, _ b: UnsafeMutableRawPointer?) -> Int32 {
    guard let a, let b else { return 0 }
    let fa = Unmanaged<AXFieldBox>.fromOpaque(a).takeUnretainedValue()
    let fb = Unmanaged<AXFieldBox>.fromOpaque(b).takeUnretainedValue()
    return CFEqual(fa.element, fb.element) ? 1 : 0
}

@_cdecl("fettle_ax_field_is_text_area")
public func fettle_ax_field_is_text_area(_ ptr: UnsafeMutableRawPointer) -> Int32 {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        return axHasRole(f.element, kAXTextAreaRole) ? 1 : 0
    }
}

@_cdecl("fettle_ax_field_on_messenger_site")
public func fettle_ax_field_on_messenger_site(_ ptr: UnsafeMutableRawPointer) -> Int32 {
    autoreleasepool {
        var el = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue().element
        for _ in 0..<axMaxDepth {
            guard let p = axAttr(el, kAXParentAttribute),
                  CFGetTypeID(p) == AXUIElementGetTypeID()
            else { return 0 }
            el = p as! AXUIElement
            if axHasRole(el, "AXWebArea") {
                if let url = axAttr(el, kAXURLAttribute) as? URL, let host = url.host {
                    return messengerSites.contains(host) ? 1 : 0
                }
                return 0
            }
        }
        return 0
    }
}

/// Reads UTF-16 code units into newly allocated little-endian byte buffer (outByteLen = count * 2).
@_cdecl("fettle_ax_field_read_utf16")
public func fettle_ax_field_read_utf16(
    _ ptr: UnsafeMutableRawPointer,
    _ maxUnits: Int,
    _ outByteLen: UnsafeMutablePointer<Int>,
    _ outOk: UnsafeMutablePointer<Int32>
) -> UnsafeMutablePointer<UInt8>? {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        if let num = axAttr(f.element, kAXNumberOfCharactersAttribute) as? NSNumber {
            if num.intValue > maxUnits {
                outOk.pointee = 0
                outByteLen.pointee = 0
                return nil
            }
        }
        guard let str = axAttr(f.element, kAXValueAttribute) as? NSString else {
            outOk.pointee = 0
            outByteLen.pointee = 0
            return nil
        }
        let len = str.length
        guard len <= maxUnits else {
            outOk.pointee = 0
            outByteLen.pointee = 0
            return nil
        }
        outOk.pointee = 1
        if len == 0 {
            outByteLen.pointee = 0
            return nil
        }
        let byteLen = len * 2
        let raw = UnsafeMutablePointer<UInt8>.allocate(capacity: byteLen)
        raw.withMemoryRebound(to: unichar.self, capacity: len) { dst in
            str.getCharacters(dst, range: NSRange(location: 0, length: len))
        }
        outByteLen.pointee = byteLen
        return raw
    }
}

private func axRangeAttr(
    _ ptr: UnsafeMutableRawPointer,
    _ attr: String,
    _ outStart: UnsafeMutablePointer<Int>,
    _ outEnd: UnsafeMutablePointer<Int>
) -> Int32 {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        guard let v = axAttr(f.element, attr),
              CFGetTypeID(v) == AXValueGetTypeID()
        else { return 0 }
        var r = CFRange(location: 0, length: 0)
        guard AXValueGetValue(v as! AXValue, .cfRange, &r), r.location >= 0, r.length >= 0 else { return 0 }
        outStart.pointee = r.location
        outEnd.pointee = r.location + r.length
        return 1
    }
}

@_cdecl("fettle_ax_field_selection")
public func fettle_ax_field_selection(
    _ ptr: UnsafeMutableRawPointer,
    _ outStart: UnsafeMutablePointer<Int>,
    _ outEnd: UnsafeMutablePointer<Int>
) -> Int32 {
    axRangeAttr(ptr, kAXSelectedTextRangeAttribute, outStart, outEnd)
}

@_cdecl("fettle_ax_field_visible")
public func fettle_ax_field_visible(
    _ ptr: UnsafeMutableRawPointer,
    _ outStart: UnsafeMutablePointer<Int>,
    _ outEnd: UnsafeMutablePointer<Int>
) -> Int32 {
    axRangeAttr(ptr, kAXVisibleCharacterRangeAttribute, outStart, outEnd)
}

@_cdecl("fettle_ax_field_frame")
public func fettle_ax_field_frame(
    _ ptr: UnsafeMutableRawPointer,
    _ outX: UnsafeMutablePointer<Double>,
    _ outY: UnsafeMutablePointer<Double>,
    _ outW: UnsafeMutablePointer<Double>,
    _ outH: UnsafeMutablePointer<Double>
) -> Int32 {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        guard let posV = axAttr(f.element, kAXPositionAttribute),
              let sizeV = axAttr(f.element, kAXSizeAttribute),
              CFGetTypeID(posV) == AXValueGetTypeID(),
              CFGetTypeID(sizeV) == AXValueGetTypeID()
        else { return 0 }
        var pt = CGPoint.zero
        var sz = CGSize.zero
        guard AXValueGetValue(posV as! AXValue, .cgPoint, &pt),
              AXValueGetValue(sizeV as! AXValue, .cgSize, &sz)
        else { return 0 }
        outX.pointee = pt.x
        outY.pointee = pt.y
        outW.pointee = sz.width
        outH.pointee = sz.height
        return 1
    }
}

@_cdecl("fettle_ax_field_bounds")
public func fettle_ax_field_bounds(
    _ ptr: UnsafeMutableRawPointer,
    _ start: Int,
    _ len: Int,
    _ outX: UnsafeMutablePointer<Double>,
    _ outY: UnsafeMutablePointer<Double>,
    _ outW: UnsafeMutablePointer<Double>,
    _ outH: UnsafeMutablePointer<Double>
) -> Int32 {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        guard let r = axBounds(f.element, start, len) else { return 0 }
        outX.pointee = r.origin.x
        outY.pointee = r.origin.y
        outW.pointee = r.size.width
        outH.pointee = r.size.height
        return 1
    }
}

@_cdecl("fettle_ax_field_select")
public func fettle_ax_field_select(_ ptr: UnsafeMutableRawPointer, _ start: Int, _ len: Int) -> Int32 {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        guard let v = axRangeValue(start, len) else { return 0 }
        return AXUIElementSetAttributeValue(f.element, kAXSelectedTextRangeAttribute as CFString, v) == .success ? 1 : 0
    }
}

@_cdecl("fettle_ax_runs_new")
public func fettle_ax_runs_new(
    _ fieldPtr: UnsafeMutableRawPointer,
    _ utf16Ptr: UnsafePointer<UInt16>?,
    _ utf16Len: Int
) -> UnsafeMutableRawPointer {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(fieldPtr).takeUnretainedValue()
        let text = (utf16Ptr != nil && utf16Len > 0)
            ? Array(UnsafeBufferPointer(start: utf16Ptr!, count: utf16Len))
            : [UInt16]()
        var runs: [AXRun] = []
        var cursor = 0
        var stack = axChildren(f.element)
        var seen = 0
        while let el = stack.popLast() {
            seen += 1
            if seen > axMaxElements { break }
            if !axHasRole(el, kAXStaticTextRole) {
                stack.append(contentsOf: axChildren(el))
                continue
            }
            guard let str = axAttr(el, kAXValueAttribute) as? NSString else { continue }
            let n = str.length
            guard n > 0 else { continue }
            var units = [UInt16](repeating: 0, count: n)
            str.getCharacters(&units, range: NSRange(location: 0, length: n))
            if cursor + n <= text.count {
                var found: Int?
                for i in cursor...(text.count - n) {
                    var eq = true
                    for j in 0..<n {
                        if text[i + j] != units[j] {
                            eq = false
                            break
                        }
                    }
                    if eq {
                        found = i
                        break
                    }
                }
                if let start = found {
                    cursor = start + n
                    runs.append(AXRun(start: start, end: cursor, element: el))
                }
            }
        }
        return Unmanaged.passRetained(AXRunsBox(runs)).toOpaque()
    }
}

@_cdecl("fettle_ax_runs_bounds")
public func fettle_ax_runs_bounds(
    _ runsPtr: UnsafeMutableRawPointer,
    _ start: Int,
    _ end: Int,
    _ outX: UnsafeMutablePointer<Double>,
    _ outY: UnsafeMutablePointer<Double>,
    _ outW: UnsafeMutablePointer<Double>,
    _ outH: UnsafeMutablePointer<Double>
) -> Int32 {
    autoreleasepool {
        let box = Unmanaged<AXRunsBox>.fromOpaque(runsPtr).takeUnretainedValue()
        let runs = box.runs
        var lo = 0
        var hi = runs.count
        while lo < hi {
            let mid = (lo + hi) / 2
            if runs[mid].end <= start {
                lo = mid + 1
            } else {
                hi = mid
            }
        }
        guard lo < runs.count, runs[lo].start <= start else { return 0 }
        let run = runs[lo]
        let clampedEnd = min(end, run.end)
        guard let r = axBounds(run.element, start - run.start, clampedEnd - start) else { return 0 }
        outX.pointee = r.origin.x
        outY.pointee = r.origin.y
        outW.pointee = r.size.width
        outH.pointee = r.size.height
        return 1
    }
}

@_cdecl("fettle_ax_runs_free")
public func fettle_ax_runs_free(_ ptr: UnsafeMutableRawPointer?) {
    guard let ptr else { return }
    _ = Unmanaged<AXRunsBox>.fromOpaque(ptr).takeRetainedValue()
}

@_cdecl("fettle_ax_watch_new")
public func fettle_ax_watch_new(_ pid: Int32) -> UnsafeMutableRawPointer? {
    guard let w = AXWatchBox(pid: pid) else { return nil }
    return Unmanaged.passRetained(w).toOpaque()
}

@_cdecl("fettle_ax_watch_take_changed")
public func fettle_ax_watch_take_changed(_ ptr: UnsafeMutableRawPointer?) -> Int32 {
    guard let ptr else { return 0 }
    let w = Unmanaged<AXWatchBox>.fromOpaque(ptr).takeUnretainedValue()
    return w.takeChanged() ? 1 : 0
}

@_cdecl("fettle_ax_watch_free")
public func fettle_ax_watch_free(_ ptr: UnsafeMutableRawPointer?) {
    guard let ptr else { return }
    _ = Unmanaged<AXWatchBox>.fromOpaque(ptr).takeRetainedValue()
}

@_cdecl("fettle_ax_waker_new")
public func fettle_ax_waker_new() -> UnsafeMutableRawPointer? {
    guard let w = AXWakerBox() else { return nil }
    return Unmanaged.passRetained(w).toOpaque()
}

@_cdecl("fettle_ax_waker_wake")
public func fettle_ax_waker_wake(_ ptr: UnsafeMutableRawPointer?) {
    guard let ptr else { return }
    let w = Unmanaged<AXWakerBox>.fromOpaque(ptr).takeUnretainedValue()
    w.wake()
}

@_cdecl("fettle_ax_waker_free")
public func fettle_ax_waker_free(_ ptr: UnsafeMutableRawPointer?) {
    guard let ptr else { return }
    _ = Unmanaged<AXWakerBox>.fromOpaque(ptr).takeRetainedValue()
}

@_cdecl("fettle_ax_wait")
public func fettle_ax_wait(_ seconds: Double) {
    CFRunLoopRunInMode(.defaultMode, max(0, seconds), true)
}
