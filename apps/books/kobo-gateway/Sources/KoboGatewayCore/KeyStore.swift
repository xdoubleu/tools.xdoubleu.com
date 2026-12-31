import Foundation
import Security

public protocol UpdateKeyStoring {
    func hasKey() -> Bool
    func readKey() -> String?
    func saveKey(_ token: String) throws
    func clearKey() throws
}

public enum KeyStoreError: Error {
    case unexpectedStatus(OSStatus)
}

public final class KeychainUpdateKeyStore: UpdateKeyStoring {
    public static let service = "com.xdoubleu.tools.kobo-gateway.update-key"
    public static let account = "pocket-id"

    public init() {}

    public func hasKey() -> Bool {
        readKey() != nil
    }

    public func readKey() -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.service,
            kSecAttrAccount as String: Self.account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        guard status == errSecSuccess, let data = item as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    public func saveKey(_ token: String) throws {
        let data = Data(token.utf8)
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.service,
            kSecAttrAccount as String: Self.account,
        ]
        let attrs: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock,
        ]
        let status = SecItemUpdate(query as CFDictionary, attrs as CFDictionary)
        if status == errSecItemNotFound {
            var add = query
            add[kSecValueData as String] = data
            add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
            let added = SecItemAdd(add as CFDictionary, nil)
            guard added == errSecSuccess else { throw KeyStoreError.unexpectedStatus(added) }
        } else if status != errSecSuccess {
            throw KeyStoreError.unexpectedStatus(status)
        }
    }

    public func clearKey() throws {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.service,
            kSecAttrAccount as String: Self.account,
        ]
        let status = SecItemDelete(query as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw KeyStoreError.unexpectedStatus(status)
        }
    }
}

public final class MemoryUpdateKeyStore: UpdateKeyStoring {
    private var token: String?

    public init(token: String? = nil) {
        self.token = token
    }

    public func hasKey() -> Bool {
        token != nil
    }

    public func readKey() -> String? {
        token
    }

    public func saveKey(_ token: String) throws {
        self.token = token
    }

    public func clearKey() throws {
        token = nil
    }
}
