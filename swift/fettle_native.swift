import AppKit
import ApplicationServices
import AVFoundation
import CoreFoundation
import CoreGraphics
import Darwin
import Foundation
import Security
import Speech

#if canImport(FoundationModels)
import FoundationModels
#endif

// MARK: - Memory & Binary Framing Helpers

private func copyToHeap(_ data: Data) -> (UnsafeMutablePointer<UInt8>?, Int) {
    let count = data.count
    guard count > 0 else { return (nil, 0) }
    let ptr = UnsafeMutablePointer<UInt8>.allocate(capacity: count)
    data.copyBytes(to: ptr, count: count)
    return (ptr, count)
}

private func copyStringToHeap(_ s: String) -> (UnsafeMutablePointer<UInt8>?, Int) {
    copyToHeap(Data(s.utf8))
}

private func appendU32(_ buf: inout Data, _ v: UInt32) {
    var le = v.littleEndian
    withUnsafeBytes(of: &le) { buf.append(contentsOf: $0) }
}

private func readU32(_ data: Data, _ at: inout Int) -> UInt32? {
    guard at + 4 <= data.count else { return nil }
    var v: UInt32 = 0
    _ = withUnsafeMutableBytes(of: &v) { dst in
        data.copyBytes(to: dst, from: at..<(at + 4))
    }
    at += 4
    return UInt32(littleEndian: v)
}

@_cdecl("fettle_free_bytes")
public func fettle_free_bytes(_ ptr: UnsafeMutablePointer<UInt8>?) {
    ptr?.deallocate()
}

// MARK: - On-Device Apple Intelligence (FoundationModels)

public typealias FettleDeltaCallback = @convention(c) (UInt64, UnsafePointer<UInt8>?, Int) -> Void
public typealias FettleDoneCallback = @convention(c) (UInt64, Int32, UnsafePointer<UInt8>?, Int) -> Void

private final class CancelBox: @unchecked Sendable {
    private let lock = NSLock()
    private var cancelFn: (() -> Void)?
    private var cancelled = false

    func set(_ fn: @escaping () -> Void) {
        lock.lock()
        let already = cancelled
        if !already { cancelFn = fn }
        lock.unlock()
        if already { fn() }
    }

    func cancel() {
        lock.lock()
        cancelled = true
        let fn = cancelFn
        cancelFn = nil
        lock.unlock()
        fn?()
    }
}

@_cdecl("fettle_on_device_status")
public func fettle_on_device_status() -> Int32 {
    #if canImport(FoundationModels)
    if #available(macOS 26.0, *) {
        switch SystemLanguageModel.default.availability {
        case .available:
            return 0
        case .unavailable(.deviceNotEligible):
            return 2
        case .unavailable(.appleIntelligenceNotEnabled):
            return 3
        case .unavailable(.modelNotReady):
            return 4
        case .unavailable(_):
            return 4
        }
    }
    return 1
    #else
    return 1
    #endif
}

