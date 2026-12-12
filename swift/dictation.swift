import AVFoundation
import Foundation
import Speech

// MARK: - Dictation (AVAudioEngine + SFSpeechRecognizer)

public typealias FettleAuthCallback = @convention(c) (UInt64, Int32) -> Void
public typealias FettleDictationWordsCallback = @convention(c) (UInt64, UnsafePointer<UInt8>?, Int, Int32, Int32) -> Void
public typealias FettleDictationLevelCallback = @convention(c) (UInt64, Float) -> Void
public typealias FettleDictationErrorCallback = @convention(c) (UInt64, UnsafePointer<UInt8>?, Int) -> Void

private let speechNoSpeechCode = 1110

private final class DictationSession: @unchecked Sendable {
    let engine = AVAudioEngine()
    let request = SFSpeechAudioBufferRecognitionRequest()
    private var task: SFSpeechRecognitionTask?
    private let lock = NSLock()
    private var stopped = false

    func setTask(_ t: SFSpeechRecognitionTask?) {
        lock.lock()
        task = t
        lock.unlock()
    }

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
        lock.lock()
        let t = task
        task = nil
        lock.unlock()
        t?.cancel()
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
    guard format.channelCount > 0, format.sampleRate > 0 else { return 3 }
    let req = session.request
    input.installTap(onBus: 0, bufferSize: 1024, format: format) { buffer, _ in
        req.append(buffer)
        if let lvl = audioLevel(buffer) {
            onLevel(reqID, lvl)
        }
    }

    session.engine.prepare()
    do {
        try session.engine.start()
    } catch {
        session.cancel()
        withUTF8Bytes(error.localizedDescription) { ptr, count in
            onError(reqID, ptr, count)
        }
        return 4
    }

    dictationLock.lock()
    let prev = activeDictation
    activeDictation = session
    dictationLock.unlock()
    prev?.cancel()

    let finishSession = { [weak session] in
        guard let session else { return }
        session.stop()
        dictationLock.lock()
        if activeDictation === session {
            activeDictation = nil
        }
        dictationLock.unlock()
    }

    session.setTask(recognizer.recognitionTask(with: session.request) { result, error in
        if let result {
            let text = result.bestTranscription.formattedString
            let pause: Int32 = result.speechRecognitionMetadata != nil ? 1 : 0
            let isFinal: Int32 = result.isFinal ? 1 : 0
            if result.isFinal {
                finishSession()
            }
            withUTF8Bytes(text) { ptr, count in
                onWords(reqID, ptr, count, pause, isFinal)
            }
        } else if let error = error as NSError? {
            finishSession()
            if error.code == speechNoSpeechCode {
                onWords(reqID, nil, 0, 0, 1)
            } else {
                withUTF8Bytes(error.localizedDescription) { ptr, count in
                    onError(reqID, ptr, count)
                }
            }
        }
    })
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
