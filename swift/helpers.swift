import Foundation

// MARK: - Memory & Binary Framing Helpers

func copyToHeap(_ data: Data) -> (UnsafeMutablePointer<UInt8>?, Int) {
    let count = data.count
    guard count > 0 else { return (nil, 0) }
    let ptr = UnsafeMutablePointer<UInt8>.allocate(capacity: count)
    data.copyBytes(to: ptr, count: count)
    return (ptr, count)
}

func appendString(_ buf: inout Data, _ text: String) {
    appendU32(&buf, UInt32(text.utf8.count))
    buf.append(contentsOf: text.utf8)
}

func withUTF8Bytes(_ s: String, _ body: (UnsafePointer<UInt8>?, Int) -> Void) {
    var copy = s
    copy.withUTF8 { buf in
        body(buf.baseAddress, buf.count)
    }
}

func appendU32(_ buf: inout Data, _ v: UInt32) {
    var le = v.littleEndian
    withUnsafeBytes(of: &le) { buf.append(contentsOf: $0) }
}

func readU32(_ data: Data, _ at: inout Int) -> UInt32? {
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