@_cdecl("fettle_on_device_stream")
public func fettle_on_device_stream(
    _ reqID: UInt64,
    _ instructionsPtr: UnsafePointer<CChar>?,
    _ promptPtr: UnsafePointer<CChar>?,
    _ onDelta: FettleDeltaCallback,
    _ onDone: FettleDoneCallback
) -> UnsafeMutableRawPointer? {
    let instructions = instructionsPtr.map { String(cString: $0) } ?? ""
    let prompt = promptPtr.map { String(cString: $0) } ?? ""
    let box = CancelBox()

    #if canImport(FoundationModels)
    if #available(macOS 26.0, *) {
        let task = Task {
            do {
                let session = LanguageModelSession(instructions: instructions)
                var emitted = ""
                let stream = session.streamResponse(to: prompt)
                for try await partial in stream {
                    try Task.checkCancellation()
                    let full = partial.content
                    if full.count > emitted.count && full.hasPrefix(emitted) {
                        let delta = String(full.dropFirst(emitted.count))
                        emitted = full
                        delta.utf8.withContiguousStorageIfAvailable { buf in
                            if let base = buf.baseAddress, buf.count > 0 {
                                onDelta(reqID, base, buf.count)
                            }
                        } ?? {
                            let arr = Array(delta.utf8)
                            arr.withUnsafeBufferPointer { buf in
                                if let base = buf.baseAddress, buf.count > 0 {
                                    onDelta(reqID, base, buf.count)
                                }
                            }
                        }()
                    }
                }
                onDone(reqID, 0, nil, 0)
            } catch is CancellationError {
                onDone(reqID, 5, nil, 0)
            } catch let err as LanguageModelSession.GenerationError {
                let code: Int32
                switch err {
                case .exceededContextWindowSize:
                    code = 1
                case .unsupportedLanguageOrLocale:
                    code = 2
                case .guardrailViolation, .refusal:
                    code = 3
                default:
                    code = 4
                }
                let msg = Array(err.localizedDescription.utf8)
                msg.withUnsafeBufferPointer { buf in
                    onDone(reqID, code, buf.baseAddress, buf.count)
                }
            } catch {
                let msg = Array(error.localizedDescription.utf8)
                msg.withUnsafeBufferPointer { buf in
                    onDone(reqID, 4, buf.baseAddress, buf.count)
                }
            }
        }
        box.set { task.cancel() }
        return Unmanaged.passRetained(box).toOpaque()
    }
    #endif

    let msg = Array("macOS 26 or later is required for Apple's on-device model".utf8)
    msg.withUnsafeBufferPointer { buf in
        onDone(reqID, 4, buf.baseAddress, buf.count)
    }
    return Unmanaged.passRetained(box).toOpaque()
}

@_cdecl("fettle_on_device_end")
public func fettle_on_device_end(_ token: UnsafeMutableRawPointer?) {
    guard let token else { return }
    let box = Unmanaged<CancelBox>.fromOpaque(token).takeRetainedValue()
    box.cancel()
}

// MARK: - Keychain

@_cdecl("fettle_keychain_set")
public func fettle_keychain_set(
    _ servicePtr: UnsafePointer<CChar>,
    _ accountPtr: UnsafePointer<CChar>,
    _ dataPtr: UnsafePointer<UInt8>?,
    _ dataLen: Int
) -> Int32 {
    let service = String(cString: servicePtr)
    let account = String(cString: accountPtr)
    let value = (dataPtr != nil && dataLen > 0) ? Data(bytes: dataPtr!, count: dataLen) : Data()

    let query: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: service,
        kSecAttrAccount as String: account,
    ]
    let attrs: [String: Any] = [
        kSecValueData as String: value,
    ]
    var status = SecItemUpdate(query as CFDictionary, attrs as CFDictionary)
    if status == errSecItemNotFound {
        var add = query
        add[kSecValueData as String] = value
        status = SecItemAdd(add as CFDictionary, nil)
    }
    return Int32(status)
}

@_cdecl("fettle_keychain_get")
public func fettle_keychain_get(
    _ servicePtr: UnsafePointer<CChar>,
    _ accountPtr: UnsafePointer<CChar>,
    _ outLen: UnsafeMutablePointer<Int>,
    _ outStatus: UnsafeMutablePointer<Int32>
) -> UnsafeMutablePointer<UInt8>? {
    let service = String(cString: servicePtr)
    let account = String(cString: accountPtr)
    let query: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: service,
        kSecAttrAccount as String: account,
        kSecReturnData as String: true,
        kSecMatchLimit as String: kSecMatchLimitOne,
    ]
    var item: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &item)
    outStatus.pointee = Int32(status)
    guard status == errSecSuccess, let data = item as? Data else {
        outLen.pointee = 0
        return nil
    }
    let (ptr, len) = copyToHeap(data)
    outLen.pointee = len
    return ptr
}

@_cdecl("fettle_keychain_delete")
public func fettle_keychain_delete(
    _ servicePtr: UnsafePointer<CChar>,
    _ accountPtr: UnsafePointer<CChar>
) -> Int32 {
    let service = String(cString: servicePtr)
    let account = String(cString: accountPtr)
    let query: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: service,
        kSecAttrAccount as String: account,
    ]
    let status = SecItemDelete(query as CFDictionary)
    if status == errSecItemNotFound {
        return 0
    }
    return Int32(status)
}

// MARK: - Pasteboard, RTF, Key Events, Screen Geometry, Utilities

