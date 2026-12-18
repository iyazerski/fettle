import AVFoundation
import Foundation

public typealias FettleAuthCallback = @convention(c) (UInt64, Int32) -> Void
public typealias FettleAudioCallback = @convention(c) (UInt64, UnsafePointer<Float>, Int, Int) -> Void

// Start and stop run on the UI thread. Only the tap runs on the audio thread.
private var activeEngine: AVAudioEngine?

@_cdecl("fettle_dictation_supported")
public func fettle_dictation_supported() -> Int32 {
    #if arch(arm64)
    if #available(macOS 14, *) { return 1 }
    #endif
    return 0
}

@_cdecl("fettle_dictation_authorize")
public func fettle_dictation_authorize(_ reqID: UInt64, _ cb: FettleAuthCallback) {
    switch AVCaptureDevice.authorizationStatus(for: .audio) {
    case .authorized:
        cb(reqID, 0)
    case .notDetermined:
        AVCaptureDevice.requestAccess(for: .audio) { granted in
            cb(reqID, granted ? 0 : 1)
        }
    default:
        cb(reqID, 1)
    }
}

@_cdecl("fettle_dictation_start")
public func fettle_dictation_start(_ reqID: UInt64, _ onAudio: FettleAudioCallback) -> Int32 {
    fettle_dictation_stop()
    let engine = AVAudioEngine()
    let input = engine.inputNode
    let format = input.outputFormat(forBus: 0)
    guard format.channelCount > 0, (8000...192000).contains(format.sampleRate),
          format.commonFormat == .pcmFormatFloat32, !format.isInterleaved else { return 2 }

    let rate = Int(format.sampleRate)
    input.installTap(onBus: 0, bufferSize: 1024, format: format) { buffer, _ in
        guard let channel = buffer.floatChannelData?[0], buffer.frameLength > 0 else { return }
        onAudio(reqID, channel, Int(buffer.frameLength), rate)
    }
    engine.prepare()
    do {
        try engine.start()
    } catch {
        input.removeTap(onBus: 0)
        return 2
    }
    activeEngine = engine
    return 0
}

@_cdecl("fettle_dictation_stop")
public func fettle_dictation_stop() {
    guard let engine = activeEngine else { return }
    activeEngine = nil
    engine.stop()
    engine.inputNode.removeTap(onBus: 0)
}
