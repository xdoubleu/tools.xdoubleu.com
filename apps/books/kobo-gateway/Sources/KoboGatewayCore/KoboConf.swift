import Foundation

public let defaultKoboEndpoint = "https://storeapi.kobo.com"

private let targetSection = "OneStoreServices"
private let targetKey = "api_endpoint"
private let featureSettingsSection = "FeatureSettings"
private let showBookCoverKey = "ShowBookCover"
private let fullscreenCoverStretchKey = "FullscreenCoverStretch"

public struct ConfKeyValue: Equatable {
    public var key: String
    public var value: String

    public init(key: String, value: String) {
        self.key = key
        self.value = value
    }
}

public struct ConfSection: Equatable {
    public var name: String
    public var keys: [ConfKeyValue]

    public init(name: String, keys: [ConfKeyValue]) {
        self.name = name
        self.keys = keys
    }
}

public struct KoboConf: Equatable {
    public var sections: [ConfSection]

    public init(sections: [ConfSection] = []) {
        self.sections = sections
    }

    public init(parsing raw: String) {
        sections = []
        var sectionIndex = -1
        for rawLine in raw.split(separator: "\n", omittingEmptySubsequences: false) {
            let line = rawLine.trimmingCharacters(in: .whitespacesAndNewlines)
            if line.hasPrefix("["), line.hasSuffix("]") {
                let name = String(line.dropFirst().dropLast())
                if let existing = index(of: name) {
                    sectionIndex = existing
                } else {
                    sections.append(ConfSection(name: name, keys: []))
                    sectionIndex = sections.count - 1
                }
            } else if sectionIndex >= 0, let eq = line.firstIndex(of: "=") {
                let key = String(line[..<eq])
                let value = String(line[line.index(after: eq)...])
                setKey(sectionIndex: sectionIndex, key: key, value: value)
            }
        }
    }

    public func serialized() -> String {
        sections.map { section in
            var lines = ["[\(section.name)]"]
            lines.append(contentsOf: section.keys.map { "\($0.key)=\($0.value)" })
            return lines.joined(separator: "\n")
        }.joined(separator: "\n\n")
    }

    public func apiEndpoint() -> String {
        guard let sectionIndex = index(of: targetSection) else { return "" }
        return sections[sectionIndex].keys.first { $0.key == targetKey }?.value ?? ""
    }

    @discardableResult
    public mutating func setAPIEndpoint(_ endpoint: String) -> String {
        let original = apiEndpoint()
        let sectionIndex = ensureSection(targetSection)
        setKey(sectionIndex: sectionIndex, key: targetKey, value: endpoint)
        return original
    }

    public mutating func setFeatureSetting(_ key: String, _ value: String) {
        let sectionIndex = ensureSection(featureSettingsSection)
        setKey(sectionIndex: sectionIndex, key: key, value: value)
    }

    public func featureSetting(_ key: String) -> String {
        guard let sectionIndex = index(of: featureSettingsSection) else { return "" }
        return sections[sectionIndex].keys.first { $0.key == key }?.value ?? ""
    }

    public mutating func removeFeatureSetting(_ key: String) {
        guard let sectionIndex = index(of: featureSettingsSection) else { return }
        sections[sectionIndex].keys.removeAll { $0.key == key }
        if sections[sectionIndex].keys.isEmpty {
            sections.remove(at: sectionIndex)
        }
    }

    public mutating func configure(endpoint: String) -> String {
        let original = setAPIEndpoint(endpoint)
        setFeatureSetting(showBookCoverKey, "true")
        setFeatureSetting(fullscreenCoverStretchKey, "true")
        return original
    }

    public mutating func revert(endpoint: String) -> String {
        let original = setAPIEndpoint(endpoint)
        removeFeatureSetting(showBookCoverKey)
        removeFeatureSetting(fullscreenCoverStretchKey)
        return original
    }

    private func index(of name: String) -> Int? {
        sections.firstIndex { $0.name == name }
    }

    private mutating func ensureSection(_ name: String) -> Int {
        if let existing = index(of: name) {
            return existing
        }
        sections.append(ConfSection(name: name, keys: []))
        return sections.count - 1
    }

    private mutating func setKey(sectionIndex: Int, key: String, value: String) {
        if let existing = sections[sectionIndex].keys.firstIndex(where: { $0.key == key }) {
            sections[sectionIndex].keys[existing].value = value
        } else {
            sections[sectionIndex].keys.append(ConfKeyValue(key: key, value: value))
        }
    }
}