private final class PasteboardSnapshot {
    let changeCount: Int
    let items: [[(NSPasteboard.PasteboardType, Data)]]

    init() {
        let pb = NSPasteboard.general
        self.changeCount = pb.changeCount
        var captured: [[(NSPasteboard.PasteboardType, Data)]] = []
        for item in pb.pasteboardItems ?? [] {
            var pairs: [(NSPasteboard.PasteboardType, Data)] = []
            for t in item.types {
                if let data = item.data(forType: t) {
                    pairs.append((t, data))
                }
            }
            if !pairs.isEmpty {
                captured.append(pairs)
            }
        }
        self.items = captured
    }

    func restore(expectedChangeCount: Int) {
        let pb = NSPasteboard.general
        guard pb.changeCount == expectedChangeCount else { return }
        pb.clearContents()
        guard !items.isEmpty else { return }
        let writing: [NSPasteboardItem] = items.map { pairs in
            let item = NSPasteboardItem()
            for (t, data) in pairs {
                item.setData(data, forType: t)
            }
            return item
        }
        pb.writeObjects(writing)
    }
}

@_cdecl("fettle_pb_change_count")
public func fettle_pb_change_count() -> Int64 {
    autoreleasepool {
        Int64(NSPasteboard.general.changeCount)
    }
}

@_cdecl("fettle_pb_snapshot_take")
public func fettle_pb_snapshot_take(_ outChangeCount: UnsafeMutablePointer<Int64>) -> UnsafeMutableRawPointer {
    autoreleasepool {
        let snap = PasteboardSnapshot()
        outChangeCount.pointee = Int64(snap.changeCount)
        return Unmanaged.passRetained(snap).toOpaque()
    }
}

@_cdecl("fettle_pb_snapshot_restore")
public func fettle_pb_snapshot_restore(_ ptr: UnsafeMutableRawPointer?, _ expectedChangeCount: Int64) {
    guard let ptr else { return }
    autoreleasepool {
        let snap = Unmanaged<PasteboardSnapshot>.fromOpaque(ptr).takeRetainedValue()
        snap.restore(expectedChangeCount: Int(expectedChangeCount))
    }
}

@_cdecl("fettle_pb_snapshot_free")
public func fettle_pb_snapshot_free(_ ptr: UnsafeMutableRawPointer?) {
    guard let ptr else { return }
    _ = Unmanaged<PasteboardSnapshot>.fromOpaque(ptr).takeRetainedValue()
}

/// Returns binary-framed `[u32 textLen][utf8 text][u32 itemCount]([u32 kindLen][kind][u32 dataLen][data])...`.
@_cdecl("fettle_pb_read_first_item")
public func fettle_pb_read_first_item(_ outLen: UnsafeMutablePointer<Int>) -> UnsafeMutablePointer<UInt8>? {
    autoreleasepool {
        let pb = NSPasteboard.general
        let text = pb.string(forType: .string) ?? ""
        var buf = Data()
        let textData = Data(text.utf8)
        appendU32(&buf, UInt32(textData.count))
        buf.append(textData)

        var pairs: [(String, Data)] = []
        if let first = pb.pasteboardItems?.first {
            for t in first.types {
                if let d = first.data(forType: t) {
                    pairs.append((t.rawValue, d))
                }
            }
        }
        appendU32(&buf, UInt32(pairs.count))
        for (k, d) in pairs {
            let kd = Data(k.utf8)
            appendU32(&buf, UInt32(kd.count))
            buf.append(kd)
            appendU32(&buf, UInt32(d.count))
            buf.append(d)
        }
        let (ptr, len) = copyToHeap(buf)
        outLen.pointee = len
        return ptr
    }
}

