import Foundation
#if canImport(FoundationModels)
import FoundationModels
#endif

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
                    if full.utf8.count > emitted.utf8.count && full.hasPrefix(emitted) {
                        let start = full.utf8.index(full.utf8.startIndex, offsetBy: emitted.utf8.count)
                        let delta = String(full[start...])
                        emitted = full
                        withUTF8Bytes(delta) { ptr, count in
                            if let ptr, count > 0 {
                                onDelta(reqID, ptr, count)
                            }
                        }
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
                withUTF8Bytes(err.localizedDescription) { ptr, count in
                    onDone(reqID, code, ptr, count)
                }
            } catch {
                withUTF8Bytes(error.localizedDescription) { ptr, count in
                    onDone(reqID, 4, ptr, count)
                }
            }
        }
        box.set { task.cancel() }
        return Unmanaged.passRetained(box).toOpaque()
    }
    #endif

    withUTF8Bytes("macOS 26 or later is required for Apple's on-device model") { ptr, count in
        onDone(reqID, 4, ptr, count)
    }
    return Unmanaged.passRetained(box).toOpaque()
}

@_cdecl("fettle_on_device_end")
public func fettle_on_device_end(_ token: UnsafeMutableRawPointer?) {
    guard let token else { return }
    let box = Unmanaged<CancelBox>.fromOpaque(token).takeRetainedValue()
    box.cancel()
}
