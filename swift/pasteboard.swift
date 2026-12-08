import AppKit
import Carbon
import Foundation

// MARK: - Pasteboard, RTF & Key Events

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
        guard let count = readU32(runsData, &at), Int(count) <= (runsData.count - at) / 4 else {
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