/// Writes binary-framed `[u32 count]([u32 kindLen][kind][u32 dataLen][data])...` plus TransientType.
@_cdecl("fettle_pb_write_transient")
public func fettle_pb_write_transient(_ bufPtr: UnsafePointer<UInt8>?, _ bufLen: Int) -> Int64 {
    autoreleasepool {
        let item = NSPasteboardItem()
        if let bufPtr, bufLen >= 4 {
            let data = Data(bytes: bufPtr, count: bufLen)
            var at = 0
            if let count = readU32(data, &at) {
                for _ in 0..<count {
                    guard let kLen = readU32(data, &at), at + Int(kLen) <= data.count else { break }
                    let kind = String(decoding: data[at..<(at + Int(kLen))], as: UTF8.self)
                    at += Int(kLen)
                    guard let dLen = readU32(data, &at), at + Int(dLen) <= data.count else { break }
                    let payload = data.subdata(in: at..<(at + Int(dLen)))
                    at += Int(dLen)
                    item.setData(payload, forType: NSPasteboard.PasteboardType(kind))
                }
            }
        }
        item.setData(Data(), forType: NSPasteboard.PasteboardType("org.nspasteboard.TransientType"))
        let pb = NSPasteboard.general
        pb.clearContents()
        pb.writeObjects([item])
        return Int64(pb.changeCount)
    }
}

@_cdecl("fettle_post_cmd_key")
public func fettle_post_cmd_key(_ keycode: UInt16) {
    let source = CGEventSource(stateID: .privateState)
    for down in [true, false] {
        if let ev = CGEvent(keyboardEventSource: source, virtualKey: CGKeyCode(keycode), keyDown: down) {
            ev.flags = .maskCommand
            ev.post(tap: .cghidEventTap)
        }
    }
}

/// Extracts NSAttributedString attribute runs from RTF bytes as `[u32 count]([u32 len][utf8])...`.
@_cdecl("fettle_rtf_extract_runs")
public func fettle_rtf_extract_runs(
    _ rtfPtr: UnsafePointer<UInt8>?,
    _ rtfLen: Int,
    _ outLen: UnsafeMutablePointer<Int>
) -> UnsafeMutablePointer<UInt8>? {
    autoreleasepool {
        guard let rtfPtr, rtfLen > 0 else {
            outLen.pointee = 0
            return nil
        }
        let data = Data(bytes: rtfPtr, count: rtfLen)
        guard let attr = NSAttributedString(rtf: data, documentAttributes: nil) else {
            outLen.pointee = 0
            return nil
        }
        let nsStr = attr.string as NSString
        var runs: [String] = []
        var at = 0
        while at < nsStr.length {
            var eff = NSRange(location: 0, length: 0)
            _ = attr.attributes(at: at, effectiveRange: &eff)
            guard eff.length > 0 else { break }
            runs.append(nsStr.substring(with: eff))
            at = eff.location + eff.length
        }
        var out = Data()
        appendU32(&out, UInt32(runs.count))
        for r in runs {
            let rd = Data(r.utf8)
            appendU32(&out, UInt32(rd.count))
            out.append(rd)
        }
        let (ptr, len) = copyToHeap(out)
        outLen.pointee = len
        return ptr
    }
}

/// Rebuilds RTF bytes by replacing each attribute run's text with the updated runs in `runsPtr`.
@_cdecl("fettle_rtf_apply_runs")
public func fettle_rtf_apply_runs(
    _ rtfPtr: UnsafePointer<UInt8>?,
    _ rtfLen: Int,
    _ runsPtr: UnsafePointer<UInt8>?,
    _ runsLen: Int,
    _ outLen: UnsafeMutablePointer<Int>
) -> UnsafeMutablePointer<UInt8>? {
    autoreleasepool {
        guard let rtfPtr, rtfLen > 0, let runsPtr, runsLen >= 4 else {
            outLen.pointee = 0
            return nil
        }
        let rtfData = Data(bytes: rtfPtr, count: rtfLen)
        guard let attr = NSAttributedString(rtf: rtfData, documentAttributes: nil) else {
            outLen.pointee = 0
            return nil
        }
        let runsData = Data(bytes: runsPtr, count: runsLen)
        var at = 0
        guard let count = readU32(runsData, &at) else {
            outLen.pointee = 0
            return nil
        }
        var texts: [String] = []
        texts.reserveCapacity(Int(count))
        for _ in 0..<count {
            guard let n = readU32(runsData, &at), at + Int(n) <= runsData.count else {
                outLen.pointee = 0
                return nil
            }
            texts.append(String(decoding: runsData[at..<(at + Int(n))], as: UTF8.self))
            at += Int(n)
        }

        let nsStr = attr.string as NSString
        var styles: [[NSAttributedString.Key: Any]] = []
        var pos = 0
        while pos < nsStr.length {
            var eff = NSRange(location: 0, length: 0)
            let dict = attr.attributes(at: pos, effectiveRange: &eff)
            guard eff.length > 0 else { break }
            styles.append(dict)
            pos = eff.location + eff.length
        }
        guard styles.count == texts.count else {
            outLen.pointee = 0
            return nil
        }
        let rebuilt = NSMutableAttributedString()
        for (text, style) in zip(texts, styles) {
            if !text.isEmpty {
                rebuilt.append(NSAttributedString(string: text, attributes: style))
            }
        }
        guard let out = rebuilt.rtf(from: NSRange(location: 0, length: rebuilt.length), documentAttributes: [:]) else {
            outLen.pointee = 0
            return nil
        }
        let (ptr, len) = copyToHeap(out)
        outLen.pointee = len
        return ptr
    }
}

