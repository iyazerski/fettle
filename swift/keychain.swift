import Foundation
import Security

private func keychainQuery(_ service: UnsafePointer<CChar>, _ account: UnsafePointer<CChar>) -> [String: Any] {
    [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: String(cString: service),
        kSecAttrAccount as String: String(cString: account),
    ]
}

@_cdecl("fettle_keychain_set")
public func fettle_keychain_set(
    _ servicePtr: UnsafePointer<CChar>,
    _ accountPtr: UnsafePointer<CChar>,
    _ dataPtr: UnsafePointer<UInt8>?,
    _ dataLen: Int
) -> Int32 {
    guard let dataPtr, dataLen > 0 else { return errSecParam }
    let value = Data(bytes: dataPtr, count: dataLen)
    let query = keychainQuery(servicePtr, accountPtr)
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
    var query = keychainQuery(servicePtr, accountPtr)
    query[kSecReturnData as String] = true
    query[kSecMatchLimit as String] = kSecMatchLimitOne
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
    let query = keychainQuery(servicePtr, accountPtr)
    return SecItemDelete(query as CFDictionary)
}
