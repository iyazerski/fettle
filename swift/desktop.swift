import AppKit
import ApplicationServices
import Foundation

// MARK: - Desktop Utilities, Screen Geometry & Panel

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
    guard let screen = screenAt(screens, x: middle, y: primaryH - (wy + wh / 2.0)) else { return 0 }
    let area = screen.visibleFrame
    let x = min(max(middle - width / 2.0, area.origin.x), area.origin.x + area.size.width - width)
    let areaTop = primaryH - (area.origin.y + area.size.height)
    let areaBottom = primaryH - area.origin.y
    let above = wy - gap - height
    let preferred = (above >= areaTop) ? above : (wy + wh + gap)
    let y = max(areaTop, min(preferred, areaBottom - height))
    outX.pointee = x.rounded()
    outY.pointee = y.rounded()
    return 1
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