@_cdecl("fettle_ax_trusted")
public func fettle_ax_trusted(_ prompt: Int32) -> Int32 {
    let key = kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String
    let opts = [key: prompt != 0] as CFDictionary
    return AXIsProcessTrustedWithOptions(opts) ? 1 : 0
}

@_cdecl("fettle_open_url")
public func fettle_open_url(_ urlPtr: UnsafePointer<CChar>) -> Int32 {
    let s = String(cString: urlPtr)
    guard let url = URL(string: s) else { return 0 }
    return NSWorkspace.shared.open(url) ? 1 : 0
}

@_cdecl("fettle_preferred_languages")
public func fettle_preferred_languages(_ outLen: UnsafeMutablePointer<Int>) -> UnsafeMutablePointer<UInt8>? {
    let joined = Locale.preferredLanguages.joined(separator: "\n")
    let (ptr, len) = copyStringToHeap(joined)
    outLen.pointee = len
    return ptr
}

@_cdecl("fettle_exchange_paths")
public func fettle_exchange_paths(_ aPtr: UnsafePointer<CChar>, _ bPtr: UnsafePointer<CChar>) -> Int32 {
    let rc = renamex_np(aPtr, bPtr, UInt32(RENAME_SWAP))
    return rc == 0 ? 0 : errno
}

private func screenAt(_ screens: [NSScreen], x: CGFloat, y: CGFloat) -> NSScreen? {
    let pt = NSPoint(x: x, y: y)
    return screens.first(where: { NSPointInRect(pt, $0.frame) }) ?? screens.first
}

@_cdecl("fettle_top_center_under_pointer")
public func fettle_top_center_under_pointer(
    _ width: Double,
    _ margin: Double,
    _ outX: UnsafeMutablePointer<Double>,
    _ outY: UnsafeMutablePointer<Double>
) -> Int32 {
    let screens = NSScreen.screens
    guard let primary = screens.first else { return 0 }
    let primaryH = primary.frame.size.height
    let pointer = NSEvent.mouseLocation
    guard let screen = screenAt(screens, x: pointer.x, y: pointer.y) else { return 0 }
    let area = screen.visibleFrame
    let x = area.origin.x + (area.size.width - width) / 2.0
    let y = primaryH - (area.origin.y + area.size.height) + margin
    outX.pointee = x.rounded()
    outY.pointee = y.rounded()
    return 1
}

@_cdecl("fettle_over_word")
public func fettle_over_word(
    _ wx: Double,
    _ wy: Double,
    _ ww: Double,
    _ wh: Double,
    _ width: Double,
    _ height: Double,
    _ gap: Double,
    _ outX: UnsafeMutablePointer<Double>,
    _ outY: UnsafeMutablePointer<Double>
) -> Int32 {
    let screens = NSScreen.screens
    guard let primary = screens.first else { return 0 }
    let primaryH = primary.frame.size.height
    let middle = wx + ww / 2.0
    guard let screen = screenAt(screens, x: middle, y: primaryH - wy) else { return 0 }
    let area = screen.visibleFrame
    let x = min(max(middle - width / 2.0, area.origin.x), area.origin.x + area.size.width - width)
    let areaTop = primaryH - (area.origin.y + area.size.height)
    let areaBottom = primaryH - area.origin.y
    let above = wy - gap - height
    let y = (above >= areaTop) ? above : min(wy + wh + gap, areaBottom - height)
    outX.pointee = x.rounded()
    outY.pointee = y.rounded()
    return 1
}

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
    private var asked: [pid_t: String?] = [:]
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
        if asked[pid] == nil {
            asked[pid] = exposeWebContent(app, id)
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
        for (pid, attr) in asked {
            guard let attr else { continue }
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

@_cdecl("fettle_ax_field_selection")
public func fettle_ax_field_selection(
    _ ptr: UnsafeMutableRawPointer,
    _ outStart: UnsafeMutablePointer<Int>,
    _ outEnd: UnsafeMutablePointer<Int>
) -> Int32 {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        guard let v = axAttr(f.element, kAXSelectedTextRangeAttribute),
              CFGetTypeID(v) == AXValueGetTypeID()
        else { return 0 }
        var r = CFRange(location: 0, length: 0)
        guard AXValueGetValue(v as! AXValue, .cfRange, &r), r.location >= 0, r.length >= 0 else { return 0 }
        outStart.pointee = r.location
        outEnd.pointee = r.location + r.length
        return 1
    }
}

@_cdecl("fettle_ax_field_visible")
public func fettle_ax_field_visible(
    _ ptr: UnsafeMutableRawPointer,
    _ outStart: UnsafeMutablePointer<Int>,
    _ outEnd: UnsafeMutablePointer<Int>
) -> Int32 {
    autoreleasepool {
        let f = Unmanaged<AXFieldBox>.fromOpaque(ptr).takeUnretainedValue()
        guard let v = axAttr(f.element, kAXVisibleCharacterRangeAttribute),
              CFGetTypeID(v) == AXValueGetTypeID()
        else { return 0 }
        var r = CFRange(location: 0, length: 0)
        guard AXValueGetValue(v as! AXValue, .cfRange, &r), r.location >= 0, r.length >= 0 else { return 0 }
        outStart.pointee = r.location
        outEnd.pointee = r.location + r.length
        return 1
    }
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

    func show(_ newLines: [FettleLine]) {
        if newLines.isEmpty {
            hide()
            return
        }
        guard let primary = NSScreen.screens.first else { return }
        let height = primary.frame.size.height

        words = newLines.map { l in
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
        lines = newLines
    }

    func hide() {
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
        clickMonitor = NSEvent.addGlobalMonitorForEvents(matching: .leftMouseDown) { _ in
            let pt = NSEvent.mouseLocation
            cb(Double(pt.x), Double(pt.y))
        }
    }

    func stopClicks() {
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

// MARK: - Dictation (AVAudioEngine + SFSpeechRecognizer)

public typealias FettleAuthCallback = @convention(c) (UInt64, Int32) -> Void
public typealias FettleDictationWordsCallback = @convention(c) (UInt64, UnsafePointer<UInt8>?, Int, Int32, Int32) -> Void
public typealias FettleDictationLevelCallback = @convention(c) (UInt64, Float) -> Void
public typealias FettleDictationErrorCallback = @convention(c) (UInt64, UnsafePointer<UInt8>?, Int) -> Void

private let speechNoSpeechCode = 1110

private final class DictationSession: @unchecked Sendable {
    let engine = AVAudioEngine()
    let request = SFSpeechAudioBufferRecognitionRequest()
    var task: SFSpeechRecognitionTask?
    private let lock = NSLock()
    private var stopped = false

    func stop() {
        lock.lock()
        let already = stopped
        stopped = true
        lock.unlock()
        if already { return }
        engine.stop()
        engine.inputNode.removeTap(onBus: 0)
        request.endAudio()
    }

    func cancel() {
        stop()
        task?.cancel()
        task = nil
    }
}

private let dictationLock = NSLock()
private var activeDictation: DictationSession?

private func audioLevel(_ buffer: AVAudioPCMBuffer) -> Float? {
    guard let channels = buffer.floatChannelData else { return nil }
    let n = Int(buffer.frameLength)
    guard n > 0 else { return nil }
    let samples = UnsafeBufferPointer(start: channels[0], count: n)
    var sum: Float = 0
    for s in samples { sum += s * s }
    let rms = sqrt(sum / Float(n))
    let db = 20.0 * log10(max(rms, 1e-6))
    return min(max((db + 50.0) / 40.0, 0.0), 1.0)
}

@_cdecl("fettle_dictation_authorize")
public func fettle_dictation_authorize(_ reqID: UInt64, _ cb: FettleAuthCallback) {
    func checkMic() {
        switch AVCaptureDevice.authorizationStatus(for: .audio) {
        case .authorized:
            cb(reqID, 0)
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .audio) { granted in
                cb(reqID, granted ? 0 : 2)
            }
        default:
            cb(reqID, 2)
        }
    }

    switch SFSpeechRecognizer.authorizationStatus() {
    case .authorized:
        checkMic()
    case .notDetermined:
        SFSpeechRecognizer.requestAuthorization { status in
            if status == .authorized {
                checkMic()
            } else {
                cb(reqID, 1)
            }
        }
    default:
        cb(reqID, 1)
    }
}

@_cdecl("fettle_dictation_start")
public func fettle_dictation_start(
    _ reqID: UInt64,
    _ onWords: FettleDictationWordsCallback,
    _ onLevel: FettleDictationLevelCallback,
    _ onError: FettleDictationErrorCallback
) -> Int32 {
    guard let recognizer = SFSpeechRecognizer(), recognizer.isAvailable else {
        return 3
    }
    let session = DictationSession()
    session.request.shouldReportPartialResults = true
    session.request.addsPunctuation = true
    if recognizer.supportsOnDeviceRecognition {
        session.request.requiresOnDeviceRecognition = true
    }

    let input = session.engine.inputNode
    let format = input.outputFormat(forBus: 0)
    let req = session.request
    input.installTap(onBus: 0, bufferSize: 1024, format: format) { buffer, _ in
        req.append(buffer)
        if let lvl = audioLevel(buffer) {
            onLevel(reqID, lvl)
        }
    }

    session.task = recognizer.recognitionTask(with: session.request) { result, error in
        if let result {
            let text = result.bestTranscription.formattedString
            let pause: Int32 = result.speechRecognitionMetadata != nil ? 1 : 0
            let isFinal: Int32 = result.isFinal ? 1 : 0
            let bytes = Array(text.utf8)
            bytes.withUnsafeBufferPointer { buf in
                onWords(reqID, buf.baseAddress, buf.count, pause, isFinal)
            }
        } else if let error = error as NSError? {
            if error.code == speechNoSpeechCode {
                onWords(reqID, nil, 0, 0, 1)
            } else {
                let bytes = Array(error.localizedDescription.utf8)
                bytes.withUnsafeBufferPointer { buf in
                    onError(reqID, buf.baseAddress, buf.count)
                }
            }
        }
    }

    session.engine.prepare()
    do {
        try session.engine.start()
    } catch {
        session.cancel()
        let bytes = Array(error.localizedDescription.utf8)
        bytes.withUnsafeBufferPointer { buf in
            onError(reqID, buf.baseAddress, buf.count)
        }
        return 4
    }

    dictationLock.lock()
    let prev = activeDictation
    activeDictation = session
    dictationLock.unlock()
    prev?.cancel()
    return 0
}

@_cdecl("fettle_dictation_stop")
public func fettle_dictation_stop() {
    dictationLock.lock()
    let s = activeDictation
    dictationLock.unlock()
    s?.stop()
}

@_cdecl("fettle_dictation_cancel")
public func fettle_dictation_cancel() {
    dictationLock.lock()
    let s = activeDictation
    activeDictation = nil
    dictationLock.unlock()
    s?.cancel()
}

// Configure the main MyGo nonactivating panel so macOS routes mouseMoved events
// to it instead of letting hover pass through to the active app behind it.
@_cdecl("fettle_configure_panel")
public func fettle_configure_panel() {
    let apply = {
        for win in NSApp.windows {
            if let panel = win as? NSPanel, !panel.ignoresMouseEvents {
                panel.acceptsMouseMovedEvents = true
            }
        }
    }
    if Thread.isMainThread {
        apply()
    } else {
        DispatchQueue.main.async(execute: apply)
    }
}
